package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/blueprint"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/grill"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// adds writes a file, also in a folder that is not there.
func (s *scene) adds(dir, name, text string) {
	s.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
		s.Fatal(err)
	}
	s.put(dir, name, text)
}

type args = map[string]any

// piece is one part, as the agent puts it on the map.
func piece(name, file string, more args) args {
	x := args{"name": name, "for": "It is for " + name + ".", "files": []string{file}, "done_when": name + " works"}
	for k, v := range more {
		x[k] = v
	}
	return x
}

func puts(parts ...args) args { return args{"set": parts} }

// drawnMap begins a map of the project as it is, and has the lead put these on it.
func drawnMap(t *testing.T, parts ...args) *scene {
	t.Helper()
	s := &scene{led: gitLeader(t)}
	s.startsAgain()
	s.keys("ctrl+]", "j")
	s.pick("Blueprint")
	s.shows("What does the map begin from?", "Draw one from my own words")
	s.pick("Draw one of the project as it is")
	s.shows("Draw a map of this project?", "The map begins from the project as it is.", "Nothing is built before you say yes to the map")
	s.reads()
	s.pick("Draw the map")
	s.back()
	if s.mapper() == nil {
		t.Fatal("it did not begin")
	}
	s.idle()
	if len(parts) > 0 {
		if got := s.uses(changeMap, puts(parts...)); !strings.HasPrefix(got, "true On the map now: ") {
			t.Fatal(got)
		}
	}
	return s
}

// mapped is a project with a map that the person has said yes to.
func mapped(t *testing.T, parts ...args) *scene {
	t.Helper()
	s := drawnMap(t, parts...)
	if got := s.uses(doneMap, args{}); !strings.HasPrefix(got, "true ") {
		t.Fatal(got)
	}
	s.shows("The map is drawn", "Nothing is built before you say yes to it.")
	s.later(time.Second)
	s.reads()
	s.pick("Yes, this is the map of my project")
	if s.mapper().s.Step != living {
		t.Fatal(s.screen())
	}
	s.pick("Close")
	s.idle()
	return s
}

// theBox opens the map, and the box of this part on it.
func (s *scene) theBox(part string) {
	s.Helper()
	if s.dialog == nil {
		s.keys("ctrl+]", "j")
		s.pick("Show the map")
	}
	s.pick(part)
}

// builds has a part built from its box, and its helper write these files.
func (s *scene) builds(part string, who crew.Who, files map[string]string) {
	s.Helper()
	s.theBox(part)
	s.pick("Build this part")
	s.shows("Start this thread?", "Part ", "Done when: "+part+" works", "It works in a copy of its own")
	s.reads()
	s.pick("Start it")
	if s.tileOf(who) == nil {
		s.Fatalf("no helper:\n%s", s.screen())
	}
	s.event(s.index(s.tileOf(who)), provider.Ready{})
	s.ends(who, files)
	s.idle()
}

// keepsIt puts the work that the box shows into the folder.
func (s *scene) keepsIt() {
	s.Helper()
	s.shows("Put ")
	s.reads()
	s.pick("Put")
	s.idle()
}

func (s *scene) state(n int) blueprint.State {
	return s.mapper().m.State(n, s.sess.ID, s.mapper().facts())
}

func (s *scene) isNow(n int, want blueprint.Is) {
	s.Helper()
	if got := s.state(n); got.Is != want {
		s.Fatalf("part %d is %q, and not %q: %+v\n%s", n, got.Is, want, got, s.screen())
	}
}

// looksAgain opens the map, for which the folder is looked at again.
func (s *scene) looksAgain() {
	s.Helper()
	s.dialog = nil
	s.keys("ctrl+]", "j")
	s.pick("Show the map")
}

var (
	oldText = piece("Text", "text", nil)
	door    = piece("Door", "door", args{"check": "/bin/sh door/test.sh", "needs": []string{"Text"}})
	passes  = map[string]string{"door/test.sh": "exit 0\n"}
)

// From an answer sheet to a map, with my changes, a circle that is refused, the yes, a
// part that is built, checked, put into the folder and taken out again.
func TestBlueprintAllTheWay(t *testing.T) {
	s := &scene{led: gitLeader(t)}
	s.startsAgain()
	s.write(plan)
	s.lights()
	s.back()
	s.asksAbout("no wifi", "empty tank")
	s.answers("1")
	s.calls0(grill.AskPerson, hole("2"))
	s.ends0()
	s.answers("7")
	s.shows("The answer sheet")
	s.reads()
	s.pick("Draw a map from it")
	s.shows("Draw a map of this project?", "The map begins from your answer sheet", "The sheet is not finished")
	s.reads()
	s.pick("Draw the map")
	s.back()
	if got := s.told(); !strings.Contains(got, "you are the architect") && !strings.Contains(got, "You are the architect") || !strings.Contains(got, "Water anyway") {
		t.Fatal(got)
	}
	s.idle()

	// A circle, a decision without a part, and then a map that is whole.
	s.uses(changeMap, puts(oldText, door))
	s.uses(changeMap, puts(args{"part": 1, "needs": []string{"Door"}}))
	if got := s.uses(doneMap, args{}); !strings.Contains(got, "in a circle") || !strings.Contains(got, "No part follows decision 1") {
		t.Fatal(got)
	}
	s.uses(changeMap, puts(args{"part": 1, "needs": []string{}}))
	if got := s.uses(doneMap, args{"not_covered": []int{1}, "next": "Door", "why": "All else is there."}); !strings.HasPrefix(got, "true ") {
		t.Fatal(got)
	}
	s.later(time.Second)
	s.shows("2 parts, and no yes yet", "No part follows decision 1", "The agent would build this one next: All else is there.")

	// My own changes: a name at once, and more in my own words.
	s.pick("Door")
	s.shows("Part 2: Door", "Done when: Door works", "Command that checks it: /bin/sh door/test.sh")
	s.pick("Give it another name")
	s.write("Front door")
	s.pick("Go on")
	s.shows("Part 2: Front door")
	s.pick("Change it, in your own words")
	s.write("it has to lock")
	s.pick("Go on")
	if got := s.told(); !strings.Contains(got, "Change part 2, Front door, on the map: it has to lock") {
		t.Fatal(got)
	}
	s.uses(changeMap, args{"why": "You asked for it.", "set": []args{{"part": 2, "done_when": "Door works"}}})
	s.uses(changeMap, args{"why": "You asked for it.", "set": []args{{"part": 2, "done_when": "Door works", "name": "Door", "for": "It locks."}}})
	s.dialog = nil // the map had opened again
	s.shows("before: It is for Door.", "after:  It locks.")
	if s.mapper().s.Draft.Part(2).Name != "Front door" {
		t.Error("it changed the map before the yes")
	}
	s.answers("y")
	if x := s.mapper().s.Draft.Part(2); x.Name != "Door" || x.For != "It locks." {
		t.Fatal(x)
	}
	s.idle()
	s.looksAgain()
	s.reads()
	s.pick("Yes, this is the map of my project")
	s.shows("0 of 2 built", "not checked", "missing")
	s.isNow(1, blueprint.Unchecked)
	s.isNow(2, blueprint.Missing)

	s.builds("Door", "t1", passes)
	s.isNow(2, blueprint.Waiting)
	s.shows("Run the check of part 2, Door?", "/bin/sh door/test.sh")
	s.answers("y")
	s.idle()
	s.isNow(2, blueprint.Waiting) // it passed, and is not in the folder
	s.shows("Part 2, Door, is done in a copy", "Its check has passed.")
	s.answers("y")
	s.keepsIt()
	s.isNow(2, blueprint.Built)
	s.looksAgain()
	s.shows("1 of 2 built", "its check passed")
	s.pick("Door")
	s.shows("BUILT", "This check passed, ", "/bin/sh door/test.sh")
	s.pick("Take its last work out again")
	s.reads()
	s.pick("Change 1 file back")
	s.isNow(2, blueprint.Waiting)
	if !s.state(2).Fits() {
		t.Error("what was taken out doesn't fit")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "door")); err == nil {
		t.Error("it is still in the folder")
	}
}

func (s *scene) calls0(tool, args string) { s.Helper(); s.led.calls(tool, args) }
func (s *scene) ends0()                   { s.Helper(); s.led.ends() }

// The agent that leads changes no file and starts no thread, whatever it tries.
func TestBlueprintOnlyDraws(t *testing.T) {
	s := drawnMap(t, oldText)
	if got := s.uses(startThreads, args{"threads": []args{{"title": "x", "task": "y"}}}); !strings.Contains(got, "In Blueprint the person starts the work") || len(s.crew.Tasks()) != 0 {
		t.Error(got)
	}
	s.event(0, provider.Approval{ID: "w", Question: "Write?", Files: []string{"a.txt"}})
	if got := s.last(); got != "approve w 0" || s.asking0()[0].id != "map stopped" {
		t.Error(got)
	}
	s.keep(s.panes[0])
	s.shows("The agent that leads only draws the map")
	s.keys("ctrl+]", "o")
	s.shows("asks first and stays in the built-in view")
}

func TestBlueprintTooManyParts(t *testing.T) {
	s := drawnMap(t)
	var many, two []args
	for i := range 13 {
		n := string(rune('a' + i))
		many = append(many, piece("part "+n, n, nil))
	}
	if got := s.uses(changeMap, puts(many...)); !strings.Contains(got, "at most 12 boxes") {
		t.Fatal(got)
	}
	two = append(two, args{"name": "All of it", "for": "The rest."})
	for _, x := range many {
		x["inside"] = "All of it"
	}
	many[12]["inside"] = ""
	if got := s.uses(changeMap, puts(append(two, many...)...)); !strings.HasPrefix(got, "true ") {
		t.Fatal(got)
	}
	s.uses(doneMap, args{})
	s.shows("12 parts in it ▸")
	s.hides("part a")
	s.pick("All of it")
	s.shows("The map of All of it", "part a", "part l")
	s.keys("esc")
	s.shows("All of it", "part m")
}

// The keys go from box to box as they lie on the screen, and a small window has a list
// that says the same.
func TestBlueprintByKeysAndInASmallWindow(t *testing.T) {
	s := mapped(t, oldText, door, piece("Wall", "wall", args{"needs": []string{"Text"}}))
	s.looksAgain()
	d := s.dialog
	for _, x := range []struct {
		key  string
		want int
	}{{"down", 1}, {"right", 2}, {"up", 0}, {"up", 0}, {"down", 1}, {"left", 1}} {
		if s.keys(x.key); d.sel != x.want {
			t.Fatalf("%s goes to %d, and not %d\n%s", x.key, d.sel, x.want, s.screen())
		}
	}
	for range 3 {
		s.keys("down")
	}
	if d.sel < d.inBody {
		t.Error("the list below can't be reached")
	}
	s.shows("needs Text", "─")
	s.do(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.shows("› ", "╌ Door  missing", "needs Text", "0 of 3 built")
	s.hides("┌╌")
}

// A map that is not finished, and a change that waits, are there after a restart.
func TestBlueprintComesBack(t *testing.T) {
	s := drawnMap(t, oldText)
	n := &scene{led: s.again()}
	n.startsAgain()
	if m := n.mapper(); m == nil || m.s.Step != drawing || m.s.Draft.Part(1) == nil {
		t.Fatal("the drawing is gone")
	}
	n.back()
	n.shows("The agent stopped, and the map is not done. Go on?")

	s = mapped(t, oldText)
	s.uses(changeMap, args{"why": "It is better.", "set": []args{{"part": 1, "for": "Words."}}})
	s.shows("before: It is for Text.")
	s.mapper().close() // as when its process ends
	n = &scene{led: s.again()}
	n.startsAgain()
	n.later(time.Second)
	n.shows("before: It is for Text.", "after:  Words.")
	n.answers("n")
	if x := n.mapper().m.Part(1); x == nil || x.For != "It is for Text." {
		t.Fatal(x)
	}
}

// Each thing that doesn't fit is found without an agent, and an agent can't switch it
// off.
func TestWhatDoesNotFit(t *testing.T) {
	s := mapped(t, oldText, door)
	s.adds(s.dir, "shed/a", "1")
	s.looksAgain()
	s.shows("no part", "A new file belongs to no", "1 not fitting")
	s.dialog = nil
	if got := s.uses(sayWhy, args{"part": 0, "text": "It is a leftover."}); !strings.HasPrefix(got, "true ") {
		t.Fatal(got)
	}
	if got := s.uses(sayWhy, args{"part": 1, "text": "All is fine."}); !strings.Contains(got, "false No light is on there.") {
		t.Fatal(got)
	}
	s.idle()
	s.looksAgain()
	s.pick("no part")
	s.shows("shed/a", "The agent that leads says: It is a leftover.", "change the map", "change the code")
	s.pick("It doesn't fit: leave it, with a note")
	s.write("I keep it here")
	s.pick("Go on")
	s.shows("Your note: I keep it here")
	if _, _, off := s.mapper().m.Count(s.sess.ID, s.mapper().facts()); off != 0 {
		t.Error("the light is still on")
	}

	// A part that the person called done, changed by hand after that, and then gone.
	s.looksAgain()
	s.pick("Text")
	s.pick("I looked, and it is done")
	s.reads()
	s.pick("Yes, it is done")
	s.isNow(1, blueprint.Built)
	s.shows("you said so")
	s.adds(s.dir, "text", "2\n")
	s.looksAgain()
	s.isNow(1, blueprint.Unchecked)
	s.shows("It has changed since it")
	if err := os.Remove(filepath.Join(s.dir, "text")); err != nil {
		t.Fatal(err)
	}
	s.looksAgain()
	s.isNow(1, blueprint.Missing)
	s.shows("Its files are gone from")
	s.adds(s.dir, "text", "1\n")
	s.looksAgain()
	s.isNow(1, blueprint.Built)

	// The helper of one part changes a file of another.
	s.builds("Door", "t1", map[string]string{"door/test.sh": "exit 1\n", "text": "3\n"})
	s.looksAgain()
	s.shows("Its helper also changed")
	s.pick("Door")
	s.shows("Its helper also changed files of Text.")
	s.pick("It doesn't fit: change the map")
	if got := s.told(); !strings.Contains(got, "Something doesn't fit the map, part 2, Door: Its helper also changed files of Text. text") {
		t.Error(got)
	}
}

// What did not pass is not built, and the box says why.
func TestACheckOfAPartThatFails(t *testing.T) {
	s := mapped(t, oldText, door)
	s.builds("Door", "t1", map[string]string{"door/test.sh": "exit 1\n"})
	s.answers("y")
	s.idle()
	s.shows("Its check did not pass: /bin/sh door/test.sh")
	s.answers("y")
	s.keepsIt()
	s.isNow(2, blueprint.Unchecked)

	// Put right by hand, and checked in the folder. Only then it is built.
	s.adds(s.dir, "door/test.sh", "exit 0\n")
	s.theBox("Door")
	s.pick("Run its check")
	s.shows("It runs on the files of your folder as they are now, in a throwaway folder.")
	s.answers("y")
	s.idle()
	s.isNow(2, blueprint.Built)
	s.adds(s.dir, "door/more", "x")
	s.looksAgain()
	s.isNow(2, blueprint.Unchecked)
	if s.state(2).Fits() {
		t.Error("a check that is out of date does not show")
	}
}

func TestAHelperThatFails(t *testing.T) {
	s := mapped(t, oldText, door)
	s.theBox("Door")
	s.pick("Build this part")
	s.reads()
	s.pick("Start it")
	s.isNow(2, blueprint.Building)
	i := s.index(s.tileOf("t1"))
	s.event(i, provider.Ready{})
	s.looksAgain()
	s.pick("Door")
	s.hides("Build this part")
	s.pick("Take it off the map")
	s.reads()
	s.pick("Take it off")
	s.shows("A helper is at work on it.")
	s.dialog = nil
	s.event(i, provider.TurnEnded{Err: "the limit is used up"})
	s.later(time.Second)
	s.isNow(2, blueprint.Missing)
	s.looksAgain()
	s.pick("Door")
	s.shows("Its helper failed:", "Build this part")
}

func TestAPartWaitsForWhatItNeeds(t *testing.T) {
	s := mapped(t, oldText, door, piece("Lock", "lock", args{"needs": []string{"Door"}}))
	s.theBox("Lock")
	s.shows("Needs that one first: Door")
	s.hides("Build this part")
}

// Only one window changes the map. Another one looks.
func TestTwoWindowsWithOneMap(t *testing.T) {
	s := mapped(t, oldText, door)
	home := os.Getenv("HOME")
	n := &scene{led: gitLeader(t)}
	t.Setenv("HOME", home) // both are the same person's
	n.dir = s.dir
	n.startsAgain()
	n.keys("ctrl+]", "j")
	n.pick("Blueprint")
	n.pick("Open the map of this project")
	n.shows("Another window has it open, so here you can only look", "Door")
	n.hides("Change something, in your own words")
	n.pick("Door")
	for _, x := range []string{"Give it another name", "Take it off the map", "Build this part"} {
		n.hides(x)
	}
}

func TestABrokenMapFile(t *testing.T) {
	s := mapped(t, oldText, door)
	files, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_DATA_HOME"), "*", "maps", "*.json"))
	if len(files) == 0 {
		files, _ = filepath.Glob(filepath.Join(os.Getenv("HOME"), ".local", "share", "*", "maps", "*.json"))
	}
	if len(files) != 2 {
		t.Fatal(files)
	}
	s.keys("ctrl+]", "j")
	s.pick("Pause Blueprint")
	for _, f := range files {
		if !strings.HasSuffix(f, ".good.json") {
			if err := os.WriteFile(f, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.keys("ctrl+]", "j")
	s.pick("Go on with Blueprint")
	s.later(time.Second)
	s.shows("The map can't be opened: the file of the map is broken.")
	s.keys("ctrl+]", "j")
	s.pick("Open the map again")
	s.shows("The map of this project is broken", "Border-line keeps it")
	s.pick("Take the last good one")
	s.shows("0 of 2 built", "Door")
	if s.mapper().m.Part(2) == nil {
		t.Error("it is not back")
	}
}

// A copy that can't be read keeps nobody busy for ever, and hides nothing else.
func TestACopyOfAPartThatIsGone(t *testing.T) {
	s := mapped(t, oldText, piece("Door", "door", nil))
	s.builds("Door", "t1", passes)
	if err := os.RemoveAll(s.copyOf("t1")); err != nil {
		t.Fatal(err)
	}
	s.looksAgain()
	s.isNow(1, blueprint.Unchecked)
	if got := s.state(2).Failed; !strings.Contains(got, "Its copy can't be read") {
		t.Error(got)
	}
	// The same for the project itself.
	if err := os.Rename(filepath.Join(s.dir, ".git"), filepath.Join(s.dir, ".git2")); err != nil {
		t.Fatal(err)
	}
	s.looksAgain()
	s.shows("Your folder could not be looked at", "not looked at yet")
	s.isNow(1, blueprint.Unseen)
}

func TestTheLeadLeavesTheHelpersAlone(t *testing.T) {
	s := mapped(t, oldText, piece("Door", "door", nil))
	s.builds("Door", "t1", passes)
	for tool, in := range map[string]args{messageThread: {"thread": "t1", "message": "rewrite all"}, stopThread: {"thread": "t1"}} {
		if got := s.uses(tool, in); !strings.Contains(got, "false In Blueprint only the person talks to the helpers") {
			t.Error(got)
		}
	}
	s.isNow(2, blueprint.Waiting)
}

// A helper that changed nothing, and then did it, has not failed.
func TestAnOldFailureGoes(t *testing.T) {
	s := mapped(t, oldText, piece("Door", "door", nil))
	s.builds("Door", "t1", nil)
	if got := s.state(2).Failed; got != "Its helper changed nothing." {
		t.Fatal(got)
	}
	s.dialog = nil
	s.keys("ctrl+]", "p")
	s.pick("Claude Code 2")
	s.pick("In a new tile")
	s.says("go on")
	s.event(s.index(s.tileOf("t1")), provider.Ready{})
	s.ends("t1", passes)
	s.isNow(2, blueprint.Waiting)
	if got := s.state(2).Failed; got != "" {
		t.Error(got)
	}
}

// Somebody has said yes to another map since this one was begun.
func TestAnotherMapMeanwhile(t *testing.T) {
	s := drawnMap(t, oldText)
	s.uses(doneMap, args{})
	other, err := blueprint.New(s.mapper().s.Root, nil).Change([]blueprint.Edit{}, nil, nil)
	if err == nil {
		t.Fatal("an empty change")
	}
	other = s.mapper().s.Draft.Copy()
	other.ID = "other"
	other.Part(1).Name = "Theirs"
	if err := other.Save(); err != nil {
		t.Fatal(err)
	}
	s.later(time.Second)
	s.reads()
	s.pick("Yes, this is the map of my project")
	s.shows("This project has got another map meanwhile")
	if m, _ := blueprint.Read(other.Root); m.Part(1).Name != "Theirs" {
		t.Fatal("it is written over")
	}
	s.reads()
	s.pick("Put this one in its place")
	if m, _ := blueprint.Read(other.Root); m.Part(1).Name != "Text" || s.mapper().s.Step != living {
		t.Error("no")
	}
}

// A change that was drawn up for a map that is another one by now would take back what
// happened to it.
func TestAnOldChangeIsDropped(t *testing.T) {
	s := mapped(t, oldText)
	s.uses(changeMap, args{"why": "It is better.", "set": []args{{"part": 1, "for": "Words."}}})
	s.shows("before: It is for Text.")
	s.mapper().m.Part(1).Name = "Notes" // as another window did while this one was closed
	s.later(time.Second)
	s.do(nil)
	s.hides("before: It is for Text.")
	if s.mapper().s.Wants != nil || s.mapper().m.Part(1).Name != "Notes" {
		t.Error("it still waits")
	}
}

// What the person does to a part counts, also when the agent draws on meanwhile.
func TestANameWhileTheAgentDraws(t *testing.T) {
	s := drawnMap(t, oldText)
	s.keys("ctrl+]", "j")
	s.pick("Look at what is drawn so far")
	s.pick("Text")
	s.pick("Give it another name")
	s.write("Notes")
	s.event(0, provider.Call{ID: "m", Tool: changeMap, Args: []byte(`{"set":[{"name":"Door","for":"x","files":["door"],"done_when":"y"}]}`)})
	s.pick("Go on")
	if x := s.mapper().s.Draft; x.Part(1).Name != "Notes" || x.Part(2) == nil {
		t.Error(x.Parts)
	}
	s.pick("Back to the map")
	s.keys("ctrl+n")
	s.shows("› Door")
}
