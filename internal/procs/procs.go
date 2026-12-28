// Package procs ends an official tool together with everything it started.
//
// A helper can leave its tool's group and session, and it loses its parent
// when the tool ends first. So none of those say whom it belongs to. What a
// program does keep is the environment it was started with. Every tool gets a
// mark there that nothing else has, and whatever carries the mark ends with
// the tool. A program is not found if it was given an empty environment, if it
// overwrites its own, as Redis does, or if others may not look into it. A web
// browser is left alone on purpose: a tool opens it to sign the person in, and
// from then on it is theirs, with everything else they have open in it and all
// that they open from it.
package procs

import (
	"bytes"
	"crypto/rand"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
)

const (
	// polite is how long a helper gets to end by itself after its tool.
	polite = 300 * time.Millisecond
	// giveUp is when to stop waiting for what even a kill does not end, such
	// as a program that hangs in a broken network drive.
	giveUp = 2 * time.Second
)

// Variable holds the marks in the environment of a tool.
var Variable = strings.ToUpper(brand.Name) + "_TILE"

var session = strings.ToUpper(brand.Name) + "_SESSION"

// Tool is an official tool and everything it starts.
type Tool struct {
	cmd *exec.Cmd
	id  []byte
}

// launchers are variables that a program gets when a desktop or a browser opens
// it for the person: from GLib, from any desktop for the new window, and from
// Chromium. CHROME_DESKTOP is not one of them. Every Electron app has it, and
// an agent can be working on one.
var launchers = []string{"GIO_LAUNCHED_DESKTOP_FILE", "DESKTOP_STARTUP_ID", "XDG_ACTIVATION_TOKEN", "MM_NOTTTY"}

func launched(env []string) bool {
	return slices.ContainsFunc(env, func(kv string) bool {
		k, v, _ := strings.Cut(kv, "=")
		return v != "" && slices.Contains(launchers, k)
	})
}

// Mark puts a mark into the environment of a command that has not been
// started yet. It takes the launchers out, because harness can have been
// opened by a desktop too. So what has both a launcher and the mark was opened
// after the tool was started.
func Mark(cmd *exec.Cmd) *Tool {
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	id := rand.Text()
	// harness can itself run inside a tile. Then the outer mark stays too,
	// unless the person opened this harness from a browser that has the mark.
	outer := os.Getenv(Variable)
	if launched(os.Environ()) {
		outer = ""
	}
	env := slices.DeleteFunc(slices.Clone(cmd.Env), func(kv string) bool { return launched([]string{kv}) })
	cmd.Env = append(env, Variable+"="+strings.TrimSpace(outer+" "+id))
	return &Tool{cmd, []byte(id)}
}

// Unmarked is an environment for a program that must not end with a tool or a
// session.
func Unmarked(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == Variable || k == session
	})
}

// starter runs the starts of all tools on one thread that never ends. Linux
// can end a program together with whoever started it, and that is a thread.
var starter = sync.OnceValue(func() chan func() {
	jobs := make(chan func())
	go func() {
		runtime.LockOSThread()
		for job := range jobs {
			job()
		}
	}()
	return jobs
})

// Start starts the tool in a session of its own, without a terminal. Otherwise
// sudo or ssh could ask for a password in the middle of the window, where
// nobody could answer. If harness is gone without having ended the tool,
// because it was killed, the system tells the tool what it would hear when a
// terminal closes. Nobody would see any more what it does, or answer its
// questions.
func (t *Tool) Start() error {
	t.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Pdeathsig: syscall.SIGHUP}
	err := make(chan error)
	starter() <- func() { err <- t.cmd.Start() }
	return <-err
}

// InSession adds the session that tools belong to to their environment.
func InSession(env []string, id string) []string {
	return append(slices.Clip(env), session+"="+id)
}

// EndSession ends what the tools of a session have left running, and reports
// whether there was anything. Only use it for a session that is not open in
// another window.
func EndSession(id string) bool {
	if id == "" || os.Getenv(session) == id {
		return false // harness itself was started from what is left
	}
	t := &Tool{&exec.Cmd{}, []byte(session + "=" + id)}
	if !t.signal(syscall.SIGTERM) {
		return false
	}
	if !t.wait(polite, 0) {
		t.wait(giveUp, syscall.SIGKILL)
	}
	return true
}

// KillSession is EndSession without asking first.
func KillSession(id string) {
	if id != "" {
		(&Tool{&exec.Cmd{}, []byte(session + "=" + id)}).wait(giveUp, syscall.SIGKILL)
	}
}

// Stop ends the tool and everything that carries its mark: first by asking
// with sig, and after grace by force. done closes when the tool itself has
// ended. For a tool that is known to have ended it can be nil, with no grace:
// then only what it left behind ends, and nothing else is touched.
func (t *Tool) Stop(sig syscall.Signal, done <-chan struct{}, grace time.Duration) {
	t.signal(sig)
	select {
	case <-done:
	case <-time.After(grace):
	}
	// Helpers can ignore sig, as anything started with nohup does.
	t.signal(syscall.SIGTERM)
	if !t.wait(polite, 0) {
		t.wait(giveUp, syscall.SIGKILL)
	}
}

// wait returns true once nothing is left, or false after limit. Until then it
// sends sig again and again, because a program can start another one at any
// moment.
func (t *Tool) wait(limit time.Duration, sig syscall.Signal) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		// Look twice: while a program is being loaded it shows no environment.
		if !t.signal(sig) && !t.signal(sig) {
			return true
		}
	}
	return false
}

// signal sends sig to the tool and its helpers, and reports whether there are
// any. Signal 0 only looks.
//
// os.Process is a handle on one process and not only its number, so this
// can't hit another program that was given the same number later.
func (t *Tool) signal(sig syscall.Signal) bool {
	found := t.cmd.Process != nil && t.cmd.Process.Signal(sig) == nil
	for p := range t.helpers() {
		found = p.Signal(sig) == nil || found
	}
	return found
}

// Helpers returns the numbers of the programs that the tool has started and
// that still run.
func (t *Tool) Helpers() []int {
	var out []int
	for p := range t.helpers() {
		out = append(out, p.Pid)
	}
	return out
}

func (t *Tool) helpers() iter.Seq[*os.Process] {
	return func(yield func(*os.Process) bool) {
		dirs, _ := filepath.Glob("/proc/[0-9]*")
		for _, dir := range dirs {
			pid, err := strconv.Atoi(filepath.Base(dir))
			if err != nil || t.cmd.Process != nil && pid == t.cmd.Process.Pid {
				continue
			}
			p, err := os.FindProcess(pid)
			if err != nil {
				continue
			}
			// Read this after the handle was made: if the number has changed
			// hands in between, the mark is not there.
			env, _ := os.ReadFile(dir + "/environ")
			ends := bytes.Contains(env, t.id) && !launched(strings.Split(string(env), "\x00")) && !t.inBrowser(pid)
			more := !ends || yield(p)
			_ = p.Release()
			if !more {
				return
			}
		}
	}
}

// inBrowser reports whether a process is the person's browser or part of it.
func (t *Tool) inBrowser(pid int) bool {
	for range 50 {
		if pid <= 1 || t.cmd.Process != nil && pid == t.cmd.Process.Pid {
			break
		}
		dir := "/proc/" + strconv.Itoa(pid)
		exe, _ := os.Readlink(dir + "/exe")
		line, _ := os.ReadFile(dir + "/cmdline")
		if browser(exe, string(line)) {
			return true
		}
		stat, _ := os.ReadFile(dir + "/stat")
		// The name in front can hold anything, also spaces and brackets.
		f := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
		if len(f) < 2 {
			break
		}
		pid, _ = strconv.Atoi(f[1])
	}
	return false
}

var (
	browsers = regexp.MustCompile(`^(chrome|chromium|firefox|brave|vivaldi|opera|msedge|zen|librewolf|helium|floorp|waterfox|qutebrowser|epiphany)(-(stable|beta|dev|bin|browser|esr|nightly))*$`)
	// The parts of a browser, and one that a program drives. That is a helper
	// like any other. Chromium can put spaces between its options.
	notMain = regexp.MustCompile(`[\x00 ]--?(type=|contentproc|headless|remote-debugging|enable-automation|test-type|marionette|juggler)`)
)

// browser reports whether a program is a browser with a window for a person.
func browser(exe, line string) bool {
	return browsers.MatchString(strings.TrimSuffix(filepath.Base(exe), " (deleted)")) && !notMain.MatchString(line)
}
