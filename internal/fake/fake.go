// Package fake plays the official tools in tests and demos. It speaks the
// same messages as the real ones (Claude Code 2.1.341 and Codex 0.175.0, as
// recorded while Border-line was written) and does what the prompt says:
//
//	"run ..."      asks to run a command
//	"edit"         asks to change notes.txt, and changes it
//	"write NAME"   writes a file without asking
//	"question"     asks a multiple choice question
//	"slow"         works until it is stopped
//	"two"          asks two things at once
//	"evil"         sends text meant to break the screen
//	"flood"        sends a lot of output
//	"flood on"     does so until it is stopped (Claude Code)
//	"crash"        ends in the middle of a turn
//	"stuck"        stops reading and ignores requests to end
//	"withdraw"     asks, then takes the question back
//	"broken"       sends messages that are not what they should be
//	"serve"        starts a command and leaves it running
//	"build"        starts one and works until it is stopped, but the command
//	               goes on after that
//	"form"         an MCP server wants a form filled in
//	"signout"      reports that the account is signed out
//	"fail"         ends with an error
//	"call NAME {}" uses one of Border-line's own tools with these arguments, and
//	               repeats what Border-line answered
//
// Only the stand-in for Claude Code:
//
//	"background"   starts work and ends the turn. Then it starts a turn by
//	               itself and works for 5s, or as long as "background 1m" says
//	"helper"       a helper asks to run a command after the turn has ended
//	"address"      an MCP server wants the person to open an address
//	"wait FILE"    works until there is such a file
//	"retry"        tries three times to reach a busy server, then answers
//	"/compact"     shortens the conversation
//	"/clear"       begins a new one
//	"limits"       reports how much of the plan is used
//	"full 87"      fills 87% of the conversation, "full unknown" can't tell
//	"raw JSON"     sends the rest of the prompt as it is
//
// It keeps to its mode and to the rules it is given: a file command such as
// "run rm notes.txt" asks no more once it is in the mode acceptEdits.
//
// And with Codex:
//
//	"background"   ends the turn, then begins one by itself and works until
//	               it is stopped
//	"sudden"       like "build", but it is stopped before it tells of the command
//	"helper"       ends the turn while a helper still asks to change notes.txt;
//	               a helper that began in auto never asks
//	"tool"         asks to use a tool of an MCP server
//	"later"        asks a question and works on until it is answered;
//	               "later end" ends the turn and leaves the question open
//	"shell"        asks to start a shell, and again before it types into it
//	"access"       asks for more access than its sandbox gives
//	"compact"      shortens the conversation to make room
//	"fail"         tries to reconnect, then gives up
//
// Environment: FAKE_LOG is a folder where it writes down its arguments,
// everything it was sent and, in the file "ran", every command that it would
// have run. FAKE_SIGNED_OUT makes it start signed out until its sign-in command
// has run. FAKE_SIGN_IN is how long that takes. FAKE_NO_AUTO makes Claude Code
// refuse auto mode, and FAKE_OLD makes it a version that does not say which one
// it is. FAKE_RULES is the profile that Codex says it goes by, if not the one it
// was told, and FAKE_EFFORT how much its own settings let it think.
// FAKE_VERSION is what it prints for --version. The MCP server, mcp-server,
// keeps its notes in the file FAKE_NOTES, with the value of NOTES_KEY.
//
// OpenCode and Hermes are asked for the conversations of a folder. The stand-ins
// note each one in FAKE_LOG when something is first said in it.
package fake

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// offered reports whether one of these tools has this name.
func offered(tools []any, name string) bool {
	return slices.ContainsFunc(tools, func(t any) bool {
		x, _ := t.(map[string]any)
		return x["name"] == name
	})
}

// refused checks option values the way the real tools do. A stand-in that
// takes anything once hid that the real Codex no longer knew a value.
func refused(name string, args []string) string {
	ok := map[string]string{
		"claude --permission-mode": "default acceptEdits auto plan bypassPermissions manual dontAsk",
		"claude --effort":          "low medium high xhigh max ultracode",
		"codex --ask-for-approval": "on-request never",
		"codex --sandbox":          "read-only workspace-write danger-full-access",
	}
	// These end at once with an option that they don't know.
	if all, ok := map[string][]string{"opencode": {"--session", "--format"}, "pi": {"--session-id", "--no-approve"}, "hermes": {"--resume", "--workspace", "--limit", "--session-id"}}[name]; ok {
		for _, a := range args {
			if strings.HasPrefix(a, "--") && a != "--version" && !slices.Contains(all, a) {
				return "unknown option '" + a + "'"
			}
		}
	}
	for i := 0; i+1 < len(args); i++ {
		if want := ok[name+" "+args[i]]; want != "" && !slices.Contains(strings.Fields(want), args[i+1]) {
			return "invalid value '" + args[i+1] + "' for '" + args[i] + "'"
		}
	}
	return ""
}

// together joins the parts of a prompt. The last one is what the person wrote.
// It comes first here, because the first word says what to do.
func together(parts []any) string {
	var out []string
	for i := len(parts) - 1; i >= 0; i-- {
		text, _ := parts[i].(obj)["text"].(string)
		out = append(out, text)
	}
	return strings.Join(out, "\n\n")
}

// work is what a prompt asks for. In the window of an agent that leads,
// Border-line sends text of its own along with it. Of a lead that leaves what
// the person wrote. A helper has nothing from the person, so it does its task.
func work(prompt string) string {
	if strings.HasPrefix(prompt, "Go on with what is written above.") {
		if _, task, ok := strings.Cut(prompt, "\nYour task, from the agent that leads. It is thread "); ok {
			_, task, _ = strings.Cut(task, ":\n\n")
			task, _, _ = strings.Cut(task, "\n\n")
			return task
		}
		if _, task, ok := strings.Cut(prompt, "\nYour job:\n\n"); ok { // of a mode
			task, _, _ = strings.Cut(task, "\n\n")
			return task
		}
	}
	own, _, _ := strings.Cut(prompt, "\n\nFrom Border-line, not from the person: ")
	return own
}

// makePage does the job "Make a page, in the file NAME at the top of your folder."
// The page is about notes.txt.
func makePage(job string) {
	name, _, _ := strings.Cut(strings.TrimPrefix(job, "a page, in the file "), " ")
	_ = os.WriteFile(name, []byte(`<!DOCTYPE html><html lang="en"><head><title>What is in the notes</title></head><body><main>
<h1>What is in the notes</h1><section data-from="notes.txt"><p>Two lines, one after the other.</p></section></main></body></html>
`), 0o644)
}

// Main runs the stand-in and returns its exit code.
func Main(args []string) int {
	name := filepath.Base(args[0])
	note(name+".args", strings.Join(args[1:], " ")+"\n")
	a := args[1:]
	has := func(w ...string) bool {
		if len(a) < len(w) {
			return false
		}
		for i := range w {
			if a[i] != w[i] {
				return false
			}
		}
		return true
	}
	if bad := refused(name, a); bad != "" {
		fmt.Fprintln(os.Stderr, "error: "+bad)
		return 2
	}
	switch {
	case has("acp"):
		// Whatever it is called: the lock starts the program itself, not the
		// link that gave it the tool's name.
		return agyACP()
	case has("auth", "login"), has("login") && !has("login", "status"):
		fmt.Println("Signing in with the stand-in...")
		if wait, _ := time.ParseDuration(os.Getenv("FAKE_SIGN_IN")); wait > 0 {
			time.Sleep(wait)
		}
		_ = os.WriteFile(signedIn(name), nil, 0o600)
		return 0
	case has("auth", "logout"), has("logout"):
		_ = os.Remove(signedIn(name))
		fmt.Println("Signed out.")
		return 0
	case has("auth", "status"), has("login", "status"):
		if signedOut(name) {
			fmt.Println("Not signed in")
			return 1
		}
		fmt.Println("Signed in")
		return 0
	case has("mcp", "get"):
		fmt.Println("No MCP server named that.")
		return 1
	case has("--version"):
		fmt.Println(cmp.Or(os.Getenv("FAKE_VERSION"), map[string]string{
			"claude": "2.1.358 (Claude Code)", "codex": "codex-cli 0.180.0", "agy": "1.6.4",
			"opencode": "1.19.6", "pi": "1.12.0", "hermes": "Hermes Agent v0.19.0",
		}[name]))
		return 0
	}
	if code, ok := talks(name, a); ok {
		return code
	}
	switch name {
	case "claude":
		for _, x := range a {
			if x == "stream-json" {
				return (&claude{}).run(a)
			}
		}
	case "codex":
		if has("app-server") {
			return (&codex{pending: map[int]chan json.RawMessage{}}).run()
		}
	case "mcp-server":
		return server()
	}
	return screen(name, a)
}

func note(file, text string) {
	dir := os.Getenv("FAKE_LOG")
	if dir == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(text)
}

// ran notes a command at the moment when the real tool would run it.
func ran(command string) { note("ran", command+"\n") }

func there(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

func signedIn(name string) string {
	dir := os.Getenv("FAKE_LOG")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, name+".signed-in")
}

func signedOut(name string) bool {
	if os.Getenv("FAKE_SIGNED_OUT") == "" {
		return false
	}
	return !there(signedIn(name))
}

// out writes lines of JSON from several goroutines.
type out struct{ mu sync.Mutex }

func (o *out) send(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	o.raw(string(b))
}

func (o *out) raw(s string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	fmt.Println(s)
}

type obj = map[string]any

func lines(name string, each func(json.RawMessage)) {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		note(name+".in", sc.Text()+"\n")
		each(append(json.RawMessage(nil), sc.Bytes()...))
	}
}

const evil = "Here is \x1b]52;c;ZXZpbA==\x07 some \x1b[2J\x1b[H\x1b[31mred\x1b[0m text\x1b]0;owned\x07 and a hidden \u202egnp.exe\u202c word\r\x9b5n."

func pause() { time.Sleep(pace) }

var pace = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("FAKE_PACE")); err == nil {
		return d
	}
	return time.Millisecond
}()

func words(s string) []string {
	var out []string
	for _, w := range strings.SplitAfter(s, " ") {
		if w != "" {
			out = append(out, w)
		}
	}
	return out
}

func edited(name string) (old, new string) {
	b, _ := os.ReadFile("notes.txt")
	old = strings.TrimSuffix(string(b), "\n")
	return old, old + "\nA line from " + name
}
