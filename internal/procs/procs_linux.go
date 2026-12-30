package procs

import (
	"bytes"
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

// handles are of the helpers that were told to end, by their numbers. A program
// that ends loses its environment first, and the mark with it, so a look doesn't
// find it any more. But for a moment its files and locks are still open, and what
// one of its threads was writing still arrives. Its handle says when all of that
// is over.
type handles map[int]int

// note adds a helper. Without a handle, which a very old Linux doesn't have,
// only the looks count.
func (h handles) note(p *os.Process) {
	if h == nil {
		return
	}
	if fd, ok := h[p.Pid]; ok {
		if !readable(fd, 0) {
			return
		}
		// That one has ended, and its number went to this one.
		_ = unix.Close(fd)
		delete(h, p.Pid)
	}
	_ = p.WithHandle(func(handle uintptr) {
		if fd, err := unix.FcntlInt(handle, unix.F_DUPFD_CLOEXEC, 0); err == nil {
			h[p.Pid] = fd
		}
	})
}

// ended waits until all of them have ended, and reports whether they had by
// then.
func (h handles) ended(by time.Time) bool {
	for _, fd := range h {
		if !readable(fd, time.Until(by)) {
			return false
		}
	}
	return true
}

func (h handles) forget() {
	for _, fd := range h {
		_ = unix.Close(fd)
	}
}

// readable waits for a handle to become readable, for no longer than limit.
// Linux makes it so when the program has ended with all of its threads, also
// when nobody has taken note of that yet.
func readable(handle int, limit time.Duration) bool {
	for end := time.Now().Add(limit); ; {
		left := max(0, time.Until(end)+time.Millisecond-1).Milliseconds()
		n, err := unix.Poll([]unix.PollFd{{Fd: int32(handle), Events: unix.POLLIN}}, int(left))
		if err != unix.EINTR {
			return n > 0
		}
	}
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
