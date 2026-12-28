package main

import (
	"path/filepath"
	"strings"
	"testing"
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
	s.wait("Orchestrator", "What shall we get done?", "Claude", "ChatGPT", "Antigravity", "Each agent has its own copy of ~/code/my-app")
	s.wait("only reads and plans", "Orchestrator ›")
	s.say(start("chatgpt", "Change the notes", "edit", "Say hello", "hello from t2"))
	s.wait("Start 2 threads?", "1. Change the notes", "ChatGPT, its default model", "2. Say hello")
	s.answer("y")
	s.wait("Started t1 “Change the notes” on ChatGPT and t2 “Say hello” on ChatGPT")
	s.wait("t1 Change the notes", "t2 Say hello", "t1 needs you", "needs you")
	s.wait("t2 “Say hello” is done", "You said: hello from t2")
	if got := w.read(filepath.Join(w.app, "notes.txt")); got != "one\ntwo\n" {
		t.Fatalf("the notes changed: %q", got)
	}
	// The report of one woke the orchestrator, though the other still waits.
	s.leader("w")
	s.wait("ChatGPT t1 ›", "Make these edits?")
	s.answer("y")
	s.wait("t1 “Change the notes” is done", "done · 1 file")
	s.say("and you?")
	s.wait("You said: and you?")
	s.leader("k")
	s.wait("Put ChatGPT t1's changes into", "Not now")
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
	if !strings.Contains(end, "Open this again with: harness resume") {
		t.Errorf("the last screen is:\n%s", end)
	}
	w.noneLeft()

	s = w.run(200, 58, "resume")
	s.wait("t1 Change the notes", "t2 Say hello", "not running", "Orchestrator ›")
	s.leader("t")
	s.wait("Threads", "started by the orchestrator")
	s.Press("enter")
	s.gone("started by the orchestrator")
	s.wait("ChatGPT t1 ›")
	s.say("are you back?")
	s.wait("You said: are you back?")
	s.quit()
	w.noneLeft()
}

// An orchestrator that only says it starts something is sent back, first by
// harness and then by the person. Either tool can be the orchestrator.
func TestOrchestratorKeepsItsWord(t *testing.T) {
	for _, planner := range []string{"claude", "chatgpt"} {
		t.Run(planner, func(t *testing.T) {
			w := newWorld(t).project().config("orchestrator = \"" + planner + "\"\n")
			s := w.open(200, 58, "orchestrator")
			s.wait("Orchestrator ›")
			s.say("promise promise " + start("claude", "Say hello", "hello"))
			s.wait("I'll start a thread now.", "harness sent this back:", "no thread was started")
			s.wait("Send the orchestrator back once more?")
			s.answer("y")
			s.wait("Start 1 thread?", "1. Say hello")
			s.answer("y")
			s.wait("t1 “Say hello” is done")
			if n := strings.Count(s.Text(), "harness sent this back:"); n != 2 {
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
	s.wait("ChatGPT ›", "ready │")
	s.say(start("claude", "Work on", "slow"))
	s.wait("Start 1 thread?", "Claude, its default model")
	s.answer("y")
	s.wait("t1 Work on", "thinking")
	s.leader("t")
	s.wait("started by ChatGPT")
	s.Press("esc")
	s.gone("started by ChatGPT")
	s.leader("!")
	s.wait("Stopped the orchestrator and 1 thread.")
	s.leader("1")
	s.wait("Claude t1 ›", "You stopped this thread.", "Stopped.")
	s.quit()
	w.noneLeft()
}

// In a window that is too small for a circle, one tile shows at a time.
func TestOrchestratorInASmallWindow(t *testing.T) {
	w := newWorld(t).project()
	s := w.open(100, 30, "orchestrator")
	s.wait("Orchestrator ›", "1 ✻ Claude", "2 ● ChatGPT", "3 ▲ Antigravity")
	s.leader("3")
	s.wait("0 ◆ Orchestrator", "You are typing in the tile")
	s.leader("0")
	s.wait("Orchestrator ›")
	s.leader("tab")
	s.wait("Claude ›")
	s.quit()
	w.noneLeft()
}
