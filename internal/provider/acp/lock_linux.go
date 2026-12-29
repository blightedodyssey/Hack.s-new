package acp

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

var bwrap = "/usr/bin/bwrap" // a test names one that is not there

// passed are the only variables that the locked tool gets, besides LC_*.
// Others can hold keys, or name the sockets of the desktop.
var passed = []string{
	"PATH", "TERM", "COLORTERM", "LANG", "LANGUAGE", "TZ", "USER", "LOGNAME", "SHELL",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR",
}

// shown is what the tool needs of /etc to find names, users and certificates.
var shown = []string{
	"alternatives", "ca-certificates", "ssl", "pki", "resolv.conf", "hosts", "host.conf", "nsswitch.conf",
	"gai.conf", "services", "protocols", "passwd", "group", "localtime", "ld.so.cache", "ld.so.conf", "ld.so.conf.d",
}

// settings are its sign-in and settings, below ~/.gemini. All are read-only:
// the next Antigravity without a lock would run what they name.
var settings = []string{
	"GEMINI.md", "config",
	"antigravity-cli/settings.json", "antigravity-cli/installation_id", "antigravity-cli/antigravity-oauth-token",
}

// lock starts "<command> acp" in Bubblewrap. It sees the system folders, its
// sign-in and settings, and its copy, which alone it shares with the person.
// Home and /tmp are empty. The network stays.
func lock(o provider.Options, data string) (*provider.Pipe, error) {
	start, err := confined()
	if err != nil {
		return nil, err
	}
	env := o.Env
	if env == nil {
		env = os.Environ()
	}
	home := ""
	o.Env = nil
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if k == "HOME" {
			home = v
		} else if slices.Contains(passed, k) || strings.HasPrefix(k, "LC_") {
			o.Env = append(o.Env, kv)
		}
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil || !filepath.IsAbs(home) || home == "/" || within(home, "/usr") || within(home, "/etc") ||
		within(home, "/proc") || within(home, "/dev") || within(home, o.Dir) {
		return nil, errors.New("HOME does not name a home folder")
	}
	// The sign-in in the keyring of the desktop is out of reach, so it has to be a file.
	o.Env = append(o.Env, "HOME="+home, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1", "AGY_CLI_DISABLE_AUTO_UPDATE=1")

	command, err := exec.LookPath(o.Command)
	if err == nil {
		command, err = filepath.Abs(command)
	}
	if err == nil {
		command, err = filepath.EvalSymlinks(command)
	}
	if err != nil {
		return nil, err
	}

	// Border-line follows this file to git's folder outside of the lock.
	link := filepath.Join(o.Dir, ".git")
	if info, err := os.Lstat(link); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("the .git file of the copy is not a plain file")
	}

	// What it remembers of this copy. Its own folder holds the other
	// conversations too, so it does not get that one.
	sum := sha256.Sum256([]byte(o.Dir))
	state := filepath.Join(data, "antigravity-helper", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, err
	}

	args := []string{
		"--die-with-parent", "--unshare-user", "--disable-userns", "--unshare-pid", "--unshare-ipc",
		"--unshare-uts", "--unshare-cgroup-try", "--cap-drop", "ALL",
		"--ro-bind", "/usr", "/usr",
	}
	for _, dir := range []string{"/bin", "/sbin", "/lib", "/lib64"} {
		if to, err := os.Readlink(dir); err == nil {
			args = append(args, "--symlink", to, dir)
		} else {
			args = append(args, "--ro-bind-try", dir, dir)
		}
	}
	for _, name := range shown {
		at := "/etc/" + name
		args = append(args, "--ro-bind-try", at, at)
	}
	own := filepath.Join(home, ".gemini", "antigravity-cli")
	args = append(args, "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--tmpfs", home,
		"--ro-bind", command, command, "--bind", state, own)
	for _, name := range settings {
		at := filepath.Join(home, ".gemini", name)
		info, err := os.Lstat(at)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a plain file or folder", at)
		}
		// A link that it left there would lead the mount somewhere else.
		if rest, ok := strings.CutPrefix(name, "antigravity-cli/"); ok {
			if left, err := os.Lstat(filepath.Join(state, rest)); err == nil && !left.Mode().IsRegular() {
				return nil, fmt.Errorf("%s is not a plain file", filepath.Join(state, rest))
			}
		}
		args = append(args, "--ro-bind", at, at)
	}
	args = append(args, "--bind", o.Dir, o.Dir, "--ro-bind", link, link, "--remount-ro", "/",
		"--chdir", o.Dir, "--", command, "acp")

	// A file that was open for Border-line itself would stay open in there.
	open, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return nil, err
	}
	for _, f := range open {
		if fd, err := strconv.Atoi(f.Name()); err == nil && fd > 2 {
			unix.CloseOnExec(fd)
		}
	}
	o.Command = bwrap
	return provider.StartPipeWith(o, args, start)
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

var confined = sync.OnceValues(func() (func(*procs.Tool) error, error) { return procs.Confined(limit) })

// limit takes from this thread what Bubblewrap can't while the network is
// shared: the sockets of the desktop without a file, and the kernel's keyrings.
func limit() error {
	var arch uint32
	switch runtime.GOARCH {
	case "amd64":
		arch = unix.AUDIT_ARCH_X86_64
	case "arm64":
		arch = unix.AUDIT_ARCH_AARCH64
	default:
		return errors.New("there is no lock for this kind of processor")
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	// Landlock from version 6, Linux 6.12, can close abstract sockets.
	version, _, errno := syscall.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 || version < 6 {
		return errors.New("this needs Linux 6.12 or newer with Landlock")
	}
	const abstractSockets, signals = 1, 2
	rules := struct{ files, network, scoped uint64 }{scoped: abstractSockets | signals}
	ruleset, _, errno := syscall.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&rules)), unsafe.Sizeof(rules), 0)
	if errno != 0 {
		return errno
	}
	defer unix.Close(int(ruleset))
	if _, _, errno := syscall.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, ruleset, 0, 0); errno != 0 {
		return errno
	}

	load := func(at uint32) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: at}
	}
	when := func(test uint16, k uint32, yes, no uint8) unix.SockFilter {
		return unix.SockFilter{Code: unix.BPF_JMP | test | unix.BPF_K, K: k, Jt: yes, Jf: no}
	}
	answer := func(k uint32) unix.SockFilter { return unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: k} }
	// The number of the call is at 0 of what a filter reads, the processor at 4.
	// Numbers from 1<<30 are those of x32, which would get around the list.
	filter := []unix.SockFilter{
		load(4), when(unix.BPF_JEQ, arch, 0, 6),
		load(0), when(unix.BPF_JGE, 1<<30, 4, 0),
		when(unix.BPF_JEQ, unix.SYS_KEYCTL, 3, 0),
		when(unix.BPF_JEQ, unix.SYS_ADD_KEY, 2, 0),
		when(unix.BPF_JEQ, unix.SYS_REQUEST_KEY, 1, 0),
		answer(unix.SECCOMP_RET_ALLOW),
		answer(unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)),
	}
	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	return unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&program)), 0, 0)
}
