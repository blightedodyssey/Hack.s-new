// Package procs ends an official tool together with everything it started.
//
// A helper can leave its tool's group and session, and it loses its parent
// when the tool ends first. So none of those say whom it belongs to. What a
// program does keep is the environment it was started with. Every tool gets a
// mark there that nothing else has, and whatever carries the mark ends with
// the tool. A program that was given an empty environment has no mark, and is
// left alone. So is a web browser: a tool opens it to sign the person in, and
// from then on it is theirs, with everything else they have open in it.
package procs

import (
	"bytes"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

var variable = strings.ToUpper(brand.Name) + "_TILE"

// Tool is an official tool and everything it starts.
type Tool struct {
	cmd *exec.Cmd
	id  []byte
}

// Mark puts a mark into the environment of a command that has not been
// started yet.
func Mark(cmd *exec.Cmd) *Tool {
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	id := rand.Text()
	// harness can itself run inside a tile. Then the outer mark stays too.
	outer := os.Getenv(variable)
	// Clip, because tiles that start together are given the same list. Without
	// it each would write its mark over the one before.
	cmd.Env = append(slices.Clip(cmd.Env), variable+"="+strings.TrimSpace(outer+" "+id))
	return &Tool{cmd, []byte(id)}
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
		if env, _ := os.ReadFile(dir + "/environ"); bytes.Contains(env, t.id) && !t.inBrowser(pid) {
			found = p.Signal(sig) == nil || found
		}
		_ = p.Release()
	}
	return found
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
