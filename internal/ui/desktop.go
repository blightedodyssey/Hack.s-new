package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/session"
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
	want    string // the mode that this window wants there, or ""
	has     string // and the one that it asked for last
	looked  bool   // whether it has seen to what an earlier window left behind
}

func (d *desktop) wish(mode string) (news bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.want = mode
	return d.want != d.has || !d.looked
}

// dressedPath is where all windows keep which of them have a mode on. It says
// what the desktop looks like when a window closes while another has a mode on,
// and what is left to do after one that crashed.
func dressedPath() string { return filepath.Join(config.DataDir(), "desktop.json") }

type dressings struct {
	// Has is the mode that the desktop was last told, until it took it off.
	Has     string     `json:"has,omitempty"`
	Windows []dressing `json:"windows,omitempty"` // the newest wish is last
}

type dressing struct {
	Session string `json:"session"`
	Mode    string `json:"mode"`
}

// tell brings the desktop to the last wish of the window with this session.
func (d *desktop) tell(env []string, id string) error {
	d.running.Lock()
	defer d.running.Unlock()
	d.mu.Lock()
	mine := d.want
	same := mine == d.has && d.looked
	d.has, d.looked = mine, true
	d.mu.Unlock()
	at, err := exec.LookPath(eggentic)
	if same || err != nil {
		return nil
	}
	// One window at a time. Without the lock, each just says what it wants.
	if os.MkdirAll(config.DataDir(), 0o700) == nil {
		if f, err := os.OpenFile(dressedPath()+".lock", os.O_RDWR|os.O_CREATE, 0o600); err == nil {
			defer f.Close()
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		}
	}
	var all dressings
	if b, err := os.ReadFile(dressedPath()); err == nil && json.Unmarshal(b, &all) != nil {
		all = dressings{}
	}
	all.Windows = slices.DeleteFunc(all.Windows, func(w dressing) bool {
		return w.Session == id || !session.Open(w.Session)
	})
	if mine != "" {
		all.Windows = append(all.Windows, dressing{id, mine})
	}
	want := ""
	if n := len(all.Windows); n > 0 {
		want = all.Windows[n-1].Mode
	}
	was := all.Has
	if want != "" {
		all.Has = want
	}
	all.save()
	// The person can have changed the desktop since, so a mode of this window
	// is always said.
	if want == was && mine == "" {
		return nil
	}
	if err := wear(at, cmp.Or(want, "off"), env); err != nil {
		return err
	}
	if want == "" {
		all.Has = "" // only now, so that the next window tries again otherwise
		all.save()
	}
	return nil
}

func (all dressings) save() {
	if b, err := json.Marshal(all); err == nil {
		_ = config.WriteFile(dressedPath(), b, 0o600)
	}
}

func wear(at, mode string, env []string) error {
	ctx, done := context.WithTimeout(context.Background(), patienceWithDesktop)
	defer done()
	cmd := exec.CommandContext(ctx, at, "skin", "mode", mode)
	// It is no tool of the session. With the mark of one, closing the window
	// would end it halfway, and with it what it started anew on the desktop.
	cmd.Env, cmd.Dir, cmd.WaitDelay = procs.Unmarked(env), "/", time.Second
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
	env, id := a.env, a.sessionID()
	return a.errands.do(func() tea.Msg {
		if a.modes.desktop.tell(env, id) != nil {
			return flashMsg("The desktop did not change its look with the mode. Border-line goes on without that.")
		}
		return nil
	})
}

// undressDesktop takes the look of this window's mode off the desktop while the
// window closes.
func (a *App) undressDesktop() {
	if a.modes.desktop.wish("") {
		_ = a.modes.desktop.tell(a.env, a.sessionID())
	}
}

func (a *App) sessionID() string {
	if a.sess == nil {
		return ""
	}
	return a.sess.ID
}
