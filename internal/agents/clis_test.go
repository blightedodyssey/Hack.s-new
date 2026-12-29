package agents

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// These tools use any account that they find a key for.
func TestNoKeyChoosesAnAccount(t *testing.T) {
	keys := []string{
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_PROFILE", "AWS_BEARER_TOKEN_BEDROCK", "AWS_ROLE_ARN",
		"GITHUB_TOKEN", "GH_TOKEN", "HF_TOKEN", "OPENROUTER_API_KEY", "302AI_API_KEY", "SOME_APIKEY", "NEW_MAKER_KEY", "GITLAB_PAT",
		"GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_VERTEX_PROJECT", "GOOGLE_CLOUD_PROJECT", "CLIENT_SECRET",
		"GCP_PROJECT", "GCLOUD_PROJECT", "GEMINI_API_KEY_2", "OPENCODE_AUTH_CONTENT",
		"AWS_DEFAULT_PROFILE", "AWS_SHARED_CREDENTIALS_FILE", "AWS_CONFIG_FILE", "ANTHROPIC_VERTEX_PROJECT_ID", "VERTEXAI_PROJECT", "CLOUDSDK_CORE_PROJECT", "OPENAI_API_KEYS",
	}
	plain := []string{"HOME", "PATH", "TERM", "SSH_AUTH_SOCK", "KEYBOARD", "TOKENS_SHOWN", "MONKEY", "AWS_REGION", "ANTHROPIC_BASE_URL", "XDG_CONFIG_HOME", "STARSHIP_SESSION_KEY", "XDG_ACTIVATION_TOKEN"}
	var env []string
	for _, k := range slices.Concat(keys, plain) {
		env = append(env, k+"=made-up")
	}
	for _, a := range Every() {
		own, removed := a.Environ(env, false)
		for _, k := range keys {
			if out := slices.Contains(removed, k); out != a.AnyKey || slices.Contains(own, k+"=made-up") == a.AnyKey {
				t.Errorf("%s: %s is left out: %v", a.Name, k, out)
			}
		}
		for _, k := range plain {
			if !slices.Contains(own, k+"=made-up") {
				t.Errorf("%s doesn't get %s", a.Name, k)
			}
		}
		if own, removed = a.Environ(env, true); len(removed) > 0 || len(own) != len(env)+len(a.Env) {
			t.Errorf("%s: use_api_keys left out %q", a.Name, removed)
		}
	}
	for _, a := range More {
		if !a.AnyKey {
			t.Errorf("%s: nobody has checked which keys it looks for", a.Name)
		}
	}
}

// What a tile says about a tool that can act without a question.
func TestAToolSaysWhetherItAsks(t *testing.T) {
	for _, a := range More {
		if a.Modes != nil || a.Start != nil || a.Asks == "" {
			t.Errorf("%s: %q", a.Name, a.Asks)
		}
	}
	if a, _ := Find("opencode"); a.Unasked || !slices.ContainsFunc(a.Env, func(v string) bool {
		return strings.HasPrefix(v, "OPENCODE_CONFIG_CONTENT=") && strings.Count(v, `"bash":"ask"`) == 4 && strings.Count(v, `"edit":"ask"`) == 2
	}) {
		t.Errorf("OpenCode: %q", a.Env)
	}
	for _, name := range []string{"pi", "hermes"} {
		if a, _ := Find(name); !a.Unasked {
			t.Errorf("nobody is warned about %s", a.Name)
		}
	}
}

func TestArgumentsOfTheOtherTools(t *testing.T) {
	for _, c := range []struct {
		name, want string
		cli        CLI
	}{
		{"opencode", "", CLI{Used: true, Model: "m", Limited: true}},
		{"opencode", "--session ses_1", CLI{Resume: "ses_1"}},
		{"pi", "--session-id new", CLI{New: "new"}},
		{"pi", "--session-id old --no-approve", CLI{Resume: "old", Limited: true}},
		{"hermes", "", CLI{Used: true}},
		{"hermes", "--resume 20261228_184156_602d99", CLI{Resume: "20261228_184156_602d99"}},
	} {
		a, _ := Find(c.name)
		if got := strings.Join(a.Args(c.cli), " "); got != c.want {
			t.Errorf("%s gets %q, want %q", c.name, got, c.want)
		}
	}
}

// The list of Hermes takes any folder whose path holds these letters, so that of
// the first tile also has what was said in the second one.
func TestHermesWithTwoTiles(t *testing.T) {
	const one, two = "/copies/shop/hermes", "/copies/shop/hermes-2"
	for _, c := range []struct {
		name         string
		newer, older int // in the second tile
		mine         bool
		want         string
	}{
		{"many newer ones in the second", 30, 0, true, "20261228_100000_aaaaaa"},
		{"none of its own", 3, 0, false, ""},
		{"too many to look at all", 13, 0, false, "error"},
		{"a full list", 100, 100, false, "error"},
	} {
		dirs := map[string]string{"20261228_100000_aaaaaa": one}
		list := ""
		add := func(n int, day string) {
			for i := range n {
				id := fmt.Sprintf("202612%s_1%05d_bbbbbb", day, i)
				dirs[id] = two
				list += "Tea          hermes-2           1m ago        " + id + "\n"
			}
		}
		add(c.newer, "29")
		if c.mine {
			list += "Tea          hermes             9m ago        20261228_100000_aaaaaa\n"
		}
		add(c.older, "27")
		asked := 0
		got, err := hermes.Last(one, func(args ...string) (string, error) {
			if args[1] == "list" {
				return list, nil
			}
			asked++
			return fmt.Sprintf(`{"id":%q,"cwd":%q}`, args[3], dirs[args[3]]), nil
		})
		if err != nil {
			got = "error"
		}
		if got != c.want || c.mine && asked != 1 || asked > 12 {
			t.Errorf("%s: %q after %d questions (%v)", c.name, got, asked, err)
		}
	}
}

// What the real tools said on 28 December 2026, with other folders.
func TestTheLastConversationOfAFolder(t *testing.T) {
	const here = "/copies/shop/hermes"
	sessions := `[
  {"id": "ses_other", "title": "Tea", "updated": 1798482907785, "created": 1798482905686, "projectId": "global", "directory": "/copies/shop/opencode-2"},
  {"id": "ses_older", "title": "Tea", "updated": 1798482804330, "created": 1798482804330, "projectId": "global", "directory": "/copies/shop/hermes"},
  {"id": "ses_newer", "title": "Tea", "updated": 1798482804543, "created": 1798482804330, "projectId": "global", "directory": "/copies/shop/hermes"}
]`
	list := `Title                        Workspace          Last Active   ID
────────────────────────────────────────────────────────────────────────────────────────────────────
Rename 20261228_1 to tea     hermes-2           10m ago       20261228_184258_993d9c
Done as asked. #3            hermes             11m ago       20261228_184214_aa6958
Done as asked.               hermes             11m ago       20261228_184156_602d99
`
	for _, c := range []struct {
		name, want string
		says       map[string]string
	}{
		{"opencode", "ses_newer", map[string]string{"session list --format json": sessions}},
		{"opencode", "", map[string]string{"session list --format json": "[]"}},
		{"opencode", "", map[string]string{"session list --format json": "\n"}},
		{"opencode", "error", map[string]string{"session list --format json": "Unknown command"}},
		{"opencode", "error", nil},
		{"hermes", "20261228_184156_602d99", map[string]string{
			"sessions list --workspace " + here + " --limit 200":    list,
			"sessions export --session-id 20261228_184258_993d9c -": `{"id": "20261228_184258_993d9c", "cwd": "/copies/shop/hermes-2"}`,
			"sessions export --session-id 20261228_184214_aa6958 -": "Session '20261228_184214_aa6958' not found.",
			"sessions export --session-id 20261228_184156_602d99 -": `{"id": "20261228_184156_602d99", "cwd": "/copies/shop/hermes"}` + "\n",
		}},
		{"hermes", "", map[string]string{"sessions list --workspace " + here + " --limit 200": "No sessions found.\n"}},
		{"hermes", "error", nil},
	} {
		a, _ := Find(c.name)
		got, err := a.Last(here, func(args ...string) (string, error) {
			s, ok := c.says[strings.Join(args, " ")]
			if !ok {
				return "", errors.New("it ended with code 1")
			}
			return s, nil
		})
		if err != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q (%v)", c.name, got, c.want, err)
		}
	}
}
