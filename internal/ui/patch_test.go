package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/worktree"
)

func patchText(patch string, limit int) []string {
	var out []string
	for _, l := range patchRows(patch, 200, limit, "The files are in ~/copy.", palette{}) {
		s := ""
		for _, x := range l {
			s += x.Text
		}
		out = append(out, s)
	}
	return out
}

// Everything git says about a change is there in words, for every kind of file
// and name. Only what says nothing to a person is left out.
func TestAChangeInWords(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "core.quotePath=false", "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	do := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	file := func(name string) string { return filepath.Join(dir, name) }
	write := func(name, text string, mode os.FileMode) {
		do(os.MkdirAll(filepath.Dir(file(name)), 0o700))
		do(os.WriteFile(file(name), []byte(text), 0o600))
		do(os.Chmod(file(name), mode))
	}
	var many []string
	for i := range 100 {
		many = append(many, fmt.Sprint("line ", i+1))
	}
	text := func() string { return strings.Join(many, "\n") + "\n" }
	git("init", "-q")
	write("a long one.txt", text(), 0o644)
	write("bin", "\x00a", 0o644)
	write("gone", "-- a/x\n", 0o644)
	write("gone empty", "", 0o644)
	write("mode", "x\n", 0o755)
	write("tail", "x\n", 0o644)
	write("to link", "x\n", 0o644)
	write("run", "x\n", 0o644)
	do(os.Symlink("here", file("link")))
	git("add", "-A")
	git("commit", "-q", "-m", "start")

	many[1], many[59] = "second", "sixtieth"
	write("a long one.txt", text(), 0o644)
	write("bin", "\x00b", 0o644)
	do(os.Remove(file("gone")))
	do(os.Remove(file("gone empty")))
	do(os.Chmod(file("mode"), 0o644))
	write("tail", "y", 0o644)
	do(os.Remove(file("to link")))
	do(os.Symlink("/etc/passwd", file("to link")))
	write("run", "y\n", 0o755)
	do(os.Remove(file("link")))
	do(os.Symlink("there", file("link")))
	write("new/empty", "", 0o644)
	write("new/tool", "++ b/x\n\ttab \x1b[31m\n", 0o755)
	write("odd \"é\u202e\n● deleted file: x\t", "x\n", 0o644)
	git("add", "-A")
	git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",other")

	want := []string{
		"● edited: a long one.txt",
		" line 1", "-line 2", "+second", " line 3", " line 4", " line 5",
		"⋯ line 57",
		" line 57", " line 58", " line 59", "-line 60", "+sixtieth", " line 61", " line 62", " line 63",
		"● edited, binary, so its content is not shown: bin",
		"● deleted file: gone", "--- a/x",
		"● deleted file, empty: gone empty",
		"● edited link: link", "-here", "+there",
		"● no longer executable: mode",
		"● new file, empty: new/empty",
		"● new file, executable: new/tool", "+++ b/x", `+    tab \x1b[31m`,
		`● new file: odd "é\u202e\x0a● deleted file: x`, "+x",
		"● new link to another repository: other", "+Subproject commit " + strings.Repeat("1", 40),
		"● edited, now executable: run", "-x", "+y",
		"● edited: tail", "-x", "+y", "⋯ no newline at the end",
		"● deleted file: to link", "-x",
		"● new link: to link", "+/etc/passwd",
	}
	patch := git("diff", "--cached", "--no-renames", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "--unified=3")
	got := patchText(patch, 1000)
	for i := range got {
		got[i] = strings.TrimRight(got[i], " ")
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s\nfrom:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), patch)
	}

	// With too many lines, no file is left out.
	got = patchText(patch, 2)
	if n := len(slices.DeleteFunc(slices.Clone(got), func(s string) bool { return !strings.HasPrefix(s, "● ") })); n != 14 {
		t.Errorf("%d files:\n%s", n, strings.Join(got, "\n"))
	}
	if last := got[len(got)-1]; last != "⋯ 27 more lines of this can't be shown here. The files are in ~/copy." {
		t.Errorf("it ends with %q", last)
	}
	// One line can be too much too, such as one of a generated file.
	long := "diff --git a/x b/x\nindex 1..2 100644\n@@ -1 +1,2 @@\n-a\n+" + strings.Repeat("b", 9999) + "\n+c"
	if got := patchText(long, 9); !slices.Equal(got, []string{"● edited: x", "-a", "⋯ 2 more lines of this can't be shown here. The files are in ~/copy."}) {
		t.Errorf("%q", got)
	}
	// What it can't read stays as it is.
	odd := "warning: something\ndiff --git a/x b/y\nnew thing 5\n@@ what @@\n+x"
	if got := patchText(odd, 9); !slices.Equal(got, []string{"warning: something", "● edited: diff --git a/x b/y", "new thing 5", "+x"}) {
		t.Errorf("%q", got)
	}
}

// Like an approval, a yes to files in the person's folder only counts when all
// of the change was on the screen. The no always counts.
func TestAChangeMustBeSeen(t *testing.T) {
	patch := []byte("diff --git a/new.txt b/new.txt\nnew file mode 100644\nindex 0000000..1111111\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1,60 @@\n" + strings.Repeat("+x\n", 59) + "+the end\n")
	files := []string{"A new.txt"}
	for key, yes := range map[string]string{"k": "2 Put 1 file there", "x": "2 Change 1 file back"} {
		b := window(t, 100, 32, 1)
		p := b.panes[0]
		p.tree = &worktree.Tree{Root: "/r", Path: "/nowhere"}
		open := func() {
			b.keys("ctrl+]")
			b.App.Update(tea.KeyPressMsg{Code: rune(key[0]), Text: key})
			c := worktree.Change{Files: files, Patch: patch}
			if key == "k" {
				b.do(changesMsg{d: b.dialog, p: p, tree: *p.tree, change: c, missing: files, rest: patch})
			} else {
				b.do(lastMsg{d: b.dialog, p: p, trees: []worktree.Tree{*p.tree}, last: worktree.Last{Change: c}, rest: patch})
			}
			b.later(time.Minute)
			b.shows("● new file: new.txt", "rows more, then choose", yes)
			for _, s := range []string{"diff --git", "@@", "the end"} {
				b.hides(s)
			}
		}
		chose := false
		watch := func() {
			b.dialog.pick = func(c choice) tea.Cmd { chose = c.value == "yes"; return nil }
		}
		open()
		watch()
		b.keys("2", "enter")
		b.shows("Scroll down to see all of it first (PgDn), then press Enter.")
		row := b.dialog.rows[1].r
		if b.click(row.X+5, row.Y); b.dialog == nil || chose {
			t.Fatalf("%s: it counts unread", key)
		}
		b.keys("up", "enter")
		if b.dialog != nil || chose {
			t.Errorf("%s: the no does not count", key)
		}
		open()
		watch()
		for range 20 {
			b.do(tea.KeyPressMsg{Code: tea.KeyPgDown})
		}
		b.shows("the end")
		b.hides("rows more")
		if b.keys("2", "enter"); b.dialog != nil || !chose {
			t.Errorf("%s: the yes does not count when all was read", key)
		}

		// The wheel shows every row too, also when only a few fit.
		open()
		b.do(tea.WindowSizeMsg{Width: 32, Height: 14})
		for range 200 {
			b.do(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		}
		if !b.dialog.gate.Seen() {
			t.Errorf("%s: %d of the rows were skipped, with %d on the screen", key, b.dialog.gate.Unseen(), b.dialog.bodyH)
		}
		b.keys("esc")
	}
}
