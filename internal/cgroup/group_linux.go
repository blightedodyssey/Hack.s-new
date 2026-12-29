// Package cgroup experiments with keeping a tool in a private Linux cgroup.
// The caller must have a delegated cgroup v2 directory. It is not a sandbox.
// Use one Group per tool and serialize its operations.
package cgroup

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Group only addresses a directory this process created. Keep its descriptor
// open so a later pathname lookup cannot redirect a control write.
type Group struct {
	dir  *os.File
	path string
}

// New creates a leaf below the current process. It never uses an ancestor
// or an existing group as a fallback when delegation is unavailable.
func New() (*Group, error) {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return nil, err
	}
	rel, ok := strings.CutPrefix(strings.TrimSuffix(string(b), "\n"), "0::/")
	if !ok || strings.ContainsAny(rel, "\n\\") || (rel != "" && !filepath.IsLocal(rel)) {
		return nil, errors.New("cannot locate a private cgroup v2 parent")
	}
	base := filepath.Join("/sys/fs/cgroup", rel)
	var st unix.Statfs_t
	if err := unix.Statfs(base, &st); err != nil {
		return nil, err
	}
	if st.Type != unix.CGROUP2_SUPER_MAGIC {
		return nil, errors.New("cgroup v2 is unavailable")
	}
	// Check the mount and membership agree before creating the directory.
	parent, err := os.ReadFile(filepath.Join(base, "cgroup.procs"))
	if err != nil {
		return nil, err
	}
	if !slices.Contains(strings.Fields(string(parent)), strconv.Itoa(os.Getpid())) {
		return nil, errors.New("current process is outside the visible cgroup")
	}
	p, err := os.MkdirTemp(base, "borderline-")
	if err != nil {
		return nil, err
	}
	d, err := os.Open(p)
	if err != nil {
		_ = os.Remove(p)
		return nil, err
	}
	return &Group{dir: d, path: p}, nil
}

// Start puts the child in the group at creation, before it can start helpers.
// A failed clone is an error. Never silently retry the command outside.
func (g *Group) Start(cmd *exec.Cmd) error {
	var attr syscall.SysProcAttr
	if cmd.SysProcAttr != nil {
		attr = *cmd.SysProcAttr
	}
	if attr.UseCgroupFD {
		return errors.New("a cgroup was already requested")
	}
	attr.UseCgroupFD = true
	attr.CgroupFD = int(g.dir.Fd())
	cmd.SysProcAttr = &attr
	return cmd.Start()
}

func (g *Group) open(name string, flags int) (*os.File, error) {
	fd, err := unix.Openat(int(g.dir.Fd()), name, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

// Kill is deliberately conservative for this experiment. The caller supplies
// all children it owns. No nested groups or unaccounted processes are allowed.
// The snapshot cannot prevent a new arrival. Use only in a private test leaf.
func (g *Group) Kill(owned ...int) error {
	if len(owned) == 0 {
		return errors.New("empty list of owned processes")
	}
	ents, err := g.dir.ReadDir(-1)
	if err != nil {
		return err
	}
	if _, err := g.dir.Seek(0, 0); err != nil {
		return err
	}
	for _, e := range ents {
		if e.IsDir() {
			return errors.New("unexpected nested group")
		}
	}
	f, err := g.open("cgroup.procs", unix.O_RDONLY)
	if err != nil {
		return err
	}
	b, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	if !matches(strings.Fields(string(b)), owned) {
		return errors.New("unexpected group membership")
	}
	kill, err := g.open("cgroup.kill", unix.O_WRONLY)
	if err != nil {
		return err
	}
	defer kill.Close()
	_, err = kill.WriteString("1")
	return err
}

func matches(members []string, owned []int) bool {
	if len(members) != len(owned) || len(owned) == 0 {
		return false
	}
	want := make(map[int]bool)
	for _, pid := range owned {
		if pid <= 1 || pid == os.Getpid() || want[pid] {
			return false
		}
		want[pid] = true
	}
	for _, s := range members {
		pid, err := strconv.Atoi(s)
		if err != nil || !want[pid] {
			return false
		}
		delete(want, pid)
	}
	return len(want) == 0
}

// Close only removes the original empty leaf. It never kills on cleanup.
func (g *Group) Close() error {
	before, err := g.dir.Stat()
	if err != nil {
		return err
	}
	now, err := os.Lstat(g.path)
	if err != nil {
		return err
	}
	if !os.SameFile(before, now) {
		return errors.New("cgroup changed before cleanup")
	}
	if err := os.Remove(g.path); err != nil {
		return err
	}
	return g.dir.Close()
}
