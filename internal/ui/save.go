package ui

import (
	"strings"
	"sync"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/session"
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

func (a *App) snapshot() *session.Session {
	if a.sess == nil {
		return nil
	}
	x := *a.sess
	x.Tiles = nil
	title := ""
	for _, p := range a.panes {
		a.keepID(p)
		t := session.Tile{Provider: p.Key, View: "built-in", ID: p.id, Model: p.want, Used: p.used}
		if p.cli {
			t.View = "cli"
		}
		if p.newID && !p.used {
			t.ID = ""
		}
		if p.tree != nil {
			tr := *p.tree
			t.Tree = &tr
		}
		for _, e := range p.log {
			t.Log = append(t.Log, e.Entry)
			if title == "" && e.Kind == "you" {
				title, _, _ = strings.Cut(e.Text, "\n")
			}
		}
		x.Tiles = append(x.Tiles, t)
	}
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
	x := a.snapshot()
	var wg sync.WaitGroup
	for _, p := range a.panes {
		s, t := p.sess, p.tile
		p.sess, p.tile = nil, nil
		if s != nil {
			wg.Add(1)
			go func() { defer wg.Done(); s.Close() }()
		}
		if t != nil {
			wg.Add(1)
			go func() { defer wg.Done(); t.Close(1500 * time.Millisecond) }()
		}
	}
	wg.Wait()
	if x == nil {
		return nil
	}
	var said []string
	for i, p := range a.panes {
		t := x.Tiles[i].Tree
		if t == nil {
			continue
		}
		if t.Unsaved() {
			c, err := t.Changes()
			what := "work"
			if err == nil && !c.Empty() {
				what = plural(len(c.Files), "changed file")
			}
			said = append(said, p.Name+" has "+what+" you have not put into your folder: "+config.Short(t.Path))
			continue
		}
		if err := t.Remove(false); err != nil {
			said = append(said, "The copy for "+p.Name+" could not be removed: "+err.Error())
		}
		// Kept in the session even so: opening it again makes a new copy in
		// the same place, which is where the agent expects its conversation.
	}
	talked := false
	for _, t := range x.Tiles {
		talked = talked || t.ID != "" || t.Used || len(t.Log) > 0
	}
	if !talked && len(said) == 0 {
		a.saver.wait()
		_ = x.Delete()
		return nil
	}
	a.saver.put(x)
	if err := a.saver.wait(); err != nil {
		said = append(said, "The session could not be saved: "+err.Error())
	} else {
		said = append(said, "Open this again with: "+brand.Name+" resume "+x.ID)
	}
	return said
}
