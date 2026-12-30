package ui

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
)

// tracked is a tool that knows of all others that run.
type tracked struct {
	*puppet
	dir, key string
	mu       *sync.Mutex
	open     map[*tracked]bool
}

func (s *tracked) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.open, s)
	_ = s.note("close")
}

// These open, close, put aside, keep, take back and hand over in any order, while
// what runs in the background comes in in any order too. No file may be lost, no
// two tiles may share something, and nothing may run in one that was put aside.
// BORDERLINE_SEED plays another round.
func TestTilesInAnyOrder(t *testing.T) {
	from, _ := strconv.ParseUint(os.Getenv("BORDERLINE_SEED"), 10, 64)
	for i, end := range []string{"", "kill", "close"} {
		seed := 3*from + uint64(i)
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) { tilesInAnyOrder(t, seed, end) })
	}
}

func tilesInAnyOrder(t *testing.T, seed uint64, end string) {
	const steps = 200
	r := rand.New(rand.NewPCG(seed, 7))
	b := copies(t, 200, 50, 2)
	var mu sync.Mutex
	open := map[*tracked]bool{}
	made := 0
	for i := range b.opt.Agents {
		ag := &b.opt.Agents[i]
		ag.Start = func(o provider.Options) (provider.Session, error) {
			mu.Lock()
			defer mu.Unlock()
			made++
			id := o.Resume
			if id == "" {
				id = fmt.Sprintf("%s-%d", ag.Key, made)
			}
			s := &tracked{&puppet{id: id}, o.Dir, ag.Key, &mu, open}
			for x := range open {
				if x.dir == s.dir {
					t.Errorf("two run in %s", s.dir)
				}
				if x.id == s.id {
					t.Errorf("two have the conversation %s", s.id)
				}
			}
			open[s] = true
			return s, nil
		}
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), ag.Command), nil, 0o700); err != nil {
			b.Fatal(err)
		}
	}
	type job struct{ rest []tea.Cmd }
	var jobs []*job
	gone := map[string]bool{} // files that the person agreed to lose
	var trace []string
	feed := func(m tea.Msg) {
		_, c := b.App.Update(m)
		b.View()
		if c != nil {
			jobs = append(jobs, &job{[]tea.Cmd{c}})
		}
	}
	runOne := func() {
		i := r.IntN(len(jobs))
		j := jobs[i]
		c := j.rest[0]
		j.rest = j.rest[1:]
		if len(j.rest) == 0 {
			jobs = slices.Delete(jobs, i, i+1)
		}
		if c == nil {
			return
		}
		done := make(chan tea.Msg, 1)
		go func() { defer close(done); done <- c() }()
		m := <-done
		v := reflect.ValueOf(m)
		if m != nil && v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
			var all []tea.Cmd
			for k := range v.Len() {
				all = append(all, v.Index(k).Interface().(tea.Cmd))
			}
			if _, ok := m.(tea.BatchMsg); ok {
				for _, c := range all {
					jobs = append(jobs, &job{[]tea.Cmd{c}})
				}
			} else if len(all) > 0 {
				j.rest = append(all, j.rest...)
				if !slices.Contains(jobs, j) {
					jobs = append(jobs, j)
				}
			}
			return
		}
		if m != nil {
			feed(m)
		}
	}
	key := func(names ...string) {
		for _, k := range names {
			feed(press(k))
		}
	}
	files := map[string]bool{}
	check := func() {
		tags, trees, ids := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, p := range b.everyone() {
			if p.state == asleep && (p.sess != nil || p.tile != nil || p.coming != nil || len(p.waits()) > 0) {
				t.Errorf("%s is asleep with a process or waiting message", p.Name)
			}
			if tags[p.tag()] {
				t.Errorf("two are %s", p.tag())
			}
			tags[p.tag()] = true
			s := p.saved()
			if s.Tree != nil {
				if trees[s.Tree.Path] {
					t.Errorf("two have %s", s.Tree.Path)
				}
				trees[s.Tree.Path] = true
			}
			if s.ID != "" && ids[p.Key+s.ID] {
				t.Errorf("two have %s", s.ID)
			}
			ids[p.Key+s.ID] = true
		}
		for _, p := range b.aside {
			if p.sess != nil || p.tile != nil || p.coming != nil || p.state != ended {
				t.Errorf("%s was put aside and runs: %v", p.Name, p.state)
			}
		}
		if len(b.panes) < 1 || len(b.panes) > maxTiles || len(b.panes) != len(b.share) || b.focus < 0 || b.focus >= len(b.panes) {
			t.Errorf("%d tiles, %d widths, focus %d", len(b.panes), len(b.share), b.focus)
		}
	}
	n := 0
	for step := range steps {
		if t.Failed() {
			break
		}
		b.later(answer.Pause)
		if len(jobs) > 0 && r.IntN(3) > 0 {
			runOne()
			check()
			continue
		}
		if d := b.dialog; d != nil {
			if len(d.items) == 0 || r.IntN(6) == 0 {
				key("esc")
				check()
				continue
			}
			i := r.IntN(len(d.items))
			trace = append(trace, fmt.Sprintf("%d: %s: %s", step, d.title, d.items[i].label))
			b.readAll()
			now := b.pane()
			d.sel = i
			key("enter")
			if strings.HasPrefix(d.items[i].label, "Delete that") {
				if at := now.saved().Tree; at != nil {
					for f := range files {
						if _, err := os.Stat(filepath.Join(at.Path, f)); err == nil {
							gone[f] = true
						}
					}
				}
			}
			check()
			continue
		}
		p := b.pane()
		switch r.IntN(15) {
		case 14:
			if p.state == asleep && !p.cli {
				key("a")
			}
		case 0, 1:
			key("ctrl+]", "p")
		case 2, 3:
			key("ctrl+]", "w")
		case 4:
			key("ctrl+]", "k")
		case 5:
			key("ctrl+]", "x")
		case 6:
			key("ctrl+]", "h")
		case 7:
			key("ctrl+]", "u")
		case 8, 9:
			n++
			text := fmt.Sprintf("message%dm", n)
			key("ctrl+c")
			if p.gift == nil || !p.gift.coming {
				b.edit.Set(text)
				key("enter", "enter")
			}
		case 10:
			key("ctrl+]", "tab")
		case 11:
			if p.tree != nil && p.state == ready {
				n++
				f := fmt.Sprintf("file%d", n)
				if os.WriteFile(filepath.Join(p.tree.Path, f), []byte(f+"\n"), 0o600) == nil {
					files[f] = true
				}
			}
		case 12:
			key("ctrl+]", []string{"r", "n", "z"}[r.IntN(3)])
		case 13:
			if p.sess != nil {
				if p.state == starting {
					feed(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: []provider.Event{provider.Ready{}}})
				} else if p.state == working {
					feed(eventsMsg{p: p, gen: p.gen, sess: p.sess, events: []provider.Event{provider.TurnEnded{}}})
				}
			}
		}
		check()
	}
	nowhere := func(in []string) {
		t.Helper()
		for f := range files {
			if !gone[f] && !slices.ContainsFunc(append(in, b.dir), func(dir string) bool { _, err := os.Stat(filepath.Join(dir, f)); return err == nil }) {
				t.Errorf("%s is nowhere in %q", f, in)
			}
		}
	}
	onDisk := func() (in []string) {
		s, err := session.Load(b.sess.ID)
		if err != nil {
			t.Logf("no session: %v", err)
			return nil
		}
		for _, x := range s.Tiles {
			if x.Tree != nil {
				in = append(in, x.Tree.Path)
			}
		}
		return in
	}
	if end != "" { // while things are still on their way
		_ = b.saver.wait()
		nowhere(onDisk()) // as after a kill
		if end == "close" {
			said := b.Close()
			nowhere(onDisk())
			mu.Lock()
			if len(open) > 0 {
				t.Errorf("%d still run", len(open))
			}
			mu.Unlock()
			if t.Failed() {
				t.Logf("%d on their way\n%s", len(jobs), strings.Join(said, "\n"))
			}
		}
		if t.Failed() {
			t.Logf("seed %d\n%s\n%s", seed, strings.Join(trace, "\n"), b.names())
		}
		return
	}
	for range 3000 {
		if len(jobs) == 0 {
			break
		}
		runOne()
	}
	check()
	if b.dialog == nil {
		for _, p := range b.everyone() {
			if p.moving || p.state == waiting {
				t.Errorf("%s never gets on: moving %v, %v", p.Name, p.moving, p.state)
			}
		}
	}
	var in []string
	for _, p := range b.everyone() {
		if at := p.saved().Tree; at != nil {
			in = append(in, at.Path)
		}
	}
	nowhere(in)
	if t.Failed() {
		t.Logf("seed %d\n%s\n%s", seed, strings.Join(trace, "\n"), b.names())
	}
}

// readAll lets a choice count that has to be read first.
func (b *bench) readAll() {
	for range 20 {
		if b.dialog == nil || b.dialog.gate.Seen() || !slices.ContainsFunc(b.dialog.items, func(c choice) bool { return c.read }) {
			break
		}
		b.do(press("pgdown"))
	}
	b.later(answer.Pause)
}
