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
		busy   bool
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
		{None, true, "I'll compare them next."},
		{None, true, "I'll start the review once t1 is done."},
		{None, true, "Thread 1: tests\nThread 2: docs"},
	} {
		if got := In(x.answer, have, x.busy); got != x.want {
			t.Errorf("%v instead of %v for:\n%s", got, x.want, x.answer)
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
