package ui

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// saver writes sessions one at a time, in the background, newest last.
type saver struct {
	mu   sync.Mutex
	next *session.Session
	busy bool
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
			err := x.Save()
			s.mu.Lock()
			s.err, s.told = err, false
		}
		s.busy = false
		s.idle.Broadcast()
	}()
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
	return a.after(3*time.Second, func() tea.Msg { return saveMsg{} })
}

func (a *App) snapshot() *session.Session {
	if a.sess == nil {
		return nil
	}
	x := *a.sess
	x.Tiles = nil
	title := ""
	for _, p := range a.panes {
		_ = a.keepID(p)
		t := session.Tile{Provider: p.Key, View: "built-in", ID: p.id, Model: p.want, Used: p.used}
		if p.cli {
			t.View = "cli"
		}
		if p.newID && !p.used {
			t.ID = ""
		}
		if at := p.tree; at != nil || p.old != nil {
			if at == nil {
				at = p.old
			}
			tr := *at
			t.Tree = &tr
		}
		for _, e := range p.log {
			t.Log = append(t.Log, e.Entry)
			if title == "" && e.Kind == "you" {
				title, _, _ = strings.Cut(e.Text, "\n")
			}
		}
		for _, m := range p.queue {
			t.Waiting = append(t.Waiting, m.text)
		}
		x.Tiles = append(x.Tiles, t)
	}
	x.Tiles = append(x.Tiles, a.others...)
	if len(title) > 120 {
		title = strings.ToValidUTF8(title[:120], "") + "…"
	}
	x.Title = title
	return &x
}

// Close ends every agent, saves the session and removes copies that hold
// nothing. It returns what the person should know, and must be called after
// the window has closed, however that happened.
func (a *App) Close() []string {
	defer func() { a.held.Release() }()
	// First of all, in case the rest is interrupted.
	a.save()
	for _, p := range a.panes {
		a.stop(p)
	}
	a.ending.Wait()
	// A tool may only just be starting, and files may still be on their way
	// into a folder. What came of that matters for the copies.
	for _, m := range a.errands.finish() {
		a.settle(m)
	}
	x := a.snapshot()
	if x == nil {
		return nil
	}
	procs.EndSession(x.ID)

	var wg sync.WaitGroup
	left := make([]string, len(a.panes))
	for i, p := range a.panes {
		if p.tree != nil {
			wg.Go(func() { left[i] = p.tidyUp() })
		}
	}
	wg.Wait()
	said := slices.DeleteFunc(left, func(s string) bool { return s == "" })

	talked := len(a.others) > 0
	for _, t := range x.Tiles {
		talked = talked || t.ID != "" || t.Used || len(t.Log) > 0
	}
	if !talked && len(said) == 0 {
		_ = a.saver.wait()
		_ = x.Delete()
		return nil
	}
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

// settle takes in the result of an errand after the window has closed.
func (a *App) settle(m tea.Msg) {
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
		if m.err == nil {
			m.p.tree = &m.tree
		}
	case freshMsg:
		m.p.tree = &m.at.tree
	case noteMsg:
		m.p.say(m.text)
	}
}

// tidyUp removes the tile's copy, unless something would be lost with it.
// Then it says what and where. The session remembers the copy in both cases:
// opening it again makes a new one in the same place, which is where the
// agent expects its conversation.
func (p *pane) tidyUp() string {
	err := p.tree.Remove(false)
	if err == nil {
		return ""
	}
	where := config.Short(p.tree.Path)
	var l *worktree.Loss
	if errors.As(err, &l) && l.Err == nil {
		return p.Name + " has " + l.Error() + " that you have not put into your folder: " + where
	}
	return "The copy for " + p.Name + " was kept, because it could not be checked or removed (" + err.Error() + "): " + where
}
