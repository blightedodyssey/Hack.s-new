package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Rule 2 says that nothing opens the tools' sign-in files, so a question to
// write over one doesn't show what is in it. The stand-in is not a real sign-in.
func TestAQuestionShowsNoSignIn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	creds := filepath.Join(home, ".claude", ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(creds), 0o700); err != nil {
		t.Fatal(err)
	}
	token := "sk-" + "ant-" + "made-up-for-this-test"
	if err := os.WriteFile(creds, []byte(`{"claudeAiOauth":{"accessToken":"`+token+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, _ := json.Marshal(map[string]string{"file_path": creds, "content": "{}"})
	got := approval(dir, skillsOf(provider.Options{Dir: dir}), permission{Tool: "Write", Input: in})
	if strings.Contains(got.Diff, token) || strings.Contains(got.Subject, token) {
		t.Errorf("the question shows the sign-in:\n%s", got.Diff)
	}
}

// A question shows nothing of any file outside the agent's folder, whatever
// its name.
func TestAQuestionShowsNothingOutsideTheFolder(t *testing.T) {
	elsewhere := t.TempDir()
	notes := filepath.Join(elsewhere, "notes.txt")
	if err := os.WriteFile(notes, []byte("stand-in private notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, _ := json.Marshal(map[string]string{"file_path": notes, "content": "new"})
	got := approval(dir, skillsOf(provider.Options{Dir: dir}), permission{Tool: "Write", Input: in})
	if strings.Contains(got.Diff, "stand-in private notes") {
		t.Errorf("the question shows a file outside the folder:\n%s", got.Diff)
	}
}
