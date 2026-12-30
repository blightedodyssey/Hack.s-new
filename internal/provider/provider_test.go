package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

func TestEnv(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "secret-value")
	t.Setenv("OPENAI_API_KEY", "secret-value")
	t.Setenv("ALACRITTY_SOCKET", "x")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("TERM", "alacritty")
	t.Setenv("MY_SETTING", "kept")
	env, removed := EnvWithout([]string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "NOT_SET"}, []string{"CLAUDECODE"})
	all := strings.Join(env, "\n")
	for _, no := range []string{"secret-value", "ALACRITTY", "CLAUDECODE", "TERM=alacritty"} {
		if strings.Contains(all, no) {
			t.Errorf("%s was passed on", no)
		}
	}
	if !slices.Contains(env, "MY_SETTING=kept") || !slices.Contains(env, "TERM=xterm-256color") {
		t.Error("something needed is missing")
	}
	if slices.Sort(removed); !slices.Equal(removed, []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY"}) {
		t.Errorf("%v", removed)
	}
	if env, _ = EnvWithout(nil, nil); !slices.Contains(env, "OPENAI_API_KEY=secret-value") {
		t.Error("use_api_keys did not keep the key")
	}
}

func TestDiff(t *testing.T) {
	d := Diff("a\nb\nc", "a\nB\nc")
	if !strings.Contains(d, "-b\n+B") || strings.Contains(d, "-a") {
		t.Errorf("%q", d)
	}
	if d := Diff("", "x\ny"); d != "+x\n+y" {
		t.Errorf("%q", d)
	}
	for _, c := range [][3]string{
		{"a\nb\n", "a\nb", " a\n b\n+\\ No line end here"},
		{"a\nb", "a\nb\n", " a\n b\n-\\ No line end here"},
		{"b", "c", "-b\n+c"},
		{"", "c", "+c"},
	} {
		if d := Diff(c[0], c[1]); d != c[2] {
			t.Errorf("%q to %q is %q", c[0], c[1], d)
		}
	}
	start := testkit.Work(t, os.Getpid())
	Diff(strings.Repeat("a\n", 60000), strings.Repeat("b\n", 60000))
	if e := testkit.Work(t, os.Getpid()) - start; e > 2*time.Second {
		t.Errorf("a large diff took %s of work", e)
	}
}

// run starts a script as a tool and returns a channel with what is said about
// its end. The script can write the numbers of its processes to the file pids.
func run(t *testing.T, script string) (p *Pipe, dir string, end chan string) {
	t.Helper()
	dir, end = t.TempDir(), make(chan string, 1)
	p, err := StartPipe(Options{Command: "bash", Dir: dir, Env: os.Environ()}, []string{"-c", script})
	if err != nil {
		t.Fatal(err)
	}
	p.Listen(func(json.RawMessage) {}, func(e string) { end <- e })
	t.Cleanup(p.Close)
	return p, dir, end
}

func said(t *testing.T, end chan string) string {
	t.Helper()
	select {
	case e := <-end:
		return e
	case <-time.After(15 * time.Second):
		t.Fatal("the end of the tool was not noticed")
		return ""
	}
}

// pid waits for the number a script wrote down. That process is ended after
// the test, whatever happens.
func pid(t *testing.T, dir string) int {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		b, _ := os.ReadFile(filepath.Join(dir, "pid"))
		if n, err := strconv.Atoi(strings.TrimSuffix(string(b), "\n")); err == nil && strings.HasSuffix(string(b), "\n") {
			t.Cleanup(func() { _ = syscall.Kill(n, syscall.SIGKILL) })
			return n
		}
	}
	t.Fatal("the script did not start its helper")
	return 0
}

func running(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return err == nil && !strings.Contains(string(b), ") Z ")
}

// helper leaves the tool's group and session, as Claude Code's commands do.
const helper = `setsid bash -c 'echo $$ > pid; exec sleep 987 >/dev/null 2>&1' & while [ ! -s pid ]; do sleep 0.01; done; `

func TestHelpersEndWithTheTool(t *testing.T) {
	t.Run("it crashed", func(t *testing.T) {
		_, dir, end := run(t, helper+"exit 4")
		if e := said(t, end); !strings.Contains(e, "4") {
			t.Errorf("%q", e)
		}
		if running(pid(t, dir)) {
			t.Error("the helper is still running, and the tool is said to have ended")
		}
	})
	t.Run("it was closed", func(t *testing.T) {
		p, dir, _ := run(t, helper+"cat > /dev/null")
		n := pid(t, dir)
		if !running(n) {
			t.Fatal("the helper is gone too early, so this proves nothing")
		}
		p.Close()
		if running(n) {
			t.Error("the helper is still running")
		}
	})
}

// A tool can end while something it started still holds its output open. With
// an empty environment that helper is not found and lives on.
func TestEndIsNoticedWithHelperLeft(t *testing.T) {
	_, dir, end := run(t, `env -i bash -c 'echo $$ > pid; exec sleep 20' & while [ ! -s pid ]; do sleep 0.01; done; exit 4`)
	n := pid(t, dir)
	if e := said(t, end); !strings.Contains(e, "4") {
		t.Errorf("%q", e)
	}
	if !running(n) {
		t.Error("the helper had ended already, so this proves nothing")
	}
}

// Without its output a tool can't say what it does or ask for permission.
func TestClosedOutputIsTheEnd(t *testing.T) {
	_, dir, end := run(t, `echo $$ > pid; echo '{"a":1}'; echo "my last words" >&2; exec >&-; while :; do sleep 0.05; done`)
	e := said(t, end)
	if !strings.Contains(e, "closed its connection") || !strings.Contains(e, "my last words") {
		t.Errorf("%q", e)
	}
	if running(pid(t, dir)) {
		t.Error("the tool is still running")
	}
}

// arrived waits until a file holds all of the texts.
func arrived(t *testing.T, file string, texts ...string) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		b, _ := os.ReadFile(file)
		missing := slices.DeleteFunc(slices.Clone(texts), func(s string) bool { return strings.Contains(string(b), s) })
		if len(missing) == 0 {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%q never arrived", missing)
		}
	}
}

// A tool can write while it does not read, as Node does. Then a big prompt and
// an answer to the tool must not wait for each other, and a stop gets through.
func TestToolThatDoesNotReadMeanwhile(t *testing.T) {
	// It must not close its output, or it is stopped soon.
	const script = `head -c 100 >/dev/null; echo '{"ask":1}'; head -c 300000 /dev/zero | tr '\0' x; echo; exec cat 3>&1 > got`
	dir := t.TempDir()
	p, err := StartPipe(Options{Command: "bash", Dir: dir, Env: os.Environ()}, []string{"-c", script})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	p.Listen(func(json.RawMessage) { _ = p.Write("the answer") }, func(string) {})
	go func() {
		_ = p.Write(strings.Repeat("y", 200_000))
		_ = p.Write("the stop")
	}()
	arrived(t, filepath.Join(dir, "got"), "the answer", "the stop")
}

func TestCloseDeliversWhatWasSent(t *testing.T) {
	p, dir, _ := run(t, `trap '' TERM; exec cat 3>&1 > got`)
	big := strings.Repeat("y", 200_000)
	if err := p.Write(big); err != nil {
		t.Fatal(err)
	}
	p.Close()
	if b, _ := os.ReadFile(filepath.Join(dir, "got")); string(b) != `"`+big+"\"\n" {
		t.Errorf("only %d bytes arrived", len(b))
	}
	if err := p.Write("more"); err != ErrGone {
		t.Errorf("a message after the end gives %v", err)
	}
}

// A message that gets lost can be a question that nobody then answers.
func TestTextAroundMessages(t *testing.T) {
	const script = `printf 'hook: done{"a":1}\n{plain} text\n{"b":2}{"c":3}\n{"d":\n{"e":5}\n{"cut":'`
	p, err := StartPipe(Options{Command: "bash", Dir: t.TempDir(), Env: os.Environ()}, []string{"-c", script})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	var got []string
	p.Listen(func(m json.RawMessage) { got = append(got, string(m)) }, func(string) {})
	var told []Event
	for e := range p.Events() {
		told = append(told, e)
	}
	if want := []string{`{"a":1}`, `{"b":2}`, `{"c":3}`, `{"e":5}`}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if want := []Event{Notice{Text: unreadable}}; !slices.Equal(told, want) {
		t.Errorf("told %#v, want %#v", told, want)
	}
}

func TestLastWordsAreKept(t *testing.T) {
	for script, want := range map[string]string{
		`echo "config.toml line 3: unknown variant foo" >&2; exit 2`: "config.toml line 3: unknown variant foo",
		`exit 3`:                    "exit status 3",
		`echo "just a warning" >&2`: "",
	} {
		_, _, end := run(t, script)
		if e := said(t, end); e != want {
			t.Errorf("%s: %q, want %q", script, e, want)
		}
	}
}

func TestHugeMessageStopsTheTool(t *testing.T) {
	_, dir, end := run(t, `echo $$ > pid; head -c 80000000 /dev/zero | tr '\0' 'x'; sleep 30`)
	if e := said(t, end); !strings.Contains(e, "too large") {
		t.Errorf("%q", e)
	}
	if running(pid(t, dir)) {
		t.Error("the tool is still running")
	}
}

func TestPlace(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	os.MkdirAll(filepath.Join(in, "sub"), 0o755)
	os.MkdirAll(filepath.Join(out, "deep"), 0o755)
	os.Symlink(out, filepath.Join(in, "link"))
	os.Symlink(in, filepath.Join(dir, "home"))
	for link, to := range map[string]string{
		"in/deep": out + "/deep", "in/new": out + "/new", "in/newer": "new", "in/away": "../gone",
		"out/back": "../in/b.txt", "in/sub/up": "../up", "out/up": "..",
		"in/round": "sub/round", "in/sub/round": "../round",
	} {
		os.Symlink(to, filepath.Join(dir, link))
	}
	t.Setenv("HOME", out)
	for file, want := range map[string]string{
		".":                   in,
		"a.txt":               "a.txt",
		in + "/a.txt":         "a.txt",
		in + "/sub/new/b.txt": "sub/new/b.txt",
		dir + "/home/a.txt":   "a.txt",
		in + "/../out/x":      out + "/x|outside",
		"../out/x":            out + "/x|outside",
		"/etc/passwd":         "/etc/passwd|outside",
		in + "/link/x":        in + "/link/x|link to " + out + "/x,",
		// What these lead to is only made by writing to it.
		in + "/new":                  in + "/new|link to " + out + "/new,",
		in + "/newer":                in + "/newer|link to " + out + "/new,",
		in + "/away/x":               in + "/away/x|link to " + dir + "/gone/x,",
		in + "/link/back":            "b.txt",
		in + "/sub/up/x":             "up/x", // it leads back into the folder
		in + "/link/up/x":            in + "/link/up/x|link to " + dir + "/x,",
		in + "/round/x":              in + "/round/x|circle",
		in + "/sub/round/x":          in + "/sub/round/x|circle",
		in + "/sub/../../in2/file.x": dir + "/in2/file.x|outside",
		"~/x":                        out + "/x|outside",
		"~":                          out + "|outside",
		in + "/~/x":                  "./~/x", // a folder that only looks like the home folder
		"":                           "",
		// ".." after a link: the system goes back from where the link leads.
		in + "/deep/../x":           "x|also mean " + out + "/x.",
		"deep/../x":                 "x|also mean " + out + "/x.",
		in + "/deep/../../in/x":     "x", // both are the same file
		in + "/round/../x":          "x", // only one way leads anywhere
		in + "/link/../round":       in + "/round|link to " + dir + "/round,",
		in + "/link/../x":           "x|also mean " + dir + "/x.",
		in + "/sub/../deep/../../x": dir + "/x|outside",
	} {
		got, remark := Place(filepath.Join(dir, "home"), file)
		name, kind, _ := strings.Cut(want, "|")
		if got != name || (kind == "") != (remark == "") || !strings.Contains(remark, kind) {
			t.Errorf("%q: %q %q, want %q", file, got, remark, want)
		}
	}
}

// What a write would replace is only shown when it is clear which file that is.
func TestReplaced(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "in"), 0o755)
	os.MkdirAll(filepath.Join(dir, "out", "deep"), 0o755)
	os.Symlink("../out/deep", filepath.Join(dir, "in", "deep"))
	const there, hidden = "There is already a file with this name. It would be replaced.", " What is in it now can't be shown."
	const outside = " It is outside this agent's folder, so what is in it is not shown."
	for _, c := range []struct{ write, old, remark string }{
		{"", "", ""},
		{"out/x", "", there + outside}, // the link leads out of the folder
		{"in/x", "", there + hidden},   // now there are both
	} {
		if c.write != "" {
			os.WriteFile(filepath.Join(dir, c.write), []byte(c.write), 0o600)
		}
		if old, remark := Replaced(filepath.Join(dir, "in"), "deep/../x"); old != c.old || remark != c.remark {
			t.Errorf("after %q: %q %q", c.write, old, remark)
		}
	}
	os.Remove(filepath.Join(dir, "out/x"))
	if old, _ := Replaced(filepath.Join(dir, "in"), "deep/../x"); old != "in/x" {
		t.Errorf("only that one is left: %q", old)
	}
}

// A level that a tool lacks becomes the next lower one it has, and never a
// higher one.
func TestNearestEffort(t *testing.T) {
	for _, tc := range []struct {
		want    string
		offered []string
		got     string
	}{
		{"medium", []string{"low", "medium", "high"}, "medium"},
		{"high", []string{"Low", "Medium"}, "Medium"},
		{"low", []string{"high"}, ""},
		{"ultracode", []string{"low", "high", "xhigh", "max"}, "xhigh"},
		{"ultracode", []string{"low", "high"}, "high"},
		{"high", []string{"fast", "deep"}, ""},
		{"unknown", []string{"low"}, ""},
		{"medium", nil, ""},
	} {
		if got := Nearest(tc.want, tc.offered); got != tc.got {
			t.Errorf("Nearest(%q, %q) = %q, want %q", tc.want, tc.offered, got, tc.got)
		}
	}
}
