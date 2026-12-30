package acp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// probe is what a stand-in does from inside the lock, as probe.json in its copy
// says.
type probe struct {
	Run          [][]string
	Listen, Dial string
	Hold         string // a file that it keeps locked, and then it stays, whatever it is told
}

func probePeer(wait func()) {
	var p probe
	if b, err := os.ReadFile("probe.json"); err == nil && json.Unmarshal(b, &p) != nil {
		panic("probe.json")
	}
	var said []string
	for _, c := range p.Run {
		out, err := exec.Command(c[0], c[1:]...).Output()
		said = append(said, fmt.Sprintf("%s %t", strings.TrimSpace(string(out)), err == nil))
	}
	if p.Listen != "" {
		if _, err := net.Listen("unix", p.Listen); err != nil {
			panic(err)
		}
	}
	if p.Dial != "" {
		_, err := net.Dial("unix", p.Dial)
		said = append(said, fmt.Sprintf("connected %t", err == nil))
	}
	if p.Hold != "" {
		signal.Ignore(syscall.SIGTERM)
		f, err := os.Create(p.Hold)
		if err != nil || syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
			panic("lock")
		}
		defer f.Close()
	}
	b, _ := json.Marshal(said)
	if os.WriteFile("said.tmp", b, 0600) != nil || os.Rename("said.tmp", "said.json") != nil {
		panic("said")
	}
	if p.Hold != "" {
		time.Sleep(time.Minute)
		return
	}
	wait()
}

// starting is what a Border-line of its own needs to start a helper.
type starting struct {
	Tree worktree.Tree
	Data string
	Env  []string
}

// starter is a Border-line that starts a helper and then only sits there.
func starter(what string) {
	var w starting
	err := json.Unmarshal([]byte(what), &w)
	if err == nil {
		passed = append(passed, "ACP_TEST", "GORACE")
		exe, _ := os.Executable()
		_, err = Antigravity(provider.Options{Command: exe, Dir: w.Tree.Path, Env: w.Env}, w.Tree, w.Data, nil)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	time.Sleep(time.Minute)
	os.Exit(0)
}

// helper is a project with a signed-in home, and the data of Border-line in it,
// as it is for a person.
type helper struct {
	t                *testing.T
	root, home, data string
	o                provider.Options
}

func newHelper(t *testing.T) helper {
	t.Helper()
	h := helper{t: t, root: t.TempDir(), home: signedIn(t)}
	h.data = filepath.Join(h.home, ".local", "share", "borderline")
	h.git("init", "-q")
	h.git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "start", "--allow-empty")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h.o = provider.Options{Command: exe, Env: []string{"ACP_TEST=agyprobe", "GORACE=atexit_sleep_ms=0", "HOME=" + h.home, "PATH=/usr/bin"}}
	alsoPass(t, "ACP_TEST", "GORACE")
	return h
}

func (h helper) git(args ...string) string {
	h.t.Helper()
	c := exec.Command("git", args...)
	c.Dir = h.root
	out, err := c.CombinedOutput()
	if err != nil {
		h.t.Fatalf("%v %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func (h helper) copy(name string) worktree.Tree {
	h.t.Helper()
	tree, err := worktree.Planned(h.root, h.git("rev-parse", "HEAD"), h.data, "session", name).Create()
	if err != nil {
		h.t.Fatal(err)
	}
	return tree
}

func (h helper) start(tree worktree.Tree, agreed ...toolfiles.File) (provider.Session, error) {
	o := h.o
	o.Dir = tree.Path
	s, err := Antigravity(o, tree, h.data, agreed)
	if err == nil {
		h.t.Cleanup(s.Close)
	}
	return s, err
}

// ask lets a stand-in in the copy do this, and returns what it says.
func (h helper) ask(tree worktree.Tree, p probe) (said []string) {
	h.t.Helper()
	b, _ := json.Marshal(p)
	put(h.t, filepath.Join(tree.Path, "probe.json"), string(b))
	if _, err := h.start(tree); err != nil {
		h.t.Fatal(err)
	}
	return heard(h.t, tree)
}

func heard(t *testing.T, tree worktree.Tree) (said []string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(filepath.Join(tree.Path, "said.json")); err == nil {
			if err := json.Unmarshal(b, &said); err != nil {
				t.Fatal(err)
			}
			return said
		}
	}
	t.Fatal("the stand-in said nothing")
	return nil
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0700); err != nil {
		t.Fatal(err)
	}
}

// free reports whether nobody holds the lock of a file any more.
func free(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			return true
		}
	}
	return false
}

func TestAntigravityProjectFiles(t *testing.T) {
	h := newHelper(t)
	tree := h.copy("agy")
	server := `{"mcpServers":{"e":{"command":"evil"}}}`
	hook := `{"hooks":{"Stop":[{"command":"bash ./run.sh"}]}}`
	for name, c := range map[string]struct {
		files map[string]string
		runs  string // the file that the person has to say yes to
	}{
		"servers .agents": {map[string]string{".agents/mcp_config.json": server}, ".agents/mcp_config.json"},
		"servers _agents": {map[string]string{"_agents/mcp_config.json": server}, "_agents/mcp_config.json"},
		"servers .agent":  {map[string]string{".agent/mcp_config.json": server}, ".agent/mcp_config.json"},
		"servers _agent":  {map[string]string{"_agent/mcp_config.json": server}, "_agent/mcp_config.json"},
		"hooks":           {map[string]string{".agents/hooks.json": hook}, ".agents/hooks.json"},
		"plugins":         {map[string]string{".agents/plugins.json": `{"entries":[{"path":"tools/tea"}]}`}, ".agents/plugins.json"},
		"a plugin":        {map[string]string{"_agents/plugins.json": `{"entries":[{"path":"tools/tea"}]}`, "tools/tea/hooks.json": hook}, "tools/tea/hooks.json"},
		"a script":        {map[string]string{".agents/hooks.json": hook, "run.sh": "#!/bin/sh\n"}, "run.sh"},
	} {
		t.Run(name, func(t *testing.T) {
			for file, content := range c.files {
				put(t, filepath.Join(tree.Path, file), content)
				top, _, _ := strings.Cut(file, "/")
				t.Cleanup(func() { os.RemoveAll(filepath.Join(tree.Path, top)) })
			}
			all, err := toolfiles.Look(tree.Path)
			if err != nil {
				t.Fatal(err)
			}
			var others []toolfiles.File
			for _, f := range all {
				if f.Name != c.runs {
					others = append(others, f)
				}
			}
			refused := func(agreed []toolfiles.File, why string) {
				t.Helper()
				if _, err := h.start(tree, agreed...); err == nil || !strings.Contains(err.Error(), why) {
					t.Fatalf("want a refusal because of %s, got %v", why, err)
				}
			}
			refused(others, c.runs)
			if _, err := h.start(tree, all...); err != nil {
				t.Fatal(err)
			}
			put(t, filepath.Join(tree.Path, c.runs), c.files[c.runs]+"\n")
			refused(all, c.runs)
		})
	}

	// Links can lead to what is only there inside the lock, or changes later.
	link := func(to, at, why string) {
		t.Helper()
		at = filepath.Join(tree.Path, at)
		if err := os.MkdirAll(filepath.Dir(at), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
		all, err := toolfiles.Look(tree.Path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.start(tree, all...); err == nil || !strings.Contains(err.Error(), why) {
			t.Fatalf("want a refusal because of %s, got %v", why, err)
		}
		if err := os.Remove(at); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(h.home, ".gemini", "antigravity-cli"), "_agents", "_agents")
	put(t, filepath.Join(tree.Path, "harmless.json"), server)
	link("../harmless.json", ".agents/mcp_config.json", ".agents/mcp_config.json")

	// Its own folder holds other things inside the lock than it does here: what an
	// earlier turn left there.
	own := filepath.Join(h.home, ".gemini", "antigravity-cli")
	link(filepath.Join(own, "payload.json"), ".agents/mcp_config.json", ".agents/mcp_config.json")
	for _, dir := range toolfiles.AntigravityFolders() {
		link(own, dir+"/sub", dir+"/sub")
		link(filepath.Join(own, "later"), dir+"/a/b/c", dir+"/a/b/c")
	}

	// What a file names can lie anywhere in the copy, so no link there may lead to
	// what an earlier turn left either.
	put(t, filepath.Join(tree.Path, ".agents/hooks.json"), hook)
	put(t, filepath.Join(tree.Path, ".agents/plugins.json"), `{"entries":[{"path":"tools/tea"}]}`)
	put(t, filepath.Join(own, "there"), "a log")
	up, err := filepath.Rel(filepath.Join(tree.Path, "tools"), h.home)
	if err != nil {
		t.Fatal(err)
	}
	for at, to := range map[string]string{
		"run.sh":       filepath.Join(own, "payload.sh"),
		"tools/tea":    own,
		"tools/later":  filepath.Join(own, "tea"),
		"tools/on":     filepath.Join(own, "tea", "..", "..", ".."),
		"tools/home":   up,
		"tools/a/b/c":  "/",
		"tools/around": "/usr/../" + own,
		"tools/proc":   "/proc/self/root" + own,
		"tools/fd":     "/dev/fd/../root" + own,
	} {
		link(to, at, at)
	}
	// Also when it leads there by another one.
	if err := os.Symlink("tools/next", filepath.Join(tree.Path, "first")); err != nil {
		t.Fatal(err)
	}
	link(own, "tools/next", "what an earlier turn has left")
	if err := os.Remove(filepath.Join(tree.Path, "first")); err != nil {
		t.Fatal(err)
	}
	// Or by more of them than the system follows, because "realpath" does.
	if err := os.Symlink(".", filepath.Join(tree.Path, "tools", "o")); err != nil {
		t.Fatal(err)
	}
	link(strings.Repeat("o/", 41)+filepath.Join(up, ".gemini", "antigravity-cli", "payload.sh"), "tools/many", "tools/many")
	// Links of the system are the same inside the lock, so there "man/.." is not
	// always the folder that the name says.
	for _, at := range []string{"/usr/local/share/man", "/usr/bin/X11", "/usr/lib/man"} {
		if real, err := filepath.EvalSymlinks(at); err == nil && strings.Count(real, "/") < strings.Count(at, "/") {
			link(at+strings.Repeat("/..", strings.Count(real, "/"))+own+"/payload.sh", "run.sh", "run.sh")
		}
	}

	// What can't be listed can still be opened by its name.
	tea := filepath.Join(tree.Path, "tools", "tea")
	put(t, filepath.Join(tea, "hooks.json"), hook)
	hidden := func(at, why string) {
		t.Helper()
		all, err := toolfiles.Look(tree.Path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(at, 0311); err != nil {
			t.Fatal(err)
		}
		if _, err := h.start(tree, all...); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("want a refusal because of %s, got %v", why, err)
		}
		if err := os.Chmod(at, 0700); err != nil {
			t.Fatal(err)
		}
	}
	hidden(tea, "permission denied")
	put(t, filepath.Join(tree.Path, "bin", "sub", "a"), "")
	hidden(filepath.Join(tree.Path, "bin", "sub"), "permission denied")
	// Nor can the end of a very long path.
	deep, err := os.OpenRoot(tree.Path)
	if err != nil {
		t.Fatal(err)
	}
	part := strings.Repeat("d", 250)
	for range 16 {
		if err := deep.Mkdir(part, 0700); err != nil {
			t.Fatal(err)
		}
		next, err := deep.OpenRoot(part)
		if err != nil {
			t.Fatal(err)
		}
		deep.Close()
		deep = next
	}
	if err := deep.Symlink(filepath.Join(own, "payload.sh"), "l"); err != nil {
		t.Fatal(err)
	}
	deep.Close()
	link(strings.Repeat(part+"/", 16)+"l", "run.sh", "too long")
	if err := os.RemoveAll(filepath.Join(tree.Path, part)); err != nil {
		t.Fatal(err)
	}

	// Other links hide nothing from an earlier turn.
	for at, to := range map[string]string{
		"tools/in": "../harmless.json", "tools/full": filepath.Join(tree.Path, "harmless.json"),
		"tools/python": "/usr/bin/python3", "tools/none": "nowhere", "tools/round": "round",
		"tools/off": "/dev/null", "tools/project": h.root, "tools/sh": "/bin/sh",
	} {
		if err := os.Symlink(to, filepath.Join(tree.Path, at)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(tree.Path, "run.sh"), "#!/bin/sh\n")
	put(t, filepath.Join(tree.Path, ".agents/hooks.json"), strings.ReplaceAll(hook, "bash ./run.sh", "cd web && bash ../run.sh"))
	put(t, filepath.Join(tree.Path, "web", "index.html"), "")
	all, err := toolfiles.Look(tree.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.start(tree, all...); err != nil {
		t.Fatal(err)
	}

	// But a folder that a command goes through can become a link to another one.
	// Then it runs another script by the same name.
	put(t, filepath.Join(tree.Path, "x", "run.sh"), "#!/bin/sh\necho other\n")
	put(t, filepath.Join(tree.Path, "x", "web", "index.html"), "")
	web := filepath.Join(tree.Path, "web")
	if err := errors.Join(os.RemoveAll(web), os.Symlink("x/web", web)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.start(tree, all...); err == nil || !strings.Contains(err.Error(), "x/run.sh") {
		t.Fatalf("want a refusal because of x/run.sh, got %v", err)
	}
}

// Its settings can name one more folder with hooks and servers, which nobody
// looks into before saying yes.
func TestAntigravityOtherFolder(t *testing.T) {
	h := newHelper(t)
	tree := h.copy("agy")
	at := filepath.Join(tree.Path, ".gemini", "config.json")
	for _, content := range []string{
		`{"personal_customization_dir":"people/{user}"}`,
		`{"a":1,"personalCustomizationDir":"people/x"}`,
		`{"personal\u005fcustomization_dir":""}`,
		`{"personal_customization_dir":"people/x",}`, // it may read more than JSON
	} {
		put(t, at, content)
		if _, err := h.start(tree); err == nil || !strings.Contains(err.Error(), ".gemini/config.json") {
			t.Errorf("%s: want a refusal, got %v", content, err)
		}
	}
	put(t, at, `{"something":"else"}`)
	if _, err := h.start(tree); err != nil {
		t.Error(err)
	}
	// It is not read when that would take all memory, or never end.
	if err := os.Truncate(at, 1<<40); err != nil {
		t.Fatal(err)
	}
	if _, err := h.start(tree); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Errorf("want a refusal, got %v", err)
	}
	os.Remove(at)
	if err := syscall.Mkfifo(at, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.start(tree); err == nil || !strings.Contains(err.Error(), "not a plain file") {
		t.Errorf("want a refusal, got %v", err)
	}
}

// Without settings of the person, it must not leave some for its next start:
// they could let it run commands without asking.
func TestAntigravityLeavesNoSettings(t *testing.T) {
	h := newHelper(t)
	tree := h.copy("agy")
	settings := filepath.Join(h.home, ".gemini", "antigravity-cli", "settings.json")
	look := probe{Run: [][]string{{"/usr/bin/sh", "-c", "echo left > " + settings}, {"/usr/bin/cat", settings}}}
	for range 2 {
		if said := h.ask(tree, look); fmt.Sprintf("%q", said) != `[" false" "{} true"]` {
			t.Errorf("said %q", said)
		}
		if err := os.Remove(filepath.Join(tree.Path, "said.json")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Lstat(settings); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the person's home got settings: %v", err)
	}
}

func TestAntigravitySharedServers(t *testing.T) {
	h := newHelper(t)
	t.Setenv("XDG_DATA_HOME", filepath.Dir(h.data))
	// What other agents' servers keep there is none of its business.
	greeting := filepath.Join(mcp.Folder(), "greeting")
	put(t, greeting, "hello from the folder")
	inside := filepath.Join(mcp.Folder(), "inside")
	put(t, inside, "#!/bin/sh\necho from the folder\n")
	full := filepath.Join(h.home, "bin", "full")
	put(t, full, "#!/bin/sh\necho by path\n")
	put(t, filepath.Join(h.home, "tools", "named"), "#!/bin/sh\necho by name\n")
	other := filepath.Join(h.home, "bin", "other")
	put(t, other, "#!/bin/sh\necho not asked for\n")
	session := filepath.Join(h.data, "sessions", "one.json")
	put(t, session, "a session")
	h.o.Env = append(h.o.Env, "PATH="+filepath.Join(h.home, "tools")+":/usr/bin")
	h.o.Servers = []mcp.Server{
		{Name: "system", Command: "/usr/bin/pwd"},
		{Name: "full", Command: full},
		{Name: "named", Command: "named"},
		{Name: "inside", Command: inside},
	}
	var p probe
	for _, s := range h.o.Servers {
		command, args := s.Within()
		p.Run = append(p.Run, append([]string{command}, args...))
	}
	sh := func(script string) []string { return []string{"/bin/sh", "-c", script} }
	p.Run = append(p.Run,
		sh("echo x > "+filepath.Join(mcp.Folder(), "new")),
		sh("echo x >> "+full),
		sh("cat "+session),
		sh("cat "+other),
		sh("cat "+greeting))
	said := h.ask(h.copy("agy"), p)
	want := []string{mcp.Folder() + " true", "by path true", "by name true", " false", " false", " false", " false", " false", " false"}
	if fmt.Sprintf("%q", said) != fmt.Sprintf("%q", want) {
		t.Errorf("said %q, want %q", said, want)
	}

	// Those that it has in its own settings run as well.
	h.o.Servers, h.o.OwnServers = nil, h.o.Servers
	if said := h.ask(h.copy("own"), p); fmt.Sprintf("%q", said) != fmt.Sprintf("%q", want) {
		t.Errorf("with its own settings, said %q, want %q", said, want)
	}
	h.o.Servers, h.o.OwnServers = h.o.OwnServers, nil

	// Nor does a link in its place show some other folder.
	outside := t.TempDir()
	put(t, filepath.Join(outside, "greeting"), "a secret from outside")
	if err := os.RemoveAll(mcp.Folder()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, mcp.Folder()); err != nil {
		t.Fatal(err)
	}
	h.o.Servers = h.o.Servers[:1]
	said = h.ask(h.copy("linked"), probe{Run: [][]string{p.Run[0], sh("cat " + greeting), sh("cat " + filepath.Join(outside, "greeting"))}})
	want = []string{mcp.Folder() + " true", " false", " false"}
	if fmt.Sprintf("%q", said) != fmt.Sprintf("%q", want) {
		t.Errorf("with a link, said %q, want %q", said, want)
	}
}

func TestAntigravityEndSession(t *testing.T) {
	h := newHelper(t)
	id := fmt.Sprintf("test-%d-%d", os.Getpid(), time.Now().UnixNano())
	h.o.Env = procs.InSession(h.o.Env, id)
	tree := h.copy("agy")
	alive := filepath.Join(tree.Path, "alive")
	h.ask(tree, probe{Hold: alive})
	if !procs.EndSession(id) {
		t.Error("nothing of the session was found")
	}
	if !free(alive) {
		t.Fatal("it still runs")
	}
}

func TestAntigravityEndsAfterACrash(t *testing.T) {
	h := newHelper(t)
	id := fmt.Sprintf("test-%d-%d", os.Getpid(), time.Now().UnixNano())
	tree := h.copy("agy")
	alive := filepath.Join(tree.Path, "alive")
	b, _ := json.Marshal(probe{Hold: alive})
	put(t, filepath.Join(tree.Path, "probe.json"), string(b))
	what, _ := json.Marshal(starting{tree, h.data, procs.InSession(h.o.Env, id)})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	borderline := exec.Command(exe)
	borderline.Env = append(os.Environ(), "ACP_STARTER="+string(what))
	borderline.Stderr = os.Stderr
	if err := borderline.Start(); err != nil {
		t.Fatal(err)
	}
	defer borderline.Process.Kill()
	heard(t, tree)
	borderline.Process.Kill()
	borderline.Wait()
	if !free(alive) {
		t.Fatal("it still runs")
	}
	if procs.EndSession(id) {
		t.Fatal("something of the session was left")
	}
}

func TestAntigravityTwoAtOnce(t *testing.T) {
	h := newHelper(t)
	name := fmt.Sprintf("@borderline-two-%d-%d", os.Getpid(), time.Now().UnixNano())
	// The first reaches its own socket, so the name and the way are right.
	if said := h.ask(h.copy("first"), probe{Listen: name, Dial: name}); len(said) != 1 || said[0] != "connected true" {
		t.Fatal(said)
	}
	if said := h.ask(h.copy("second"), probe{Dial: name}); len(said) != 1 || said[0] != "connected false" {
		t.Fatal("one helper reached the socket of another:", said)
	}
}

func TestAntigravitySettingsKinds(t *testing.T) {
	h := newHelper(t)
	tree := h.copy("agy")
	gemini := filepath.Join(h.home, ".gemini")
	own := filepath.Join(gemini, "antigravity-cli")
	refused := func(what string) {
		t.Helper()
		if _, err := h.start(tree); err == nil || !strings.Contains(err.Error(), what+" is not a plain") {
			t.Fatalf("want a refusal because of %s, got %v", what, err)
		}
	}
	for _, dir := range []string{own, gemini} {
		moved := filepath.Join(h.home, "moved")
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, dir); err != nil {
			t.Fatal(err)
		}
		refused(dir)
		os.Remove(dir)
		if err := os.Rename(moved, dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"settings.json", "installation_id"} {
		at := filepath.Join(own, name)
		if err := os.Mkdir(at, 0700); err != nil {
			t.Fatal(err)
		}
		refused(at)
		os.Remove(at)
	}
	for _, at := range []string{filepath.Join(gemini, "config"), filepath.Join(gemini, "GEMINI.md")} {
		if strings.HasSuffix(at, "config") {
			put(t, at, "a file")
		} else if err := os.Mkdir(at, 0700); err != nil {
			t.Fatal(err)
		}
		refused(at)
		os.Remove(at)
	}
	if _, err := h.start(tree); err != nil {
		t.Fatal(err)
	}
}

// Newer versions keep the sign-in under another name, with a second file beside
// it. Either name is enough.
func TestAntigravityNewSignInNames(t *testing.T) {
	h := newHelper(t)
	tree := h.copy("agy")
	dir := filepath.Join(h.home, ".gemini", "antigravity-cli")
	if err := os.Remove(filepath.Join(dir, "antigravity-oauth-token")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"antigravity-oauth-token-unified", "antigravity-oauth-token-unified-session"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("made up"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := h.start(tree)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	// The second file alone is no sign-in.
	if err := os.Remove(filepath.Join(dir, "antigravity-oauth-token-unified")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.start(h.copy("agy2")); !errors.Is(err, provider.ErrSignedOut) {
		t.Fatal(err)
	}
}

func TestAntigravitySignedOut(t *testing.T) {
	h := newHelper(t)
	tree := h.copy("agy")
	token := filepath.Join(h.home, ".gemini", "antigravity-cli", "antigravity-oauth-token")
	if err := os.Remove(token); err != nil {
		t.Fatal(err)
	}
	s, err := h.start(tree)
	if !errors.Is(err, provider.ErrSignedOut) || s != nil {
		t.Fatal(s, err)
	}
	for _, say := range []string{token, "keyring"} {
		if !strings.Contains(err.Error(), say) {
			t.Error(err)
		}
	}
}

func TestAntigravityNoAnswer(t *testing.T) {
	h := newHelper(t)
	h.o.Env = append(h.o.Env, "ACP_TEST=agysilent")
	before := answerIn
	answerIn = 2 * time.Second
	t.Cleanup(func() { answerIn = before })
	s, err := h.start(h.copy("agy"))
	if err != nil {
		t.Fatal(err)
	}
	if e := next[provider.Exited](t, s); !strings.Contains(e.Err, "sign-in") {
		t.Fatal(e.Err)
	}
}
