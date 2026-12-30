package service

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/blightedodyssey/hack.s/internal/procs"
)

// What comes from a program that shows a window counts as the person's keys,
// also as their yes. An agent runs as the same user, so the socket alone would
// let a command of it in, and it could say yes to itself. So the service turns
// away what an agent started. Two things tell: the mark that every tool gets
// (see procs), which stays with all that it starts, and that it comes from the
// service, which starts the tools of its windows. The service takes in what
// loses its parent, so nothing gets away from it like that.
//
// It does not stop what an agent has another program start for it, as with
// systemd-run. An agent that can do that can also type into a terminal.

const notForAgents = "An agent started this. Only you may use the service."

// adopt has what loses its parent stay below the service, and takes note of its
// end, until ctx ends.
func adopt(ctx context.Context) error {
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return err
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
				reap()
			}
		}
	}()
	return nil
}

// reap takes note of the end of what was adopted. What the service started
// itself leads a session of its own, or is in that of the service. Whoever
// started those waits for them, so they are left alone.
func reap() {
	own, _ := unix.Getsid(0)
	files, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, f := range files {
		pid, err := strconv.Atoi(filepath.Base(filepath.Dir(f)))
		if err != nil {
			continue
		}
		s := stat(pid) // state, parent, group, session
		if len(s) > 3 && s[0] == "Z" && s[1] == strconv.Itoa(os.Getpid()) && s[3] != strconv.Itoa(pid) && s[3] != strconv.Itoa(own) {
			var how syscall.WaitStatus
			_, _ = syscall.Wait4(pid, &how, syscall.WNOHANG, nil)
		}
	}
}

// stat returns what Linux says about a program, from its state on. The name in
// front of that can hold anything.
func stat(pid int) []string {
	b, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	var out []string
	for _, f := range bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:]) {
		out = append(out, string(f))
	}
	return out
}

func parent(pid int) int {
	if s := stat(pid); len(s) > 1 {
		n, _ := strconv.Atoi(s[1])
		return n
	}
	return 0
}

// deepest is how many programs up byAgent looks, and lineage.
const deepest = 100

// proc is one program as it was when it was looked at. Its number alone could
// go to a new program once it has ended, but not with the same start.
type proc struct {
	pid   int
	start string
}

// at is the program pid now, with when it began.
func at(pid int) proc {
	p := proc{pid: pid}
	if s := stat(pid); len(s) > 19 {
		p.start = s[19]
	}
	return p
}

// is reports whether p is still the program that it was.
func (p proc) is(pid int) bool {
	return p.pid == pid && p.start != "" && at(pid).start == p.start
}

// lineage are the programs that started this one.
func lineage() (list []proc) {
	for pid := os.Getppid(); pid > 1 && len(list) < deepest; pid = parent(pid) {
		list = append(list, at(pid))
	}
	return list
}

// marked reports whether an environment has the mark of a tool.
func marked(env []byte) bool {
	for _, kv := range bytes.Split(env, []byte{0}) {
		if bytes.HasPrefix(kv, []byte(procs.Variable+"=")) && len(kv) > len(procs.Variable)+1 {
			return true
		}
	}
	return false
}

// byTool reports whether a tool started one of these. Then the service would
// take what that tool starts for the person. It is a variable for the tests,
// which an agent can run.
var byTool = func(list []proc) bool {
	return slices.ContainsFunc(list, func(p proc) bool {
		env, _ := os.ReadFile("/proc/" + strconv.Itoa(p.pid) + "/environ")
		return marked(env)
	})
}

// byAgent reports whether an agent started the program pid. kin are those that
// started the service. What they have in common with it says nothing.
func byAgent(pid int, kin []proc) bool {
	self := os.Getpid()
	if pid == self {
		return false
	}
	here := pid
	for n := 0; here > 1; n++ {
		if n == deepest {
			return true // what can't be followed to its start is not let in
		}
		switch {
		case slices.ContainsFunc(kin, func(k proc) bool { return k.is(here) }):
			return false
		case here == self:
			return true
		}
		env, err := os.ReadFile("/proc/" + strconv.Itoa(here) + "/environ")
		if (err != nil || len(env) == 0) && n == 0 {
			// What nobody may look into is not let in, nor what has no
			// environment at all: that takes the mark away, and the
			// person's terminal always has one.
			return true
		}
		if marked(env) {
			return true
		}
		here = parent(here)
		if here == 0 {
			return true // it ended while this looked at it
		}
	}
	return false
}

// pidOf is the program at the other end of a connection, or 0.
func pidOf(c *net.UnixConn) (pid int) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0
	}
	_ = raw.Control(func(fd uintptr) {
		if who, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED); err == nil {
			pid = int(who.Pid)
		}
	})
	return pid
}
