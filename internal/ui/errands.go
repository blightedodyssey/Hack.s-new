package ui

import (
	"sync"

	tea "charm.land/bubbletea/v2"
)

// errands are commands that write files, such as making the copies or putting
// changes into the person's folder. Looking at a copy is one too, because git
// needs files of its own for that. Bubble Tea drops what still runs when the
// window closes. These are waited for, and their results are not lost.
type errands struct {
	mu      sync.Mutex
	running sync.WaitGroup
	closed  bool
	last    int
	results map[int]tea.Msg // of errands the window has not heard of yet
}

// errandMsg says that an errand is done. Its result is in errands.
type errandMsg struct{ n int }

// do makes a command of f. Once the window is closing it does nothing.
func (e *errands) do(f func() tea.Msg) tea.Cmd {
	return func() tea.Msg {
		e.mu.Lock()
		if e.closed {
			e.mu.Unlock()
			return nil
		}
		e.running.Add(1)
		e.last++
		n := e.last
		e.mu.Unlock()
		defer e.running.Done()
		m := f()
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.results == nil {
			e.results = map[int]tea.Msg{}
		}
		e.results[n] = m
		return errandMsg{n}
	}
}

// take returns the result of an errand, once.
func (e *errands) take(n int) tea.Msg {
	e.mu.Lock()
	defer e.mu.Unlock()
	m := e.results[n]
	delete(e.results, n)
	return m
}

// finish lets no new errand begin, waits for those that run, and returns what
// the window has not heard of.
func (e *errands) finish() []tea.Msg {
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
	e.running.Wait()
	var out []tea.Msg
	for n := 1; n <= e.last; n++ {
		if m := e.take(n); m != nil {
			out = append(out, m)
		}
	}
	return out
}
