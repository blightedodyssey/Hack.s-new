package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Whatever is printed goes through say, which cleans it.
func TestOnlySayPrints(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		n += len(regexp.MustCompile(`fmt\.F?[Pp]rint|\bprint(ln)?\(|os\.Std(out|err)\.Write`).FindAll(b, -1))
	}
	if n != 1 {
		t.Errorf("there are %d places that print, and only say may", n)
	}
}

// docs/architecture.md lists the parts from top to bottom, and says that a
// part only uses parts below it. Other work is built on that.
func TestTheListOfPartsIsTrue(t *testing.T) {
	doc, err := os.ReadFile("../../docs/architecture.md")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(doc), "```\n")
	list, rest, _ := strings.Cut(list, "```")
	var parts []string
	for line := range strings.Lines(list) {
		parts = append(parts, strings.Fields(line)[0])
	}
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}} {{join .Imports " "}}`, "../../cmd/...", "../../internal/...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(out)) {
		var uses []string
		for _, path := range strings.Fields(line) {
			if _, ours, ok := strings.Cut(path, "/hack.s/"); ok {
				uses = append(uses, ours)
			}
		}
		at := slices.Index(parts, uses[0])
		if at < 0 && !strings.Contains(rest, "`"+uses[0]+"`") {
			t.Errorf("%s is not in the document", uses[0])
		}
		for _, u := range uses[1:] {
			if at >= 0 && slices.Index(parts, u) <= at {
				t.Errorf("%s uses %s, which is not below it", uses[0], u)
			}
		}
	}
}

// Another program with the same name can use the same folders. So the way to
// remove Border-line names what Border-line itself put there, all of it.
func TestTheWayToRemoveItNamesAllFiles(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile("../../docs/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	_, step, _ := strings.Cut(read("live-test.md"), "## Remove it again")
	files := regexp.MustCompile("(?m)^\\| `(~/\\.(?:config|local/share)/borderline)/([^/`]+)").FindAllStringSubmatch(read("settings.md"), -1)
	if len(files) < 10 {
		t.Fatalf("settings.md names only %q", files)
	}
	// The copies have a step of their own, which only works when no work is left in them.
	if !strings.Contains(step, "\n4. Run `rmdir ~/.local/share/borderline/worktrees`. ") {
		t.Error("live-test.md does not say to delete the folder of the copies only when it is empty")
	}
	for _, f := range files {
		if f[2] == "worktrees" {
			continue
		}
		if !regexp.MustCompile("(?m)^ *- in `" + f[1] + "`:.*`" + regexp.QuoteMeta(f[2]) + "`").MatchString(step) {
			t.Errorf("live-test.md does not say to delete %s in %s", f[2], f[1])
		}
	}
}
