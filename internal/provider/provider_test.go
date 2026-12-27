package provider

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEnv(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "secret-value")
	t.Setenv("OPENAI_API_KEY", "secret-value")
	t.Setenv("ALACRITTY_SOCKET", "x")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("TERM", "alacritty")
	t.Setenv("MY_SETTING", "kept")
	env, removed := Env(false)
	all := strings.Join(env, "\n")
	for _, no := range []string{"secret-value", "ALACRITTY", "CLAUDECODE", "TERM=alacritty"} {
		if strings.Contains(all, no) {
			t.Errorf("%s was passed on", no)
		}
	}
	if !slices.Contains(env, "MY_SETTING=kept") || !slices.Contains(env, "TERM=xterm-256color") {
		t.Error("something needed is missing")
	}
	if !slices.Contains(removed, "ANTHROPIC_API_KEY") || strings.Contains(strings.Join(removed, " "), "secret-value") {
		t.Errorf("%v", removed)
	}
	if env, _ = Env(true); !slices.Contains(env, "OPENAI_API_KEY=secret-value") {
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
	start := time.Now()
	Diff(strings.Repeat("a\n", 60000), strings.Repeat("b\n", 60000))
	if e := time.Since(start); e > 2*time.Second {
		t.Errorf("a large diff took %s", e)
	}
}

// A tool can end while something it started still holds its output open.
func TestEndIsNoticedWithHelperLeft(t *testing.T) {
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("needs setsid")
	}
	got := make(chan string, 1)
	p, err := StartPipe(Options{Command: "bash", Dir: t.TempDir(), Env: os.Environ()},
		[]string{"-c", `setsid sleep 3 & echo '{"a":1}'; exit 4`})
	if err != nil {
		t.Fatal(err)
	}
	p.Listen(func(json.RawMessage) {}, func(e string) { got <- e })
	defer p.Close()
	select {
	case e := <-got:
		if !strings.Contains(e, "4") {
			t.Errorf("%q", e)
		}
	case <-time.After(2 * time.Second):
		t.Error("the end of the tool was not noticed")
	}
}

func TestHugeMessageStopsTheTool(t *testing.T) {
	got := make(chan string, 1)
	p, err := StartPipe(Options{Command: "bash", Dir: t.TempDir(), Env: os.Environ()},
		[]string{"-c", `head -c 80000000 /dev/zero | tr '\0' 'x'; sleep 30`})
	if err != nil {
		t.Fatal(err)
	}
	p.Listen(func(json.RawMessage) {}, func(e string) { got <- e })
	defer p.Close()
	select {
	case e := <-got:
		if !strings.Contains(e, "too large") {
			t.Errorf("%q", e)
		}
	case <-time.After(20 * time.Second):
		t.Error("the tool was not stopped")
	}
}

func TestPlace(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	os.MkdirAll(filepath.Join(in, "sub"), 0o755)
	os.Mkdir(out, 0o755)
	os.Symlink(out, filepath.Join(in, "link"))
	os.Symlink(in, filepath.Join(dir, "home"))
	for file, want := range map[string]string{
		"a.txt":                      "a.txt",
		in + "/a.txt":                "a.txt",
		in + "/sub/new/b.txt":        "sub/new/b.txt",
		dir + "/home/a.txt":          "a.txt",
		in + "/../out/x":             out + "/x|outside",
		"../out/x":                   out + "/x|outside",
		"/etc/passwd":                "/etc/passwd|outside",
		in + "/link/x":               in + "/link/x|link",
		in + "/sub/../../in2/file.x": dir + "/in2/file.x|outside",
		"":                           "",
	} {
		got, remark := Place(filepath.Join(dir, "home"), file)
		name, kind, _ := strings.Cut(want, "|")
		if got != name || (kind == "") != (remark == "") || !strings.Contains(remark, kind) {
			t.Errorf("%q: %q %q, want %q", file, got, remark, want)
		}
	}
}
