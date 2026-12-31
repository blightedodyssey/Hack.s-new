package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The orchestrator's window runs in a service in the background. These tests
// run the real program: a window in a test terminal, and the service it starts.

// orchestrated is a world with a place for the service's socket. Whatever the
// test does, no service is left when it ends.
func orchestrated(t *testing.T) *world {
	t.Helper()
	w := newWorld(t).project()
	// The path to a socket can only have some hundred bytes, and that of a
	// test's own folder is often longer.
	runtime, err := os.MkdirTemp("", "bl-")
	if err != nil {
		t.Fatal(err)
	}
	w.env = append(w.env, "XDG_RUNTIME_DIR="+runtime)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), soon)
		defer cancel()
		stop := exec.CommandContext(ctx, w.binary, "service", "stop")
		stop.Env, stop.Stdin = w.env, strings.NewReader("y\n")
		if out, err := stop.CombinedOutput(); err != nil {
			t.Errorf("the service could not be stopped: %v\n%s\n%s", err, out, w.read(filepath.Join(w.home, ".local", "share", "borderline", "service.log")))
		}
		_ = os.RemoveAll(runtime)
	})
	return w
}

// lead opens the orchestrator's window and starts its agent.
func (w *world) lead() screen {
	w.t.Helper()
	s := w.trust(120, 40, "orchestrator")
	s.startTools("1")
	s.wait("ready")
	return s
}

// hangUp is what happens when the person closes the terminal.
func (s screen) hangUp() {
	s.w.t.Helper()
	if err := s.cmd.Process.Signal(syscall.SIGHUP); err != nil {
		s.w.t.Fatal(err)
	}
	s.ended()
}

// back opens the window again.
func (w *world) back() screen {
	w.t.Helper()
	return w.run(120, 40, "orchestrator")
}

// status waits until the service says this about its windows.
func (w *world) status(want ...string) string {
	w.t.Helper()
	var out string
	until(w.t, strings.Join(want, " and "), func() bool {
		out = w.command("service", "status")
		for _, x := range want {
			if !strings.Contains(out, x) {
				return false
			}
		}
		return true
	})
	return out
}

// Closing the window stops no job, and the window comes back as it is then.
func TestClosingTheWindowStopsNoJob(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	hasNot(t, s.Text(), "Codex", "Antigravity") // the lead is alone
	done := filepath.Join(w.home, "done")
	s.say("wait " + done)
	s.wait("I wait for it.")
	s.hangUp()
	w.status("agents at work: 1", "waiting for you: 0", "nobody looks at it")
	w.put(done, "")
	w.status("agents at work: 0", "nobody looks at it")

	s = w.back()
	s.wait("There it is.")
	w.status("open in a terminal")
}

// A question waits while nobody looks, and nothing is answered for the person.
func TestAQuestionWaitsForThePerson(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	s.say("run rm notes.txt")
	s.wait("Run this command?")
	s.hangUp()
	w.status("waiting for you: 1", "nobody looks at it")
	if ran := w.sent("ran"); ran != "" {
		t.Fatalf("ran without a yes: %q", ran)
	}

	s = w.back()
	s.wait("Run this command?", "rm notes.txt")
	if ran := w.sent("ran"); ran != "" {
		t.Fatalf("ran without a yes: %q", ran)
	}
	s.answer("y")
	until(t, "the command to run", func() bool { return strings.Contains(w.sent("ran"), "rm notes.txt") })
}

// Quitting while something runs offers to leave it, and then it goes on.
// Stopping the service asks first, and keeps the session.
func TestLeaveItRunningAndStopTheService(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	s.say("slow")
	s.wait("working")
	s.leader("q")
	s.wait("Quit now?", "Leave it running")
	time.Sleep(pause)
	s.Press("down")
	s.Press("enter")
	said := s.ended()
	has(t, said, "All in the window goes on")

	has(t, w.commandIn("n\n", "service", "stop"), "agents at work: 1", "Stop it all anyway? [y/N]", "Nothing was stopped.")
	w.status("agents at work: 1")
	has(t, w.commandIn("y\n", "service", "stop"), "resume", "The service has ended.")
	has(t, w.command("service", "status"), "Nothing runs in the background.")

	// As after a restart of the computer: the same session opens again.
	s = w.back()
	s.wait("slow")
}

// A second terminal takes the window over. There is only one of it.
func TestOneWindowForAFolder(t *testing.T) {
	w := orchestrated(t)
	first := w.lead()
	first.say("hello there")
	first.wait("You said")
	second := w.back()
	second.wait("You said")
	has(t, first.ended(), "shown somewhere else")
	if out := w.status("open in a terminal"); strings.Count(out, "code/my-app") != 1 {
		t.Errorf("not one window:\n%s", out)
	}
}

// Quitting with nothing at work ends the window, and the service with it.
func TestQuittingAnIdleWindowEndsIt(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	s.leader("q")
	s.ended()
	until(t, "the service to end", func() bool {
		return strings.Contains(w.command("service", "status"), "Nothing runs")
	})
}

// resume finds the orchestrator's session too: it shows the window when that
// runs, and opens it in the service when it does not.
func TestResumeAnOrchestratorsSession(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	s.say("hello there")
	s.wait("You said")
	s.hangUp()

	s = w.run(120, 40, "resume")
	s.wait("You said")
	w.status("open in a terminal")
	s.hangUp()

	has(t, w.commandIn("y\n", "service", "stop"), "The service has ended.")
	s = w.run(120, 40, "resume")
	s.wait("You said")
	w.status("open in a terminal")
}

// The lead gives out a task, the person says yes once, a helper does it in a
// tile of its own and changes a file without a further question, its report
// comes back to the lead, and after one look the change is in the person's
// folder.
func TestALeadAndItsHelper(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	s.say(`call start_threads {"threads":[{"title":"greet","task":"edit"}]}`)
	s.wait("Start this thread?")
	s.wait("t1  greet")
	s.answer("y")
	s.wait("Thread t1, greet, is done.")
	s.wait("Report from thread t1")
	s.wait("All threads are through.")
	if got := w.read(filepath.Join(w.app, "notes.txt")); got != "one\ntwo\n" {
		t.Fatalf("it is in the folder without a look: %q", got)
	}
	s.answer("y")
	s.wait("changes into ~/code/my-app?", "M notes.txt", "Put 1 file there")
	s.answer("2")
	s.wait("Put 1 file into ~/code/my-app, not committed.")
	if got := w.read(filepath.Join(w.app, "notes.txt")); got != "one\ntwo\nA line from Codex\n" {
		t.Errorf("notes.txt is %q", got)
	}
}

// A plan is grilled until it has no hole left. The window is closed in the middle
// and the question is back. No file changes on the way, and the answer sheet only
// goes into the folder after a look.
func TestGrillAPlan(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	s.Type(`call change_holes {"add":[{"hole":"no wifi","about":"goes wrong"},{"hole":"the price","about":"needs"}]}`)
	s.leader("j")
	s.wait("One agent asks you hard questions about your plan")
	s.answer("2")
	s.wait("Grill this plan?", "Nothing is built and no file changes", "Light the grill")
	s.answer("2")
	s.wait("2 holes left", "The agent stopped, and it is not done")

	// Whatever it tries, no file changes now.
	s.answer("edit")
	s.wait("The person said no", "The agent stopped, and it is not done")
	if got := w.read(filepath.Join(w.app, "notes.txt")); got != "one\ntwo\n" {
		t.Fatalf("it wrote while the plan was grilled: %q", got)
	}

	s.answer(`call ask_person {"hole":1,"question":"And if the wifi dies?","choices":[{"label":"Water anyway"},{"label":"Wait"}],"pick":2,"why":"Too much water kills."}`)
	s.wait("Hole 1: And if the wifi dies?", "The agent would take this one: Too much water kills.")
	s.hangUp()
	has(t, w.commandIn("y\n", "service", "stop"), "The service has ended.")

	s = w.run(120, 40, "resume")
	s.wait("Hole 1: And if the wifi dies?", "2 holes left")
	s.answer("only when it is dry")
	s.wait("Hole 1: only when it is dry", "1 hole left", "The agent stopped, and it is not done")
	s.answer("2")
	s.wait("Not finished: 1 hole still open")
	s.Press("pgdown", "pgdown", "pgdown", "pgdown")
	s.answer("3")
	s.wait("Put answer-sheet.md into ~/code/my-app?", "# Answer sheet")
	s.Press("pgdown", "pgdown", "pgdown", "pgdown")
	s.answer("2")
	s.wait("The answer sheet is in ~/code/my-app/answer-sheet.md.")
	has(t, w.read(filepath.Join(w.app, "answer-sheet.md")), "Decision 1. And if the wifi dies?\n  only when it is dry", "## Still open\n\n- Decision 2. the price")
}

// An idea is rolled through rounds of every kind: an offer, the person's own words,
// a layer off and back, fresh snow from the other tool. The window is closed in the
// middle of a round. The page goes on into Grill, and no file has changed.
func TestRollASnowball(t *testing.T) {
	w := orchestrated(t)
	s := w.lead()
	round := func(n string) string {
		return `call offer_round {"sentence":"A theme from the wallpaper, ` + n + `.","useful":{"text":"lamp` + n + `","about":"more light"},"stranger":{"text":"whale` + n + `","about":"it sings"},"simpler":{"text":"button` + n + `","about":"one key"},"pick":2}`
	}
	missing := func(what string) { s.wait("this is still missing: " + what) }
	s.Type("a theme from my wallpaper")
	s.leader("j")
	s.wait("One small idea grows by a layer each round")
	s.answer("4")
	s.wait("Roll this idea?", "a theme from my wallpaper", "Nothing is built and no file changes.")
	s.answer("2")
	missing("the next round")
	s.answer("edit") // whatever it tries, no file changes
	s.wait("The person said no")
	missing("the next round")
	s.answer(round("one"))
	s.wait("Round 1 · 0 layers: A theme from the wallpaper, one. What sticks?")
	s.answer("1")
	s.wait("It sticks: lampone (from Claude Code)")
	missing("the next round")
	s.answer(round("two"))
	s.wait("Round 2 · 1 layer: A theme from the wallpaper, two. What sticks?")
	s.answer("it hums when it rains")
	s.wait("It sticks: it hums when it rains (from you)")

	missing("the next round")
	s.leader("j")
	s.wait("Knock a layer off")
	s.answer("3")
	s.wait("Which layer comes off?")
	s.answer("2")
	s.wait("Off the ball: lampone", "Round 3 · 1 layer")
	s.leader("j")
	s.wait("Bring something back from the pile")
	s.answer("4")
	s.wait("What comes back?")
	s.answer("7")
	s.wait("Round 3 · 2 layers")

	missing("the next round")
	s.answer(round("three"))
	s.wait("Round 3 · 2 layers: A theme from the wallpaper, three. What sticks?")
	s.hangUp()
	has(t, w.commandIn("y\n", "service", "stop"), "The service has ended.")
	s = w.run(120, 40, "resume")
	s.wait("Round 3 · 2 layers: A theme from the wallpaper, three. What sticks?", "+ lampone · Claude")

	s.answer("8")
	s.wait("fresh snow from Codex", "it dreams at night")
	s.answer("2")
	s.wait("It sticks: it dreams at night (from Codex)", "next round. Go on?") // two tiles now, so rows are short
	s.answer("2")
	s.wait("Stop rolling. Make the page.", "The agent stopped", "2 Keep rolling")
	s.answer(`call make_page {"sentence":"A desktop that hums.","who":"People who hum.","strange":"It dreams.","smallest":"One note.","doubt":"It gets old."}`)
	s.wait("Send it to Grill", "A desktop that hums.")
	s.Press("pgdown", "pgdown", "pgdown", "pgdown")
	s.wait("The biggest doubt: It gets old.")
	s.answer("3")
	s.wait("Grill this plan?", "wrote this down as your plan:")
	s.Press("pgdown", "pgdown", "pgdown", "pgdown", "pgdown")
	s.answer("2")
	s.wait("Grill the plan that you wrote down for me.", "Looking for holes")
	if got := w.read(filepath.Join(w.app, "notes.txt")); got != "one\ntwo\n" {
		t.Errorf("a file changed: %q", got)
	}
}
