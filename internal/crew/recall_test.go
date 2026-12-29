package crew

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestRefusalsDoNotAsk(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	turn := b.turn(Lead)
	for _, want := range [][]Wish{nil, wishes(" ")} {
		if ns, asked, err := b.Propose(turn, want, false); err == nil || asked || len(ns) != 0 {
			t.Fatal(ns, asked, err)
		}
	}
	if asked, err := b.Tell(turn, "t1", " "); err == nil || asked {
		t.Fatal(asked, err)
	}
	if len(b.Questions()) != 0 {
		t.Fatal(b.Questions())
	}
}
func TestWakeTransfersWatchers(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	b.give("t1", "a")
	b.ends("t1", Done, "done")
	if b.Woke("t1") == 0 {
		t.Fatal("did not wake")
	}
	task, _ := b.Task(1)
	if len(task.Later) != 0 || len(task.Waits) != 1 || task.Waits[0] != Lead {
		t.Fatal(task)
	}
}
func TestAgentStopDropsQueuedMessage(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "a")
	turn := b.turn(Lead)
	if asked, err := b.Tell(turn, "t1", "extra"); asked || err != nil {
		t.Fatal(asked, err)
	}
	if err := b.StopTask(turn, "t1"); err != nil {
		t.Fatal(err)
	}
	for _, m := range b.Mail("t1") {
		if m.Text == "extra" {
			t.Fatal(m)
		}
	}
}
func TestRecallLeavesOtherMailWaiting(t *testing.T) {
	b := start(t, usual)
	b.ends(Lead, Done, "")
	b.Note(Lead, "notice")
	id := b.Write(Lead, "first")
	turn, err := b.Begin(Lead, id)
	if err != nil {
		t.Fatal(err)
	}
	next := b.Write(Lead, "second")
	back := b.Recalled(turn)
	if len(back) != 1 || back[0].N != id {
		t.Fatal(back)
	}
	mail := b.Mail(Lead)
	if len(mail) != 2 || mail[1].N != next {
		t.Fatal(mail)
	}
	for _, m := range mail {
		if m.Way != Waiting || m.Turn != 0 {
			t.Fatal(m)
		}
	}
}

func TestTakeBackOne(t *testing.T) {
	b := start(t, usual)
	first := b.Write(Lead, "same")
	second := b.Write(Lead, "same")
	b.Note(Lead, "note")
	mail := b.Mail(Lead)
	note := mail[len(mail)-1].N
	for _, id := range []int{0, note, mail[0].N} {
		if _, ok := b.TakeBackOne(id); ok {
			t.Fatal(id)
		}
	}
	if m, ok := b.TakeBackOne(second); !ok || m.N != second || m.Text != "same" {
		t.Fatal(m, ok)
	}
	if _, ok := b.TakeBackOne(second); ok {
		t.Fatal("returned twice")
	}
	b.ends(Lead, Done, "")
	turn, err := b.Begin(Lead, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.TakeBackOne(first); ok {
		t.Fatal("in flight")
	}
	b.Gone(turn, "lost")
	if _, ok := b.TakeBackOne(first); ok {
		t.Fatal("uncertain")
	}
}

func TestStoppingLastChildReleasesParentReport(t *testing.T) {
	b := start(t, usual)
	b.hands(Lead, "parent")
	b.give("t1", "parent")
	b.hands("t1", "child")
	b.ends("t1", Done, "parent done")
	if err := b.StopTask(b.turn(Lead), "t2"); err != nil {
		t.Fatal(err)
	}
	for _, m := range b.Mail(Lead) {
		if m.Kind == Report && m.From == "t1" && m.Text == "parent done" {
			return
		}
	}
	t.Fatal(b.Mail(Lead))
}

// Recalled removes human mail before over sees it. Only human mail can
// become Unclear, so the queue alone cannot distinguish true from false.
// Check the certainty passed to over without relying on lines or spacing.
func TestRecallIsCertain(t *testing.T) {
	isTrue := func(e ast.Expr) bool { id, ok := e.(*ast.Ident); return ok && id.Name == "true" }
	f, err := parser.ParseFile(token.NewFileSet(), "crew.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Recalled" {
			continue
		}
		for n := range ast.Preorder(fn.Body) {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 3 {
				continue
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "over" && isTrue(call.Args[2]) {
				return
			}
		}
	}
	t.Fatal("a recall must tell over that delivery was ruled out")
}
