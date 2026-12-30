package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// orchestra measures the orchestrator's window: how long it takes to come up,
// with the service that it starts, how long a key in the lead's tile takes
// until it is on the screen, and what the service, the lead and its helpers
// take while they wait. Then it closes the terminal's view, opens it again and
// says how long that took, and stops the service.
func orchestra(b *bench) error {
	n := or(b.n, 100)
	length := or(b.length, 2*time.Minute)
	b.pace(length)
	// The path of a socket can't be long, and that of the home folder often is.
	run, err := os.MkdirTemp("", "bl-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(run)
	b.env = append(b.env, "XDG_RUNTIME_DIR="+run)
	defer b.stopService()
	// Two helpers at once, so that the work has more than one tile.
	settings := filepath.Join(b.home, ".config", "borderline", "config.toml")
	if err := os.WriteFile(settings, []byte("helpers = 2\n"), 0o600); err != nil {
		return err
	}
	if err := b.project(); err != nil {
		return err
	}
	var failed error
	first, err := b.ear.until("Do you trust", func() { failed = b.start("orchestrator") })
	if failed != nil || err != nil {
		return errors.Join(failed, err)
	}
	b.say("the first window asks after %s, with a new service", first.Round(time.Millisecond))
	if err := b.pick("Do you trust this folder?"); err != nil {
		return err
	}
	from := time.Now()
	if err := b.lead(); err != nil {
		return err
	}
	b.say("the lead is ready %s after the yes", took(from))
	b.meter.stage("lead")
	if err := b.watch(10 * time.Second); err != nil {
		return err
	}
	if err := b.leadKeys("the lead alone, a key", n); err != nil {
		return err
	}
	b.tell(`call start_threads {"threads":[{"title":"one","task":"slow"},{"title":"two","task":"slow"}]}`)
	if err := b.s.Wait(time.Minute, "Start these 2 threads?"); err != nil {
		return err
	}
	time.Sleep(time.Second) // a box only counts an answer once it can have been read
	b.s.Type("y")
	b.s.Press("enter")
	from = time.Now()
	for ; strings.Count(b.s.Text(), " working ") < 2; time.Sleep(20 * time.Millisecond) {
		if b.s.T.Exited() || time.Since(from) > time.Minute {
			return fmt.Errorf("the helpers did not start:\n%s", b.s.Text())
		}
	}
	b.say("two helpers work %s after the yes", took(from))
	if err := b.watch(10 * time.Second); err != nil {
		return err
	}
	b.meter.stage("run") // the helpers work
	if err := b.halves(length, b.watch); err != nil {
		return err
	}
	b.s.Press("ctrl+]", "1")
	if err := b.leadKeys("two helpers work, a key in the lead", n); err != nil {
		return err
	}
	// The person closes the view, and opens it again.
	b.meter.stage("again")
	if err := b.leave(); err != nil {
		return err
	}
	from = time.Now()
	if err := b.start("orchestrator"); err != nil {
		return err
	}
	if err := b.s.Wait(time.Minute, "one"); err != nil {
		return err
	}
	b.say("the window is back after %s", took(from))
	return b.watch(5 * time.Second)
}

// lead starts the agent in the only tile and waits until it is ready.
func (b *bench) lead() error {
	if err := b.s.Wait(time.Minute, "asleep"); err != nil {
		return err
	}
	b.s.Press("ctrl+]", "1", "ctrl+]", "r")
	for end := time.Now().Add(5 * time.Minute); !strings.Contains(b.s.Text(), " ready "); time.Sleep(20 * time.Millisecond) {
		if b.s.T.Exited() || time.Now().After(end) {
			return fmt.Errorf("the lead did not come up:\n%s", b.s.Text())
		}
	}
	return nil
}

// leadKeys types n letters into the lead's prompt, as keys does.
func (b *bench) leadKeys(what string, n int) error {
	b.s.Press("ctrl+]", "1")
	time.Sleep(200 * time.Millisecond)
	if err := b.time(what, n, func(i int) (string, func(), error) {
		var err error
		if i > 0 && i%20 == 0 {
			_, err = b.ear.until("", func() { b.s.Press("ctrl+c") })
			time.Sleep(50 * time.Millisecond)
		}
		r := rune(0x4e00 + i)
		return string(r), func() { b.s.T.Key(tea.KeyPressMsg{Code: r, Text: string(r)}) }, err
	}); err != nil {
		return err
	}
	_, err := b.ear.until("", func() { b.s.Press("ctrl+c") })
	return err
}

// leave closes the view and lets all go on.
func (b *bench) leave() error {
	b.photos.Wait()
	b.s.Press("ctrl+]", "q")
	if err := b.s.Wait(time.Minute, "Leave it running"); err != nil {
		return err
	}
	if err := b.pick("Quit now?"); err != nil { // the second choice leaves it running
		return err
	}
	for from := time.Now(); !b.s.T.Exited(); time.Sleep(20 * time.Millisecond) {
		if time.Since(from) > time.Minute {
			return fmt.Errorf("the view does not close:\n%s", b.s.Text())
		}
	}
	b.s.Close()
	return nil
}

// stopService ends the service, which a window of the orchestrator leaves behind.
func (b *bench) stopService() {
	if b.s != nil && !b.s.T.Exited() {
		_ = b.leave()
	}
	b.meter.unwatch()
	stop := exec.Command(filepath.Join(b.bin, "borderline"), "service", "stop")
	stop.Dir, stop.Env, stop.Stdin = b.app, b.env, strings.NewReader("y\n")
	if out, err := stop.CombinedOutput(); err != nil {
		b.say("the service could not be stopped: %v\n%s", err, out)
	}
	b.s = nil
}
