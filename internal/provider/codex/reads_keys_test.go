package codex

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// Settings of programming tools that hold a key are not read without a
// question: git's (a token in url.insteadOf or http.extraHeader), Cargo's (a
// registry token) and mise's (an [env] table).
func TestNoReadingOfSettingsThatHoldAKey(t *testing.T) {
	// The home folder holds keys, as nearly every one does. Otherwise all of
	// it would be under the readable /tmp in a test.
	at := aHome(t, nil, ".ssh/id", "work/app/main.go", ".gitconfig", ".config/git/config", ".cargo/config.toml", ".config/mise/config.toml")
	write := func(name, text string) {
		if err := os.WriteFile(at(name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitconfig", "[url \"https://x-access-token:ghp_STANDINstandinSTANDINstandin0000@github.com/\"]\n\tinsteadOf = https://github.com/\n")
	write(".config/git/config", "[http \"https://github.com/\"]\n\textraHeader = Authorization: Bearer stand-in-token\n")
	write(".cargo/config.toml", "[registry]\ntoken = \"cio-stand-in-token\"\n")
	write(".config/mise/config.toml", "[env]\nOPENAI_API_KEY = \"sk-stand-in\"\n")
	open, _ := inHome(t, at, provider.Options{Dir: at("work/app"), Projects: []string{at("work")}})
	for _, name := range []string{".gitconfig", ".config/git/config", ".cargo/config.toml", ".config/mise/config.toml"} {
		if slices.Contains(open, name) {
			t.Errorf("Codex may read %s without a question, and it holds a key", name)
		}
	}
}

// Other projects are not read without a question, so neither is their .env,
// also one that git ignores.
func TestNoReadingOfOtherProjectsKeys(t *testing.T) {
	at := aHome(t, nil, ".ssh/id", "work/app/main.go", "work/other/main.go", "work/other/.env")
	if err := os.WriteFile(at("work/other/.env"), []byte("STRIPE_SECRET_KEY=sk_live_standin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	open, shut := inHome(t, at, provider.Options{Dir: at("work/app"), Projects: []string{at("work")}})
	readable := slices.ContainsFunc(open, func(p string) bool {
		return p == "work" || p == "work/other" || strings.HasPrefix("work/other/.env", p+"/")
	})
	if readable && !slices.Contains(shut, "work/other/.env") {
		t.Errorf("Codex may read work/other/.env without a question: it may read %q and nothing closes it", open)
	}
}
