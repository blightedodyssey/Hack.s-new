package night

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/laptop"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/provider/claude"
	"github.com/blightedodyssey/hack.s/internal/session"
)

var (
	evening = time.Date(2026, 12, 30, 23, 0, 0, 0, time.UTC)
	rules   = Rules{Hours: 90, Days: 80, Hot: 90, Cool: 75, Longest: 2 * time.Hour, Together: 1}
)

func free(string) []provider.Window { return nil }

func list(n int) *Night {
	out := &Night{End: evening.Add(8 * time.Hour)}
	for range n {
		out.Jobs = append(out.Jobs, Job{Title: "a", Text: "b", Goal: "c", Agent: "claude", Other: "codex", State: Waiting})
	}
	out.Begin(evening)
	out.Feel(laptop.Facts{Charge: -1, Free: -1, Heat: 50}, rules, evening)
	return out
}

// Only a command that ran tests counts, and only when its end is known.
func TestWhatCountsAsATest(t *testing.T) {
	yes, no := true, false
	for command, want := range map[string][3]bool{
		"go test ./...":                       {yes, yes, yes},
		"cd app && npm test":                  {yes, yes, yes},
		"CI=1 timeout 60 pytest -n 4 -q 2>&1": {yes, yes, yes},
		"cargo test --workspace":              {yes, yes, yes},
		"go test ./... && golangci-lint run":  {yes, yes, no}, // the linter can be missing
		"npm ci && npm test":                  {yes, yes, no},
		"go test ./... | tail -5":             {yes, no, no},
		"go test ./... || true":               {yes, no, no},
		"go test ./...; echo ok":              {yes, no, no},
		"! go test ./...":                     {no, no, no},
		"pytest --collect-only":               {yes, no, no},
		"go test -c ./x":                      {yes, no, no},
		"echo go test ./...":                  {no, no, no},
		"cat test.go":                         {no, no, no},
		"npm testify":                         {no, no, no},
		"go build ./...":                      {no, no, no},
	} {
		title, _ := claude.Describe("Bash", mustJSON(map[string]string{"command": command})) // as a real tool words it
		for _, x := range []string{command, title} {
			if is, passed, failed := Test(x); [3]bool{is, passed, failed} != want {
				t.Errorf("%s: %v %v %v and not %v", x, is, passed, failed, want)
			}
		}
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestTheProof(t *testing.T) {
	run := func(command, state, output string) session.Entry {
		return session.Entry{Kind: "tool", Text: "Run " + command, State: state, Output: output}
	}
	good := func(command string) session.Entry { return run(command, "ok", "ok x 1s") }
	bad := func(command string) session.Entry { return run(command, "failed", "FAIL") }
	edit := session.Entry{Kind: "tool", Text: "Edit a.go", State: "ok", Diff: "+x"}
	all := "go test ./..."
	for name, c := range map[string]struct {
		log          []session.Entry
		passed, sure bool
	}{
		"it passed":                {[]session.Entry{edit, good(all)}, true, true},
		"it failed":                {[]session.Entry{good(all), bad(all)}, false, true},
		"a change came later":      {[]session.Entry{good(all), edit}, true, false},
		"a command changed files":  {[]session.Entry{good(all), good("sed -i s/a/b/ main.go")}, true, false},
		"it took its work back":    {[]session.Entry{good(all), good("git checkout -- .")}, true, false},
		"it wrote over a file":     {[]session.Entry{good(all), good("echo x > main.go")}, true, false},
		"it only looked then":      {[]session.Entry{good(all), good("git status && git diff | head -5"), {Kind: "tool", Text: "Read a.go", State: "ok"}}, true, true},
		"it committed then":        {[]session.Entry{good(all), good("git add -A && git commit -m x")}, true, true},
		"there was no test":        {[]session.Entry{run("pytest", "ok", "collected 0 items")}, true, false},
		"some had none":            {[]session.Entry{run(all, "ok", "? x [no test files]\nok y 1s")}, true, true},
		"it goes on":               {[]session.Entry{run(all, "ok", goesOn)}, false, false},
		"nothing but words":        {[]session.Entry{{Kind: "agent", Text: all + " passes"}}, false, false},
		"it runs still":            {[]session.Entry{run(all, "running", "")}, false, false},
		"all failed, a few passed": {[]session.Entry{bad(all), good("go test -run TestOther ./x")}, true, false},
		"a few failed, all passed": {[]session.Entry{bad("go test ./x"), edit, good(all)}, true, true},
		"the same passed at last":  {[]session.Entry{bad("go test ./x"), edit, good("go test ./x")}, true, true},
		"other tests passed":       {[]session.Entry{bad("pytest tests/a.py"), good("pytest tests/b.py")}, true, false},
	} {
		if command, passed, sure := Tests(c.log); passed != c.passed || sure != c.sure || strings.HasPrefix(command, "Run ") {
			t.Errorf("%s: %q passed %v, sure %v", name, command, passed, sure)
		}
	}
}

func TestOffline(t *testing.T) {
	for _, s := range []string{"API Error: Connection error.", "stream disconnected before completion", "getaddrinfo ENOTFOUND api.example.com", "503 Service Unavailable", "429 Too Many Requests"} {
		if !Offline(s) {
			t.Error(s)
		}
	}
	for _, s := range []string{"the test for the network fails", "error at line 5021", ""} {
		if Offline(s) {
			t.Error(s)
		}
	}
}

// From the edge of a limit on, an agent gets nothing new. The other one gets it only
// when the first one's limit lasts longer than the night.
func TestTheLimitsOfANight(t *testing.T) {
	plan := func(used float64, resets time.Time) func(string) []provider.Window {
		return func(agent string) []provider.Window {
			if agent == "claude" {
				return []provider.Window{{Name: "5h", Used: used, Resets: resets}}
			}
			return nil
		}
	}
	for name, c := range map[string]struct {
		used   float64
		resets time.Time
		agent  string
		stuck  bool
	}{
		"room":             {.89, evening.Add(time.Hour), "claude", false},
		"back in time":     {.90, evening.Add(time.Hour), "", false},
		"not back in time": {.90, evening.Add(9 * time.Hour), "codex", false},
		"nobody knows":     {1, time.Time{}, "codex", false},
		"over already":     {1, evening.Add(-time.Hour), "claude", false},
	} {
		n := list(1)
		_, agent, _ := n.Next(plan(c.used, c.resets), rules, evening)
		if agent != c.agent || n.Stuck(plan(c.used, c.resets), rules, evening) != c.stuck {
			t.Errorf("%s: %q", name, agent)
		}
	}
	n := list(1)
	n.Jobs[0].Other = "" // the box named nobody else
	if at, _, _ := n.Next(plan(1, evening.Add(9*time.Hour)), rules, evening); at >= 0 || !n.Stuck(plan(1, evening.Add(9*time.Hour)), rules, evening) {
		t.Error("it begins, or waits for nothing")
	}
	// Both reset together: the paused one goes on before another one begins.
	n = list(2)
	n.Start(0, 1, "claude", "", evening)
	resets := evening.Add(time.Hour)
	n.Limited(0, resets)
	if at, _, _ := n.Next(plan(1, resets), rules, resets); at >= 0 {
		t.Error("another one was faster")
	}
	if n.GoesOn(resets.Add(slack)) != 0 {
		t.Error("it does not go on")
	}
}

func TestTheTurnsOfANight(t *testing.T) {
	n := list(5)
	if n.Bound != 26 {
		t.Error(n.Bound)
	}
	n.Turns = n.Bound
	if n.Stop(evening) == "" || n.Hold(rules, evening) == "" {
		t.Error("it goes on over its bound")
	}
}

func TestEnds(t *testing.T) {
	for in, want := range map[string]string{"07:00": "31 07:00", "23:30": "30 23:30", "23:00": "31 23:00", "+30": "30 23:30", "7": "", "+0": "", "+9999": "", "25:00": ""} {
		end, err := Ends(in, evening)
		if got := end.Format("02 15:04"); err == nil && got != want || err != nil && want != "" {
			t.Errorf("%s: %s %v", in, got, err)
		}
	}
}

// A saved list can have been changed by somebody.
func TestAnOddNightIsRefused(t *testing.T) {
	for name, change := range map[string]func(*Night){
		"a loop":       func(n *Night) { n.Jobs[0].After = 1 },
		"no state":     func(n *Night) { n.Jobs[0].State = "" },
		"no task":      func(n *Night) { n.Jobs[0].State = Running },
		"below zero":   func(n *Night) { n.Turns = -1 },
		"no agent":     func(n *Night) { n.Jobs[1].Agent = "" },
		"far too long": func(n *Night) { n.Jobs = append(n.Jobs, make([]Job, Most)...) },
	} {
		n := list(2)
		if err := n.Check(); err != nil {
			t.Fatal(err)
		}
		change(n)
		if n.Check() == nil {
			t.Errorf("%s was taken", name)
		}
	}
}

// The next night has what did not begin, without what builds on something else.
func TestTheRestOfANight(t *testing.T) {
	n := list(4)
	n.Jobs[2].After, n.Jobs[3].After = 1, 2
	n.Start(0, 1, "claude", "", evening)
	n.Close("x", evening)
	if r := n.Rest(); len(r) != 2 || r[1].After != 1 || r[1].Why != "" {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(n.Jobs[2].Why, "builds on job 1") {
		t.Error(n.Jobs[2].Why)
	}
}

// Go's own clock stands still while a computer sleeps, so only the time on the wall
// counts. A time from time.Now() has both.
func TestSleepIsNoticed(t *testing.T) {
	now := time.Now()
	n := list(1)
	n.Begin(now)
	n.End, _ = Ends("+30", now)
	woke := now.Round(0).Add(2 * time.Hour) // what the wall shows. The other clock is not in it
	if n.Last != now.Round(0) || n.End != now.Round(0).Add(30*time.Minute) {
		t.Error("the clock that stands still is in a time of the night")
	}
	if d := n.Pass(woke, func(int) bool { return true }); d != 2*time.Hour || len(n.Slept) != 1 {
		t.Errorf("slept %v", d)
	}
}

// Nothing is left when a job waits for one that can't begin any more tonight.
func TestNothingIdlesUntilTheEnd(t *testing.T) {
	n := list(2)
	n.Jobs[0].Other, n.Jobs[1].Agent, n.Jobs[1].After = "", "codex", 1
	plan := func(agent string) []provider.Window {
		if agent == "claude" {
			return []provider.Window{{Name: "7d", Used: 1, Resets: evening.Add(48 * time.Hour)}}
		}
		return nil
	}
	if !n.Stuck(plan, rules, evening) {
		t.Error("it waits for nothing")
	}
	if n.Stuck(free, rules, evening) {
		t.Error("both could begin")
	}
}

// One outage counts once, however many jobs it hits.
func TestOneOutage(t *testing.T) {
	n := list(4)
	for i := range n.Jobs {
		n.Start(i, i+1, "claude", "", evening)
	}
	for i := range n.Jobs {
		n.Dropped(i, evening)
	}
	if n.Lost != 1 || n.Count(Pausing) != 4 || n.Stop(evening) != "" {
		t.Errorf("%+v", n)
	}
}
