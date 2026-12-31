package modes

import (
	"io/fs"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// copied is the pack of Showdown as files that a test can change.
func copied(t *testing.T) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	dir := os.DirFS("packs/showdown")
	err := fs.WalkDir(dir, ".", func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(dir, at)
		out[at] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestThePacks(t *testing.T) {
	if len(All()) == 0 || Find("showdown") == nil || Find("nothing") != nil {
		t.Fatal(All())
	}
	for _, p := range All() {
		if p.Lead == "" || p.Helper == "" {
			t.Errorf("%s tells its agents nothing", p.Key)
		}
		if len(p.drawings) == 0 || len(p.lines) == 0 {
			t.Errorf("%s has no drawings or no lines", p.Key)
		}
	}
}

// Another system reads the same packs one day, so nothing in one is about this one.
func TestNothingInAPackIsAboutOneDesktop(t *testing.T) {
	no := regexp.MustCompile(`(?i)omarchy|hyprland|quickshell|qml|waybar|linux|arch\b|windows\b|/usr|/home|~/|\.config|eggentic`)
	err := fs.WalkDir(own, "packs", func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := own.ReadFile(at)
		if s := no.FindString(string(b)); s != "" {
			t.Errorf("%s says %q", at, s)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAPackThatDoesNotFit(t *testing.T) {
	if _, err := Read(copied(t), "showdown"); err != nil {
		t.Fatal(err)
	}
	for name, x := range map[string]struct{ file, text, says string }{
		"another format":       {"mode.json", `{"format":2,"skill":"showdown","title":"a","about":"b"}`, "format 2"},
		"another skill":        {"mode.json", `{"format":1,"skill":"grill","title":"a","about":"b"}`, "grill"},
		"no title":             {"mode.json", `{"format":1,"skill":"showdown","about":"b"}`, "title"},
		"damaged":              {"colors.json", `{`, "damaged"},
		"no color":             {"colors.json", `{"screen":"red"}`, `"red"`},
		"a color for nothing":  {"colors.json", `{"sky":"#112233"}`, `"sky"`},
		"colors missing":       {"colors.json", `{"screen":"#112233"}`, "no color for text"},
		"a letter for nothing": {"skin.json", `{"format":1,"letters":{"k":"sky"}}`, `"sky"`},
		"the letter of none":   {"skin.json", `{"format":1,"letters":{".":"ink"}}`, `"."`},
		"rows of any length":   {"drawings/left-stand.txt", "kk\nk", "row 2"},
		"an unknown letter":    {"drawings/left-stand.txt", "kZ", `'Z'`},
		"no drawing":           {"drawings/left-stand.txt", "# nothing", "pixels"},
		"a hidden character":   {"lines/en.json", `{"start":["a\u202eb"]}`, "hidden"},
		"a line without end":   {"lines/en.json", `{"start":["` + strings.Repeat("a", 101) + `"]}`, "too long"},
	} {
		files := copied(t)
		files[x.file] = &fstest.MapFile{Data: []byte(x.text)}
		if _, err := Read(files, "showdown"); err == nil || !strings.Contains(err.Error(), x.says) || !strings.Contains(err.Error(), x.file) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for file := range copied(t) {
		if strings.HasPrefix(file, "drawings/") {
			continue
		}
		files := copied(t)
		maps.DeleteFunc(files, func(at string, _ *fstest.MapFile) bool { return at == file })
		if _, err := Read(files, "showdown"); err == nil || !strings.Contains(err.Error(), "missing") {
			t.Errorf("without %s: %v", file, err)
		}
	}
	files := copied(t)
	files["skill/lead.md"] = &fstest.MapFile{Data: []byte("mode.json"), Mode: fs.ModeSymlink}
	if _, err := Read(files, "showdown"); err == nil {
		t.Error("it follows a link")
	}
}
