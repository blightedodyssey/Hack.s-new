package night

import (
	"regexp"
	"slices"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/session"
)

// This file decides whether the tests of a job have passed. It goes only by what
// a tool reported about the commands that it ran. In doubt they have not.

// runner is a command that runs tests, at its beginning.
var runner = regexp.MustCompile(`^(go test|go tool gotestsum|gotestsum|cargo (test|nextest)|(npm|pnpm|yarn|bun)( run)? test|deno test|(npx |pnpm exec |bunx )?(jest|vitest|playwright test)|(uv run |poetry run )?(pytest|python3? -m (pytest|unittest))|tox|nox|make (check|test)|just test|cmake --build \S+ --target test|ctest|mvn( -\S+)* (test|verify)|(\./)?gradlew? (test|check)|(bundle exec )?(rspec|rake test)|rails test|mix test|dotnet test|(vendor/bin/)?phpunit|swift test|zig build test)([\s:]|$)`)

// before is what can stand in front of it.
var before = regexp.MustCompile(`^(([A-Za-z_][A-Za-z0-9_]*=\S*|time|env|nice( -n ?\d+)?|timeout( -\S+)* \S+)\s+)+`)

// idle is a command that only looks as if it ran them.
var idle = regexp.MustCompile(`^go test .*-(c|list\S*)\b|^make .*-n\b|\s(--list\S*|--no-run|--collect-only|--co|--help|-h|--version|--dry-run|--passWithNoTests|--pass-with-no-tests)(\s|=|$)`)

// between is what stands between the parts of a command.
var between = regexp.MustCompile(`\|\||&&|[|;&\n]`)

// plain is the command in the title of a step. The adapters write "Run " before it.
func plain(title string) string {
	title = strings.TrimPrefix(strings.TrimSpace(title), "Run ")
	return strings.TrimSpace(strings.ReplaceAll(title, "2>&1", ""))
}

func parts(command string) (out []string) {
	for _, p := range between.Split(command, -1) {
		p = strings.TrimSpace(p)
		out = append(out, strings.TrimSpace(before.ReplaceAllString(p, "")))
	}
	return out
}

// Test reports whether a step runs tests, and what can be told from its end. passed
// means that a good end is one of the tests, and failed that a bad one is. After a
// pipe or a semicolon it is only how the last part did. And with something else in
// the same command, that can be what went wrong.
func Test(title string) (is, passed, failed bool) {
	command := plain(title)
	list := parts(command)
	others := false
	for _, p := range list {
		switch {
		case !runner.MatchString(p):
			others = others || !strings.HasPrefix(p, "cd ")
		case idle.MatchString(p):
			return true, false, false
		default:
			is = true
		}
	}
	passed = is && !strings.ContainsAny(strings.ReplaceAll(command, "&&", ""), "|;&\n`") && !strings.HasPrefix(command, "! ")
	return is, passed, passed && !others
}

// picks is what picks only a few of the tests.
var picks = regexp.MustCompile(`\s(-run|-k|-t|-g|--filter|--grep|--testNamePattern|--testPathPattern|-skip|--ignore|--deselect|--last-failed|--lf|--only\S*|--exclude)\b|::`)

// whole reports whether a command runs all tests of a project: no test is picked,
// and no folder but the whole.
func whole(title string) bool {
	for _, p := range parts(plain(title)) {
		at := runner.FindStringIndex(p + " ")
		if at == nil {
			continue
		}
		if picks.MatchString(p) || strings.HasPrefix(p, "go test") && !strings.Contains(p, " ./...") {
			return false
		}
		for _, w := range strings.Fields((p + " ")[at[1]:]) {
			if !strings.HasPrefix(w, "-") && w != "./..." && w != "." {
				return false
			}
		}
		return true
	}
	return false
}

// looks is a command that changes no files, or only puts them into git.
var looks = regexp.MustCompile(`^(git (status|diff|log|show|rev-parse|add|commit|ls-files)|ls|cat|head|tail|wc|grep|rg|pwd|cd|echo|which|sleep|true|sort|uniq|go (vet|version|list|env)|sed -n)(\s|$)`)

// changes reports whether files may be others after a step.
func changes(e session.Entry) bool {
	command, ran := strings.CutPrefix(e.Text, "Run ")
	if !ran {
		return e.State != "failed" && (e.Diff != "" || strings.HasPrefix(e.Text, "Edit ") || strings.HasPrefix(e.Text, "Write "))
	}
	command = plain(command)
	if strings.ContainsAny(command, ">`") || strings.Contains(command, "$(") {
		return true
	}
	for _, p := range parts(command) {
		if p != "" && !looks.MatchString(p) && !runner.MatchString(p) {
			return true
		}
	}
	return false
}

var (
	none  = regexp.MustCompile(`(?i)no tests? (files|to run|found|ran|were)|\b0 tests\b|collected 0 items|\brunning 0 tests|\b0 passing`)
	works = regexp.MustCompile(`(?im)^ok\s|\b[1-9]\d* (passed|passing|tests?|examples?|ok)\b|\bpassed\b`)
)

// empty reports whether the output says that there was nothing to test.
func empty(output string) bool {
	if !none.MatchString(output) {
		return false
	}
	var rest []string
	for l := range strings.Lines(output) {
		if !none.MatchString(l) {
			rest = append(rest, l)
		}
	}
	return !works.MatchString(strings.Join(rest, ""))
}

// goesOn is what a tool says of a command that it left running.
const goesOn = "It goes on in the background."

// Tests finds the last command that ran tests in the steps of a job. sure is
// whether how it ended is known, and still says something: what the agent did to
// files after that may have broken what passed, and a few tests that pass don't
// make up for all that failed.
func Tests(log []session.Entry) (command string, passed, sure bool) {
	at, changed := -1, false
	for i := len(log) - 1; i >= 0 && at < 0; i-- {
		if log[i].Kind != "tool" {
			continue
		}
		if is, _, _ := Test(log[i].Text); is {
			at = i
		} else {
			changed = changed || changes(log[i])
		}
	}
	if at < 0 {
		return "", false, false
	}
	e := log[at]
	_, good, bad := Test(e.Text)
	command, passed = plain(e.Text), e.State == "ok"
	if e.State == "running" || strings.Contains(e.Output, goesOn) {
		return command, false, false
	}
	if !passed {
		return command, false, bad
	}
	if !good || changed || empty(e.Output) {
		return command, true, false
	}
	// Those that failed before have to be among what passed since.
	won := []string{}
	all := false
	for i := at; i >= 0; i-- {
		is, good, _ := Test(log[i].Text)
		if log[i].Kind != "tool" || !is {
			continue
		}
		switch c := plain(log[i].Text); {
		case log[i].State == "ok" && good:
			won, all = append(won, c), all || whole(c)
		case log[i].State != "ok" && !all && !slices.Contains(won, c):
			return command, true, false
		}
	}
	return command, true, true
}

var offline = regexp.MustCompile(`(?i)rate.?limit|too many requests|\b429\b|connection (error|refused|reset|closed|failed|lost|timed out)|network (error|is unreachable|request failed)|unable to connect|could not connect|failed to connect|can'?t reach|fetch failed|error sending request|stream disconnected|dns error|no route to host|(could not|couldn'?t|failed to) resolve|name resolution|getaddrinfo|\bE(CONNREFUSED|CONNRESET|NOTFOUND|AI_AGAIN|TIMEDOUT|NETUNREACH|HOSTUNREACH)\b|request timed out|\b(502|503|504|529)\b|overloaded`)

// Offline reports whether what went wrong is the connection, or a service that is
// down, and not the job.
func Offline(why string) bool { return offline.MatchString(why) }
