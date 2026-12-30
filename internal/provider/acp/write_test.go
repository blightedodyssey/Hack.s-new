package acp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Antigravity writes a whole file with its names in capitals. Only that shape
// is taken, and nothing beside it.
func TestAntigravityWriteInput(t *testing.T) {
	for input, want := range map[string]bool{
		`{"Content":"hi\n","Overwrite":true,"Path":"/project/hello.txt"}`:               true,
		`{"Content":"hi\n","Overwrite":false,"Path":"/project/hello.txt"}`:              true,
		`{"Content":"hi\n","Overwrite":"yes","Path":"/project/hello.txt"}`:              false,
		`{"Content":"hi\n","Overwrite":true}`:                                           false,
		`{"Content":"hi\n","Overwrite":true,"Path":" "}`:                                false,
		`{"Overwrite":true,"Path":"/project/hello.txt"}`:                                false,
		`{"Content":"hi\n","Overwrite":true,"Path":"/project/a","Mode":"0755"}`:         false,
		`{"Content":"hi\n","Overwrite":true,"Path":"/project/a","Path":"/elsewhere/b"}`: false,
		`{"Content":"hi\n","Overwrite":true,"Path":"/project/a","path":"/elsewhere/b"}`: false,
		`{"content":"hi\n","Overwrite":true,"path":"/project/a"}`:                       false,
		`{"Content":"hi\n","Overwrite":true,"Path":"/project/a","oldString":"x"}`:       false,
		`{"Content":"hi\n","Path":"/project/hello.txt"}`:                                true,
		`{"Path":"/project/hello.txt","Content":""}`:                                    true,
		`{"Content":"hi\n","Path":""}`:                                                  false,
		`{"Content":"hi\n","Path":" "}`:                                                 false,
		`{"Content":"hi\n","Path":"/project/a","Path":"/elsewhere/b"}`:                  false,
		`{"Content":"hi\n","Content":"bye\n","Path":"/project/a"}`:                      false,
		`{"Content":"hi\n","Path":"/project/a","path":"/elsewhere/b"}`:                  false,
		`{"Content":"hi\n","Path":"/project/a","content":"bye\n"}`:                      false,
		`{"Content":"hi\n","Path":"/project/a","Mode":"0755"}`:                          false,
		`{"Content":"hi\n","Path":"/project/a","oldString":"x"}`:                        false,
		`{"Content":true,"Path":"/project/a"}`:                                          false,
		`{"Content":"hi\n","Path":7}`:                                                   false,
	} {
		if completeInput(tool{Kind: "edit", RawInput: json.RawMessage(input)}, "/project") != want {
			t.Error(input)
		}
	}
	if completeInput(tool{Kind: "execute", RawInput: json.RawMessage(`{"command":"pwd","Overwrite":true}`)}, "/project") {
		t.Error("Overwrite counts for a command")
	}
}

// A write of a whole file shows what is in the file now as what goes.
func TestAWriteShowsTheRealChange(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(file, []byte("old line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{file, filepath.Join(dir, "new.txt")} {
		s := &session{name: "Antigravity", dir: dir, pending: "session/prompt", asks: map[string]permission{}}
		s.id.Store("sid")
		raw, _ := json.Marshal(map[string]any{"Content": "hi\n", "Overwrite": true, "Path": name})
		params, _ := json.Marshal(map[string]any{
			"sessionId": "sid",
			"toolCall":  map[string]any{"kind": "edit", "toolCallId": "w", "rawInput": json.RawMessage(raw)},
			"options":   []map[string]string{{"kind": "allow_once", "optionId": "yes"}, {"kind": "reject_once", "optionId": "no"}},
		})
		s.request(envelope{ID: json.RawMessage(`"q"`), Method: "session/request_permission", Params: params})
		if len(s.batch) != 1 {
			t.Fatalf("%s: %v", name, s.batch)
		}
		a, _ := s.batch[0].(provider.Approval)
		if a.OnlyNo || !strings.Contains(a.Diff, "+hi") {
			t.Errorf("%s: the write can only be refused, or does not show the new text: %+v", name, a)
		}
		if replaced := name == file; strings.Contains(a.Diff, "-old line") != replaced || strings.Contains(a.Reason, "replaced") != replaced {
			t.Errorf("%s: the question does not show what is there now: %+v", name, a)
		}
	}
}

// Antigravity's view asks for a new file with only Content and Path. That is a
// whole file too, so it gets yes and no, and the diff shows what goes.
func TestAntigravityNewFileWrite(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "lime.txt")
	ask := func(raw string) provider.Approval {
		t.Helper()
		s := &session{name: "Antigravity", dir: dir, pending: "session/prompt", asks: map[string]permission{}}
		s.id.Store("sid")
		params, _ := json.Marshal(map[string]any{
			"sessionId": "sid",
			"toolCall":  map[string]any{"kind": "edit", "toolCallId": "w", "rawInput": json.RawMessage(raw)},
			"options":   []map[string]string{{"kind": "allow_once", "optionId": "yes"}, {"kind": "reject_once", "optionId": "no"}},
		})
		s.request(envelope{ID: json.RawMessage(`"q"`), Method: "session/request_permission", Params: params})
		if len(s.batch) != 1 {
			t.Fatalf("%s: %v", raw, s.batch)
		}
		a, _ := s.batch[0].(provider.Approval)
		return a
	}
	path, _ := json.Marshal(file)
	raw := `{"Content":"lime\n","Path":` + string(path) + `}`

	a := ask(raw)
	if a.OnlyNo || !strings.Contains(a.Diff, "+lime") || strings.Contains(a.Reason, "replaced") {
		t.Errorf("a new file can only be refused, or does not show its text: %+v", a)
	}

	if err := os.WriteFile(file, []byte("lemon\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a = ask(raw)
	if a.OnlyNo || !strings.Contains(a.Diff, "-lemon") || !strings.Contains(a.Diff, "+lime") || !strings.Contains(a.Reason, "replaced") {
		t.Errorf("the question does not show the file that is replaced: %+v", a)
	}

	for _, bad := range []string{
		`{"Content":"lime\n","Path":""}`,
		`{"Content":"lime\n","Path":` + string(path) + `,"Path":"/elsewhere/lime.txt"}`,
		`{"Content":"lime\n","Path":` + string(path) + `,"Mode":"0755"}`,
	} {
		if a := ask(bad); !a.OnlyNo {
			t.Errorf("%s can be allowed: %+v", bad, a)
		}
	}
}
