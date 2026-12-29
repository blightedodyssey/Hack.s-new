package procs

import (
	"bytes"
	"io"
	"iter"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// This file holds what only Linux has. There is none for other systems on
// purpose: Border-line then does not build there, instead of leaving behind
// what the agents have started without a word.

// starter runs the starts of all tools on one thread that never ends. Linux
// can end a program together with whoever started it, and that is a thread.
var starter = sync.OnceValue(thread)

func thread() chan func() {
	jobs := make(chan func())
	go func() {
		// Never unlocked, so the thread ends with this and nothing else gets it.
		runtime.LockOSThread()
		for job := range jobs {
			job()
		}
	}()
	return jobs
}

// Confined returns a Start for tools that may do less than Border-line. limit
// takes rights from a thread of its own, and what starts there has no more.
func Confined(limit func() error) (func(*Tool) error, error) {
	jobs := thread()
	done := make(chan error)
	jobs <- func() { done <- limit() }
	if err := <-done; err != nil {
		close(jobs)
		return nil, err
	}
	return func(t *Tool) error { return t.start(jobs, &syscall.SysProcAttr{Setsid: true}) }, nil
}

// Start starts the tool in a session of its own, without a terminal. Otherwise
// sudo or ssh could ask for a password in the middle of the window, where
// nobody could answer. If Border-line is gone without having ended the tool,
// because it was killed, the system tells the tool to end. Nobody would see any
// more what it does, or answer its questions.
func (t *Tool) Start() error { return t.start(starter(), &syscall.SysProcAttr{Setsid: true}) }

// StartHere is for a tool that only answers a question. It stays in the group of
// Border-line, so Ctrl+C ends it as well, and so does a closed terminal if it
// ends Border-line. It also ends when Border-line is gone.
func (t *Tool) StartHere() error { return t.start(starter(), &syscall.SysProcAttr{}) }

func (t *Tool) start(on chan func(), how *syscall.SysProcAttr) error {
	how.Pdeathsig = syscall.SIGTERM // SIGHUP would be ignored after nohup
	t.cmd.SysProcAttr = how
	err := make(chan error)
	on <- func() { err <- t.cmd.Start() }
	return <-err
}

func (t *Tool) helpers() iter.Seq[*os.Process] {
	return func(yield func(*os.Process) bool) {
		dirs, _ := filepath.Glob("/proc/[0-9]*")
		room := make([]byte, 1<<18)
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
			env := environ(dir, room)
			ends := bytes.Contains(env, t.id) && !launched(strings.Split(string(env), "\x00")) && !t.inBrowser(pid)
			more := !ends || yield(p)
			_ = p.Release()
			if !more {
				return
			}
		}
	}
}

// environ reads the environment of a program, into room if that is enough. When
// loading begins between two reads, the rest is missing, so nearly always there
// is only one.
//
// A program shows none while it is being loaded, see commandLine. That can also
// happen again and again, with one that hands over to another one all the time.
func environ(dir string, room []byte) []byte {
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		f, err := os.Open(dir + "/environ")
		if err != nil {
			break
		}
		n, _ := f.Read(room)
		env := room[:n:n]
		if n == len(room) {
			more, _ := io.ReadAll(f)
			env = append(env, more...)
		}
		_ = f.Close()
		if n > 0 || commandLine(dir) == nil || hasNone(dir) {
			return env
		}
	}
	return nil
}

// hasNone reports whether a program was started without any environment. Linux
// says where in its memory that begins and ends. Both are the same for a moment
// while it is being loaded, but Linux notes where its code ends only after that.
func hasNone(dir string) bool {
	f := stat(dir)
	return len(f) > 48 && f[24] != "0" && f[47] == f[48]
}

// stat returns what Linux says about a program, from its state on, which is the
// third field. The name in front of that can hold anything, also spaces and
// brackets.
func stat(dir string) []string {
	b, _ := os.ReadFile(dir + "/stat")
	return strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:]))
}

// commandLine reads the command line of a program. While the program is being
// loaded there is none. That takes a moment, or longer when the machine is busy.
// What has ended, or is a part of the system, never has one.
func commandLine(dir string) []byte {
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if line, err := os.ReadFile(dir + "/cmdline"); err != nil || len(line) > 0 {
			return line
		}
		if _, err := os.Readlink(dir + "/exe"); err != nil {
			break
		}
	}
	return nil
}

// inBrowser reports whether a process is the person's browser or part of it.
func (t *Tool) inBrowser(pid int) bool {
	for range 50 {
		if pid <= 1 || t.cmd.Process != nil && pid == t.cmd.Process.Pid {
			break
		}
		dir := "/proc/" + strconv.Itoa(pid)
		line := commandLine(dir) // first, or the file can be the one from before it was loaded
		exe, _ := os.Readlink(dir + "/exe")
		if browser(exe, string(line)) {
			return true
		}
		f := stat(dir)
		if len(f) < 2 {
			break
		}
		pid, _ = strconv.Atoi(f[1])
	}
	return false
}
