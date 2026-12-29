package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// ear hears when a text goes to the terminal. That is what a person waits for after
// a key, and it needs no look at the whole screen.
type ear struct {
	mu   sync.Mutex
	want []byte // nothing: whatever comes
	last []byte // the end of what came before, since a text can be cut in two
	when chan time.Time
}

func (e *ear) hear(p []byte) {
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.when == nil {
		return
	}
	e.last = append(e.last, p...)
	if bytes.Contains(e.last, e.want) {
		e.when <- now
		e.when = nil
		return
	}
	e.last = bytes.Clone(e.last[max(0, len(e.last)-len(e.want)):])
}

// until does something, and returns how long it took until the text came.
func (e *ear) until(want string, do func()) (time.Duration, error) {
	when := make(chan time.Time, 1)
	e.mu.Lock()
	e.want, e.last, e.when = []byte(want), nil, when
	e.mu.Unlock()
	from := time.Now()
	do()
	select {
	case at := <-when:
		return at.Sub(from), nil
	case <-time.After(10 * time.Second):
		e.mu.Lock()
		e.when = nil
		e.mu.Unlock()
		return 0, fmt.Errorf("%q does not come", want)
	}
}

// typing measures what a person feels: how long the window takes to open, and how
// long a key takes until it is on the screen, while more and more goes on. With
// -project it does that in a copy of that repository.
func typing(b *bench) error {
	n := or(b.n, 100)
	b.pace(time.Minute)
	if b.word == 0 {
		b.env = append(b.env, "FAKE_PACE=20ms") // about as fast as a quick model
	}
	if b.copied == "" {
		if err := b.project(); err != nil {
			return err
		}
	} else if out, err := exec.Command("git", "clone", "-q", "--local", b.copied, b.app).CombinedOutput(); err != nil {
		return fmt.Errorf("git clone: %w\n%s", err, out)
	}
	if err := b.third("2000"); err != nil {
		return err
	}
	var failed error
	first, err := b.ear.until("Do you trust", func() { failed = b.start() })
	if failed != nil || err != nil {
		return errors.Join(failed, err)
	}
	b.say("the first window asks after %s", first.Round(time.Millisecond))
	if err := b.pick("Do you trust this folder?"); err != nil {
		return err
	}
	if err := b.here("That was all."); err != nil {
		return err
	}
	b.meter.stage("run")
	b.s.Paste("Remember this. " + strings.Repeat("A long text to page through. ", 1000) + "That is all.")
	b.s.Press("enter")
	if err := b.s.Wait(time.Minute, "That is all."); err != nil {
		return err
	}
	if err := b.watch(2 * time.Second); err != nil { // so that nobody writes any more
		return err
	}
	b.picture("nobody writes")
	if err := b.keys("nobody writes", n); err != nil {
		return err
	}
	if err := b.scroll(n); err != nil {
		return err
	}
	b.tell("flood")
	if err := b.keys("Claude Code writes", n); err != nil {
		return err
	}
	b.s.Press("ctrl+]", "2")
	b.tell("flood")
	if err := b.keys("Claude Code and Codex write", n); err != nil {
		return err
	}
	if err := b.quit(); err != nil {
		return err
	}

	if err := b.third("on"); err != nil {
		return err
	}
	from := time.Now()
	if err := b.start(); err != nil {
		return err
	}
	if err := b.here("a colored part"); err != nil {
		return err
	}
	b.say("the second window has all tiles ready after %s", took(from))
	b.meter.stage("run")
	b.picture("the third tile writes")
	if err := b.keys("the third tile writes without a pause", n); err != nil {
		return err
	}
	for _, i := range []string{"1", "2"} {
		b.s.Press("ctrl+]", i)
		b.tell("flood")
	}
	return b.keys("and the other two write too", n)
}

// keys types n letters, about ten a second like a fast typist, and says how long
// each took until it was on the screen.
func (b *bench) keys(what string, n int) error {
	return b.time(what+", a key", n, func(i int) (string, func()) {
		if i%20 == 0 {
			b.s.Press("ctrl+c") // empties the prompt
		}
		r := rune(0x4e00 + i) // no other text here has these
		return string(r), func() { b.s.T.Key(tea.KeyPressMsg{Code: r, Text: string(r)}) }
	})
}

// scroll goes up a page and down again in the first tile.
func (b *bench) scroll(n int) error {
	return b.time("a page up or down", n, func(i int) (string, func()) {
		return "", func() { b.s.Press([]string{"pgup", "pgdown"}[i%2]) }
	})
}

// time does something n times, and says how long each took until the text was on
// the screen that has to follow.
func (b *bench) time(what string, n int, next func(i int) (text string, do func())) error {
	before, _ := read(b.cmd.Process.Pid)
	began, drew := time.Now(), b.drew.Load()
	var all []time.Duration
	for i := range n {
		text, do := next(i)
		d, err := b.ear.until(text, do)
		if err != nil {
			return fmt.Errorf("%s: %w\n%s", what, err, b.s.Text())
		}
		all = append(all, d)
		time.Sleep(time.Duration(40+i*37%60) * time.Millisecond)
	}
	b.s.Press("ctrl+c")
	after, _ := read(b.cmd.Process.Pid)
	took := time.Since(began).Seconds()
	slices.Sort(all)
	at := func(p int) time.Duration { return all[min(n-1, n*p/100)].Round(100 * time.Microsecond) }
	b.say("%s: half within %s, 95%% within %s, the slowest %s; %.0f%% of one core, %.0f KB a second drawn, %.0f MB",
		what, at(50), at(95), at(100), 100*(after.cpu-before.cpu)/took, float64(b.drew.Load()-drew)/1024/took, after.rss)
	return nil
}
