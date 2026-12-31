package blueprint

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/sheet"
)

func p[T any](v T) *T { return &v }

func fine(string) string { return "" }

// piece is an edit for a new part.
func piece(name, file string, needs ...string) Edit {
	return Edit{Name: &name, For: p("It is for " + name + "."), Files: &[]string{file}, Needs: &needs, Done: p("it works")}
}

func made(t *testing.T, edits ...Edit) *Map {
	t.Helper()
	m, err := New("/x", nil).Change(edits, nil, fine)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

const me = "s1"

func TestAMapThatIsNotWhole(t *testing.T) {
	s := &sheet.Sheet{Mine: []sheet.Decision{{N: 1, Question: "Who?", Answer: "Me."}}, Picks: []sheet.Decision{{N: 4, Question: "Where?", Answer: "Here."}}}
	m := New("/x", s)
	says := func(want string) {
		t.Helper()
		if got := strings.Join(m.Errors(), "\n"); !strings.Contains(got, want) || want == "" && got != "" {
			t.Errorf("%q, and not %q", got, want)
		}
	}
	says("There is no part on it yet.")
	change := func(edits ...Edit) {
		t.Helper()
		var err error
		if m, err = m.Change(edits, nil, fine); err != nil {
			t.Fatal(err)
		}
	}
	a := piece("Door", "door", "Wall") // it names one that comes later in the list
	a.Done = p("")
	change(a, piece("Wall", "wall"))
	says("“Door” does not say when it is done.")
	change(Edit{Part: 1, Done: p("it opens")}, Edit{Part: 2, Needs: &[]string{"door"}})
	says("in a circle, so none could begin: “Door” needs “Wall” needs “Door”.")
	change(Edit{Part: 2, Needs: &[]string{}, Follows: &[]int{4}})
	says("")
	if u := m.Uncovered(); len(u) != 1 || u[0].N != 1 {
		t.Error(u)
	}
}

func TestChangesThatAreRefused(t *testing.T) {
	m := made(t, piece("Door", "door"), piece("Wall", "wall"))
	inside := func(name, in string) Edit { e := piece(name, name); e.In = &in; return e }
	var many []Edit
	for i := range Most {
		many = append(many, piece("x"+string(rune('a'+i)), "f"+string(rune('a'+i))))
	}
	for _, x := range []struct {
		want  string
		edits []Edit
		out   []int
	}{
		{"at least one part", nil, nil},
		{"There is no part 9", []Edit{{Part: 9}}, nil},
		{"There is no part 9", nil, []int{9}},
		{"Two parts have the name", []Edit{piece("door", "a")}, nil},
		{"both have door", []Edit{piece("Gate", "door")}, nil},
		{"needs \"Roof\", and there is no such part", []Edit{piece("Gate", "gate", "Roof")}, nil},
		{"no file or folder in the project", []Edit{piece("Gate", "../gate")}, nil},
		{"no file or folder in the project", []Edit{piece("Gate", "/etc")}, nil},
		{"at most 12 boxes", many, nil},
		{"no decision 3", []Edit{{Part: 1, Follows: &[]int{3}}}, nil},
		{"why you are not sure", []Edit{{Part: 1, For: p("")}}, nil},
		{"which is on another map", []Edit{inside("Lock", "Door"), {Part: 2, Needs: &[]string{"Lock"}}}, nil},
		{"too deep", []Edit{{Part: 1, In: p("Wall")}, {Part: 2, In: p("Door")}}, nil},
		{"not a command", []Edit{{Part: 1, Check: p("rm")}}, nil},
	} {
		before := m.Text(func(int) string { return "" })
		if _, err := m.Change(x.edits, x.out, func(s string) string { return "not a command" }); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%v, and not %q", err, x.want)
		}
		if m.Text(func(int) string { return "" }) != before {
			t.Error("it changed the map all the same")
		}
	}
}

// Every way in which a part stands, and every reason why something doesn't fit.
func TestStates(t *testing.T) {
	m := made(t, piece("Door", "door"), piece("Wall", "wall"))
	f := Facts{Files: map[string]string{}, Copies: map[int]Copy{}}
	is := func(n int, want Is, lights ...string) State {
		t.Helper()
		m.Look(me, f)
		s := m.State(n, me, f)
		var kinds []string
		for _, l := range s.Lights {
			kinds = append(kinds, l.Kind)
		}
		if s.Is != want || !slices.Equal(kinds, lights) {
			t.Fatalf("%q %q, and not %q %q", s.Is, kinds, want, lights)
		}
		return s
	}
	is(1, Missing)
	m.Begin(1, me, 3)
	f.Copies[3] = Copy{Busy: true}
	is(1, Building)
	f.Copies[3] = Copy{Failed: "It broke."}
	if s := is(1, Missing); s.Failed != "It broke." {
		t.Error(s.Failed)
	}
	f.Copies[3] = Copy{Unknown: true}
	is(1, Waiting)
	f.Copies[3] = Copy{Waits: []string{"door/a"}}
	is(1, Waiting)

	// The check passed in the copy. That says nothing about the folder yet.
	done := map[string]string{"door/a": "1"}
	m.Prove(1, Proof{Line: "true", Print: m.Print(1, done)})
	is(1, Waiting)
	f.Copies[3], f.Files = Copy{}, done
	if s := is(1, Built); s.Proof == nil || s.Proof.Line != "true" {
		t.Error("no proof")
	}
	if b, of, off := m.Count(me, f); b != 1 || of != 2 || off != 0 {
		t.Error(b, of, off)
	}

	// Changed after its check, and changed back.
	f.Files = map[string]string{"door/a": "2"}
	s := is(1, Unchecked, "changed")
	if b, _, off := m.Count(me, f); b != 0 || off != 1 {
		t.Error(b, off)
	}
	m.Leave(s.Lights[0], "I know")
	if s := is(1, Unchecked); len(s.Noted) != 1 || m.Notes[s.Noted[0].Key] != "I know" {
		t.Error("no note")
	}
	f.Files = map[string]string{"door/a": "3"}
	is(1, Unchecked, "changed") // the note was about another change
	f.Files = done
	is(1, Built)

	// Gone, and not because its work was taken out again.
	f.Files = map[string]string{}
	is(1, Missing, "gone")
	// That a helper has something in a copy puts nothing right, and an undo is no fault.
	f.Copies[3] = Copy{Waits: []string{"door/a"}}
	is(1, Waiting)
	f.Copies = map[int]Copy{}
	is(1, Missing, "gone")
	m.TakenOut(1)
	is(1, Missing)

	// A new file that nobody knows of.
	f.Files = map[string]string{"shed": "1"}
	m.Look(me, f)
	l := m.LooseFiles(me, f)
	if len(l.Lights) != 1 || !slices.Equal(l.Lights[0].Files, []string{"shed"}) {
		t.Fatal(l)
	}
	m.Explain(l.Lights, "It is old.")
	if l = m.LooseFiles(me, f); l.Fits() || m.Said[l.Lights[0].Key] != "It is old." {
		t.Error("an agent switched it off, or its words are gone")
	}
	m.Leave(l.Lights[0], "mine")
	if !m.LooseFiles(me, f).Fits() {
		t.Error("it is still on")
	}

	// A helper that changed what belongs to another part.
	m.Begin(2, me, 4)
	m.Works[len(m.Works)-1].Touched = []string{"wall", "door/a", "shed"}
	f.Files, f.Copies = map[string]string{"wall": "1"}, map[int]Copy{4: {}}
	if s := is(2, Unchecked, "helper"); !slices.Equal(s.Lights[0].Files, []string{"door/a"}) || !strings.Contains(s.Lights[0].Why, "Door") {
		t.Error(s.Lights)
	}
	// Another window's thread with the same number is not this one. What it brought into
	// the folder is still there, also when its copy is gone.
	if s := m.State(2, "s2", f); s.Work != nil || s.Fits() {
		t.Error(s)
	}
	f.Copies = nil
	is(2, Unchecked, "helper")
	m.Begin(1, me, 5)
	m.Works[len(m.Works)-1].Touched = []string{"door/a"}
	f.Copies = map[int]Copy{5: {}}
	is(2, Unchecked) // its own helper has been at the file since

	// Nobody has looked. Then nothing is missing, and nothing is wrong.
	if s := m.State(2, me, Facts{}); s.Is != Unseen || !s.Fits() {
		t.Error(s)
	}
}

// What was said about something is not said about the next time that it happens.
func TestANoteIsForOneTime(t *testing.T) {
	m := made(t, piece("Door", "door"))
	there, gone := Facts{Files: map[string]string{"door": "1"}}, Facts{Files: map[string]string{}}
	m.Look(me, there)
	m.Look(me, gone)
	s := m.State(1, me, gone)
	if len(s.Lights) != 1 {
		t.Fatal(s)
	}
	m.Explain(s.Lights, "The cat.")
	m.Leave(s.Lights[0], "fine")
	m.Look(me, gone)
	if s := m.State(1, me, gone); !s.Fits() || len(s.Noted) != 1 {
		t.Error("the note is lost while it holds")
	}
	m.Look(me, there)
	m.Look(me, gone)
	if s := m.State(1, me, gone); s.Fits() || m.Said[s.Lights[0].Key] != "" {
		t.Error("an old note keeps it dark")
	}
}

func TestAMapInABox(t *testing.T) {
	in := func(name string) Edit { e := piece(name, name); e.In = p("House"); return e }
	m := made(t, piece("House", "house"), in("roof"), in("floor"), piece("Garden", "garden", "House"))
	if h := m.Part(1); !m.Holds(1) || len(h.Files) != 0 || len(m.Errors()) != 0 {
		t.Fatal(h, m.Errors())
	}
	f := Facts{Files: map[string]string{"roof": "1"}}
	m.Prove(2, Proof{Mine: true, Print: m.Print(2, f.Files)})
	m.Look(me, f)
	if s := m.State(1, me, f); s.Is != Unchecked || s.Of != 2 || s.Built != 1 {
		t.Error(s)
	}
	if l := m.Lacks(4, me, f); len(l) != 1 || l[0].N != 1 {
		t.Error(l)
	}
	f.Files["floor"] = "1"
	if l := m.Lacks(4, me, f); len(l) != 0 {
		t.Error(l)
	}
	if b, of, _ := m.Count(me, f); b != 1 || of != 3 {
		t.Error(b, of)
	}
	if c := m.TakeOut(1); len(c.Parts) != 1 || len(c.Part(4).Needs) != 0 || len(m.Parts) != 4 {
		t.Error(c.Parts)
	}
}

// What a part is changes with a yes. What was checked does not count for something else.
func TestTake(t *testing.T) {
	m := made(t, piece("Door", "door"), piece("Wall", "wall"))
	to, err := m.Change([]Edit{{Part: 1, Done: p("it locks")}, {Part: 2, Name: p("Stone wall")}, piece("Roof", "roof", "Stone wall")}, nil, fine)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Changes part 1, Door", "before: it works", "after:  it locks", "Changes part 2, Wall", "New: part 3", "Needs first: Stone wall"} {
		if got := m.Difference(to); !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	files := map[string]string{"door": "1", "wall": "1"} // both are proven while the change waits
	for n := 1; n <= 2; n++ {
		m.Prove(n, Proof{Mine: true, Print: m.Print(n, files)})
	}
	m.Take(to)
	if a, b := m.State(1, me, Facts{Files: files}).Is, m.State(2, me, Facts{Files: files}).Is; a != Unchecked || b != Built {
		t.Error(a, b)
	}
	if m.Rename(2, "door") == nil || m.Rename(2, "") == nil || m.Part(2).Name != "Stone wall" {
		t.Error("a name twice, or none")
	}
}

func TestTheFile(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	if m, err := Read("/x"); m != nil || err != nil {
		t.Fatal(m, err)
	}
	l, err := Take("/x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Take("/x"); !errors.Is(err, ErrTaken) {
		t.Error(err)
	}
	if o, err := Take("/y"); err != nil {
		t.Error(err)
	} else {
		o.Release()
	}
	m := made(t, piece("Door", "door"))
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file("/x"), []byte(`{"format":1,`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read("/x"); !errors.Is(err, ErrBroken) {
		t.Error(err)
	}
	at, good, err := Rescue("/x", time.Unix(1, 0))
	if err != nil || good == nil || good.Part(1).Name != "Door" {
		t.Fatal(good, err)
	}
	if b, err := os.ReadFile(at); err != nil || string(b) != `{"format":1,` {
		t.Errorf("the broken file is not kept: %q %v", b, err)
	}
	if err := os.WriteFile(file("/x"), []byte(`{"format":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read("/x"); !errors.Is(err, ErrNewer) {
		t.Error(err)
	}
	l.Release()
	if l, err = Take("/x"); err != nil {
		t.Error("the lock is not let go of:", err)
	}
	l.Release()
}
