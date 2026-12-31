package check

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func sh(t *testing.T, line, shows string) Command {
	t.Helper()
	return Command{Line: line, Dir: t.TempDir(), Env: Env([]string{"PATH=" + os.Getenv("PATH")}), Shows: shows, Limit: 20 * time.Second}
}

func TestRunSaysHowItEnded(t *testing.T) {
	for _, x := range []struct {
		line, shows   string
		exit          int
		cut, out      string
		passed, found bool
	}{
		{line: "echo fine", out: "fine\n", passed: true},
		{line: "echo out; echo err >&2; exit 3", out: "out\nerr\n", exit: 3},
		{line: "echo 'want 4, got 5'; exit 1", shows: "want 4, got 5", out: "want 4, got 5\n", exit: 1, found: true},
		{line: "no-such-program", exit: 127, out: "no-such-program"},
		{line: "kill -9 $$", cut: "It ended without an exit code"},
		// Text that is long gone from what is kept, and in two pieces.
		{line: "printf 'want 4,'; sleep 0.1; echo ' got 5'; seq 1 9999; exit 1", shows: "want 4, got 5", out: "…\n", exit: 1, found: true},
	} {
		r := sh(t, x.line, x.shows).Run(context.Background())
		if r.Exit != x.exit || r.Passed() != x.passed || r.Found != x.found || !strings.HasPrefix(r.Cut, x.cut) || (x.cut == "") != (r.Cut == "") || !strings.Contains(r.Output, x.out) {
			t.Errorf("%s: %+v", x.line, r)
		}
		if len(r.Output) > longest+10 {
			t.Errorf("%s: %d bytes were kept", x.line, len(r.Output))
		}
	}
}

// A check takes with it what it has started, also in the background, and that keeps
// nobody waiting.
func TestNothingIsLeftRunning(t *testing.T) {
	for name, limit := range map[string]time.Duration{"it ends": 20 * time.Second, "its time is over": time.Second} {
		c := sh(t, "nohup sh -c 'while :; do date +%N >beat; sleep 0.05; done' >/dev/null 2>&1 & sleep 0.5", "")
		if c.Limit = limit; limit == time.Second {
			c.Line += "; trap '' TERM; sleep 30"
		}
		begin := time.Now()
		r := c.Run(context.Background())
		if time.Since(begin) > 10*time.Second {
			t.Errorf("%s: it took %s", name, time.Since(begin))
		}
		if (r.Cut != "") != (limit == time.Second) {
			t.Errorf("%s: %+v", name, r)
		}
		was, err := os.ReadFile(filepath.Join(c.Dir, "beat"))
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(300 * time.Millisecond)
		if is, _ := os.ReadFile(filepath.Join(c.Dir, "beat")); string(is) != string(was) {
			t.Errorf("%s: something still runs", name)
		}
	}
}

func TestStopEndsIt(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, stop)
	begin := time.Now()
	if r := sh(t, "sleep 30", "").Run(ctx); r.Cut == "" || r.Passed() || time.Since(begin) > 10*time.Second {
		t.Errorf("%+v after %s", r, time.Since(begin))
	}
}

func TestEnv(t *testing.T) {
	got := Env([]string{"A=1", "PATH=/a:.:b::/c", "TERM=xterm", "FORCE_COLOR=1"})
	if want := []string{"A=1", "TERM=dumb", "NO_COLOR=1", "PATH=/a:/c"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestBad(t *testing.T) {
	for line, shows := range map[string]string{
		"": "", " ": "", "a\nb": "", "a\u202eb": "", "a \x1b[8mb": "", strings.Repeat("x", MaxCommand+1): "",
		"ok 1": "short", "ok 2": "two\nlines of it", "ok 3": "hidden\u200b text",
	} {
		if Bad(line, shows) == "" {
			t.Errorf("%q with %q is fine", line, shows)
		}
	}
	if s := Bad("go test ./x -run 'TestA|TestB'", "want 4, got 5"); s != "" {
		t.Error(s)
	}
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	at := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestLookFindsWhatTheCommandNames(t *testing.T) {
	top, away := t.TempDir(), t.TempDir()
	put(t, away, "x.sh", "secret")
	put(t, top, "run.sh", "echo run")
	put(t, top, "sub/run.sh", "echo sub")
	put(t, top, "with space.sh", "echo space")
	put(t, top, "tool", "\x7fELF\x00\x00")
	put(t, top, "long.py", strings.Repeat("#", maxShown+1))
	put(t, top, "Makefile", "test:\n\ttrue")
	if err := os.Symlink(filepath.Join(away, "x.sh"), filepath.Join(top, "out.sh")); err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string][]string{
		"go test ./...":                    nil,
		"/bin/sh -c true":                  nil,
		"./run.sh --fast":                  {"run.sh"},
		"cd sub && ./run.sh":               {"run.sh", "sub/run.sh"},
		"FOO=1 sh -c './sub/run.sh; true'": {"sub/run.sh"},
		`sh "with space.sh"`:               {"with space.sh"},
		`sh with\ space.sh | tee out`:      nil,
		"./tool <run.sh":                   {"run.sh", "tool!"},
		"python long.py":                   {"long.py!"},
		"make test":                        {"Makefile"},
		"sh out.sh":                        {filepath.Join(away, "x.sh") + "!"},
		"sh " + away + "/x.sh":             {filepath.Join(away, "x.sh") + "!"},
	} {
		files, err := Look(line, top, top)
		if err != nil {
			t.Errorf("%s: %v", line, err)
		}
		var got []string
		for _, f := range files {
			s := f.Name
			if f.Why != "" {
				s += "!"
			}
			if (f.Text == "") == (f.Why == "") || strings.Contains(f.Text, "secret") {
				t.Errorf("%s: %+v", line, f)
			}
			got = append(got, s)
		}
		if line == `sh with\ space.sh | tee out` {
			continue // only that it is no error
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
	out, _ := Look("sh out.sh", top, top)
	put(t, away, "x.sh", "other")
	if now, _ := Look("sh out.sh", top, top); Same(out, now) {
		t.Error("a change outside of the copy goes unseen")
	}
	a, _ := Look("./run.sh", top, top)
	put(t, top, "run.sh", "echo ruin")
	if b, _ := Look("./run.sh", top, top); Same(a, b) {
		t.Error("another script counts as the same")
	}
}

func TestReceipt(t *testing.T) {
	pass, bug := Run{}, Run{Exit: 1, Found: true, Output: "want 4, got 5"}
	other, cut := Run{Exit: 2, Output: "does not compile"}, Run{Cut: "It was stopped after 1 minute."}
	for _, x := range []struct {
		runs           []Run
		asked          int
		pass, fail, ok bool // all pass, all fail alike, alike
		says           string
	}{
		{[]Run{pass, pass}, 2, true, false, true, "passed 2 of 2"},
		{[]Run{bug, bug}, 2, false, true, true, "failed 2 of 2"},
		{[]Run{bug, pass}, 2, false, false, true, "passed 1 of 2, failed 1"},
		{[]Run{bug, other}, 2, false, false, false, "failed 2 of 2, 1 of these in another way"},
		{[]Run{bug, pass, cut}, 3, false, false, false, "passed 1 of 3, failed 2, 1 of these in another way"},
		{[]Run{pass}, 7, false, false, true, "passed 1 of 1, 6 more did not run"},
		{[]Run{{Found: true}}, 1, true, false, false, "passed 1 of 1"},
		{nil, 7, false, false, true, "did not run"},
	} {
		r := Receipt{Asked: x.asked, Shows: "want 4, got 5"}
		for _, run := range x.runs {
			r.Add(run)
		}
		if r.AllPass() != x.pass || r.AllFail() != x.fail || r.Alike() != x.ok || r.Says() != x.says {
			t.Errorf("%+v: %v %v %v %q", x.runs, r.AllPass(), r.AllFail(), r.Alike(), r.Says())
		}
	}
	r := Receipt{Asked: 2, Shows: "want 4, got 5"}
	r.Add(bug)
	r.Add(bug)
	if s := r.Text(); strings.Count(s, "want 4, got 5") != 2 { // what is looked for, and the output once
		t.Error(s)
	}
	if r.Cut = "The files changed."; r.AllFail() || r.AllPass() {
		t.Error("it counts although the files changed")
	}
}

func TestEnough(t *testing.T) {
	for _, x := range [][3]int{{7, 7, 1}, {4, 20, 21}, {1, 2, 7}, {0, 7, 0}, {1, 100, 459}} {
		if got := Enough(x[0], x[1]); got != x[2] {
			t.Errorf("%d of %d: %d, want %d", x[0], x[1], got, x[2])
		}
	}
}
