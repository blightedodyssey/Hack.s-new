package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// oddCase is one situation with a known right outcome.
type oddCase struct {
	name  string
	about string
	set   func(w *world)
	at    map[int]func(w *world) // what happens at which minute
	looks int                    // how often the person looks in, in minutes. 0 is never
	until int                    // when to stop. 0 is when all is done
	right func(w *world) string  // what is wrong, or ""
}

// one makes tasks for one plan. The orchestrator has the other one.
func one(plan string, size, work int, ids ...string) func(w *world) {
	return func(w *world) {
		if w.b.Lead = "claude"; plan == "claude" {
			w.b.Lead = "codex"
		}
		w.plan(plan, size)
		w.plan(w.b.Lead, 300)
		for _, id := range ids {
			w.add(Task{ID: id, Plans: []string{plan}, Group: "g"}, work)
		}
	}
}

func (w *world) count(part string) (n int) {
	for _, l := range w.log {
		if strings.Contains(l, part) {
			n++
		}
	}
	return n
}

// first is the minute of the first line with this part.
func (w *world) first(part string) string {
	for _, l := range w.log {
		if strings.Contains(l, part) {
			return l[:strings.Index(l, "  ")]
		}
	}
	return "never"
}

// wants compares numbers of lines in the log: "part", count, and so on.
func wants(pairs ...any) func(w *world) string {
	return func(w *world) string {
		for i := 0; i < len(pairs); i += 2 {
			if n := w.count(pairs[i].(string)); n != pairs[i+1].(int) {
				return fmt.Sprintf("%q %d times instead of %d", pairs[i], n, pairs[i+1])
			}
		}
		return ""
	}
}

func hour(h, m int) int { return h*60 + m }

// again lets A go on while a report is on its way.
func again(w *world) {
	if w.lead != nil {
		w.letsGoOn("A")
	}
}

var cases = []oddCase{
	{
		name: "one task, one limit", about: "The task needs 150 minutes, the plan has 100 for 5 hours.",
		set:   one("codex", 100, 150, "A"),
		right: wants("is refused", 1, "start ", 2, "go on: true", 1, "A ends", 1, "a look", 1, "report:", 1),
	},
	{
		name: "two tasks, one plan", about: "Both are refused. After the reset one tries first, and the other follows when that one was answered.",
		set:   one("codex", 100, 80, "A", "B"),
		right: wants("is refused", 2, "start ", 4, "ends", 2, "a look", 1, "report:", 1),
	},
	{
		name: "five tasks, three places", about: "A task that waits for a limit gives its place to one with another plan.",
		set: func(w *world) {
			w.plan("claude", 300)
			w.plan("codex", 60)
			for _, id := range []string{"A", "B", "C"} {
				w.add(Task{ID: id, Plans: []string{"codex"}, Group: "g"}, 40)
			}
			for _, id := range []string{"D", "E"} {
				w.add(Task{ID: id, Plans: []string{"claude"}, Group: "h"}, 50)
			}
		},
		right: wants("ends", 5, "report:", 2),
	},
	{
		name: "the reset comes 40 minutes late", about: "Claude Code still says 100%, which can be an old number. So A tries, and again after 5, 15 and 30 minutes.",
		set: func(w *world) {
			one("claude", 100, 150, "A")(w)
			w.plans["claude"].says = -40
		},
		right: wants("start ", 5, "is refused", 4, "A ends", 1, "says yes", 0),
	},
	{
		name: "the same with a clear no", about: "Codex says no, and not only 100%. So nobody tries, and Border-line only looks.",
		set: func(w *world) {
			one("codex", 100, 150, "A")(w)
			w.plans["codex"].says = -40
		},
		right: wants("start ", 2, "is refused", 1, "A ends", 1, "says yes", 0),
	},
	{
		name: "the reset comes 7 hours late", about: "After the last look the person is asked, and nothing more is tried until then.",
		set: func(w *world) {
			one("claude", 100, 150, "A")(w)
			w.plans["claude"].says, w.plans["claude"].reset = -420, 720
		},
		at:    map[int]func(*world){hour(12, 0): func(w *world) { w.plans["claude"].says = 0 }},
		looks: hour(15, 0), right: wants("is refused", 8, "when it should have", 1, "A ends", 1),
	},
	{
		name: "the limit is lifted early", about: "The maker gives everyone a fresh limit after two hours. The tool says so, and Border-line looks at once.",
		set: one("codex", 100, 150, "A"),
		at: map[int]func(*world){hour(3, 0): func(w *world) {
			w.plans["codex"].lifted = w.now
			w.plans["codex"].pass(w.now)
			w.b.Spent("codex", false, false, noTime, w.clock())
		}},
		right: func(w *world) string {
			if w.first("A ends") > stamp(hour(4, 0)) {
				return "it went on only at " + w.first("A ends")
			}
			return ""
		},
	},
	{
		name: "nobody says when it resets", about: "The tool names no time, and a look brings none either. So the person is asked, and after the yes A tries.",
		set: func(w *world) {
			one("claude", 100, 150, "A")(w)
			w.plans["claude"].silent = true
		},
		looks: hour(4, 0), right: wants("Nobody says when", 1, "A ends", 1, "says yes", 1),
	},
	{
		name: "old numbers after the reset", about: "For 20 minutes Claude Code still says 100%. A try finds out that this is old.",
		set: func(w *world) {
			one("claude", 100, 150, "A")(w)
			w.plans["claude"].lag = 20
		},
		right: wants("can be old", 1, "is refused", 1, "start ", 2, "A ends", 1),
	},
	{
		name: "old numbers, and credits are on", about: "The same, but here a try could cost money. So Border-line only looks, until the numbers are new. B waits for that.",
		set: func(w *world) {
			one("claude", 100, 110, "A")(w)
			w.add(Task{ID: "B", Plans: []string{"claude"}, After: []string{"A"}, Group: "g"}, 20)
			w.plans["claude"].lag, w.plans["claude"].credits = 20, true
		},
		right: func(w *world) string {
			if w.first("start 1 of B") < stamp(320) {
				return "B started while the numbers were old"
			}
			return wants("is refused", 0, "can be old", 2, "ends", 2)(w)
		},
	},
	{
		name: "credits pay for more", about: "The plan is used up while A works, and the tool goes on for money. A is not cut off, but C does not start before the reset.",
		set: func(w *world) {
			w.plan("claude", 300)
			w.plan("codex", 100).credits = true
			w.add(Task{ID: "A", Plans: []string{"codex"}, Group: "g"}, 120)
			w.add(Task{ID: "C", Plans: []string{"codex"}, After: []string{"A"}, Group: "g"}, 20)
		},
		right: func(w *world) string {
			if w.first("start 1 of C") < stamp(300) {
				return "C started on credits"
			}
			return wants("ends", 2)(w)
		},
	},
	{
		name: "a short sleep over the reset", about: "The laptop sleeps for 20 minutes, and the reset falls into that. The task goes on by itself.",
		set:   one("codex", 100, 150, "A"),
		at:    map[int]func(*world){290: func(w *world) { w.sleep(20) }},
		right: wants("says yes", 0, "A ends", 1),
	},
	{
		name: "a night with the lid closed", about: "The reset falls into a sleep of 8 hours. In the morning there is one question for all tasks of the plan.",
		set:   one("codex", 100, 150, "A", "B"),
		at:    map[int]func(*world){200: func(w *world) { w.sleep(480) }},
		looks: 700, right: wants("while the computer was asleep", 1, "ends", 2),
	},
	{
		name: "a sleep that ends before the reset", about: "Then there is nothing to ask. The wait goes on by the clock, not by the time awake.",
		set: one("codex", 100, 150, "A"),
		at:  map[int]func(*world){110: func(w *world) { w.sleep(120) }},
		right: func(w *world) string {
			if w.first("start 2 of A") > stamp(308) {
				return "it went on only at " + w.first("start 2 of A")
			}
			return wants("says yes", 0)(w)
		},
	},
	{
		name: "the clock is set 3 hours ahead", about: "The reset seems to have passed. Looks find the limit still there, and no task is started for nothing.",
		set:   one("codex", 100, 150, "A"),
		at:    map[int]func(*world){150: func(w *world) { w.set = 180 }},
		right: wants("is refused", 1, "A ends", 1, "says yes", 0),
	},
	{
		name: "the clock is set 3 hours back", about: "By the wall clock the reset is 3 hours further away. The other clock still knows the true moment.",
		set: one("codex", 100, 150, "A"),
		at:  map[int]func(*world){150: func(w *world) { w.set = -180 }},
		right: func(w *world) string {
			if w.first("start 2 of A") > stamp(308) {
				return "it went on only at " + w.first("start 2 of A")
			}
			return wants("says yes", 0)(w)
		},
	},
	{
		name: "a wrong clock is put right", about: "The clock was 3 hours slow when the limit came. Then it is corrected.",
		set: func(w *world) { one("codex", 100, 150, "A")(w); w.set = -180 },
		at:  map[int]func(*world){150: func(w *world) { w.set = 0 }},
		right: func(w *world) string {
			if w.first("start 2 of A") > stamp(308) {
				return "it went on only at " + w.first("start 2 of A")
			}
			return ""
		},
	},
	{
		name: "the window closes while a task waits", about: "Nothing runs without a window. The next one asks once, and then goes on.",
		set:   one("codex", 100, 150, "A"),
		at:    map[int]func(*world){200: func(w *world) { w.close(300) }},
		looks: 600, right: wants("the window opens again", 1, "says go on", 1, "A ends", 1, "start 2 of A", 1),
	},
	{
		name: "killed just before a start", about: "The start is in the book but was never sent. After a yes the task is sent, with a word that it may have it already.",
		set:   func(w *world) { one("codex", 300, 50, "A")(w); w.die = 1 },
		looks: 700, right: wants("unsure: true", 1, "A ends", 1),
	},
	{
		name: "killed just after a start", about: "The tool had it, but nobody heard that. It looks the same as the case before, and ends the same way.",
		set:   func(w *world) { one("codex", 300, 50, "A")(w); w.die = 2 },
		looks: 700, right: wants("unsure: true", 1, "A ends", 1),
	},
	{
		name: "killed before an end was saved", about: "The task was done, but the book does not know. After a yes it is asked to go on, and says that it is done.",
		set:   func(w *world) { one("codex", 300, 50, "A")(w); w.die = 3 },
		looks: 700, right: wants("go on: true", 1, "report:", 1),
	},
	{
		name: "a weekly limit", about: "The reset is 3 days away. The person is asked once if the tasks should wait for it.",
		set: func(w *world) {
			one("codex", 300, 100, "A", "B")(w)
			w.plans["codex"].most, w.plans["codex"].weekly = 120, 3*dayLen
		},
		looks: 600, right: wants("more than a day", 1, "ends", 2, "report:", 1),
	},
	{
		name: "a task for six windows", about: "It goes on three times by itself. Then the person is asked if it still makes sense.",
		set:   one("codex", 50, 290, "A"),
		looks: dayLen, right: wants("three times", 1, "A ends", 1),
	},
	{
		name: "a chain", about: "C waits for B, and B for A, which is cut off by a limit. The order stays.",
		set: func(w *world) {
			w.plan("claude", 300)
			w.plan("codex", 40)
			w.add(Task{ID: "A", Plans: []string{"codex"}, Group: "g"}, 60)
			w.add(Task{ID: "B", Plans: []string{"claude"}, After: []string{"A"}, Group: "g"}, 10)
			w.add(Task{ID: "C", Plans: []string{"claude"}, After: []string{"A", "B"}, Group: "g"}, 10)
		},
		right: func(w *world) string {
			if !(w.first("A ends") <= w.first("start 1 of B") && w.first("B ends") <= w.first("start 1 of C")) {
				return "the order is wrong"
			}
			return wants("report:", 1)(w)
		},
	},
	{
		name: "the first of a chain fails", about: "B needs A. A fails, so B asks. The report about A does not wait for that.",
		set: func(w *world) {
			w.plan("claude", 300)
			w.add(Task{ID: "A", Plans: []string{"claude"}, Group: "g"}, 30)
			w.add(Task{ID: "B", Plans: []string{"claude"}, After: []string{"A"}, Group: "g"}, 10)
			w.truth["A"].fails = true
		},
		looks: 200, right: wants("A did not get done", 1, "report:", 2, "ends", 2),
	},
	{
		name: "the first of a chain fails and is mended", about: "The person lets A go on. B then waits for it again, without another question.",
		set: func(w *world) {
			w.plan("claude", 300)
			w.add(Task{ID: "A", Plans: []string{"claude"}, Group: "g"}, 30)
			w.add(Task{ID: "B", Plans: []string{"claude"}, After: []string{"A"}, Group: "g"}, 10)
			w.truth["A"].fails = true
		},
		at:    map[int]func(*world){100: func(w *world) { w.b.GoOn("A") }},
		looks: 500, right: wants("lets B go on", 0, "report:", 2, "ends", 3),
	},
	{
		name: "reports that belong together", about: "Four tasks of two plans, one of them cut off by a limit. The orchestrator gets one report and not four.",
		set: func(w *world) {
			w.plan("claude", 300)
			w.plan("codex", 60)
			for i, p := range []string{"claude", "codex", "claude", "codex"} {
				w.add(Task{ID: string(rune('A' + i)), Plans: []string{p}, Group: "g"}, 40)
			}
		},
		right: wants("report:", 1, "ends", 4),
	},
	{
		name: "the orchestrator is at its own limit", about: "Two groups end while its plan is used up. After the reset it gets both in one message.",
		set: func(w *world) {
			w.plan("claude", 20)
			w.plan("codex", 300)
			w.add(Task{ID: "X", Plans: []string{"claude"}, Group: "x"}, 25)
			w.add(Task{ID: "A", Plans: []string{"codex"}, Group: "g"}, 40)
			w.add(Task{ID: "B", Plans: []string{"codex"}, Group: "h"}, 90)
		},
		right: wants("report: A, B", 1, "report:", 2, "orchestrator is refused", 0),
	},
	{
		name: "the first try fails for another reason", about: "A tries after the reset and breaks at once. B takes over the try, and nothing waits for ever.",
		set: func(w *world) {
			one("codex", 100, 80, "A", "B")(w)
		},
		at:    map[int]func(*world){200: func(w *world) { w.truth["A"].fails, w.truth["A"].left = true, 1 }},
		looks: 2000, right: wants("B ends", 1),
	},
	{
		name: "the person stops a task that waits", about: "It does not go on after the reset. The other one does.",
		set:   one("codex", 100, 80, "A", "B"),
		at:    map[int]func(*world){200: func(w *world) { w.stop("A") }},
		right: wants("start 2 of A", 0, "B ends", 1, "report:", 1),
	},
	{
		name: "each refusal names a time a little later", about: "The tool always says that the limit ends in 10 minutes, for 9 hours. That ends in a question too, and not in a try every few minutes.",
		set: func(w *world) {
			one("codex", 100, 150, "A")(w)
			w.plans["codex"].soon = 10
			w.plans["codex"].reset = hour(9, 0)
		},
		looks: hour(10, 0), right: wants("is refused", 1, "when it should have", 1, "A ends", 1),
	},
	{
		name: "a prompt that was refused and forgotten", about: "B is refused before the model has said a word, and its tool drops the prompt. So B gets its whole task again, and is told that it may have it already.",
		set: func(w *world) {
			one("codex", 100, 100, "A")(w)
			w.add(Task{ID: "B", Plans: []string{"codex"}, After: []string{"A"}, Group: "g"}, 20)
			w.truth["B"].forgets = true
			w.plans["codex"].stale = 0
		},
		at:    map[int]func(*world){50: func(w *world) { w.b.gate("codex").Asks = "" }},
		right: wants("start 2 of B (go on: false, unsure: true)", 1, "ends", 2),
	},
	{
		name: "a failed task goes on while its report is on the way", about: "A fails, and the report goes out. In the same minute the person lets A go on. Its real end is reported too.",
		set: func(w *world) {
			one("codex", 300, 50, "A")(w)
			w.truth["A"].fails = true
		},
		at:    map[int]func(*world){49: again, 50: again, 51: again, 52: again, 53: again, 54: again},
		right: wants("report: A", 2),
	},
	{
		name: "stopped, let go on, and then an old message", about: "The end of the stopped turn arrives when the next one works already. It counts for nothing.",
		set: one("codex", 300, 50, "A"),
		at: map[int]func(*world){20: func(w *world) {
			w.stop("A")
			w.news = []event{{w.now + 2, func() { w.b.Ended("A", 1, "") }}}
			w.letsGoOn("A")
		}},
		right: wants("start 2 of A", 1, "A ends", 1),
	},
	{
		name: "the first try hangs", about: "A tries after the reset and never says a word. After an hour the person is asked, and B may try.",
		set:   one("codex", 100, 80, "A", "B"),
		at:    map[int]func(*world){307: func(w *world) { w.truth["A"].run.hangs = true }},
		looks: 400, right: wants("no answer for an hour", 1, "ends", 2),
	},
	{
		name: "a look that never gets an answer", about: "After five minutes it counts as failed, and Border-line looks again.",
		set:   one("codex", 100, 150, "A"),
		at:    map[int]func(*world){200: func(w *world) { w.plans["codex"].mute = 1 }},
		right: wants("says yes", 0, "A ends", 1),
	},
	{
		name: "the limit of one model", about: "The Opus limit is used up for 3 days. O waits for it after a yes, and S goes on with another model.",
		set: func(w *world) {
			w.b.Lead = "codex"
			w.plan("codex", 300)
			w.plan("claude", 300)
			s := w.plan("claude opus", 300)
			s.most, s.weekly = 20, 3*dayLen
			w.add(Task{ID: "O", Plans: []string{"claude", "claude opus"}, Group: "g"}, 30)
			w.add(Task{ID: "P", Plans: []string{"claude", "claude opus"}, After: []string{"O"}, Group: "g"}, 10)
			w.add(Task{ID: "S", Plans: []string{"claude"}, Group: "h"}, 60)
		},
		looks: 200, right: wants("start 1 of S", 1, "is refused", 1, "ends", 3, "more than a day", 1),
	},
	{
		name: "the whole plan is full, and only the model has room", about: "Credits pay for Claude. O uses Opus, whose own limit is free. It waits all the same.",
		set: func(w *world) {
			w.b.Lead = "codex"
			w.plan("codex", 300)
			w.plan("claude", 100).credits = true
			w.plan("claude opus", 300)
			w.add(Task{ID: "S", Plans: []string{"claude"}, Group: "g"}, 120)
			w.add(Task{ID: "O", Plans: []string{"claude", "claude opus"}, After: []string{"S"}, Group: "g"}, 30)
		},
		right: func(w *world) string {
			if w.first("start 1 of O") < stamp(300) {
				return "O started on credits"
			}
			return wants("ends", 2)(w)
		},
	},
	{
		name: "the plan was full before Border-line opened", about: "Credits are on. The first look finds that out, so nothing starts for money.",
		set: func(w *world) {
			one("claude", 100, 30, "A")(w)
			s := w.plans["claude"]
			s.credits, s.used, s.reset = true, 100, 200
		},
		right: func(w *world) string {
			if w.first("start 1 of A") < stamp(200) {
				return "A started on credits"
			}
			return wants("A ends", 1)(w)
		},
	},
	{
		name: "a night of short sleeps", about: "The laptop wakes for a minute every 25 minutes, and the reset falls into that. The sleeps add up, so the person is asked.",
		set: one("codex", 100, 150, "A"),
		at: map[int]func(*world){
			200: func(w *world) { w.sleep(25) }, 227: func(w *world) { w.sleep(25) }, 254: func(w *world) { w.sleep(25) },
			281: func(w *world) { w.sleep(25) }, 308: func(w *world) { w.sleep(25) },
		},
		looks: 700, right: wants("while the computer was asleep", 1, "A ends", 1),
	},
	{
		name: "cut off goes before new", about: "A and B are cut off. During the wait D becomes ready, which was made before them, and Y takes one of the three places. After the reset A and B go first.",
		set: func(w *world) {
			w.plan("claude", 900)
			w.plan("codex", 60)
			w.add(Task{ID: "X", Plans: []string{"claude"}, Group: "x"}, 100)
			w.add(Task{ID: "D", Plans: []string{"codex"}, After: []string{"X"}, Group: "g"}, 5)
			w.add(Task{ID: "Y", Plans: []string{"claude"}, After: []string{"X"}, Group: "y"}, 500)
			for _, id := range []string{"A", "B"} {
				w.add(Task{ID: id, Plans: []string{"codex"}, Group: "g"}, 40)
			}
		},
		right: func(w *world) string {
			if w.first("start 1 of D") <= w.first("start 2 of B") {
				return "D did not wait for B"
			}
			return wants("ends", 5)(w)
		},
	},
	{
		name: "a task fails at once", about: "Its tool ends before the model says a word, and drops the task. The person lets it go on. It gets the whole task again, and is told that it may have it already.",
		set: func(w *world) {
			one("codex", 300, 30, "A")(w)
			w.truth["A"].early, w.truth["A"].forgets = true, true
		},
		at:    map[int]func(*world){4: func(w *world) { w.letsGoOn("A") }},
		right: wants("fails before the model", 1, "start 2 of A (go on: false, unsure: true)", 1, "A ends", 1),
	},
	{
		name: "nobody can say if the plan is free", about: "The first look brings an error, credits are on and the plan is used up. The person is asked and told that it can cost money. Here the answer is no, so A waits.",
		set: func(w *world) {
			one("claude", 100, 30, "A")(w)
			s := w.plans["claude"]
			s.credits, s.used, s.reset, s.errors = true, 100, 200, 1
		},
		until: 190, right: func(w *world) string {
			if g := w.b.gate("claude"); !strings.Contains(g.question(), "can cost credits") {
				return "the person was not asked"
			}
			return wants("start", 0)(w)
		},
	},
	{
		name: "the first try is held back by its model", about: "O uses Opus, S does not. After the reset O may try first, but there is no free place. Meanwhile Opus is used up in another program. So the try goes to S.",
		set: func(w *world) {
			w.b.Lead = "codex"
			w.plan("codex", 900)
			w.plan("claude", 90)
			w.plan("claude opus", 300)
			w.plan("other", 900)
			for _, id := range []string{"O", "S"} {
				p := []string{"claude"}
				if id == "O" {
					p = append(p, "claude opus")
				}
				w.add(Task{ID: id, Plans: p, Group: "g"}, 60)
			}
			w.add(Task{ID: "X", Plans: []string{"other"}, Group: "x"}, 500)
			for _, id := range []string{"Y", "Z"} {
				w.add(Task{ID: id, Plans: []string{"other"}, Group: "x"}, 310)
			}
		},
		at: map[int]func(*world){320: func(w *world) {
			w.plans["claude opus"].used, w.plans["claude opus"].reset = 300, 1200
			w.b.Spent("claude opus", true, false, 1200, w.clock())
		}},
		right: func(w *world) string {
			if w.first("start 2 of S") > w.first("start 2 of O") {
				return "S waited for O"
			}
			return wants("says yes", 0, "ends", 5)(w)
		},
	},
	{
		name: "always a new time", about: "For 2 days the tool says at each look that the limit ends in 90 minutes. After six rounds the person is asked.",
		set: func(w *world) {
			one("codex", 100, 150, "A")(w)
			s := w.plans["codex"]
			s.soon, s.reset = 90, 2*dayLen
		},
		looks: 2 * dayLen, right: wants("when it should have", 1, "A ends", 1),
	},
	{
		name: "a report gets no answer", about: "The orchestrator never answers. After an hour the person is asked, and the report goes out again and says so. B ends in between and goes along.",
		set: func(w *world) {
			one("codex", 900, 20, "A")(w)
			w.add(Task{ID: "B", Plans: []string{"codex"}, Group: "h"}, 60)
			w.deaf = true
		},
		looks: 200, right: wants("did not take the report", 1, "report:", 2, "report: A, B", 1),
	},
	{
		name: "a report fails", about: "It ends with an error that is no limit. The person is asked, and it goes out again.",
		set: func(w *world) {
			one("codex", 900, 20, "A")(w)
			w.cutOff = true
		},
		looks: 200, right: wants("did not take the report", 1, "report:", 2),
	},
	{
		name: "a question that is out of date", about: "A is refused without a time, so Border-line wants to ask. Before the person looks, B is refused too, with a time. Then the question is gone, and both go on after the reset.",
		set: func(w *world) {
			one("codex", 100, 80, "A", "B")(w)
			w.plans["codex"].silent = true
		},
		at: map[int]func(*world){
			50: func(w *world) { w.truth["B"].run.hangs = true },
			130: func(w *world) {
				w.truth["B"].run.hangs, w.plans["codex"].silent = false, false
				if w.b.gate("codex").Asks != asksTime {
					w.breaks("nobody was asked")
				}
			},
		},
		looks: 400, right: wants("says yes", 0, "ends", 2),
	},
	{
		name: "two reports, because the limit lasts for days", about: "A is done, B and its weekly limit take 3 more days. A is reported now and B later.",
		set: func(w *world) {
			one("codex", 300, 40, "A")(w)
			w.add(Task{ID: "B", Plans: []string{"codex"}, Group: "g"}, 100)
			w.plans["codex"].most, w.plans["codex"].weekly = 100, 3*dayLen
		},
		looks: 600, right: wants("more than a day", 1, "report: A", 1, "report: B", 1),
	},
}

// play runs one case. broken names the rule that is switched off.
func (c oddCase) play(off string) *world {
	w := newWorld(rand.New(rand.NewPCG(1, 7)), off)
	w.loud, w.kind = true, true
	c.set(w)
	for w.now < 30*dayLen && (c.until == 0 || w.now < c.until) && w.broken == "" && !w.finished() {
		if f := c.at[w.now]; f != nil {
			f(w)
		}
		w.minute()
		if c.looks > 0 && w.now%c.looks == 0 {
			w.person()
		}
	}
	switch {
	case w.broken != "":
	case c.until == 0 && !w.finished():
		w.broken = "a task is lost: it never came to an end"
	default:
		w.broken = c.right(w)
	}
	return w
}

// chance plays a random world. Everything odd can happen in it, also at once.
func chance(seed uint64, off string) *world {
	r := rand.New(rand.NewPCG(seed, 42))
	w := newWorld(r, off)
	yes := func(n int) bool { return r.IntN(n) == 0 }
	names := []string{"claude", "claude opus", "codex"}
	uses := [][]string{{"claude"}, {"claude", "claude opus"}, {"codex"}}
	for _, n := range names {
		s := w.plan(n, 30+r.IntN(270))
		if yes(3) {
			s.most, s.weekly = s.size+r.IntN(4*s.size), r.IntN(7*dayLen)
		}
		if yes(3) {
			s.says = r.IntN(130) - 120
		}
		s.silent, s.credits, s.clear = yes(12), yes(4), n == "codex"
		s.lag = r.IntN(4) * r.IntN(150)
		if yes(6) { // it was used elsewhere before
			s.used, s.reset = s.size, 1+r.IntN(300)
		}
	}
	for i := range 1 + r.IntN(9) {
		t := Task{ID: fmt.Sprintf("t%d", i+1), Plans: uses[r.IntN(3)], Group: fmt.Sprintf("g%d", r.IntN(3))}
		for j := range i {
			if yes(5) {
				t.After = append(t.After, fmt.Sprintf("t%d", j+1))
			}
		}
		w.add(t, 1+r.IntN(400))
		w.truth[t.ID].fails, w.truth[t.ID].forgets = yes(10), yes(3)
	}
	for w.now < 600*dayLen && w.broken == "" && !w.finished() {
		if w.closed < 0 && w.now >= w.asleep && w.now < 60*dayLen { // after that it has to come to an end
			switch r.IntN(2000) {
			case 0, 1:
				w.sleep(1 + r.IntN(700))
			case 2:
				w.set = r.IntN(800) - 400
			case 3:
				w.set = 0
			case 4:
				w.close(1 + r.IntN(900))
			case 5, 6, 7:
				w.die = 1 + r.IntN(3)
			case 8:
				w.stop(w.b.Tasks[r.IntN(len(w.b.Tasks))].ID)
			case 9:
				n := names[r.IntN(3)]
				w.plans[n].lifted = w.now
				w.plans[n].pass(w.now)
				w.b.Spent(n, false, w.plans[n].credits, noTime, w.clock())
			case 10, 11, 12:
				if t := w.b.Tasks[r.IntN(len(w.b.Tasks))]; t.State == Failed || t.State == Stopped {
					w.note("the person lets %s go on after all", t.ID)
					w.letsGoOn(t.ID)
				}
			}
		}
		w.minute()
		if yes(240) {
			w.person()
		}
	}
	if w.broken == "" && !w.finished() {
		w.broken = "a task is lost: it never came to an end"
	}
	return w
}

func chanceLoud(seed uint64, off string) *world {
	loud = true
	defer func() { loud = false }()
	return chance(seed, off)
}
