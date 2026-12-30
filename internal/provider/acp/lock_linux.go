package acp

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

var bwrap = "/usr/bin/bwrap" // a test names one that is not there

// passed are the only variables that the locked tool gets. Others can hold keys,
// or name the sockets of the desktop.
var passed = []string{
	"PATH", "TERM", "COLORTERM", "LANG", "LANGUAGE", "TZ", "USER", "LOGNAME", "SHELL",
	// The names of the language settings, and not all that begins like them.
	"LC_ADDRESS", "LC_ALL", "LC_COLLATE", "LC_CTYPE", "LC_IDENTIFICATION", "LC_MEASUREMENT", "LC_MESSAGES",
	"LC_MONETARY", "LC_NAME", "LC_NUMERIC", "LC_PAPER", "LC_TELEPHONE", "LC_TIME",
	// By this mark Border-line finds what is left of a session, and ends it.
	procs.SessionVariable,
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR",
}

// shown is what the tool needs of /etc to find names, users and certificates.
var shown = []string{
	"alternatives", "ca-certificates", "ssl", "pki", "resolv.conf", "hosts", "host.conf", "nsswitch.conf",
	"gai.conf", "services", "protocols", "passwd", "group", "localtime", "ld.so.cache", "ld.so.conf", "ld.so.conf.d",
}

// signIn is the sign-in that it can use inside the lock, below ~/.gemini.
// Newer versions keep it in signInNow, with signInSession beside it. Either
// counts, and both are read-only like the rest.
const (
	signIn        = "antigravity-cli/antigravity-oauth-token"
	signInNow     = "antigravity-cli/antigravity-oauth-token-unified"
	signInSession = "antigravity-cli/antigravity-oauth-token-unified-session"
)

// mainSettings say among other things what it may do without asking.
const mainSettings = "antigravity-cli/settings.json"

// settings are its sign-in and settings, below ~/.gemini. All are read-only:
// the next Antigravity without a lock would run what they name.
var settings = []string{"GEMINI.md", "config", mainSettings, "antigravity-cli/installation_id", signIn, signInNow, signInSession}

// lock starts "<command> acp" in Bubblewrap. It sees the system folders, its
// sign-in and settings, the programs of the shared MCP servers, and its copy,
// which alone it shares with the person. Home and /tmp are empty. The network
// stays. own is the folder that holds in there what earlier turns left.
func lock(o provider.Options, data string) (p *provider.Pipe, own string, err error) {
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
		} else if slices.Contains(passed, k) {
			o.Env = append(o.Env, kv)
		}
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil || !filepath.IsAbs(home) || home == "/" || within(home, "/usr") || within(home, "/etc") ||
		within(home, "/proc") || within(home, "/dev") || within(home, o.Dir) {
		return nil, "", errors.New("HOME does not name a home folder")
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
		return nil, "", err
	}

	// Border-line follows this file to git's folder outside of the lock.
	link := filepath.Join(o.Dir, ".git")
	if info, err := os.Lstat(link); err != nil || !info.Mode().IsRegular() {
		return nil, "", errors.New("the .git file of the copy is not a plain file")
	}

	// What it remembers of this copy. Its own folder holds the other
	// conversations too, so it does not get that one.
	sum := sha256.Sum256([]byte(o.Dir))
	state := filepath.Join(data, "antigravity-helper", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, "", err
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
	own = filepath.Join(home, ".gemini", "antigravity-cli")
	args = append(args, "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--tmpfs", home)
	args = append(args, serverBinds(o)...)
	args = append(args, "--ro-bind", command, command, "--bind", state, own)
	// A link on the way to the settings would show some other folder.
	for _, at := range []string{filepath.Join(home, ".gemini"), own} {
		if info, err := os.Lstat(at); err == nil && !info.IsDir() {
			return nil, "", fmt.Errorf("%s is not a plain folder", at)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, "", err
		}
	}
	if err := noWayTo(own, o.Dir); err != nil {
		return nil, "", err
	}
	signedIn := false
	for _, name := range settings {
		at := filepath.Join(home, ".gemini", name)
		from := at
		info, err := os.Lstat(at)
		if errors.Is(err, os.ErrNotExist) && name == mainSettings {
			// It would make its own there, and go by them the next time.
			from = filepath.Join(filepath.Dir(state), "settings.json")
			if err := config.WriteFile(from, []byte("{}\n"), 0o600); err != nil {
				return nil, "", err
			}
			info, err = os.Lstat(from)
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if name == "config" && (err != nil || !info.IsDir()) {
			return nil, "", fmt.Errorf("%s is not a plain folder", at)
		}
		if name != "config" && (err != nil || !info.Mode().IsRegular()) {
			return nil, "", fmt.Errorf("%s is not a plain file", at)
		}
		// A link that it left there would lead the mount somewhere else.
		if rest, ok := strings.CutPrefix(name, "antigravity-cli/"); ok {
			if left, err := os.Lstat(filepath.Join(state, rest)); err == nil && !left.Mode().IsRegular() {
				return nil, "", fmt.Errorf("%s is not a plain file", filepath.Join(state, rest))
			}
		}
		signedIn = signedIn || name == signIn || name == signInNow
		args = append(args, "--ro-bind", from, at)
	}
	// Without it, the tool could wait for a sign-in that can't happen in there.
	// Only its name is looked at, never what is in it.
	if !signedIn {
		return nil, "", fmt.Errorf("Antigravity is %w inside its lock, so it is not started: there is no sign-in file %s or %s, and the keyring of your desktop is out of its reach on purpose.",
			provider.ErrSignedOut, filepath.Join(home, ".gemini", signInNow), filepath.Join(home, ".gemini", signIn))
	}
	args = append(args, "--bind", o.Dir, o.Dir, "--ro-bind", link, link, "--remount-ro", "/",
		"--chdir", o.Dir, "--", command, "acp")

	// A file that was open for Border-line itself would stay open in there.
	open, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return nil, "", err
	}
	for _, f := range open {
		if fd, err := strconv.Atoi(f.Name()); err == nil && fd > 2 {
			unix.CloseOnExec(fd)
		}
	}
	o.Command = bwrap
	// Each start is confined on its own, so two helpers can't reach each other.
	p, err = provider.StartPipeWith(o, args, procs.Confined(limit))
	return p, own, err
}

// noWayTo makes sure that no link in the copy leads to this folder, where an
// earlier turn can have left something. A script that a hook names can lie
// anywhere in the copy, and as such a link it looks like one that is not there.
// Nor may anything hide: a tool that knows the name of a file can open it in a
// folder that can't be listed.
func noWayTo(own, dir string) error {
	return filepath.WalkDir(dir, func(at string, e fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil // it is gone by now
		case err != nil:
			return err
		case e.Type()&fs.ModeSymlink != 0 && canLeadTo(own, dir, at):
			return fmt.Errorf("%s is a link that can lead to what an earlier turn has left", at)
		}
		return nil
	})
}

// canLeadTo reports whether a link in the copy leads into a folder or to one above
// it, or could. It is followed by hand, because the folder holds other things
// inside the lock than it does here. The copy and the system are the same in
// there, with their links. Of all else only the names are known, and the ways by
// which a program comes to its own folders.
func canLeadTo(folder, dir, link string) bool {
	ways := []string{folder, "/proc", "/dev/fd"}
	at, rest := filepath.Dir(link), []string{filepath.Base(link)}
	unknown := false // whether links could be on the way to at
	for links := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		if part == "" || part == "." {
			continue
		}
		if part == ".." && unknown {
			return true
		}
		next := filepath.Join(at, part)
		if slices.ContainsFunc(ways, func(way string) bool { return within(next, way) }) {
			return true
		}
		same := within(next, dir) || slices.ContainsFunc(system, func(dir string) bool { return within(next, dir) })
		unknown = !same && !within(dir, next)
		if !same || part == ".." {
			at = next
			continue
		}
		to, err := os.Readlink(next)
		switch {
		case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOENT), errors.Is(err, unix.ENOTDIR):
			at = next // no link
			continue
		case err != nil:
			return true
		}
		// The system gives up here, but a program can follow them by hand and go
		// on. Only from a link to itself it can't.
		if links++; links > 40 {
			return len(rest) > 0 || to != part
		}
		if filepath.IsAbs(to) {
			at, unknown = "/", false
		}
		rest = append(strings.Split(to, "/"), rest...)
	}
	return slices.ContainsFunc(ways, func(way string) bool { return within(way, at) })
}

// system are the folders that the lock shows anyway.
var system = []string{"/usr", "/bin", "/sbin", "/lib", "/lib64"}

// serverBinds gives the shared MCP servers that run on this computer what they
// need, read-only: a folder to run in, and the program of each. The folder is an
// empty one. The one outside holds what other agents' servers keep there, and can
// be a link. The program is looked for as /usr/bin/env will do it, see
// mcp.Server.Within.
func serverBinds(o provider.Options) (args []string) {
	folder := mcp.Folder()
	for _, s := range slices.Concat(o.Servers, o.OwnServers) {
		if s.Command == "" {
			continue // it has an address
		}
		if args == nil {
			args = []string{"--tmpfs", folder, "--remount-ro", folder}
		}
		program := s.Command
		if !filepath.IsAbs(program) {
			program = find(program, cmp.Or(s.Env["PATH"], value(o.Env, "PATH")))
		}
		info, err := os.Stat(program)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 || within(program, o.Dir) || within(program, folder) ||
			slices.ContainsFunc(system, func(dir string) bool { return within(program, dir) }) {
			continue // it is there, or the tool says that it is not
		}
		args = append(args, "--ro-bind", program, program)
	}
	return args
}

// find is the first program of this name in the folders of path, or "".
func find(name, path string) string {
	for _, dir := range filepath.SplitList(path) {
		at := filepath.Join(dir, name)
		if info, err := os.Stat(at); filepath.IsAbs(dir) && err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return at
		}
	}
	return ""
}

func value(env []string, name string) (v string) {
	for _, kv := range env {
		if k, x, _ := strings.Cut(kv, "="); k == name {
			v = x
		}
	}
	return v
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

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
