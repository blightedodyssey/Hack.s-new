package ui

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/toolfiles"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// saver writes sessions one at a time, in the background, newest last.
type saver struct {
	mu   sync.Mutex
	next *session.Session
	busy bool
	took time.Duration // the last time
	err  error
	told bool // the person knows about err
	idle *sync.Cond
}

func (s *saver) put(x *session.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idle == nil {
		s.idle = sync.NewCond(&s.mu)
	}
	s.next = x
	if s.busy {
		return
	}
	s.busy = true
	go func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for s.next != nil {
			x := s.next
			s.next = nil
			s.mu.Unlock()
			start := time.Now()
			err := x.Save()
			s.mu.Lock()
			s.took, s.err, s.told = time.Since(start), err, false
		}
		s.busy = false
		s.idle.Broadcast()
	}()
}

// pause is how long the next save can wait while an agent works. Every save
// writes all of the session. The longer that takes, the less often it happens.
func (s *saver) pause() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return min(max(3*time.Second, 100*s.took), time.Minute)
}

// failed returns an error the person has not been told about yet.
func (s *saver) failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.told {
		return nil
	}
	s.told = true
	return s.err
}

// wait returns when everything is written.
func (s *saver) wait() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.busy {
		s.idle.Wait()
	}
	return s.err
}

// save writes down the session as it is now, if there is anything in it.
func (a *App) save() {
	if x := a.snapshot(); x != nil && x.Worth() {
		a.saver.put(x)
	}
}

type saveMsg struct{}

// saveSoon writes the session down while an agent works, so that a crash in a
// long turn only costs the last seconds of what was on the screen.
func (a *App) saveSoon() tea.Cmd {
	if a.saving {
		return nil
	}
	a.saving = true
	return a.after(a.saver.pause(), func() tea.Msg { return saveMsg{} })
}

func (a *App) snapshot() *session.Session {
	if a.sess == nil {
		return nil
	}
	x := *a.sess
	x.Tiles = nil
	title := ""
	for i, p := range a.everyone() {
		_ = a.keepID(p)
		t := p.saved()
		t.Aside = i >= len(a.panes)
		if a.led(p) {
			t.Who = string(p.who)
		}
		for _, e := range t.Log {
			if title == "" && e.Kind == "you" {
				title, _, _ = strings.Cut(e.Text, "\n")
			}
		}
		lost := []*gift{p.gift}
		for _, m := range p.waits() {
			lost = append(lost, m.gift)
		}
		if s := noLonger(lost...); s != "" { // the next window has only the text
			t.Log = append(t.Log, session.Entry{Kind: "notice", Text: s, At: time.Now()})
		}
		x.Tiles = append(x.Tiles, t)
	}
	x.Tiles = append(x.Tiles, a.others...)
	if a.leads() {
		kept := a.crew.Save()
		x.Crew = &kept
		x.Checks, x.Unchecked = slices.Clone(a.checks.receipts), a.checks.open()
	}
	x.Modes = a.saveModes()
	x.Closed, x.Left = maps.Clone(a.closed), maps.Clone(a.left)
	x.Draft = ""
	if !a.edit.secret {
		x.Draft = a.edit.String()
	}
	if len(title) > 120 {
		title = strings.ToValidUTF8(title[:120], "") + "…"
	}
	x.Title = title
	return &x
}

// saved is the tile as the session has it.
func (p *pane) saved() session.Tile {
	t := session.Tile{Provider: p.Key, View: "built-in", ID: p.id, Model: p.want, Used: p.used}
	if p.number > 1 {
		t.Number = p.number
	}
	if p.cli {
		t.View = "cli"
	}
	if p.newID && !p.used {
		t.ID = ""
	}
	if at := cmp.Or(p.tree, p.old); at != nil {
		tr := *at
		t.Tree = &tr
	} else {
		t.Direct = p.direct
	}
	for _, e := range p.log {
		t.Log = append(t.Log, e.Entry)
	}
	t.Waiting = append(t.Waiting, p.unsent...)
	for _, m := range p.waits() {
		t.Waiting = append(t.Waiting, m.text)
	}
	return t
}

// Close ends every agent, saves the session and removes copies that hold
// nothing. It returns what the person should know, and must be called after
// the window has closed, however that happened.
func (a *App) Close() []string {
	defer func() { a.held.Release() }()
	a.refuse() // the messages that wait for the answer go back to the person
	a.hush()
	// First of all, in case the rest is interrupted.
	a.save()
	for _, m := range a.modes.begun {
		if m, ok := m.(closer); ok {
			m.close()
		}
	}
	a.bar.close()
	undressed := make(chan struct{})
	go func() {
		a.undressDesktop()
		close(undressed)
	}()
	defer func() {
		// It had all the time that the tools took to end. It must not hold up more.
		select {
		case <-undressed:
		case <-time.After(time.Second):
		}
	}()
	for _, p := range a.panes {
		a.stop(p)
	}
	a.ending.Wait()
	// A tool may only just be starting, and files may still be on their way
	// into a folder. What came of that matters for the copies.
	var said []string
	for _, m := range a.errands.finish() {
		said = append(said, a.settle(m)...)
	}
	x := a.snapshot()
	if x == nil {
		return nil
	}
	procs.EndSession(x.ID)

	var wg sync.WaitGroup
	all := a.everyone()
	left := make([]string, len(all))
	removed := make([]bool, len(all))
	for i, p := range all {
		if p.tree == nil && p.old != nil && p.old.Left() {
			p.tree = p.old // it was not used, but may hold work
		}
		if _, fights := a.sideOf(p); fights && p.tree != nil {
			// Both began from the same state of the folder. A new copy would not.
			said = append(said, "The Showdown is not over, so the copy for "+p.Name+" was kept: "+p.tree.Where())
			continue
		}
		if p.tree != nil {
			wg.Go(func() {
				left[i] = p.tidyUp()
				removed[i] = left[i] == ""
			})
		}
	}
	wg.Wait()
	for i, gone := range removed {
		if !gone {
			continue
		}
		a.dropUndoOffer(all[i])
		for j := range x.Tiles[i].Log {
			if x.Tiles[i].Log[j].Kind == "notice" {
				x.Tiles[i].Log[j].Text = stripUndoOffer(x.Tiles[i].Log[j].Text)
			}
		}
	}
	said = append(said, slices.DeleteFunc(left, func(s string) bool { return s == "" })...)

	unused := len(a.others) == 0 && x.Draft == ""
	var known []worktree.Tree
	for _, t := range x.Tiles {
		unused = unused && t.Empty()
		if t.Tree != nil {
			known = append(known, *t.Tree)
		}
	}
	for _, t := range worktree.Strays(config.DataDir(), x.ID, known) {
		said = append(said, "An agent made a folder itself, beside the copies: "+t.Where())
	}
	rubbish := worktree.Rubbish(config.DataDir(), x.ID)
	if unused && len(said) == 0 {
		_ = a.saver.wait()
		_ = x.Delete()
		return rubbish
	}
	said = append(said, rubbish...)
	a.saver.put(x)
	if err := a.saver.wait(); err != nil {
		return append(said, "The session could not be saved: "+err.Error())
	}
	return append(said, "Open this again with: "+brand.Name+" resume "+x.ID)
}

// Abandon ends every agent at once, for a person who does not want to wait for
// Close.
func (a *App) Abandon() {
	if a.sess != nil {
		procs.KillSession(a.sess.ID)
	}
}

// agreedLate is agree while the window closes.
func (a *App) agreedLate(dir string, list []toolfiles.File) []string {
	if len(list) == 0 {
		return nil
	}
	a.takeIn(dir, list, nil)
	return a.settle(a.remember(session.RememberMore)())
}

// settle takes in the result of an errand after the window has closed. It
// returns what the person asked for and did not get, in lines.
func (a *App) settle(m tea.Msg) []string {
	failed := func(what, why, cut string) []string {
		return strings.Split(strings.TrimSpace(what+" failed. "+why+"\n"+cut), "\n")
	}
	switch m := m.(type) {
	case startedMsg:
		if m.sess != nil {
			m.sess.Close()
		}
	case copiesMsg:
		for p, at := range m.there {
			p.tree = &at.tree
		}
	case keptMsg:
		m.p.moving = false
		m.p.keeping = false
		if m.err != nil {
			m.p.fail(a.kept(m))
			return failed("Putting "+m.p.Name+"'s changes into your folder", a.kept(m), m.cut)
		}
		m.p.tree = &m.kept.Tree
		m.p.say(a.kept(m))
		if _, won := a.won(m.p); won {
			delete(a.modes.begun, "showdown")
			if a.modes.on == "showdown" {
				a.modes.on = ""
			}
		}
		return a.agreedLate(a.dir, m.agreed)
	case undoneMsg:
		set(m.spots, m.done.Trees, false)
		m.p.undoing = false
		if m.err != nil {
			m.p.undoFailed = true
			m.p.fail(m.said())
			return failed("Taking "+m.p.Name+"'s last changes out of your folder", m.said(), m.cut)
		}
		m.p.say(m.said())
	case freshMsg:
		m.p.tree = &m.at.tree
	case closedMsg:
		m.p.moving = false
		m.p.closing = false
		if m.err == nil {
			a.forget(m.p)
		} else {
			return []string{m.said()}
		}
	case placedMsg:
		m.p.moving = false
		return a.settle(m.then)
	case agreedMsg:
		return append(a.agreedLate(m.dir, m.list), a.settle(m.then)...)
	case changedMsg:
		a.takeBack(notGivenMsg{p: m.p, now: m.now, m: m.m})
	case notGivenMsg:
		a.onNotGiven(m)
		if m.err != nil {
			return []string{m.said()}
		}
	case flashMsg:
		return []string{string(m)}
	case noteMsg:
		if m.bad {
			m.p.fail(m.text)
		} else {
			m.p.say(m.text)
		}
	}
	return nil
}

// tidyUp removes the tile's copy, unless something would be lost with it.
func (p *pane) tidyUp() string {
	if p.undoFailed {
		return "The copy for " + p.Name + " was kept, so that you can try the undo again: " + p.tree.Where()
	}
	err := p.tree.Remove(worktree.Loss{})
	if err == nil {
		return ""
	}
	where := p.tree.Where()
	var l *worktree.Loss
	if errors.As(err, &l) && l.Err == nil {
		if l.Files = p.tree.Missing(l.Files); !l.Any() {
			return "What " + p.Name + " changed is already in your folder. Its copy was kept: " + where
		}
		return p.Name + " has " + l.Error() + " that you have not put into your folder: " + where
	}
	return "The copy for " + p.Name + " was kept, because it could not be checked or removed (" + err.Error() + "): " + where
}
