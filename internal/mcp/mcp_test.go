package mcp

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func home(t *testing.T) string {
	t.Helper()
	h, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HERMES_HOME", "")
	return h
}

func TestSaveAndLoad(t *testing.T) {
	home(t)
	if l, err := Load(); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	want := List{
		"files": {Name: "files", Command: "npx", Args: []string{"-y", "x@1", "a b"}, Env: map[string]string{"A": "<b>"}, Pass: []string{"GITHUB_TOKEN"}, Projects: []string{"/p"}},
		"docs":  {Name: "docs", URL: "https://example.com/mcp?x=1", Bearer: "DOCS_KEY", Everywhere: true},
		"local": {Name: "local", URL: "http://localhost:80/mcp"},
	}
	if got, err := Change(func(l List) error { maps.Copy(l, want); return nil }); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	if got, err := Load(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v\n%+v", err, got)
	}
	if fi, _ := os.Stat(listPath()); fi.Mode().Perm() != 0o600 {
		t.Error("others can read it")
	}
	for text, why := range map[string]string{
		`{"servers":{"a":{"comand":"x"}}}`:                         "unknown field",
		`{"servers":{"a":{"command":"x"}}} {}`:                     "after its end",
		"null":                                                     "there is no list in it",
		`{"servers":{"A b":{"command":"x"}}}`:                      "small letters",
		`{"servers":{"a":{"command":"x","projects":["../here"]}}}`: "is not a full path",
		``: "EOF",
	} {
		if err := os.WriteFile(listPath(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestChange(t *testing.T) {
	h := home(t)
	// A list that is kept among dotfiles stays there.
	real := filepath.Join(h, "dotfiles", "mcp.json")
	for _, d := range []string{filepath.Dir(real), filepath.Dir(listPath())} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(real, listPath()); err != nil {
		t.Fatal(err)
	}
	// Each of these started with an empty list.
	var all sync.WaitGroup
	for i := range 8 {
		all.Go(func() {
			name := fmt.Sprint("s", i)
			if _, err := Change(func(l List) error { l[name] = Server{Name: name, Command: "x"}; return nil }); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if l, err := Load(); err != nil || len(l) != 8 {
		t.Errorf("%d of 8 servers are there: %v", len(l), err)
	}
	if fi, err := os.Lstat(real); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("the list is not where the link leads: %v", err)
	}
	no := errors.New("no")
	if _, err := Change(func(l List) error { clear(l); return no }); !errors.Is(err, no) {
		t.Error(err)
	}
	if l, _ := Load(); len(l) != 8 {
		t.Error("saved although the change failed")
	}
}

func TestCheck(t *testing.T) {
	for why, s := range map[string]Server{
		"either a command or an":    {},
		"either a command or an ":   {Command: "x", URL: "https://x"},
		"--pass GITHUB_TOKEN":       {Command: "x", Env: map[string]string{"GITHUB_TOKEN": "1"}},
		"--pass OPENAI_API_KEY":     {Command: "x", Env: map[string]string{"OPENAI_API_KEY": "1"}},
		"--pass DOCS_KEY":           {Command: "x", Env: map[string]string{"DOCS_KEY": "1"}},
		"--pass MY_PAT":             {Command: "x", Env: map[string]string{"MY_PAT": "1"}},
		"--token gives the serv":    {Command: "x", Args: []string{"--token=abc"}},
		"--api-key gives the se":    {Command: "x", Args: []string{"-y", "--api-key", "abc"}},
		"-apiKey gives the serv":    {Command: "x", Args: []string{"-apiKey", "abc"}},
		"STRIPE_KEY gives the s":    {Command: "x", Args: []string{"-e", "STRIPE_KEY=abc"}},
		"SOME_SECRET gives the ":    {Command: "x", Args: []string{"--env=SOME_SECRET=abc"}},
		"X-Api-Key gives the se":    {Command: "x", Args: []string{"--header", "X-Api-Key: abc"}},
		"Authorization gives th":    {Command: "x", Args: []string{"--header=Authorization: Basic abc"}},
		"what looks like a key":     {Command: "x", Args: []string{"ghp_abcdefghijklmnopqrstuvwxyz0123456789"}},
		"what looks like a key  ":   {Command: "x", Args: []string{"postgres://me:pw@example.com/db"}},
		"what looks like a key   ":  {Command: "x", Env: map[string]string{"DB": "mysql://me:pw@example.com"}},
		"nor a full path":           {Command: "./x"},
		"nor a full path ":          {Command: "A=1"},
		"nor a full path  ":         {Command: "-x"},
		"what looks like a key ":    {Command: "x", Args: []string{"Bearer abc"}},
		"is not filled in here":     {Command: "x", Args: []string{"${HOME}/x"}},
		"don't show":                {Command: "x", Args: []string{"a\u202eb"}},
		"don't show ":               {Command: "x", Args: []string{"a\nb"}},
		"name of a variable":        {Command: "x", Pass: []string{"a=b"}},
		"name of a variable ":       {Command: "x", Env: map[string]string{"a b": ""}},
		"for servers with an":       {Command: "x", Bearer: "K"},
		"takes no command":          {URL: "https://x", Pass: []string{"K"}},
		"is not an address":         {URL: "https://"},
		"begins with https":         {URL: "http://example.com"},
		"begins with https ":        {URL: "file://localhost/x"},
		"what looks like a key    ": {URL: "https://me:pw@example.com"},
		"key (before the @)":        {URL: "https://me@example.com"},
		"key (before the @) ":       {Env: map[string]string{"SENTRY_DSN": "https://abc@example.com/1"}, Command: "x"},
		"a part after #":            {URL: "https://example.com#token"},
		"holds a key (apiKey)":      {URL: "https://example.com?apiKey=1"},
		"holds a key (docsApiKey)":  {Command: "x", Args: []string{"-y", "mcp-remote", "https://example.com/mcp?docsApiKey=1"}},
		"holds a key (key)":         {URL: "https://example.com?key=abcdef0123456789"},
		"holds a key (auth)":        {URL: "https://example.com?auth=0f8fad5b-d9cb-469f-a165-70867728950e"},
		"of OPTIONS holds a key (-": {Command: "x", Env: map[string]string{"OPTIONS": "--verbose --token=abc"}},
		"of HEAD holds a key (Auth": {Command: "x", Env: map[string]string{"HEAD": "Authorization: Basic abc"}},
		"--token gives the server ": {Command: "sh", Args: []string{"-c", "exec server --token abc"}},
		"X-Api-Key gives the serv":  {Command: "x", Args: []string{`{"a": 1, "X-Api-Key": "abc"}`}},
	} {
		s.Name = "x"
		if err := s.Check(); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(why)) {
			t.Errorf("want %q, got %v", why, err)
		}
	}
	for _, name := range append(taken, "", "a.b", "a b", "-a", "a-", "A", "a_b", strings.Repeat("a", 32), "a\n") {
		if (Server{Name: name, Command: "x"}).Check() == nil {
			t.Errorf("%q is taken as a name", name)
		}
	}
}

// A key has to be known by its name wherever it stands, or by its looks. The
// person reads what is wrong, but not the key itself.
func TestKeys(t *testing.T) {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	for _, name := range strings.Fields("DB_PASSWORD DB_PASSWD DB_PWD DB_PASS SSH_PASSPHRASE CLIENT_SECRET SECRET_KEY_BASE AWS_CREDENTIALS JWT COOKIE API_KEYS API_KEY_1 SIGNING_KEY AWS_SECRET_ACCESS_KEY") {
		for _, value := range []string{"hunter2", "/Jalr" + strings.ToUpper(letters) + letters} {
			for where, s := range map[string]Server{
				"--env": {Env: map[string]string{name: value}}, "an option": {Args: []string{"--" + strings.ToLower(name), value}},
				"docker's -e": {Args: []string{"-e", name + "=" + value}}, "a header": {Args: []string{"--header=X-" + name + ": " + value}},
			} {
				s.Name, s.Command = "x", "x"
				if err := s.Check(); err == nil || strings.Contains(err.Error(), value) {
					t.Errorf("%s %s as %s: %v", name, value, where, err)
				}
			}
		}
	}
	for _, key := range []string{
		"ghp_" + letters, "github_pat_" + letters, "glpat-" + letters, "xoxb-" + letters, "xapp-1-" + letters, "sk-" + letters, "sk-proj-A_b1c2-" + letters, "sk_live_" + letters,
		"hf_" + letters, "npm_" + letters, "ntn_" + letters, "lin_api_" + letters, "tvly-" + letters, "AIza" + letters, "AKIAABCDEFGHIJKLMNOP", "ASIAABCDEFGHIJKLMNOP",
		"eyJhbGciOiJIUzI1NiJ9.eyJ.x", "-----BEGIN PRIVATE KEY-----", "Bearer " + letters,
	} {
		for where, s := range map[string]Server{
			"--env": {Command: "x", Env: map[string]string{"X": key}}, "an argument": {Command: "x", Args: []string{key}},
			"the address": {URL: "https://x/" + key}, "the command": {Command: "/x/" + key},
		} {
			s.Name = "x"
			if err := s.Check(); err == nil || !strings.Contains(err.Error(), "what looks like a key") || strings.Contains(err.Error(), key) {
				t.Errorf("%s as %s: %v", key, where, err)
			}
		}
	}
}

// What is no key must stay possible.
func TestNoKeys(t *testing.T) {
	for _, s := range []Server{
		{Args: []string{"-y", "@playwright/mcp@1.2.3", "--headless", "--port=3000", "monkey=1", "--max-tokens", "100", "--max-token", "5"}},
		{Args: []string{"--key", "/etc/ssl/my.key", "--token-file=/run/token", "--ssl-key=~/x.key", "--ask-password"}},
		{Args: []string{"--ask-password", "--verbose", "--use-token=false", "--no-password", "x"}},
		{Args: []string{"--sort-key", "id", "--primary-key=id", "--public-key", "abc", "--key", "name", "--key", "server.key", "--auth", "basic"}},
		{Args: []string{"--credentials", "creds.json", "--api-key", "env:NAME", "--scope=token:read", "-v", "/run/secrets/token:/run/token"}},
		{Args: []string{"run", "-e", "GITHUB_TOKEN", "ghcr.io/github/server:1", "mcp-sk-learn-server-for-python3"}, Pass: []string{"GITHUB_TOKEN"}},
		{Args: []string{"https://example.com:8080/@scope?key=docs", "postgres://localhost:5432/db", "git+https://git@example.com/x"}},
		{Env: map[string]string{"SSH_KEY": "/home/me/.ssh/id", "KEYBOARD": "us", "MAX_TOKENS": "5", "AUTHOR": "me", "SORT_KEY": "id", "CACHE_KEY": "v1", "API_KEY": ""}},
		{Env: map[string]string{"PRIVATE_KEY": "/nix/store/0c5b8vw40d1178xlpddw65q9gf1h2186-key/x"}},
	} {
		s.Name, s.Command = "x", "x"
		if err := s.Check(); err != nil {
			t.Error(err)
		}
	}
}

func TestOnlyWhereItIsOn(t *testing.T) {
	h := home(t)
	for _, d := range []string{"one/.git", "one/deep/er", "one-more", "two/.git", "two/sub", "two/tree"} {
		if err := os.MkdirAll(filepath.Join(h, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A repository and a worktree. The empty .git in two is neither.
	for _, f := range []string{"one/.git/HEAD", "two/tree/.git"} {
		if err := os.WriteFile(filepath.Join(h, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(h, "one"), filepath.Join(h, "link")); err != nil {
		t.Fatal(err)
	}
	in := func(p string) string { return filepath.Join(h, p) }
	if got := Project(in("one/deep/er")); got != in("one") {
		t.Error(got)
	}
	if got := Project(in("link/deep")); got != in("one") {
		t.Error(got)
	}
	if got := Project(in("two/sub")); got != in("two/sub") {
		t.Error(got)
	}
	l := List{
		"a": {Name: "a", Command: "x", Projects: []string{in("one")}},
		"b": {Name: "b", Command: "x", Everywhere: true, Pass: []string{"KEY"}},
		"c": {Name: "c", Command: "x"},
		"d": {Name: "d", Command: "x", Projects: []string{in("two")}},
	}
	// A project inside another folder is one of its own.
	for dir, want := range map[string]string{"one": "a b", "one/deep": "a b", "link": "a b", "one-more": "b", "two": "b d", "two/sub": "b d", "two/tree": "b", ".": "b"} {
		var got []string
		on, missing := l.For(in(dir), []string{"KEY=1"})
		for _, s := range on {
			got = append(got, s.Name)
		}
		if strings.Join(got, " ") != want || missing != nil {
			t.Errorf("%s: %v %v", dir, got, missing)
		}
	}
	for _, env := range [][]string{nil, {"KEY="}, {"KEYS=1"}} {
		if on, missing := l.For(in("one-more"), env); len(on) != 0 || len(missing) != 1 || !strings.Contains(missing[0], "KEY is not set") {
			t.Errorf("%v: %v %v", env, on, missing)
		}
	}
	l = List{"docs": {Name: "docs", URL: "https://example.com", Bearer: "DOCS_KEY", Everywhere: true}}
	if on, missing := l.For(h, nil); len(on) != 0 || len(missing) != 1 || !strings.Contains(missing[0], "DOCS_KEY is not set") {
		t.Error(on, missing)
	}
}

// An agent can write in its own folder, and a server started there could run
// what it wrote. So every server runs somewhere else.
func TestServersRunInAFolderOfTheirOwn(t *testing.T) {
	h := home(t)
	l := List{"a": {Name: "a", Command: "sh", Args: []string{"-c", "pwd; echo $0 $1", "a b", "c"}, Everywhere: true}}
	if on, _ := l.For(h, nil); len(on) != 1 {
		t.Fatal(on)
	}
	if fi, err := os.Stat(Folder()); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatal(fi, err)
	}
	command, args := l["a"].Within()
	b, err := exec.Command(command, args...).CombinedOutput()
	if want := Folder() + "\na b c\n"; err != nil || string(b) != want {
		t.Errorf("%v\n%s\nwant %s", err, b, want)
	}
	// Without the folder they would start nowhere.
	if err := os.RemoveAll(Folder()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Folder(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if on, missing := l.For(h, nil); on != nil || len(missing) != 1 || !strings.Contains(missing[0], "no folder to run in") {
		t.Error(on, missing)
	}
}
