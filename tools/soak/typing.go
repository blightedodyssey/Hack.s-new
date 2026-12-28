package main

import (
	"bytes"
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

// typing measures what a person feels: how long the window takes to open, how long
// a key takes until it is on the screen, and what the window needs meanwhile. With
// -project it does that in a copy of that repository.
func typing(b *bench) error {
	n := or(b.n, 100)
	b.pace(time.Minute)
	if b.project2 == "" {
		if err := b.project(); err != nil {
			return err
		}
	} else if out, err := exec.Command("git", "clone", "-q", "--local", b.project2, b.app).CombinedOutput(); err != nil {
		return fmt.Errorf("git clone: %w\n%s", err, out)
	}
	if err := b.third("on"); err != nil {
		return err
	}
	first, err := b.ear.until("Do you trust", func() { err2 := b.start(); _ = err2 })
	if err != nil {
		return err
	}
	b.say("the first window asks after %s", first.Round(time.Millisecond))
	if err := b.pick("Do you trust this folder?"); err != nil {
		return err
	}
	if err := b.here("a colored part"); err != nil {
		return err
	}
	if err := b.quit(); err != nil {
		return err
	}

	from := time.Now()
	if err := b.start(); err != nil {
		return err
	}
	if err := b.here("a colored part"); err != nil {
		return err
	}
	b.say("the next one has all tiles ready after %s", took(from))
	stop := func(tile string) { b.s.Press("ctrl+]", tile, "ctrl+]", "s") }
	_ = stop

	keys := func(stage string) error {
		b.meter.stage(stage)
		before, _ := read(b.cmd.Process.Pid)
		began, drew := time.Now(), b.drew.Load()
		var all []time.Duration
		for i := range n {
			r := rune(0x4e00 + i) // no other text here has these
			d, err := b.ear.until(string(r), func() { b.s.T.Key(tea.KeyPressMsg{Code: r, Text: string(r)}) })
			if err != nil {
				return fmt.Errorf("%s: %w\n%s", stage, err, b.s.Text())
			}
			all = append(all, d)
			if i%20 == 19 {
				b.s.Press("ctrl+c") // empties the prompt
			}
			time.Sleep(time.Duration(40+i*37%60) * time.Millisecond)
		}
		b.s.Press("ctrl+c")
		b.tellTimes(stage+", a key", all, before, began, drew)
		return nil
	}
	if err := keys("one tile writes without a pause"); err != nil {
		return err
	}
	for _, i := range []string{"1", "2"} {
		b.s.Press("ctrl+]", i)
		b.tell("flood")
	}
	if err := keys("all three write"); err != nil {
		return err
	}
	return nil
}

func (b *bench) tellTimes(what string, all []time.Duration, before look, began time.Time, drew int64) {
	after, _ := read(b.cmd.Process.Pid)
	took := time.Since(began).Seconds()
	slices.Sort(all)
	at := func(p int) time.Duration { return all[min(len(all)-1, len(all)*p/100)].Round(100 * time.Microsecond) }
	b.say("%s: half within %s, 95%% within %s, the slowest %s; %.0f%% of one core, %.0f KB a second drawn, %.0f MB",
		strings.TrimSpace(what), at(50), at(95), at(100), 100*(after.cpu-before.cpu)/took, float64(b.drew.Load()-drew)/1024/took, after.rss)
}
