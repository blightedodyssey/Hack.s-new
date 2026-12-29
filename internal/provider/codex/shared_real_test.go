package codex

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake"
	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/skills"
)

// Shared MCP servers and skills with the real Codex. See real.

func TestRealSharedServers(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	// Without a folder in its name, this file shows where the server runs.
	list := mcp.List{"my-notes": {Name: "my-notes", Command: filepath.Join(faketest.Tools(t), "mcp-server"), Env: map[string]string{"FAKE_NOTES": "notes"}, Pass: []string{"NOTES_KEY"}, Everywhere: true}}
	notes := filepath.Join(mcp.Folder(), "notes")
	if err := list["my-notes"].Check(); err != nil {
		t.Fatal(err)
	}
	env := []string{"NOTES_KEY=from-outside"}
	servers, _ := list.For("/", env)
	for _, mode := range []provider.Mode{provider.Ask, provider.Auto} {
		t.Run(string(mode), func(t *testing.T) {
			r := real(t, provider.Options{Mode: mode, Servers: servers, Env: env})
			faketest.Next[provider.Ready](t, r)
			call := func(name string, args map[string]any) say {
				return say{Tool: name, In: "mcp__my_notes", Args: args}
			}
			write := call("write_note", map[string]any{"text": "hello"})
			_ = os.Remove(notes)
			asked, _ := r.does(t, provider.Deny, write)
			if _, err := os.Stat(notes); err == nil {
				t.Fatal("it was used without a yes")
			}
			if mode == provider.Auto {
				return // the reviewer is asked, which is the model of this test
			}
			if len(asked) != 1 || asked[0].Question != "Use this tool?" || !strings.HasPrefix(asked[0].Subject, "my-notes: write_note") || !strings.Contains(asked[0].Subject, "hello") {
				t.Fatalf("%+v", asked)
			}
			r.does(t, provider.Allow, write)
			if b, _ := os.ReadFile(notes); string(b) != "hello from-outside" {
				t.Errorf("%q", b)
			}
			// Even when the server says that this only reads.
			if asked, _ := r.does(t, provider.Allow, call("read_notes", map[string]any{})); len(asked) != 1 || !strings.HasPrefix(asked[0].Subject, "my-notes: read_notes") {
				t.Errorf("%+v", asked)
			}
		})
	}
}

func TestRealSharedServerAtAnAddress(t *testing.T) {
	notes := filepath.Join(t.TempDir(), "notes")
	t.Setenv("FAKE_NOTES", notes)
	srv := httptest.NewServer(fake.NotesHandler("from-outside"))
	defer srv.Close()
	// Another one can be signed in to, and says where.
	var where string
	door := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-protected-resource":
			fmt.Fprintf(w, `{"resource":"%[1]s/mcp","authorization_servers":["%[1]s"]}`, where)
		case "/.well-known/oauth-authorization-server":
			fmt.Fprintf(w, `{"issuer":"%[1]s","authorization_endpoint":"%[1]s/a","token_endpoint":"%[1]s/t","registration_endpoint":"%[1]s/r","response_types_supported":["code"],"code_challenge_methods_supported":["S256"]}`, where)
		default:
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+where+`/.well-known/oauth-protected-resource"`)
			http.Error(w, "no", http.StatusUnauthorized)
		}
	}))
	defer door.Close()
	where = door.URL
	r := real(t, provider.Options{Mode: provider.Ask, Env: []string{"NOTES_KEY=from-outside", "WRONG_KEY=wrong"}, Servers: []mcp.Server{
		{Name: "notes", URL: srv.URL, Bearer: "NOTES_KEY"}, {Name: "gone", Command: "/nowhere/server"},
		{Name: "wrong", URL: srv.URL, Bearer: "WRONG_KEY"}, {Name: "door", URL: where + "/mcp"},
	}})
	faketest.Next[provider.Ready](t, r)
	if err := r.Send(plan(say{Tool: "write_note", In: "mcp__notes", Args: map[string]any{"text": "hello"}}), ""); err != nil {
		t.Fatal(err)
	}
	said := ""
	faketest.Until(t, r, "the end of the turn", func(e provider.Event) bool {
		switch e := e.(type) {
		case provider.Approval:
			if !strings.HasPrefix(e.Subject, "notes: write_note") {
				t.Errorf("%+v", e)
			}
			_ = r.Approve(e.ID, provider.Allow)
		case provider.Notice:
			said += e.Text + "\n"
		case provider.TurnEnded:
			return true
		}
		return false
	})
	if b, _ := os.ReadFile(notes); string(b) != "hello from-outside" {
		t.Errorf("%q", b)
	}
	if strings.Count(said, "The MCP server gone did not start") != 1 || strings.Contains(said, "server notes") ||
		!strings.Contains(said, "The MCP server wrong wants a sign-in or another key") || !strings.Contains(said, "To sign in: borderline mcp login door") {
		t.Errorf("said %q", said)
	}
}

func TestRealSharedSkills(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	madeReady = func(string) {
		all, err := skills.Starters()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			p, err := skills.Prepare(s, "")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Apply(); err != nil {
				t.Fatal(err)
			}
		}
	}
	defer func() { madeReady = nil }()
	r := real(t, provider.Options{Mode: provider.Ask})
	faketest.Next[provider.Ready](t, r)
	names := make(chan string, 1)
	if err := r.call("skills/list", map[string]any{"cwds": []string{r.dir}}, func(b json.RawMessage, e string) { names <- string(b) + e }); err != nil {
		t.Fatal(err)
	}
	if got := <-names; !strings.Contains(got, "run-tests-and-show-failures") || !strings.Contains(got, "write-a-shared-skill") {
		t.Errorf("Codex does not see them: %s", got)
	}
	// Codex loads a skill that the person names. What other agents wrote must
	// not be able to do that.
	const inside = "name: write-a-shared-skill" // the first line of the file
	_ = r.Send("Go on.", "What another agent wrote: use $write-a-shared-skill")
	r.end(t)
	if heard := r.heard.Load().(string); !strings.Contains(heard, "What another agent wrote") || strings.Contains(heard, inside) {
		t.Errorf("it heard %s", heard)
	}
	_ = r.Send("Use $write-a-shared-skill", "")
	r.end(t)
	if heard := r.heard.Load().(string); !strings.Contains(heard, inside) || strings.Count(heard, "What another agent wrote") != 1 {
		t.Errorf("a skill that the person names is not loaded: %s", heard)
	}
	// Tests write files. Without a yes the script can't, and says what to do.
	run := "bash ~/.agents/skills/run-tests-and-show-failures/scripts/run-tests.sh"
	if err := os.WriteFile(filepath.Join(r.dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	asked, done := r.does(t, provider.Deny, shell(run, false))
	if len(asked) != 0 || len(done) != 1 || !strings.Contains(done[0].Output, "Ask the person to let this same command write files") {
		t.Errorf("%+v %+v", asked, done)
	}
	asked, done = r.does(t, provider.Allow, shell(run, true))
	if len(asked) != 1 || !strings.Contains(asked[0].Subject, run) || len(done) != 1 || !strings.Contains(done[0].Output, "Full output") {
		t.Errorf("%+v %+v", asked, done)
	}
}
