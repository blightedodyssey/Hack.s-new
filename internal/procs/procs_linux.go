package procs

import (
	"bytes"
	"iter"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// This file holds what only Linux has. There is none for other systems on
// purpose: Border-line then does not build there, instead of leaving behind
// what the agents have started without a word.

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
// nobody could answer. If Border-line is gone without having ended the tool,
// because it was killed, the system tells the tool to end. Nobody would see any
// more what it does, or answer its questions.
func (t *Tool) Start() error { return t.start(&syscall.SysProcAttr{Setsid: true}) }

// StartHere is for a tool that only answers a question. It stays in the group of
// Border-line, so Ctrl+C ends it as well, and so does a closed terminal if it
// ends Border-line. It also ends when Border-line is gone.
func (t *Tool) StartHere() error { return t.start(&syscall.SysProcAttr{}) }

func (t *Tool) start(how *syscall.SysProcAttr) error {
	how.Pdeathsig = syscall.SIGTERM // SIGHUP would be ignored after nohup
	t.cmd.SysProcAttr = how
	err := make(chan error)
	starter() <- func() { err <- t.cmd.Start() }
	return <-err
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
