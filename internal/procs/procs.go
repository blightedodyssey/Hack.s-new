// Package procs starts and stops the official tools without leaving
// processes behind.
package procs

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
	"time"
)

// proc is a process and its start time, so a reused id is never signalled.
type proc struct {
	pid   int
	start string
}

func stat(pid int) (ppid int, start string, ok bool) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, "", false
	}
	// The name is in brackets and may hold spaces, so read after the last one.
	i := bytes.LastIndexByte(raw, ')')
	if i < 0 {
		return 0, "", false
	}
	f := bytes.Fields(raw[i+1:])
	if len(f) < 20 {
		return 0, "", false
	}
	ppid, err = strconv.Atoi(string(f[1]))
	return ppid, string(f[19]), err == nil
}

// tree returns pid and everything it started that is still attached to it.
func tree(root int) []proc {
	_, start, ok := stat(root)
	if !ok {
		return nil
	}
	children := map[int][]proc{}
	dir, err := os.ReadDir("/proc")
	if err != nil {
		return []proc{{root, start}}
	}
	for _, e := range dir {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if ppid, st, ok := stat(pid); ok {
			children[ppid] = append(children[ppid], proc{pid, st})
		}
	}
	out := []proc{{root, start}}
	for i := 0; i < len(out); i++ {
		out = append(out, children[out[i].pid]...)
	}
	return out
}

func (p proc) alive() bool {
	_, start, ok := stat(p.pid)
	return ok && start == p.start
}

// Stop asks a tool to end with sig, waits up to grace for done, and then
// kills whatever is left of it and of what it started. The process must be
// the leader of its own group.
func Stop(pid int, sig syscall.Signal, done <-chan struct{}, grace time.Duration) {
	if pid <= 1 {
		return
	}
	family := tree(pid)
	select {
	case <-done:
	default:
		_ = syscall.Kill(-pid, sig)
		select {
		case <-done:
		case <-time.After(grace):
			family = append(family, tree(pid)...)
			if len(family) > 0 && family[0].alive() {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
		}
	}
	for _, p := range family {
		if p.alive() {
			_ = syscall.Kill(p.pid, syscall.SIGKILL)
		}
	}
}
