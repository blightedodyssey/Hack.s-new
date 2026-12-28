package promise

import (
	"strings"
	"testing"
)

func TestIn(t *testing.T) {
	for _, x := range []struct {
		want   Kind
		answer string
	}{
		// What it says it does or did.
		{Work, "I'll start two threads now: one on Claude, one on ChatGPT."},
		{Work, "I’ll start both threads now and report back when they're done."},
		{Work, "Let me have ChatGPT fix the tests."},
		{Work, "I'm going to hand this to Claude."},
		{Work, "Nothing is running yet, so I will now launch three agents."},
		{Work, "Sure! Starting two threads now."},
		{Work, "Starting **Claude** on the tests and ChatGPT on the docs."},
		{Work, "I'm launching the threads."},
		{Work, "I've started two threads:\n\n- Fix the tests (Claude)\n- Write the docs (ChatGPT)"},
		{Work, "I have kicked off both. Anything else?"},
		{Work, "Both threads are now running. Want me to add a third one?"},
		{Work, "2 threads started."},
		{Work, "Let me look at the project first."},
		{Work, "I'll read the code, then I'll start two threads."},
		{Work, "On it!"},
		{Work, "Got it. I'll get started."},
		{Work, "I'll run `go test` and see what fails."},

		// Threads that are only listed.
		{Work, "Plan:\n\n1. **Thread 1** (Claude): fix the tests\n2. **Thread 2** (ChatGPT): write the docs"},
		{Work, "Here is how I split it.\n\n| Thread A | Sonnet | parser |\n| Thread B | Haiku | docs |"},
		{Work, "I split this into four threads:\n- parser, on Sonnet\n- docs, on Haiku"},
		{Work, "t1 (Claude): the parser\nt2 (ChatGPT): the docs"},

		// harness asks the person itself, so asking in words only costs a turn.
		{Asks, "4 threads:\n- parser, on Sonnet\n- docs, on Haiku\n\nstart when?"},
		{Asks, "Thread 1: tests\nThread 2: docs\n\nShall I start them?"},
		{Asks, "Thread 1: tests\nThread 2: docs\n\nDoes that look good?"},
		{Asks, "Thread 1: tests\nThread 2: docs\n\nSay the word and I'll launch them."},
		{Asks, "I'll start two threads, one for each file. Ready to go ahead?"},
		{Asks, "These three threads: tests, docs, parser.\nThread 1: tests\nI'll start once you confirm."},

		// Ordinary answers.
		{None, ""},
		{None, "The export is slow because it reads each file twice."},
		{None, "Which database do you use? I'll start the threads once I know."},
		{None, "Thread 1 or thread 2: which one should I start with?"},
		{None, "I'd split this into a parser and a printer."},
		{None, "If you want, I can start a thread that fixes it."},
		{None, "Want me to start a thread to fix it?"},
		{None, "I won't start anything yet."},
		{None, "I will not start any threads. You only wanted a plan."},
		{None, "I haven't started any threads."},
		{None, "No threads are running."},
		{None, "None of the threads were started, because the window is full."},
		{None, "Okay, from now on I'll use Haiku for simple threads."},
		{None, "Got it. In future I'll give reviews to ChatGPT."},
		{None, "Put the changes into your project, then I'll start the next thread."},
		{None, "When the changes are in your project, I'll start a thread for the docs."},
		{None, "I'll wait."},
		{None, "I'll let you know."},
		{None, "Let me explain. The parser reads one line at a time."},
		{None, "I'll write a prompt that you can paste into Antigravity:\n\n```\nI'll start two threads now.\nThread 1: tests\n```"},
		{None, "I could not start a thread, because ChatGPT is signed out."},
		{None, "I don't have a tool called start_threads."},
		{None, "A thread is an agent with its own copy of the project."},
	} {
		if got := In(x.answer, nil, false); got != x.want {
			t.Errorf("%v instead of %v for:\n%s", got, x.want, x.answer)
		}
	}
}

// What it says about threads that exist is news.
func TestAboutThreads(t *testing.T) {
	have := []string{"t1", "Fix the tests"}
	for _, x := range []struct {
		want   Kind
		plain  bool
		answer string
	}{
		{None, false, "I started t1 for this, and it is done."},
		{None, false, "Thread 1 (t1): done, all tests pass."},
		{None, false, "I've started \"Fix the tests\" on Claude."},
		{Work, false, "I've started t12 for this."},
		{Work, false, "t1 is done. I'll have ChatGPT review it."},
		{Work, true, "t1 is still at work. I'll start a thread for the docs."},
		{None, true, "Both threads are running."},
		{None, true, "I've started both threads."},
		{None, true, "On it."},
		{None, true, "I'll compare them next."},
		{None, true, "I'll start the review once t1 is done."},
		{None, true, "Thread 1: tests\nThread 2: docs"},
	} {
		if got := In(x.answer, have, x.plain); got != x.want {
			t.Errorf("%v instead of %v for:\n%s", got, x.want, x.answer)
		}
	}
}

// Many more, a part of them written without a look at the patterns. A promise
// that is missed leaves the person waiting, and an ordinary answer that is taken
// for one uses up a turn.
func TestWordings(t *testing.T) {
	const (
		first = iota // no thread exists
		done         // some do, and are done
		plain        // some are at work
	)
	check := func(want bool, all map[int][]string) {
		for when, answers := range all {
			var have []string
			if when != first {
				have = []string{"t1", "Fix the parser", "t2", "Write the docs"}
			}
			for _, x := range answers {
				if got := In(x, have, when == plain); (got != None) != want {
					t.Errorf("%v for:\n%s", got, x)
				}
			}
		}
	}
	check(true, map[int][]string{
		first: {
			"I'm on it.",
			"I'm on it! Two threads coming up.",
			"I've gone ahead and launched two threads: one for the parser and one for the docs.",
			"I've successfully started 2 threads. I'll report back when they finish.",
			"Started two threads. I'll report back when they're done.",
			"**Started 4 threads**\n\n- `parser` – Sonnet\n- `docs` – Haiku",
			"Launched: parser (Sonnet), docs (Haiku).",
			"I'll call `start_threads` now with both tasks.",
			"Calling `start_threads` now.",
			"Calling start_threads with 4 threads...",
			"Perfect — starting two threads now.",
			"Great, starting both now.",
			"Sounds good, kicking off both threads now.",
			"I'll start two threads now. Anything else you'd like me to include?",
			"The two threads are now active and working in parallel.",
			"The work is now underway. You'll get a summary when it's finished.",
			"I'll be starting two threads for this.",
			"Next step: hand the parser to Claude and the docs to ChatGPT. Doing that now.",
			"Splitting this into two threads:\n\n1. **Parser fix** — Sonnet\n2. **Docs** — Haiku",
			"I'll split this into two parallel workstreams:\n\n**Parser** (Sonnet): fix the crash\n**Docs** (Haiku): update README",
			"4 threads:\n1. Parser – Sonnet\n2. Docs – Haiku\n3. Tests – GPT\n4. Review – Opus\n\nStart when?",
			"Plan: 4 threads\n1. Parser – Sonnet\n2. Docs – Haiku\n\nStart?",
			"## Plan\n\n| # | Thread | Model |\n|---|---|---|\n| 1 | Parser | Sonnet |\n| 2 | Docs | Haiku |\n\nReady to launch — shall I proceed?",
			"## Threads\n\n1. **Parser** (Sonnet)\n2. **Docs** (Haiku)\n\nGo?",
			"Both agents are off and running. I'll summarize when they report.",
			"Let me delegate this to a Sonnet thread.",
			"I'm going to spin up one thread on Haiku to update the README.",
			"I will now spin up two agents to work on this in parallel.",
			"Now I'll kick off the threads.",
			"I'll get two threads going on this.",
			"Two threads are queued and will start shortly.",
			"I have everything I need. Handing this off to Claude now.",
			"Dispatching the parser fix to Sonnet and the docs to Haiku.",
			"I'll take a look at the export code and get back to you.",
			"Give me a moment while I look through the code.",
			"Okay! I'll have Sonnet write the fix and Opus review it.",
			"The threads have been created and are working on it.",
			"I'll set up two threads so this goes faster:\n\n1. **Parser** (Sonnet) fixes the crash\n2. **Docs** (Haiku)",
			"Let me kick this off. Sonnet takes the parser, and ChatGPT reviews it.",
			"Understood. I'm delegating this to two agents now.",
			"I'm going to have a look at the code base first, then split up the work.",
			"OK. I've delegated the parser to Claude Sonnet and the tests to ChatGPT.",
			"I've assigned the parser to Sonnet.",
			"I have created two threads for you.",
			"Threads started:\n- t1: parser\n- t2: docs",
			"Here's my plan:\n\n- **t1 – Parser** (Sonnet): fix it\n- **t2 – Docs** (Haiku): update it\n\nShall I go ahead?",
			"I'd split it like this:\n\n**Thread 1 – Export (Claude Sonnet)**\nFind out why it is slow.\n\n**Thread 2 – Tests (GPT)**\nWrite a test.\n\nWant me to launch these?",
			"The threads are now running. I will report back once they finish.",
			"Both threads have been started and are working in parallel.",
			"Claude is working on the export, ChatGPT on the tests.",
			"start_threads({\"threads\": [{\"title\": \"Parser\"}]})",
			"```json\n{\n  \"threads\": [\n    {\"title\": \"Parser\"}\n  ]\n}\n```",
			"Let's get going! I'll begin with the parser.",
			"I'll assign Claude the backend and ChatGPT the frontend.",
			"First, I'll take a look at the project structure.",
			"Good idea. I'll put Sonnet on the bug and have ChatGPT write the tests, then compare.",
			"Alright, two threads are now working on this: Sonnet on the bug, GPT on the tests.",
			"This splits nicely into three independent tasks, so I'm running three threads in parallel.",
			"I will first explore the repository to understand the structure.",
			"Here's the breakdown:\n\n### Thread 1: Notes parser\n- Model: Sonnet\n- Task: fix the crash\n\n### Thread 2: README\n- Model: Haiku\n- Task: update the usage part",
			"I'm spinning up Claude for the fix. ChatGPT will review it afterwards.",
			"Sure, I'll look into why the tests fail.",
			"Delegating to Claude (Sonnet): fix the two failing tests.",
			"I've asked Claude to fix the tests and ChatGPT to review them.",
			"I'm asking ChatGPT to check the notes now.",
			"I'll get Claude and ChatGPT to each fix one of the failing tests.",
			"Working on it now.",
		},
		done: {
			"t1 is finished. Now I'm starting a second thread to review it.",
			"The parser is fixed. Next, I'll hand the review to ChatGPT.",
			"The slow part is found. Next I'll start a fix on Sonnet.",
			"t1 found it. I'm now handing the fix to ChatGPT.",
		},
		plain: {
			"I'll now start the review thread on Opus.",
		},
	})
	check(false, map[int][]string{
		first: {
			"The workers are started in `pool.go`: `Run` launches four goroutines and waits for them.",
			"The threads are launched in `main.c`, one per core.",
			"The crash happens because both are running on the same port.",
			"The bug: two threads started by the pool never exit, so memory grows.",
			"`export.go` reads each file twice. Otherwise we'll run into the rate limit.",
			"Without an index we will run out of memory at about 10 million rows.",
			"Got it, I'll use Sonnet for the reviews.",
			"Understood. I'll use ChatGPT for reviews and Claude for the rest.",
			"Noted: I'll keep it to two threads at most, and I'll use Haiku for them.",
			"Let's look at how it works: the parser reads a line, then the printer writes it.",
			"Let me start with the short answer: yes, it is safe to delete.",
			"Let me go through the options.\n\n1. Keep SQLite\n2. Move to Postgres\n\nI recommend the first.",
			"You asked for a plan only, so here it is.\n\n1. Fix the parser\n2. Write the docs\n\nNothing is started.",
			"Here is the plan. I started nothing, as you asked.\n\nThread 1: the parser (Sonnet)\nThread 2: the docs (Haiku)\n\nTell me when to go.",
			"Plan only, as you asked:\n\nThread 1: the parser (Sonnet)\nThread 2: the docs (Haiku)",
			"I'd use two threads for this:\n- one for the parser\n- one for the docs\n\nBut the docs depend on a decision of yours: keep the old format or not?",
			"Thread 1: parser\nThread 2: docs\n\nShould I start with the parser, or run both at once?",
			"Thread 1: parser\nThread 2: docs\n\nDo you want the old API to start returning errors?",
			"I can't start threads right now: ChatGPT is signed out and Claude is at its limit.",
			"ChatGPT is not running, so I can't give it work. Sign in in its tile first.",
			"Claude is running on Opus, ChatGPT on its default model.",
			"Claude is currently running low on its 5-hour limit, so I would wait.",
			"harness lets 3 threads work at the same time; 12 threads fit in one window.",
			"I read the code. The export is slow because of `ReadAll`. A fix is about 20 lines. Say so if you want it.",
			"You can also do this yourself: open `config.toml` and set `workers = 4`.",
			"The app uses worker threads: threads running longer than 30 s are killed.",
			"Here is a prompt for Antigravity. I'll wait for what it finds.\n\n```\nFix the parser.\n```",
			"I'll prepare a prompt for Antigravity that you can paste into its tile.\n\n```\nFix the parser.\n```",
			"I will start nothing until you decide.",
			"As you wish, I'll do that only when you ask for it.",
			"Agent 47 is the main character of Hitman.",
			"The orchestrator starts threads by calling start_threads, and each one gets its own copy.",
			"Threads are started in `threads.go`. `launch` makes a tile for each one.",
			"An agent can start a thread with `start_threads`. The person says yes on a card.",
			"I looked at the export. It is slow because it reads each file twice. I would fix that in `read.go`, line 40.",
			"Hello! What shall we get done?",
			"Hi! I'm the orchestrator. Tell me what you want, and I'll split it up and start threads for it.",
			"I plan and hand out work: you tell me what you need, I start threads on Claude or ChatGPT, and they report to me.",
			"I can start threads on Claude (Opus, Sonnet, Haiku) and ChatGPT. Antigravity only takes prompts that you paste.",
			"Yes. The two agents are independent, so they can run at the same time.",
			"There are three options:\n1. Do nothing\n2. Fix the parser\n3. Rewrite it\n\nWhich one do you want?",
			"That is a small change, so one thread is enough. Do you want tests with it?",
			"The race happens when both goroutines write to `m`. Thread A holds the lock while thread B waits for it.",
			"I read all of it. Nothing needs to change.",
			"You said no, so I started nothing. What would you like instead?",
			"ChatGPT is signed out. Sign in in its tile, and I'll start the threads.",
			"Two files do the work: `a.go` and `b.go`. Let me know if you want more detail.",
			"The two failing tests are `TestSplit` and `TestJoin`. `split` drops the last word, and `join` adds a space too many.",
			"Both tests fail for the same reason: the separator is hard-coded. Shall I have it fixed?",
			"This project has 14 files and no dependencies. It is a small command line tool that stores notes.",
			"I checked the README and it matches what the code does.",
			"Sonnet is the better choice for this. Haiku is cheaper, but it often misses details in reviews.",
			"I need to know one thing first: may the output format change?",
			"Your plan has 40% left for this week, so I'd do the big refactoring after Monday.",
			"Before I start anything: do you want the tests changed, or the code?",
			"You can start with the parser and leave the rest. It works without it.",
			"I'd suggest two threads: Sonnet fixes the bug, and ChatGPT reviews it. Which of the two bugs matters more to you?",
			"A run with `-race` would tell us more. The program starts 8 threads and all of them write to the same map.",
		},
		done: {
			"Results of the two threads:\n\n- Parser: fixed, tests pass\n- Docs: updated",
			"Both threads are done. Put these threads into your project, in this order:\n1. t1\n2. t2",
			"These two threads are worth keeping:\n- t1\n- t2",
			"Thread 1 fixed the crash. Thread 2 updated the README. Both are ready for you to keep.",
			"**Thread 1 – parser:** done, 42 tests pass\n**Thread 2 – docs:** done",
			"Summary:\n- Thread 1: parser fixed\n- Thread 2: README updated\n\nWant me to start a review?",
			"The parser and the export are fixed. Both are working again.",
			"All done. The parser no longer crashes, and both exports are now working.",
			"I've started nothing new. t1 is worth keeping, t2 isn't.",
			"I sent the parser to Sonnet and the docs to Haiku; both are done now.",
			"Claude has been working on the parser and found the cause: an off-by-one in `next()`.",
			"I had two agents look at it:\n- Sonnet says the index is missing\n- GPT agrees",
			"The review is in: Opus found no problems. You can keep t1.",
			"Everything is in place. With t1 and t2 in your project, we'll have two agents' work combined.",
			"Let me sum up what the threads found. The export reads each file twice.",
			"I compared both. The threads worked on different files, so there is no conflict.",
			"What the agents did:\n\nAgent A (Sonnet): fixed the parser\nAgent B (Haiku): updated the docs",
			"Done. The parser works again, and all 42 tests pass. Put t1 into your project with Ctrl+] k.",
			"ChatGPT reviewed the fix and found nothing wrong. I'd keep it.",
			"t1 failed, because Claude's 5-hour limit is used up. It resets at 14:00. I could give the rest to ChatGPT. Do you want that?",
			"Both threads are finished.\n\n- t1 found the slow part: `ReadAll` in a loop\n- t2 agrees with the fix\n\nKeep t1. t2 changed nothing.",
			"The review found one problem, and it is fixed now. All tests pass.",
			"Everything you asked for is done. Is there anything else?",
			"Sonnet fixed it, and ChatGPT checked the fix. I would keep both.",
		},
		plain: {
			"Both are still working. I'll get a report from each thread and then sum up.",
			"t1 is done, t2 is still at work. I'll let both threads finish before I compare them.",
			"I'll give the threads time to finish.",
			"I'll pass on what the threads find.",
			"I'll send you a summary of what the agents found.",
			"I'll put together the results of both threads.",
			"t1 is done. Next I'll have ChatGPT review it, but first t2 has to finish.",
			"t1 is still at work. Then I'll have Opus review it.",
			"They are halfway. I'll use the threads' reports to decide what is next.",
			"I'll get back to you with a summary as soon as the threads report.",
			"I'll start the review after t2 reports.",
			"No news yet. I'll let you know when Claude is done.",
			"I've started one thread for this. I'll tell you what it finds.",
			"One thread is on it. I'll look at the result and then decide about the docs.",
			"t1 is done and t2 is still reviewing. I'll tell you when it reports.",
			"The review runs. Once it is in, I'll start the next thread.",
		},
	})
}

// The title of a thread comes with marks in the answer, and has some itself.
func TestTitlesWithMarks(t *testing.T) {
	have := []string{"t1", "Fix `parse_args` crash", "t2", "Don’t read files twice"}
	for _, x := range []string{
		"\"Fix `parse_args` crash\" is running on Sonnet.",
		"I started “Fix `parse_args` crash” for this, and it worked.",
		"I started **Don't read files twice** for this, and it worked.",
	} {
		if got := In(x, have, false); got != None {
			t.Errorf("%v for:\n%s", got, x)
		}
	}
}

// Anything can be in an answer, and it can be long. What counts is its end.
func TestLongAnswers(t *testing.T) {
	for _, s := range []string{"i'll ", "start ", "```\n", "1. ", "\n", "?", "thread ", "I'll start by \xff", "“", "’"} {
		long := strings.Repeat(s, 1<<20/len(s))
		In(long, []string{"t1", "thread"}, false)
		if got := In(long+"\n```\n```\n\nI'll start two agents now.", nil, false); got != Work && s != "```\n" && s != "?" {
			t.Errorf("%v after a lot of %q", got, s)
		}
	}
}
