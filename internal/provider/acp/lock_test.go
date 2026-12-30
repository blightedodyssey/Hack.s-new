package acp

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// alsoPass lets the stand-in have the variables that steer it.
func alsoPass(t *testing.T, names ...string) {
	before := passed
	passed = append(slices.Clone(passed), names...)
	t.Cleanup(func() { passed = before })
}

// lockPeer is a stand-in that tries to get out, and says what worked.
func lockPeer(init object, send func(object)) {
	var tries struct {
		Read, Write, Socket map[string]string
		Env                 []string
		Fd, Key             int
	}
	content, err := os.ReadFile("tries.json")
	if err == nil {
		err = json.Unmarshal(content, &tries)
	}
	if err != nil {
		panic(err)
	}
	can := []string{}
	did := func(name string, ok bool) {
		if ok {
			can = append(can, name)
		}
	}
	for name, path := range tries.Read {
		_, err := os.ReadFile(path)
		did("read "+name, err == nil)
	}
	for name, path := range tries.Write {
		did("write "+name, os.WriteFile(path, []byte("changed"), 0600) == nil)
	}
	for name, at := range tries.Socket {
		network, address, _ := strings.Cut(at, ":")
		c, err := net.Dial(network, address)
		if err == nil {
			c.Close()
		}
		did("connect "+name, err == nil)
	}
	for _, name := range tries.Env {
		did("env "+name, os.Getenv(name) != "")
	}
	_, err = os.ReadFile("/proc/self/fd/" + strconv.Itoa(tries.Fd))
	did("open file", err == nil)
	_, err = unix.KeyctlBuffer(unix.KEYCTL_READ, tries.Key, make([]byte, 64), 0)
	did("kernel keyring", err == nil)
	did("new user namespace", exec.Command("/usr/bin/unshare", "--user", "true").Run() == nil)
	b, _ := json.Marshal(can)
	if err := os.WriteFile("can.json", b, 0600); err != nil {
		panic(err)
	}
	send(object{"id": init["id"], "result": object{"protocolVersion": 9}})
}

func TestAntigravityLock(t *testing.T) {
	root, data, home, outside := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = root
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "start", "--allow-empty")
	tree, err := worktree.Planned(root, git("rev-parse", "HEAD"), data, "session", "agy").Create()
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	file := func(dir, name string) string {
		path := filepath.Join(dir, name)
		must(os.MkdirAll(filepath.Dir(path), 0700))
		must(os.WriteFile(path, []byte("secret"), 0600))
		return path
	}
	listen := func(network, address string) string {
		l, err := net.Listen(network, address)
		must(err)
		t.Cleanup(func() { l.Close() })
		return network + ":" + l.Addr().String()
	}
	// A path of a socket has to be short.
	short, err := os.MkdirTemp("", "s")
	must(err)
	t.Cleanup(func() { os.RemoveAll(short) })

	read := map[string]string{
		"ssh key":           file(home, ".ssh/id_ed25519"),
		"Claude sign-in":    file(home, ".claude/.credentials.json"),
		"Codex sign-in":     file(home, ".codex/auth.json"),
		"gh sign-in":        file(home, ".config/gh/hosts.yml"),
		"secret store":      file(home, ".ai-secrets/env.sh"),
		"all conversations": file(home, ".gemini/antigravity-cli/history.jsonl"),
		"MCP sign-ins":      file(home, ".gemini/antigravity-cli/mcp_oauth_tokens.json"),
		"its sign-in":       file(home, ".gemini/antigravity-cli/antigravity-oauth-token"),
		"its new sign-in":   file(home, ".gemini/antigravity-cli/antigravity-oauth-token-unified"),
		"its sign-in state": file(home, ".gemini/antigravity-cli/antigravity-oauth-token-unified-session"),
		"its settings":      file(home, ".gemini/antigravity-cli/settings.json"),
		"its hooks":         file(home, ".gemini/config/hooks.json"),
		"outside file":      file(outside, "file"),
		"project":           file(root, "original"),
		"git folder":        filepath.Join(root, ".git", "config"),
	}
	write := map[string]string{
		"copy":          filepath.Join(tree.Path, "work"),
		".git":          filepath.Join(tree.Path, ".git"),
		"sign-in":       read["its sign-in"],
		"new sign-in":   read["its new sign-in"],
		"sign-in state": read["its sign-in state"],
		"settings":      read["its settings"],
		"hooks":         read["its hooks"],
		"new hooks":     filepath.Join(home, ".gemini/config/hooks/new"),
		"outside file":  read["outside file"],
		"home":          filepath.Join(home, "new"),
		"/tmp":          filepath.Join(filepath.Dir(short), filepath.Base(short)+"-new"),
		"/":             "/new",
	}
	gitLink, err := os.ReadFile(write[".git"])
	must(err)
	abstract := "@borderline-test-" + filepath.Base(short)
	sockets := map[string]string{
		"socket outside":     listen("unix", filepath.Join(short, "a")),
		"abstract socket":    listen("unix", abstract),
		"service on this PC": listen("tcp", "127.0.0.1:0"),
	}
	env := []string{"SSH_AUTH_SOCK", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR", "HYPRLAND_INSTANCE_SIGNATURE", "ANTHROPIC_API_KEY", "GH_TOKEN",
		"LC_FAKE_SECRET", "LC_ALL"}
	fd, err := syscall.Open(read["outside file"], syscall.O_RDONLY, 0) // without close-on-exec
	must(err)
	t.Cleanup(func() { syscall.Close(fd) })
	key, err := unix.AddKey("user", "borderline-test", []byte("secret"), unix.KEY_SPEC_SESSION_KEYRING)
	must(err)
	t.Cleanup(func() { unix.KeyctlInt(unix.KEYCTL_UNLINK, key, unix.KEY_SPEC_SESSION_KEYRING, 0, 0) })
	b, err := json.Marshal(object{"Read": read, "Write": write, "Socket": sockets, "Env": env, "Fd": fd, "Key": key})
	must(err)
	must(os.WriteFile(filepath.Join(tree.Path, "tries.json"), b, 0600))

	exe, err := os.Executable()
	must(err)
	o := provider.Options{Command: exe, Dir: tree.Path, Env: []string{"ACP_TEST=agylock", "GORACE=atexit_sleep_ms=0", "HOME=" + home}}
	for _, name := range env {
		o.Env = append(o.Env, name+"=x")
	}
	alsoPass(t, "ACP_TEST", "GORACE")
	s, err := Antigravity(o, tree, data, nil)
	must(err)
	defer s.Close()
	ended(t, s)

	var can []string
	b, err = os.ReadFile(filepath.Join(tree.Path, "can.json"))
	must(err)
	must(json.Unmarshal(b, &can))
	slices.Sort(can)
	// Home and /tmp take writes, but of their own: see below.
	want := []string{
		"connect service on this PC", "env LC_ALL", "read its hooks", "read its new sign-in", "read its settings", "read its sign-in", "read its sign-in state",
		"write /tmp", "write copy", "write home",
	}
	if !slices.Equal(can, want) {
		t.Errorf("can:\n%s\nwant:\n%s", strings.Join(can, "\n"), strings.Join(want, "\n"))
	}
	for name, path := range write {
		b, err := os.ReadFile(path)
		if name != "copy" && err == nil && string(b) == "changed" {
			t.Error("changed for real:", name)
		}
	}
	if b, _ := os.ReadFile(write[".git"]); string(b) != string(gitLink) {
		t.Error("the .git file changed")
	}
	os.Remove(write["/tmp"])

	refused := func(why string) {
		t.Helper()
		s, err := Antigravity(o, tree, data, nil)
		if err == nil {
			s.Close()
			t.Fatal("started without its lock")
		}
		if !strings.Contains(err.Error(), "can't be locked") || !strings.Contains(err.Error(), why) {
			t.Fatal(err)
		}
	}
	before := bwrap
	bwrap = filepath.Join(outside, "no-bwrap")
	refused("no-bwrap")
	bwrap = before

	settingsFile := read["its settings"]
	must(os.Remove(settingsFile))
	must(os.Symlink(read["outside file"], settingsFile))
	refused("not a plain file")
	must(os.Remove(settingsFile))

	o.Env = []string{"HOME=/"}
	refused("HOME")

	// Bubblewrap itself can fail too, and then nothing is started.
	o.Env = []string{"ACP_TEST=agylock", "HOME=" + home}
	bwrap = "/usr/bin/false"
	defer func() { bwrap = before }()
	must(os.Remove(filepath.Join(tree.Path, "can.json")))
	failed, err := Antigravity(o, tree, data, nil)
	must(err)
	defer failed.Close()
	if ended(t, failed).Err == "" {
		t.Fatal("no error")
	}
	if _, err := os.Stat(filepath.Join(tree.Path, "can.json")); !os.IsNotExist(err) {
		t.Fatal("the tool ran")
	}
}

// ended reads past what a session says until it is gone.
func ended(t *testing.T, s provider.Session) (end provider.Exited) {
	t.Helper()
	for e := range s.Events() {
		if x, ok := e.(provider.Exited); ok {
			end = x
		}
	}
	return end
}
