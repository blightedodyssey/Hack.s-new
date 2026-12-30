package procs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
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

// Confined is a Start for tools that may do less than Border-line. limit takes
// rights from a thread, and what starts there has no more. Each tool gets a
// thread of its own, so no two of them share what confines them.
func Confined(limit func() error) func(*Tool) error {
	return func(t *Tool) error {
		started := make(chan error)
		go func() {
			// Never unlocked, so the thread ends with this, and takes its rights with it.
			runtime.LockOSThread()
			err := limit()
			if err == nil {
				t.prepare(&syscall.SysProcAttr{Setsid: true})
				err = t.cmd.Start()
			}
			started <- err
			if err != nil {
				return
			}
			// Linux would end the tool with this thread, see starter. So it stays
			// until the tool has ended. It is left to Wait to take note of that.
			var info unix.Siginfo
			for unix.Waitid(unix.P_PID, t.cmd.Process.Pid, &info, unix.WEXITED|unix.WNOWAIT, nil) == unix.EINTR {
			}
		}()
		return <-started
	}
}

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
	t.prepare(how)
	err := make(chan error)
	starter() <- func() { err <- t.cmd.Start() }
	return <-err
}

func (t *Tool) prepare(how *syscall.SysProcAttr) {
	how.Pdeathsig = syscall.SIGTERM // SIGHUP would be ignored after nohup
	t.cmd.SysProcAttr = how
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

// Environ reads the environment of a program, also of one that was started just
// now. whole is false when it can't be said that this is all of it, and env is
// nil for one that can't be looked into.
func Environ(pid int) (env []byte, whole bool) {
	return wholeEnviron("/proc/" + strconv.Itoa(pid))
}

// wholeEnviron reads until it has all of it. While a program is being loaded,
// Linux can give only a part, also one that fits where Linux says at that moment
// that the environment ends: some kernels move that end along entry by entry.
// What doesn't move is the name of the program's file, which Linux puts right
// after the last entry.
func wholeEnviron(dir string) (env []byte, whole bool) {
	room := make([]byte, 1<<16)
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if env = environ(dir, room); env == nil {
			break
		}
		if f := stat(dir); len(f) > 48 {
			from, err1 := strconv.ParseUint(f[47], 10, 64)
			to, err2 := strconv.ParseUint(f[48], 10, 64)
			if err1 == nil && err2 == nil && from != 0 && to-from == uint64(len(env)) && to == fileName(dir) {
				return env, true
			}
		}
	}
	return env, false
}

// fileName is where Linux has put the name of a program's file, or 0.
func fileName(dir string) uint64 {
	const atExecFn = 31 // of the list of facts that Linux gives to a program
	b, _ := os.ReadFile(dir + "/auxv")
	word := strconv.IntSize / 8
	number := func(at int) uint64 {
		if word == 4 {
			return uint64(binary.NativeEndian.Uint32(b[at:]))
		}
		return binary.NativeEndian.Uint64(b[at:])
	}
	for at := 0; at+2*word <= len(b); at += 2 * word {
		if number(at) == atExecFn {
			return number(at + word)
		}
	}
	return 0
}

// environ reads the environment of a program, into room if that is enough. When
// loading begins between two reads, the rest is missing, so nearly always there
// is only one.
//
// A program shows none while it is being loaded, see commandLine, or Linux even
// refuses to open it. That can also happen again and again, with one that hands
// over to another one all the time.
func environ(dir string, room []byte) []byte {
	var refused time.Time // since when, without an answer in between
	last := false
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		f, err := os.Open(dir + "/environ")
		if errors.Is(err, fs.ErrPermission) && !last && own(dir) {
			if refused.IsZero() {
				refused = time.Now()
			}
			// What is being loaded is at work. What sleeps gets one more try,
			// because it can have been loaded just now.
			if last = !atWork(dir) || time.Since(refused) > loading; !last {
				time.Sleep(time.Millisecond)
			}
			continue
		}
		if err != nil {
			break
		}
		refused, last = time.Time{}, false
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

// loading is how long Linux may refuse a program that is at work before it
// counts as one that nobody may look into. Some milliseconds have been seen on
// a busy machine.
const loading = 100 * time.Millisecond

// own reports whether a program runs as this user. No other one is worth a
// second try, and there are many of those.
func own(dir string) bool {
	var s syscall.Stat_t
	return syscall.Stat(dir, &s) == nil && int(s.Uid) == os.Geteuid()
}

// atWork reports whether a program runs or waits for the disk.
func atWork(dir string) bool {
	f := stat(dir)
	return len(f) > 0 && (f[0] == "R" || f[0] == "D")
}

// hasNone reports whether a program was started without any environment. Linux
// says where in its memory that begins and ends. Both are the same for a moment
// while it is being loaded, but Linux notes where its code ends only after that.
// To who may not look, as can be for a moment, it shows 0 for both.
func hasNone(dir string) bool {
	f := stat(dir)
	return len(f) > 48 && f[24] != "0" && f[47] != "0" && f[47] == f[48]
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
