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

// The files for a package say again what the commands are. So a new command has
// to come into the manual page and the completions of each shell too.
func TestThePackageKnowsAllCommands(t *testing.T) {
	var words []string
	for _, m := range regexp.MustCompile(`(?m)^  %\[\d\]s ([a-z]+)`).FindAllStringSubmatch(usage, -1) {
		words = append(words, m[1])
	}
	code, err := os.ReadFile("share.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`what == "([a-z]+)"|\[\]string\{("on", "off"[^}]*)\}, what|(?:case|a ==) "(--[a-z]+)"(?::\n| )`).FindAllStringSubmatch(string(code), -1) {
		words = append(words, m[1], m[3])
		for _, w := range strings.Split(m[2], ", ") {
			words = append(words, strings.Trim(w, `"`))
		}
	}
	slices.Sort(words)
	// "list" is the same as nothing after skills and mcp.
	words = slices.DeleteFunc(slices.Compact(words), func(w string) bool { return w == "" || w == "list" })
	for _, w := range []string{"claude", "resume", "starter", "update", "login", "off", "--everywhere", "--bearer"} {
		if !slices.Contains(words, w) {
			t.Fatalf("%s is not among the commands %q", w, words)
		}
	}
	words = append(words, "codex", "antigravity", "--undo")
	for _, f := range []string{"borderline.1", "completions/borderline.bash", "completions/_borderline", "completions/borderline.fish"} {
		b, err := os.ReadFile("../../packaging/arch/" + f)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(b), `\-`, "-")
		// fish wants an option without its hyphens.
		text = regexp.MustCompile(` -l ([a-z]+) `).ReplaceAllString(text, " --$1 ")
		for _, w := range words {
			if !regexp.MustCompile(`(^|[^a-z-])` + w + `($|[^a-z-])`).MatchString(text) {
				t.Errorf("%s does not know %s", f, w)
			}
		}
	}
}
