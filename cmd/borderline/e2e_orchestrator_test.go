package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// start is what a person types so that the stand-in starts threads. The last
// two are the title and the task of each one.
func start(model string, threads ...string) string {
	var list []string
	for i := 0; i < len(threads); i += 2 {
		list = append(list, `{"title":"`+threads[i]+`","task":"`+threads[i+1]+`","model":"`+model+`"}`)
	}
	return `call start_threads {"threads":[` + strings.Join(list, ",") + `]}`
}

// The person asks the orchestrator, says yes to its threads, answers what one
// of them asks, writes to it, and puts what it did into the folder.
func TestOrchestrator(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 58, "orchestrator")
	s.wait("Orchestrator", "What shall we get done?", "Claude Code", "Codex", "Antigravity", "Each agent has its own copy of ~/code/my-app")
	s.wait("only reads and plans", "Orchestrator ›")
	s.say(start("codex", "Change the notes", "edit", "Say hello", "hello from t2"))
	s.wait("Start 2 threads?", "1. Change the notes", "Codex, its default model", "2. Say hello")
	s.answer("y")
	s.wait("Started t1 “Change the notes” on Codex and t2 “Say hello” on Codex")
	s.wait("t1 Change the notes", "t2 Say hello", "t1 needs you", "needs you")
	s.wait("t2 “Say hello” is done", "You said: hello from t2")
	if got := w.read(filepath.Join(w.app, "notes.txt")); got != "one\ntwo\n" {
		t.Fatalf("the notes changed: %q", got)
	}
	// The report of one woke the orchestrator, though the other still waits.
	s.leader("g")
	s.wait("Codex t1 ›", "Make these edits?")
	s.answer("y")
	s.wait("t1 “Change the notes” is done", "done · 1 file")
	s.say("and you?")
	s.wait("You said: and you?")
	s.leader("k")
	s.wait("Put Codex t1's changes into", "Not now")
	s.answer("2")
	s.wait("Put 1 file into")
	if got := w.read(filepath.Join(w.app, "notes.txt")); got == "one\ntwo\n" {
		t.Error("the change did not arrive")
	}
	s.leader("0")
	s.wait("Orchestrator ›")
	s.say(`call read_thread {"thread":"t1"}`)
	s.wait("The person wrote to it directly")
	end := s.quit()
	if !strings.Contains(end, "Open this again with: borderline resume") {
		t.Errorf("the last screen is:\n%s", end)
	}
	w.noneLeft()

	s = w.run(200, 58, "resume")
	s.wait("t1 Change the notes", "t2 Say hello", "not running", "Orchestrator ›")
	s.leader("l")
	s.wait("Threads", "started by the orchestrator")
	s.Press("enter")
	s.gone("started by the orchestrator")
	s.wait("Codex t1 ›")
	s.say("are you back?")
	s.wait("You said: are you back?")
	s.quit()
	w.noneLeft()
}

// An orchestrator that only says it starts something is sent back, first by
// Border-line and then by the person. Either tool can be the orchestrator.
func TestOrchestratorKeepsItsWord(t *testing.T) {
	for _, planner := range []string{"claude", "codex"} {
		t.Run(planner, func(t *testing.T) {
			w := newWorld(t).project().config("orchestrator = \"" + planner + "\"\n")
			s := w.open(200, 58, "orchestrator")
			s.wait("Orchestrator ›")
			s.say("promise promise " + start("claude", "Say hello", "hello"))
			s.wait("I'll start a thread now.", "Border-line sent this back:", "no thread was started")
			s.wait("Send the orchestrator back once more?")
			s.answer("y")
			s.wait("Start 1 thread?", "1. Say hello")
			s.answer("y")
			s.wait("t1 “Say hello” is done")
			if n := strings.Count(s.Text(), "Border-line sent this back:"); n != 2 {
				t.Errorf("it was sent back %d times:\n%s", n, s.Text())
			}
			s.quit()
			w.noneLeft()
		})
	}
}

// Every agent can start threads, on the models of the others too, and one key
// stops everything.
func TestAnyAgentStartsThreads(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 58, "orchestrator")
	s.wait("Orchestrator ›")
	s.leader("2")
	s.wait("Codex ›", "ready │")
	s.say(start("claude", "Work on", "slow"))
	s.wait("Start 1 thread?", "Claude Code, its default model")
	s.answer("y")
	s.wait("t1 Work on", "thinking")
	s.leader("l")
	s.wait("started by Codex")
	s.Press("esc")
	s.gone("started by Codex")
	s.leader("!")
	s.wait("Stopped the orchestrator and 1 thread.")
	s.leader("1")
	s.wait("Claude Code t1 ›", "You stopped this thread.", "Stopped.")
	s.quit()
	w.noneLeft()
}

// In a window that is too small for a circle, one tile shows at a time.
func TestOrchestratorInASmallWindow(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(100, 30, "orchestrator")
	s.wait("Orchestrator ›", "C ◆ Claude Code", "G ● Codex", "A ▲ Antigravity")
	s.Press("alt+a")
	s.wait("0 ◇ Orchestrator", "You are typing in the tile")
	s.Press("alt+0")
	s.wait("Orchestrator ›")
	s.leader("tab")
	s.wait("Claude Code ›")
	s.quit()
	w.noneLeft()
}

// A report that was on the screen is in the saved session, however the window
// ends.
func TestReportsAreSavedHoweverItEnds(t *testing.T) {
	for name, end := range map[string]func(s screen){
		"quit":                func(s screen) { s.quit() },
		"the terminal closes": func(s screen) { s.Close() },
		"it is killed":        func(s screen) { _ = s.cmd.Process.Kill() },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t).project()
			s := w.open(74, 46, "orchestrator")
			s.wait("What shall we get done?", "only reads and plans")
			s.say(start("codex", "Say hello", "hello from t1"))
			s.wait("Start 1 thread?")
			s.answer("y")
			s.wait("t1 “Say hello” is done", "You said: hello from t1")
			s.settled()
			end(s)
			until(t, "the report in the saved session", func() bool {
				all := w.saved()
				return strings.Contains(all, "t1 “Say hello” is done") && strings.Contains(all, `"owes":false`)
			})
		})
	}
}

// The person hands the lead to the other agent and back, without a file to
// edit. The threads go on, each agent hears what the other one did, and the
// next window begins with the last choice.
func TestAnotherOrchestrator(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(200, 58, "orchestrator")
	s.wait("Orchestrator ›", "Claude Code · Default")
	s.say(start("codex", "Say hello", "hello from t1", "Work on", "slow"))
	s.wait("Start 2 threads?")
	s.answer("y")
	const idle = "ready │ │ ● t2 Work on" // the orchestrator is left of it
	s.wait("t1 “Say hello” is done", "hello from t1**", idle, "1 not done, don't close yet")
	lead := func(name, who string) {
		t.Helper()
		s.Press("alt+m")
		s.wait("Who leads, and on which model?", "What you choose stays the choice for new windows.")
		s.Type(name)
		s.wait(strings.TrimSuffix(who, " leads from here.") + " · " + name) // it may start only now
		time.Sleep(pause)
		s.Press("enter")
		s.gone("Who leads, and on which model?")
		s.wait(who)
	}
	lead("GPT-5.6 mini", "Codex leads from here.")
	s.wait("Codex · GPT-5.6 mini", "t2 Work on")
	asks := func(text string) { // the answer begins with that, so it can be out of sight
		t.Helper()
		s.say(text)
		until(t, "the answer", func() bool { return strings.Contains(w.saved(), "You said: **"+text) })
	}
	asks("what did they say?")
	s.wait("You are the orchestrator of this window from now on", "hello from t1", idle)
	s.say(start("claude", "Say more", "hello from t3"))
	s.wait("Start 1 thread?", "1. Say more")
	s.answer("y")
	s.wait("t3 “Say more” is done", "hello from t3**", idle)
	lead("Opus", "Claude Code leads from here.")
	s.wait("Claude Code · Opus")
	asks("and now?")
	s.wait("t3 “Say more”", idle)
	s.Press("alt+q")
	s.wait("Quit now?", "Codex t2 is still working.")
	s.answer("2")
	s.ended()
	w.noneLeft()

	s = w.run(200, 58, "resume")
	s.wait("t1 Say hello", "t2 Work on", "t3 Say more", "Orchestrator ›")
	lead("GPT-5.6 Codex", "Codex leads from here.")
	asks("still there?")
	s.quit()
	w.noneLeft()

	// Codex is the orchestrator of the next one, and its settings file was
	// never touched.
	s = w.run(200, 58, "orchestrator")
	s.wait("Orchestrator ›", "Codex · GPT-5.6 Codex")
	s.say("hello")
	s.wait("You said: hello")
	s.quit()
	w.noneLeft()
}
