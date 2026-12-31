package ui

import (
	"context"
	"os/exec"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The rest of the desktop has a look for each mode too. That is the project
// Eggentic. Border-line owns which mode is on, and tells it with one command. Where
// that isn't installed, nothing happens and nothing is said.

// eggentic is that command, looked up in PATH.
const eggentic = "eggentic-theme"

// patienceWithDesktop is how long it may take.
const patienceWithDesktop = 10 * time.Second

// desktop runs the command, one at a time. Only the last wish counts.
type desktop struct {
	running sync.Mutex
	mu      sync.Mutex
	want    string // the mode that the desktop should have, or ""
	has     string // and the one that it was last told
}

func (d *desktop) wish(mode string) (news bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.want = mode
	return d.want != d.has
}

// tell brings the desktop to the last wish.
func (d *desktop) tell(env []string) error {
	d.running.Lock()
	defer d.running.Unlock()
	d.mu.Lock()
	want := d.want
	same := want == d.has
	d.has = want
	d.mu.Unlock()
	at, err := exec.LookPath(eggentic)
	if same || err != nil {
		return nil
	}
	if want == "" {
		want = "off"
	}
	ctx, done := context.WithTimeout(context.Background(), patienceWithDesktop)
	defer done()
	cmd := exec.CommandContext(ctx, at, "skin", "mode", want)
	cmd.Env, cmd.Dir, cmd.WaitDelay = env, "/", time.Second
	return cmd.Run()
}

// dressDesktop tells the desktop which mode is on, if that is new to it.
func (a *App) dressDesktop() tea.Cmd {
	mode := a.modes.on
	if a.cfg.Modes != "desktop" {
		mode = ""
	}
	if !a.modes.desktop.wish(mode) {
		return nil
	}
	env := a.env
	return a.errands.do(func() tea.Msg {
		if a.modes.desktop.tell(env) != nil {
			return flashMsg("The desktop did not change its look with the mode. Border-line goes on without that.")
		}
		return nil
	})
}

// undressDesktop gives the desktop its own look back while the window closes.
func (a *App) undressDesktop() {
	if a.modes.desktop.wish("") {
		_ = a.modes.desktop.tell(a.env)
	}
}
