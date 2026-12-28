// Package contracttest checks what the window relies on in every adapter, with
// the adapter's stand-in. The stand-in has to know these prompts:
//
//	"run ..."      asks to run the command, unless its mode is auto, and ends
//	               the turn after a no
//	"question"     asks something, and repeats the answers
//	"slow"         says something, then works until it is stopped
//	"call echo {}" uses Border-line's own tool of this name, and repeats the answer
//	"flood"        says something in thousands of pieces
//	"serve"        starts a command that goes on after the turn
//	"crash"        writes "crashed on purpose" to its error output and ends
//	anything else  gives a plain answer that repeats all parts, the last first
//
// With each plain answer it has to say that the conversation is fuller.
//
// An adapter could say one thing to the window and another to the tool. So
// the stand-in also has to write down what it was sent and what it ran, with
// lines, note and ran in internal/fake.
package contracttest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
)

const limit = 15 * time.Second

// talk is a conversation with the stand-in, and everything it said so far.
type talk struct {
	*testing.T
	provider.Session
	said []provider.Event
	mark string // in the environment of all its processes
	log  string // the folder where the stand-in writes down what happens
	open func(*testing.T, provider.Options) *talk
}

// Run starts the stand-in for command with an adapter's start function, once
// for each promise.
func Run(t *testing.T, command string, start func(provider.Options) (provider.Session, error)) {
	tool := filepath.Join(faketest.Tools(t), command)
	begin := func(t *testing.T, o provider.Options, signedOut string) (*talk, error) {
		k := &talk{T: t, mark: "CONTRACT_TEST=" + t.TempDir(), log: t.TempDir()}
		o.Command, o.Dir, o.Mode = cmp.Or(o.Command, tool), t.TempDir(), cmp.Or(o.Mode, provider.Ask)
		o.Tools = []provider.Tool{echo}
		o.Env = append(os.Environ(), "FAKE_PACE=0s", "FAKE_LOG="+k.log, "FAKE_SIGNED_OUT="+signedOut, k.mark)
		s, err := start(o)
		if err == nil {
			t.Cleanup(s.Close)
		}
		k.Session = s
		return k, err
	}
	var open func(*testing.T, provider.Options) *talk
	open = func(t *testing.T, o provider.Options) *talk {
		t.Helper()
		k, err := begin(t, o, "")
		if err != nil {
			t.Fatal(err)
		}
		k.open = open
		k.ready()
		return k
	}
	// These are written before anything runs at the same time. A program that
	// starts in that moment would hold the file open too, and then the system
	// refuses to run it.
	script := func(text string, args ...any) string {
		file := filepath.Join(t.TempDir(), command)
		if err := os.WriteFile(file, fmt.Appendf(nil, text, args...), 0o700); err != nil {
			t.Fatal(err)
		}
		return file
	}
	now := filepath.Join(t.TempDir(), "now")
	goesOn, hearsNothing := script(stubborn, tool), script(deaf, tool, now)
	for name, check := range map[string]func(*talk){
		"one end for each prompt":         (*talk).prompts,
		"it says how full it is":          (*talk).context,
		"others are told apart":           (*talk).others,
		"a mode reaches the tool":         (*talk).modes,
		"a model reaches the tool":        (*talk).models,
		"a conversation is opened again":  (*talk).resumes,
		"an answer counts, and only once": (*talk).answers,
		"a yes for the session":           (*talk).sessionYes,
		"a reply reaches the tool":        (*talk).replies,
		"Border-line's own tool is used":  (*talk).calls,
		"a stop takes a call back":        (*talk).stopCall,
		"a stop ends the turn":            (*talk).stop,
		"a stop takes back what is asked": (*talk).stopAsking,
		"the window can fall behind":      (*talk).behind,
		"what goes on is told":            (*talk).goesOn,
		"a crash is told":                 (*talk).crash,
		"closing during a question too":   (*talk).closeAsking,
	} {
		t.Run(name, func(t *testing.T) { t.Parallel(); check(open(t, provider.Options{})) })
	}
	t.Run("nobody is signed in", func(t *testing.T) {
		t.Parallel()
		if k, err := begin(t, provider.Options{}, "yes"); err == nil {
			wait[provider.SignedOut](k)
		} else if !errors.Is(err, provider.ErrSignedOut) {
			t.Error(err)
		}
	})
	t.Run("closing leaves nothing", func(t *testing.T) {
		t.Parallel()
		open(t, provider.Options{Command: goesOn}).close()
	})
	t.Run("a prompt that can't be sent", func(t *testing.T) {
		t.Parallel()
		open(t, provider.Options{Command: hearsNothing}).unheard(now)
	})
}

// stubborn is a tool that goes on when its input is closed, and when it is
// asked to end.
const stubborn = `#!/bin/bash
tool=%q
[ -p /dev/stdin ] || exec "$tool" "$@"
trap '' TERM HUP INT
"$tool" "$@"
sleep 60
`

// deaf is a tool that closes its input when a file appears, and runs on. It
// hands the input on until then, also the part of a line that a read has when
// its time is up. Asked something without a connection, such as whether the
// person is signed in, it answers as usual.
const deaf = `#!/bin/bash
tool=%q now=%q
[ -p /dev/stdin ] || exec "$tool" "$@"
exec "$tool" "$@" < <(
	while [ ! -e "$now" ]; do IFS= read -r -t 0.05 part && part+=$'\n'; printf %%s "$part"; done
	exec <&-
	touch "$now.done"
	exec sleep 60
)
`

// next reads events until ok says it is the one.
func (k *talk) next(what string, ok func(provider.Event) bool) provider.Event {
	k.Helper()
	end := time.After(limit)
	for {
		select {
		case e, open := <-k.Events():
			if !open {
				k.Fatalf("the events ended before %s: %#v", what, k.said)
			}
			k.said = append(k.said, e)
			if ok(e) {
				return e
			}
		case <-end:
			k.Fatalf("no %s: %#v", what, k.said)
		}
	}
}

func wait[E provider.Event](k *talk) E {
	k.Helper()
	var want E
	e := k.next(fmt.Sprintf("%T", want), func(e provider.Event) bool { _, ok := e.(E); return ok })
	return e.(E)
}

// rest reads all events up to the end of them.
func (k *talk) rest() {
	k.Helper()
	end := time.After(limit)
	for {
		select {
		case e, open := <-k.Events():
			if !open {
				return
			}
			k.said = append(k.said, e)
		case <-end:
			k.Fatalf("the events never ended: %#v", k.said)
		}
	}
}

func (k *talk) send(text string) {
	k.Helper()
	if err := k.Send(text, ""); err != nil {
		k.Fatalf("%q was not sent: %v", text, err)
	}
}

// turns checks how many turns began and ended.
func (k *talk) turns(want int) {
	k.Helper()
	began, ended := 0, 0
	for _, e := range k.said {
		switch e.(type) {
		case provider.TurnStarted:
			began++
		case provider.TurnEnded:
			ended++
		}
	}
	if began != want || ended != want {
		k.Errorf("%d turns began and %d ended, want %d of both: %#v", began, ended, want, k.said)
	}
}

// ready comes before anything that belongs to a prompt.
func (k *talk) ready() {
	k.Helper()
	wait[provider.Ready](k)
	for _, e := range k.said {
		switch e.(type) {
		case provider.Ready, provider.Limits, provider.Context, provider.Notice, provider.Status, provider.ModeChanged, provider.ModelChanged:
		default:
			k.Errorf("%#v came before Ready", e)
		}
	}
}

func (k *talk) prompts() {
	for range 2 {
		k.send("hello")
		if e := wait[provider.TurnEnded](k); e.Err != "" || e.Interrupted {
			k.Errorf("%+v", e)
		}
	}
	switch id := k.ID(); {
	case id == "":
		k.Error("there is a conversation, but no ID to open it again")
	case !session.Resumable(id):
		k.Errorf("a saved session drops the ID %q", id)
	}
	k.Close()
	k.rest()
	k.turns(2)
}

// others checks that what the person did not write reaches the tool too, and as
// a part of its own. The stand-in answers with the last part first.
func (k *talk) others() {
	if err := k.Send("hello", "a report"); err != nil {
		k.Fatal(err)
	}
	if text := wait[provider.TextDone](k).Text; !strings.Contains(text, "hello\n\na report") {
		k.Errorf("it got %q", text)
	}
	wait[provider.TurnEnded](k)
}

// context checks that the conversation fills up. An adapter may only find out
// once a turn has ended.
func (k *talk) context() {
	k.send("hello")
	first := wait[provider.Context](k)
	k.send("hello")
	second := k.next("a higher count", func(e provider.Event) bool {
		c, ok := e.(provider.Context)
		return ok && c != first
	}).(provider.Context)
	if first.Used <= 0 || second.Used <= first.Used || second.Used > 1 {
		k.Errorf("%v, then %v", first, second)
	}
}

func (k *talk) modes() {
	for _, m := range []provider.Mode{provider.Auto, provider.Ask} {
		if err := k.SetMode(m); err != nil {
			k.Fatal(err)
		}
		if e := wait[provider.ModeChanged](k); e.Mode != m || e.Refused != "" {
			k.Errorf("asked for %s, got %+v", m, e)
		}
		k.worksIn(m)
		k.open(k.T, provider.Options{Mode: m}).worksIn(m)
	}
}

// worksIn checks that a command needs a yes unless the mode is auto.
func (k *talk) worksIn(m provider.Mode) {
	k.Helper()
	k.send("run echo hi")
	first := k.next("question or end", func(e provider.Event) bool {
		_, asks := e.(provider.Approval)
		_, ends := e.(provider.TurnEnded)
		return asks || ends
	})
	a, asks := first.(provider.Approval)
	if asks != (m == provider.Ask) {
		k.Errorf("asked in the mode %s: %v", m, asks)
	}
	if asks {
		_ = k.Approve(a.ID, provider.Deny)
		wait[provider.TurnEnded](k)
	}
}

func (k *talk) models() {
	var name string
	for _, e := range k.said {
		if r, ok := e.(provider.Ready); ok && len(r.Models) > 0 {
			name = r.Models[len(r.Models)-1].ID
		}
	}
	if name == "" {
		return // it offers none
	}
	if err := k.SetModel(name); err != nil {
		k.Fatal(err)
	}
	if e := wait[provider.ModelChanged](k); e.Refused != "" {
		k.Errorf("%+v", e)
	}
	k.send("hello")
	wait[provider.TurnEnded](k)
	k.heard(name)
}

func (k *talk) resumes() {
	k.send("hello")
	wait[provider.TurnEnded](k)
	id := k.ID()
	k.Close()
	k = k.open(k.T, provider.Options{Resume: id})
	k.heard(id)
	k.send("hello")
	wait[provider.TurnEnded](k)
	if k.ID() != id {
		k.Errorf("opened %q, and now it is %q", id, k.ID())
	}
}

// heard checks that the tool was sent this text or got it as an argument.
func (k *talk) heard(text string) {
	k.Helper()
	files, _ := filepath.Glob(filepath.Join(k.log, "*"))
	for _, f := range files {
		if b, _ := os.ReadFile(f); bytes.Contains(b, []byte(text)) {
			return
		}
	}
	k.Errorf("%q never reached the tool", text)
}

// ran checks which commands the tool ran so far.
func (k *talk) ran(want string) {
	k.Helper()
	if got, _ := os.ReadFile(filepath.Join(k.log, "ran")); string(got) != want {
		k.Errorf("the tool ran %q, want %q", got, want)
	}
}

func (k *talk) answers() {
	k.send("run echo hi")
	a := wait[provider.Approval](k)
	if !strings.Contains(a.Subject, "echo hi") || a.Question == "" {
		k.Errorf("this does not say what would run: %+v", a)
	}
	if err := k.Approve("nobody asked this", provider.Allow); !errors.Is(err, provider.ErrStale) {
		k.Errorf("an answer to nothing gives %v", err)
	}
	if err := k.Reply("nobody asked this", nil); !errors.Is(err, provider.ErrStale) {
		k.Errorf("a reply to nothing gives %v", err)
	}
	if err := k.Approve(a.ID, provider.Deny); err != nil {
		k.Error(err)
	}
	if err := k.Approve(a.ID, provider.Allow); !errors.Is(err, provider.ErrStale) {
		k.Errorf("a second answer gives %v", err)
	}
	wait[provider.TurnEnded](k)
	k.ran("")

	k.send("run echo hi")
	if err := k.Approve(wait[provider.Approval](k).ID, provider.Allow); err != nil {
		k.Error(err)
	}
	wait[provider.TurnEnded](k)
	k.ran("echo hi\n")
	k.turns(2)
}

func (k *talk) sessionYes() {
	k.send("run echo hi")
	a := wait[provider.Approval](k)
	if a.Session == "" {
		return // it can't limit a yes to the session
	}
	if err := k.Approve(a.ID, provider.AllowSession); err != nil {
		k.Error(err)
	}
	wait[provider.TurnEnded](k)
	k.worksIn(provider.Auto) // no question, as in auto
	k.ran("echo hi\necho hi\n")
}

func (k *talk) replies() {
	k.send("question")
	q := wait[provider.Question](k)
	answers := map[string][]string{}
	for i, item := range q.Items {
		answers[item.ID] = []string{fmt.Sprintf("answer %d", i)}
		if len(item.Options) > 0 {
			answers[item.ID] = []string{item.Options[0].Label}
		}
	}
	if len(answers) == 0 {
		k.Fatalf("a question that asks nothing: %+v", q)
	}
	if err := k.Reply(q.ID, answers); err != nil {
		k.Error(err)
	}
	if err := k.Reply(q.ID, answers); !errors.Is(err, provider.ErrStale) {
		k.Errorf("a second reply gives %v", err)
	}
	text := wait[provider.TextDone](k).Text
	for _, a := range answers {
		if !strings.Contains(text, a[0]) {
			k.Errorf("the answer %q did not reach the tool. It says %q", a[0], text)
		}
	}
	wait[provider.TurnEnded](k)
}

// echo is a tool that Border-line could offer.
var echo = provider.Tool{
	Name: "echo", About: "Says it again", Schema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
	Title: func(args json.RawMessage) string { return "Say it again: " + string(args) },
}

func (k *talk) calls() {
	for i, ok := range []bool{true, false} {
		k.said = nil
		k.send(`call echo {"text":"hi"}`)
		c := wait[provider.Call](k)
		var args struct{ Text string }
		if json.Unmarshal(c.Args, &args) != nil || c.Tool != "echo" || args.Text != "hi" {
			k.Errorf("%+v, %s", c, c.Args)
		}
		for _, e := range k.said {
			if a, is := e.(provider.Approval); is {
				k.Errorf("Border-line decides about its own tools, and the person was asked %+v", a)
			}
		}
		answer := fmt.Sprintf("answer <%d> & more", i)
		if err := k.Result("nobody asked this", answer, ok); !errors.Is(err, provider.ErrStale) {
			k.Errorf("a result for nothing gives %v", err)
		}
		if err := k.Result(c.ID, answer, ok); err != nil {
			k.Error(err)
		}
		if err := k.Result(c.ID, answer, ok); !errors.Is(err, provider.ErrStale) {
			k.Errorf("a second result gives %v", err)
		}
		if d := wait[provider.ToolDone](k); d.OK != ok || d.Output != answer {
			k.Errorf("%+v", d)
		}
		if d := wait[provider.TextDone](k); !strings.Contains(d.Text, answer) {
			k.Errorf("the agent got %q", d.Text)
		}
		wait[provider.TurnEnded](k)
		steps := 0
		for _, e := range k.said {
			if s, is := e.(provider.ToolStarted); is {
				if steps++; s.Title != `Say it again: {"text":"hi"}` || s.Own != "echo" {
					k.Errorf("the step is %+v", s)
				}
			}
		}
		if steps != 1 {
			k.Errorf("%d steps", steps)
		}
		k.turns(1)
	}
}

func (k *talk) stopCall() {
	k.send(`call echo {}`)
	c := wait[provider.Call](k)
	if err := k.Interrupt(); err != nil {
		k.Fatal(err)
	}
	if e := wait[provider.Closed](k); e.ID != c.ID {
		k.Errorf("%+v was closed, not %+v", e, c)
	}
	if e := wait[provider.TurnEnded](k); !e.Interrupted {
		k.Errorf("%+v", e)
	}
	if err := k.Result(c.ID, "too late", true); !errors.Is(err, provider.ErrStale) {
		k.Errorf("a late result gives %v", err)
	}
}

func (k *talk) stop() {
	k.send("slow")
	wait[provider.TextDone](k)
	if err := k.Interrupt(); err != nil {
		k.Fatal(err)
	}
	if e := wait[provider.TurnEnded](k); !e.Interrupted || e.Err != "" {
		k.Errorf("%+v", e)
	}
	k.send("hello")
	if e := wait[provider.TurnEnded](k); e.Interrupted || e.Err != "" {
		k.Errorf("the next prompt gives %+v", e)
	}
	k.turns(2)
}

// stopAsking stops the tool while it waits for an answer. The question has to
// leave the screen, and a late answer must not reach the tool.
func (k *talk) stopAsking() {
	k.send("run echo hi")
	a := wait[provider.Approval](k)
	if err := k.Interrupt(); err != nil {
		k.Fatal(err)
	}
	// Also while the tool has not closed its question yet.
	if err := k.Approve(a.ID, provider.Allow); !errors.Is(err, provider.ErrStale) {
		k.Errorf("a yes right after the stop gives %v", err)
	}
	k.stopped(a.ID)
	if err := k.Approve(a.ID, provider.Allow); !errors.Is(err, provider.ErrStale) {
		k.Errorf("a yes after the stop gives %v", err)
	}
	k.send("question")
	q := wait[provider.Question](k)
	k.stopped(q.ID)
	if err := k.Reply(q.ID, nil); !errors.Is(err, provider.ErrStale) {
		k.Errorf("a reply after the stop gives %v", err)
	}
	k.turns(2)
	k.ran("")
}

// stopped stops a turn and waits until its question is closed too.
func (k *talk) stopped(question string) {
	k.Helper()
	if err := k.Interrupt(); err != nil {
		k.Fatal(err)
	}
	closed, ended := false, false
	k.next("end of the turn and of its question", func(e provider.Event) bool {
		switch e := e.(type) {
		case provider.Closed:
			closed = closed || e.ID == question
		case provider.TurnEnded:
			ended = e.Interrupted
		}
		return closed && ended
	})
}

// behind asks for the ID while the adapter waits for the window to take events.
// The window takes none before it has the answer.
func (k *talk) behind() {
	k.send("flood")
	for end := time.Now().Add(limit); len(k.Events()) < cap(k.Events()); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			k.Fatalf("only %d events", len(k.Events()))
		}
	}
	answered := make(chan struct{})
	go func() { k.ID(); close(answered) }()
	select {
	case <-answered:
	case <-time.After(limit):
		k.Error("ID waits for a lock that is held during Emit")
	}
}

func (k *talk) goesOn() {
	k.send("serve")
	wait[provider.TurnEnded](k)
	var last provider.Behind
	for _, e := range k.said {
		if b, ok := e.(provider.Behind); ok {
			last = b
		}
	}
	if len(last.Tasks) != 1 || last.Tasks[0].What == "" {
		k.Errorf("after the turn a command goes on, and the window hears %+v", last)
	}
	if err := k.Interrupt(); err != nil {
		k.Fatal(err)
	}
	k.next("end of the command, or wish to start again", func(e provider.Event) bool {
		b, ended := e.(provider.Behind)
		_, again := e.(provider.Renew)
		return ended && len(b.Tasks) == 0 || again
	})
}

func (k *talk) crash() {
	k.send("crash")
	if e := wait[provider.TurnEnded](k); e.Err == "" || e.Interrupted {
		k.Errorf("%+v", e)
	}
	k.rest()
	k.turns(1)
	if e, ok := k.said[len(k.said)-1].(provider.Exited); !ok || !strings.Contains(e.Err, "crashed on purpose") {
		k.Errorf("the last event is not the end with the tool's own words: %#v", k.said[len(k.said)-1])
	}
	if err := k.Send("hello", ""); err == nil {
		k.Error("a prompt was taken by a tool that has ended")
	}
}

// unheard sends a prompt to a tool that no longer reads its input. Such a tool
// can't be told to stop either, so it has to end.
func (k *talk) unheard(now string) {
	if err := os.WriteFile(now, nil, 0o600); err != nil {
		k.Fatal(err)
	}
	for end := time.Now().Add(limit); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(now + ".done"); err == nil {
			break
		}
		if time.Now().After(end) {
			k.Fatal("the stand-in did not close its input")
		}
	}
	_ = k.Send("hello", "") // the adapter may only find out later
	if e := wait[provider.TurnEnded](k); e.Err == "" || e.Interrupted {
		k.Errorf("%+v", e)
	}
	k.rest()
	k.turns(1)
	if e, ok := k.said[len(k.said)-1].(provider.Exited); !ok || e.Err == "" {
		k.Errorf("the last event does not say why the tool was ended: %#v", k.said[len(k.said)-1])
	}
	if err := k.Send("hello", ""); err == nil {
		k.Error("a prompt was taken for a tool that has ended")
	}
	k.closed()
}

func (k *talk) close() {
	k.send("slow")
	wait[provider.TextDone](k)
	k.closed()
}

func (k *talk) closeAsking() {
	k.send("run echo hi")
	wait[provider.Approval](k)
	k.closed()
}

func (k *talk) closed() {
	k.Helper()
	k.Close()
	files, _ := filepath.Glob("/proc/[0-9]*/environ")
	for _, f := range files {
		if env, _ := os.ReadFile(f); bytes.Contains(env, []byte(k.mark)) {
			cmd, _ := os.ReadFile(filepath.Join(filepath.Dir(f), "cmdline"))
			k.Errorf("still running after Close: %q", cmd)
		}
	}
	k.rest()
}
