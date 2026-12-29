package antigravity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/mcp"
)

var (
	files = mcp.Server{Name: "files", Command: "npx", Args: []string{"-y", "x@1"}, Env: map[string]string{"A": "<1>"}}
	docs  = mcp.Server{Name: "docs", URL: "https://example.com/mcp"}
)

func put(t *testing.T, text string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	if err := os.MkdirAll(filepath.Dir(settings()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings(), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func change(t *testing.T, want ...mcp.Server) string {
	t.Helper()
	e, _, err := Shared(want)
	if err != nil {
		t.Fatal(err)
	}
	if e != nil {
		if _, err := e.Apply(); err != nil {
			t.Fatal(err)
		}
	}
	if e, _, err := Shared(want); e != nil || err != nil {
		t.Errorf("not settled: %+v %v", e, err)
	}
	b, err := os.ReadFile(settings())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInAndOutAgain(t *testing.T) {
	theirs := "{\n\t\"other\": [1,  2],\n\t\"mcpServers\": {\n\t\t\"mine\": {\"command\": \"m\",   \"disabled\": true}\n\t}\n}\n"
	for _, text := range []string{
		theirs, `{}`, `{"mcpServers":{}}`, `{"mcpServers":{"mine":{"command":"m"}}}`, `{"other":1}`,
		"{ \"mcpServers\" : { \"a{\\\"b\" : { \"command\" : \"}\" } , \"n\":1 } , \"z\":null}",
	} {
		put(t, text)
		got := change(t, docs, files)
		var v struct {
			Servers map[string]map[string]any `json:"mcpServers"`
		}
		_ = json.Unmarshal([]byte(got), &v) // the last text holds a number
		if !strings.Contains(got, `"serverUrl": "https://example.com/mcp"`) || !strings.Contains(got, `"A": "<1>"`) {
			t.Errorf("from %s\ngot %s", text, got)
		}
		if got := change(t, files); strings.Contains(got, "docs") || !strings.Contains(got, `"files"`) {
			t.Errorf("docs is still in\n%s", got)
		}
		var was, is map[string]any
		_ = json.Unmarshal([]byte(text), &was)
		if err := json.Unmarshal([]byte(change(t)), &is); err != nil {
			t.Fatal(err)
		}
		if was["mcpServers"] == nil {
			delete(is, "mcpServers") // an empty one stays
		}
		if !reflect.DeepEqual(was, is) {
			t.Errorf("from %s\nleft %v", text, is)
		}
	}
	put(t, theirs)
	change(t, docs, files)
	if got := change(t); got != theirs {
		t.Errorf("not as it was:\n%s", got)
	}
}

// Whatever cuts a change short, Border-line still knows what is its own.
func TestCutShort(t *testing.T) {
	put(t, "{}")
	newer := files
	newer.Args = []string{"-y", "x@2"}
	change(t, docs, files)
	e, _, err := Shared([]mcp.Server{newer})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Before(); err != nil {
		t.Fatal(err)
	}
	// The file was not written: both old entries are still known.
	if e, notes, err := Shared(nil); err != nil || len(notes) != 0 || !strings.Contains(e.Removed, "x@1") || !strings.Contains(e.Removed, "docs") {
		t.Fatalf("%+v %v %v", e, notes, err)
	}
	// It was, and nothing after that: the new one is known.
	if err := os.WriteFile(settings(), e.Result, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := change(t); strings.Contains(got, "files") {
		t.Error(got)
	}
	// Once it is through, only what is there counts. The same entry could be
	// the person's own next time.
	if err := os.WriteFile(settings(), e.Result, 0o600); err != nil {
		t.Fatal(err)
	}
	if e, _, err := Shared(nil); e != nil || err != nil {
		t.Errorf("%+v %v", e, err)
	}
}

func TestNoFileYet(t *testing.T) {
	put(t, "")
	if err := os.RemoveAll(filepath.Dir(settings())); err != nil {
		t.Fatal(err)
	}
	if e, _, err := Shared(nil); e != nil || err != nil {
		t.Fatal(e, err)
	}
	want := `{
  "mcpServers": {
    "docs": {
      "serverUrl": "https://example.com/mcp"
    }
  }
}
`
	if got := change(t, docs); got != want {
		t.Errorf("%s", got)
	}
	if fi, _ := os.Stat(settings()); fi.Mode().Perm() != 0o600 {
		t.Error("others can read it")
	}
	// Antigravity can start before Border-line ever does.
	if got := change(t, docs, files); !strings.Contains(got, `"command": "/usr/bin/env"`) || !strings.Contains(got, mcp.Folder()) {
		t.Errorf("it does not run where it should: %s", got)
	}
	if _, err := os.Stat(mcp.Folder()); err != nil {
		t.Error(err)
	}
}

func TestOnlyWhatIsOurs(t *testing.T) {
	put(t, `{"mcpServers":{"docs":{"command":"theirs"}}}`)
	e, notes, err := Shared([]mcp.Server{docs, {Name: "gh", Command: "x", Pass: []string{"GH"}}, {Name: "web", URL: "https://x", Bearer: "K"}})
	if e != nil || err != nil || len(notes) != 3 {
		t.Fatalf("%+v %v %v", e, notes, err)
	}
	put(t, "{}")
	text := change(t, docs, files)
	if err := os.WriteFile(settings(), []byte(strings.Replace(text, "example.com", "example.org", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	e, notes, err = Shared(nil)
	if err != nil || len(notes) != 1 || strings.Contains(e.Removed, "docs") || !strings.Contains(e.Removed, "files") {
		t.Fatalf("%+v %v %v", e, notes, err)
	}
	// A change of ours takes the place of what was there.
	other := files
	other.Args = nil
	e, _, err = Shared([]mcp.Server{other})
	if err != nil || !strings.Contains(e.Removed, "x@1") || strings.Contains(e.Added, "x@1") || !strings.Contains(e.Added, "files") {
		t.Fatalf("%+v %v", e, err)
	}
	// It changed after it was shown.
	if err := os.WriteFile(settings(), []byte("{ }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(); err == nil {
		t.Error("a newer file was overwritten")
	}
}

func TestTheirsStays(t *testing.T) {
	// The same one as Border-line's, but they had it first.
	put(t, `{"mcpServers":{"docs":{"serverUrl":"https://example.com/mcp"}}}`)
	change(t, docs, files)
	if got := change(t); !strings.Contains(got, "example.com") || strings.Contains(got, "files") {
		t.Errorf("the person's own entry is gone:\n%s", got)
	}
	// They changed Border-line's, so it is theirs from the next change on.
	put(t, "{}")
	text := change(t, docs, files)
	if err := os.WriteFile(settings(), []byte(strings.Replace(text, "example.com", "example.org", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	change(t)
	if _, notes, _ := Shared(nil); notes != nil {
		t.Error(notes)
	}
	// Without its record, Border-line can't tell.
	for _, damaged := range []string{"{", "null", ""} {
		if err := os.WriteFile(record(), []byte(damaged), 0o600); err != nil {
			t.Fatal(err)
		}
		if e, _, err := Shared([]mcp.Server{docs}); err == nil {
			t.Errorf("with %q Border-line forgot what it put there: %+v", damaged, e)
		}
	}
}

func TestTheChangeIsShownWhole(t *testing.T) {
	put(t, "{}")
	e, _, err := Shared([]mcp.Server{docs, files})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"npx"`, `"-y"`, `"x@1"`, `"A": "<1>"`, mcp.Folder(), "https://example.com/mcp"} {
		if !strings.Contains(e.Added, want) {
			t.Errorf("%s is missing in\n%s", want, e.Added)
		}
	}
}

func TestUnclearFilesAreLeftAlone(t *testing.T) {
	for _, text := range []string{
		"// my servers\n{}", "[]", `{"mcpServers":[]}`, `{"mcpServers":{}} x`, `{"mcpServers":{},"mcpServers":{}}`,
		`{"mcpServers":{"a":1,"a":2}}`, `{"mcpServers":{"a":1,}}`, `{"mcpServers":`, `{"mcpServers":null}`,
	} {
		put(t, text)
		if e, _, err := Shared([]mcp.Server{docs}); err == nil {
			t.Errorf("%s would become %s", text, e.Result)
		}
	}
}

func FuzzInAndOut(f *testing.F) {
	f.Add(`{"a":1,"mcpServers":{"x":{"y":[1.5e3,"\u007b"]}, "z" : "" }}`)
	f.Add("{\n  \"mcpServers\": {\n  }\n}")
	f.Fuzz(func(t *testing.T, text string) {
		d, err := parse([]byte(text))
		if err != nil {
			return
		}
		if _, there := d.find("docs"); there {
			return
		}
		had := d.servers != nil && len(d.servers.list) > 0
		if d, err = parse(d.put("docs", entry(docs))); err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if m, ok := d.find("docs"); !ok || !same(m.value, entry(docs)) {
			t.Fatalf("%q became %q", text, d.text)
		}
		if out := d.cut("docs"); had && string(out) != text {
			t.Fatalf("%q came back as %q", text, out)
		}
	})
}

// What an earlier Border-line put into the file and noted has to come out
// again.
func TestTheRecordOfBefore(t *testing.T) {
	put(t, `{"mcpServers":{"docs":{"serverUrl":"https://example.com/mcp"},"files":{"command":"/usr/bin/env","args":["-C","/home/ada/.local/share/borderline/servers","npx"]},"mine":{"command":"m"}}}`)
	b, err := os.ReadFile("testdata/antigravity-servers.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := config.WriteFile(filepath.Join(os.Getenv("HOME"), ".local/share/borderline/antigravity-servers.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := change(t); got != `{"mcpServers":{"mine":{"command":"m"}}}` {
		t.Error(got)
	}
}
