package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// or is what the person chose, or else what suits the case.
func or[T int | time.Duration](chosen, usual T) T {
	if chosen > 0 {
		return chosen
	}
	return usual
}

// pace sets the time between two looks.
func (b *bench) pace(length time.Duration) {
	b.meter.start(or(b.every, min(max(length/1000, 200*time.Millisecond), 5*time.Second)))
}

// halves runs something for a time and takes profiles at its start, in its
// middle and at its end.
func (b *bench) halves(length time.Duration, do func(time.Duration) error) error {
	b.picture("start")
	if err := do(length / 2); err != nil {
		return err
	}
	b.picture("middle")
	if err := do(length / 2); err != nil {
		return err
	}
	if !b.profile {
		return nil
	}
	b.picture("end")
	return do(b.options.look + 2*time.Second)
}

func idle(b *bench) error {
	length := or(b.length, time.Hour)
	b.pace(length)
	if err := b.project(); err != nil {
		return err
	}
	if err := b.open("Antigravity CLI"); err != nil {
		return err
	}
	if err := b.watch(10 * time.Second); err != nil { // the start has work of its own
		return err
	}
	b.meter.stage("run")
	return b.halves(length, b.watch)
}

// busy keeps all three writing. Claude Code and Codex get the next message as soon
// as they take one, and each answer is long. One reply that never ends would
// not do: after 1 MB the window drops the rest of it. The third tile shows a
// program that never stops to write.
func busy(b *bench) error {
	length := or(b.length, 30*time.Minute)
	b.pace(length)
	if err := b.project(); err != nil {
		return err
	}
	if err := b.third("on"); err != nil {
		return err
	}
	if err := b.open("a colored part"); err != nil {
		return err
	}
	b.tell("serve") // to see that a program which goes on in the background ends too
	if err := b.s.Wait(time.Minute, "The server runs."); err != nil {
		return err
	}
	sent := [2]int{}
	keep := func(d time.Duration) error {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if b.s.T.Exited() {
				return errGone
			}
			for i := range sent {
				if strings.Contains(b.tile(i), "(next)") {
					continue // one message waits already
				}
				b.s.Press("ctrl+]", fmt.Sprint(i+1))
				b.tell("flood")
				sent[i]++
				// It takes a moment until the window shows it. When the agent
				// was not at work, it has the message already.
				for wait := time.Now().Add(300 * time.Millisecond); time.Now().Before(wait) && !strings.Contains(b.tile(i), "(next)"); {
					time.Sleep(15 * time.Millisecond)
				}
			}
		}
		return nil
	}
	b.meter.stage("run")
	if err := b.halves(length, keep); err != nil {
		return err
	}
	b.say("Claude Code got %d messages, Codex %d", sent[0], sent[1])
	return nil
}

// tile is what one of three tiles side by side shows.
func (b *bench) tile(i int) string {
	var out strings.Builder
	for _, l := range strings.Split(b.s.Text(), "\n") {
		r := []rune(l)
		from := min(len(r), i*b.w/3)
		out.WriteString(string(r[from:min(len(r), from+b.w/3)]) + "\n")
	}
	return out.String()
}

// third lets soak itself play Antigravity, see writeOn.
func (b *bench) third(lines string) error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	agy := filepath.Join(b.home, "tools", "agy")
	b.env = append(b.env, writer+"="+lines)
	return errors.Join(os.Remove(agy), os.Symlink(me, agy))
}

func messages(b *bench) error {
	n := or(b.n, 500)
	b.pace(5 * time.Minute)
	if err := b.project(); err != nil {
		return err
	}
	if err := b.open("Antigravity CLI"); err != nil {
		return err
	}
	if err := b.watch(5 * time.Second); err != nil {
		return err
	}
	b.meter.stage("run")
	if err := b.talk(n); err != nil {
		return err
	}
	b.meter.stage("rest")
	if err := b.watch(b.longRest); err != nil {
		return err
	}
	if err := b.quit(); err != nil {
		return err
	}
	b.say("the session takes %d KB on the disk", b.saved()/1024)
	for i := range 5 {
		b.meter.stage(fmt.Sprintf("again-%d", i+1))
		from := time.Now()
		if err := b.start("resume"); err != nil {
			return err
		}
		if err := b.here("Antigravity CLI"); err != nil {
			return err
		}
		b.say("opened again after %s", took(from))
		if i == 4 {
			b.picture("opened again")
		}
		if err := b.watch(b.longRest / 3); err != nil {
			return err
		}
		if i < 4 {
			if err := b.quit(); err != nil {
				return err
			}
		}
	}
	return nil
}

// talk sends messages to Claude Code, each after the answer to the one before. The
// stand-in says back what it was sent, so both have the same length.
func (b *bench) talk(n int) error {
	b.picture("start")
	from, part := time.Now(), max(1, n/10)
	last := from
	for i := 1; i <= n; i++ {
		end := fmt.Sprintf("end-%d.", i)
		words := strings.Repeat("some words that say nothing at all ", b.size/35+1)
		b.s.Paste(fmt.Sprintf("Message %d: %s%s", i, words[:max(0, b.size-20)], end))
		b.s.Press("enter")
		for limit := time.Now().Add(2 * time.Minute); strings.Count(b.s.Text(), end) < 2; time.Sleep(5 * time.Millisecond) {
			if b.s.T.Exited() || time.Now().After(limit) {
				return fmt.Errorf("no answer to message %d:\n%s", i, b.s.Text())
			}
		}
		if i%part == 0 {
			b.say("%d messages, %.0f ms for each of the last %d, %d KB saved", i, float64(time.Since(last).Milliseconds())/float64(part), part, b.saved()/1024)
			last = time.Now()
		}
		if i == n/2 {
			b.picture("middle")
			last = time.Now()
		}
	}
	b.picture("end")
	b.photos.Wait()
	return nil
}

func (b *bench) tell(text string) {
	b.s.Type(text)
	b.s.Press("enter")
}

// saved is the size of all saved sessions.
func (b *bench) saved() (n int64) {
	files, _ := filepath.Glob(filepath.Join(b.home, ".local/share/borderline/sessions/*.json"))
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			n += fi.Size()
		}
	}
	return n
}

// resize drags the corner of the window: a new size every 50 ms, between one
// tile at a time and three wide ones.
func resize(b *bench) error {
	length := or(b.length, 5*time.Minute)
	b.pace(length)
	if err := b.project(); err != nil {
		return err
	}
	// More lines than the tile keeps, so its history is full.
	if err := b.third("6000"); err != nil {
		return err
	}
	if err := b.open("That was all."); err != nil {
		return err
	}
	if err := b.talk(or(b.n, 100)); err != nil {
		return err
	}
	b.meter.stage("run")
	step, times := 0, 0
	drag := func(d time.Duration) error {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if b.s.T.Exited() {
				return errGone
			}
			step = (step + 1) % 160
			i := min(step, 160-step) // 0 to 80 and back
			b.s.Resize(60+2*i, 20+i/2)
			times++
		}
		return nil
	}
	if err := b.halves(length, drag); err != nil {
		return err
	}
	b.say("%d sizes", times)
	b.meter.stage("rest")
	b.s.Resize(b.w, b.h)
	from := time.Now()
	b.s.Type("wide again")
	if err := b.s.Wait(time.Minute, "wide again"); err != nil {
		return err
	}
	b.say("what was typed right after that is on the screen after %s", took(from))
	b.s.Press("ctrl+c") // empties the prompt
	return b.watch(b.longRest)
}

func large(b *bench) error {
	n := or(b.n, 100000)
	b.pace(time.Minute)
	b.say("making %d files", n)
	for i := range n {
		if stopped.Load() {
			return errStopped
		}
		dir := filepath.Join(b.app, fmt.Sprintf("part-%03d", i/1000), fmt.Sprintf("group-%02d", i/100%10))
		if i%100 == 0 {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		text := strings.Repeat(fmt.Sprintf("line of file %d\n", i), 1+i%100)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file-%d.txt", i)), []byte(text), 0o644); err != nil {
			return err
		}
	}
	from := time.Now()
	if err := b.project(); err != nil {
		return err
	}
	b.say("git add and commit took %s", took(from))
	b.meter.stage("open")
	if err := b.open("Antigravity CLI"); err != nil {
		return err
	}
	b.meter.stage("run")
	b.picture("opened")
	if err := b.watch(b.longRest); err != nil {
		return err
	}
	b.meter.stage("messages")
	if err := b.talk(20); err != nil {
		return err
	}
	b.meter.stage("rest")
	return b.watch(b.longRest)
}
