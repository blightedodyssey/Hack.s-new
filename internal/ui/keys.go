package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
)

// action is something a key after the leader does.
type action struct{ name, key, about string }

// Actions are everything the leader key can do. The names are used in the
// [keys] part of the settings file.
var actions = []action{
	{"next", "tab", "Next tile"},
	{"previous", "shift+tab", "Previous tile"},
	{"zoom", "z", "Zoom this tile, or show all again"},
	{"all", "a", "Write the next message to every agent"},
	{"view", "v", "Switch between the built-in view and the tool's own CLI"},
	{"stop", "s", "Stop what the agent is doing (also Esc)"},
	{"model", "m", "Choose the model"},
	{"mode", "o", "Ask first, or let the provider's reviewer decide"},
	{"handoff", "h", "Hand this agent's work to another"},
	{"keep", "k", "Put this agent's changes into your folder"},
	{"copy", "y", "Copy the last reply"},
	{"expand", "e", "Show more or less detail in the log"},
	{"new", "n", "Start a new conversation"},
	{"restart", "r", "Restart the tool, keeping the conversation"},
	{"wider", ">", "Make this tile larger (also right and down)"},
	{"narrower", "<", "Make this tile smaller (also left and up)"},
	{"even", "=", "Make all tiles the same size"},
	{"help", "?", "Show all keys"},
	{"quit", "q", "Quit"},
}

func bindings(c config.Config) (map[string]string, error) {
	out := map[string]string{}
	for name := range c.Keys {
		if !slices.ContainsFunc(actions, func(x action) bool { return x.name == name }) {
			var all []string
			for _, x := range actions {
				all = append(all, x.name)
			}
			return nil, fmt.Errorf("the settings file has a key for %q, but there are only: %s", name, strings.Join(all, ", "))
		}
	}
	for _, x := range actions {
		k := x.key
		if c.Keys[x.name] != "" {
			k = strings.ToLower(c.Keys[x.name])
		}
		if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
			return nil, fmt.Errorf("the settings file uses %s for %s, but numbers choose a tile", k, x.name)
		}
		if other, ok := out[k]; ok {
			return nil, fmt.Errorf("the settings file uses the key %s for both %s and %s", k, other, x.name)
		}
		out[k] = x.name
	}
	if c.Leader == "" || !strings.Contains(c.Leader, "+") {
		return nil, fmt.Errorf("the leader key is %q, but it needs a modifier, such as ctrl+]", c.Leader)
	}
	return out, nil
}

// keyFor is the key of an action, for hints.
func (a *App) keyFor(name string) string {
	for k, n := range a.keys {
		if n == name {
			return k
		}
	}
	return "?"
}

func (a *App) leaderName() string { return strings.Replace(a.cfg.Leader, "ctrl+", "Ctrl+", 1) }

func (a *App) key(k tea.KeyPressMsg) tea.Cmd {
	name := keyName(k)
	if a.dialog != nil {
		return a.dialogKey(k)
	}
	p := a.pane()
	if a.leader {
		a.leader = false
		if name == a.cfg.Leader {
			if p.cli && p.tile != nil && !a.all {
				p.used = true
				p.tile.Key(k)
			}
			return nil
		}
		return a.command(name, k)
	}
	if name == a.cfg.Leader {
		a.leader = true
		return nil
	}
	if p.cli && !a.all {
		if p.tile != nil && !p.tile.Exited() {
			if name == "enter" {
				p.used = true
			}
			p.lastKey = time.Now()
			p.bell = false
			p.tile.Key(k)
			return nil
		}
		if name == "enter" {
			return a.wakeUp(p)
		}
		return nil
	}
	return a.promptKey(p, name, k)
}

// promptKey handles a key while the shared prompt has the keyboard.
func (a *App) promptKey(p *pane, name string, k tea.KeyPressMsg) tea.Cmd {
	defer a.syncSecret()
	if cmd, ok := a.askKey(p, name); ok {
		return cmd
	}
	page := max(1, p.body.H-2)
	switch name {
	case "enter":
		return a.submit()
	case "esc":
		switch {
		case a.all:
			a.setAll(false)
		case p.state == working:
			return a.interrupt(p)
		default:
			a.flashText, p.scroll = "", 0
		}
		return nil
	case "ctrl+c":
		switch {
		case !a.edit.Empty():
			if !a.edit.secret {
				a.edit.Remember(a.edit.String())
			}
			a.edit.Clear()
		case p.state == working && !a.all:
			return a.interrupt(p)
		case time.Since(a.ctrlC) < 2*time.Second:
			return a.askQuit()
		default:
			a.ctrlC = time.Now()
			a.flash("Press Ctrl+C again to quit.")
		}
		return nil
	case "pgup", "shift+up":
		if name == "shift+up" {
			page = 1
		}
		a.scroll(p, page)
		return nil
	case "pgdown", "shift+down":
		if name == "shift+down" {
			page = 1
		}
		a.scroll(p, -page)
		return nil
	case "backspace":
		if a.edit.Empty() && p.gift != nil && !a.all {
			p.gift = nil
			return nil
		}
	}
	// A key that writes text begins an answer when there is a question.
	if q := a.answerable(p); q != nil && q.question != nil && k.Text != "" {
		q.open = true
		a.syncSecret()
	}
	if a.edit.Key(k) && k.Text != "" {
		a.typed = time.Now()
	}
	return nil
}

func (a *App) scroll(p *pane, n int) {
	if k := p.ask(); k != nil && !p.cli && (k.more > 0 || k.scroll > 0) {
		k.scroll = max(0, k.scroll-n)
		return
	}
	if p.tile != nil {
		p.tile.ScrollBy(n)
		return
	}
	p.scroll = max(0, p.scroll+n)
}

func (a *App) paste(m tea.PasteMsg) tea.Cmd {
	if a.dialog != nil {
		if d := a.dialog; d.find != nil {
			d.text.Insert(strings.TrimSpace(m.Content))
			d.items, d.sel = d.find(d.text.String()), 0
		}
		return nil
	}
	a.leader = false
	p := a.pane()
	if p.cli && !a.all {
		if p.tile != nil {
			p.bell = false
			p.tile.Paste(m)
		}
		return nil
	}
	if q := a.answerable(p); q != nil && q.question != nil {
		q.open = true
	}
	a.edit.Insert(m.Content)
	a.typed = time.Now()
	a.syncSecret()
	return nil
}

func (a *App) setAll(on bool) {
	a.all = on
	if t := a.pane().tile; t != nil {
		t.Focus(!on && a.focused)
	}
	a.syncSecret()
}

// command runs what the key after the leader stands for.
func (a *App) command(name string, k tea.KeyPressMsg) tea.Cmd {
	p := a.pane()
	if len(name) == 1 && name[0] >= '1' && name[0] <= '9' {
		if i := int(name[0] - '1'); i < len(a.panes) {
			a.setAll(false)
			a.setFocus(a.focused, i)
		}
		return nil
	}
	act, ok := a.keys[name]
	if !ok && k.Text != "" {
		act, ok = a.keys[k.Text] // shifted keys, such as ?
	}
	if !ok {
		switch name {
		case "right", "down", "shift+right", "shift+down":
			act = "wider"
		case "left", "up", "shift+left", "shift+up":
			act = "narrower"
		case "esc":
			return nil
		case "pgup", "pgdown": // a CLI tile gets the plain keys itself
			n := max(1, p.body.H-2)
			if name == "pgdown" {
				n = -n
			}
			a.scroll(p, n)
			return nil
		default:
			a.flash("Nothing is on that key. " + a.leaderName() + " " + a.keyFor("help") + " shows them all.")
			return nil
		}
	}
	switch act {
	case "next", "previous":
		d := 1
		if act == "previous" {
			d = len(a.panes) - 1
		}
		a.setAll(false)
		a.setFocus(a.focused, (a.focus+d)%len(a.panes))
	case "zoom":
		a.zoom = !a.zoom
	case "all":
		if len(a.panes) == 1 {
			a.flash("There is only one agent.")
			return nil
		}
		a.setAll(!a.all)
	case "view":
		return a.switchView(p)
	case "stop":
		return a.interrupt(p)
	case "model":
		a.pickModel(p)
	case "mode":
		return a.switchMode(p)
	case "handoff":
		return a.handOff(p)
	case "keep":
		return a.keep(p)
	case "copy":
		if s := p.lastReply(); s != "" && !p.cli {
			a.flash("Copied " + p.Name + "'s last reply.")
			return tea.SetClipboard(s)
		}
		a.flash("There is no reply to copy here. Drag over text to copy it.")
	case "expand":
		p.long = !p.long
		p.scroll = 0
	case "new":
		return a.newConversation(p)
	case "restart":
		return a.restart(p)
	case "wider", "narrower":
		a.resize(act == "wider")
	case "even":
		for i := range a.share {
			a.share[i] = 1
		}
	case "help":
		a.help()
	case "quit":
		return a.askQuit()
	}
	return nil
}

func (a *App) resize(more bool) {
	if len(a.panes) == 1 {
		return
	}
	s := a.share[a.focus]
	if more {
		s = min(3, s*1.15)
	} else {
		s = max(0.4, s/1.15)
	}
	a.share[a.focus] = s
}

func (a *App) help() {
	t := a.theme
	key := canvas.Style{Fg: t.Accent, Bold: true}
	say := canvas.Style{Fg: t.Text}
	muted := canvas.Style{Fg: t.Muted}
	byName := map[string]string{}
	for k, n := range a.keys {
		byName[n] = k
	}
	line := func(k, what string) canvas.Line {
		return canvas.Line{{Text: k + strings.Repeat(" ", max(1, 13-canvas.Width(k))), Style: key}, {Text: what, Style: say}}
	}
	a.open(&dialog{
		title: "Keys",
		body: func(w int) []canvas.Line {
			var out []canvas.Line
			add := func(l canvas.Line) { out = append(out, wrap(l, w, 13)...) }
			out = append(out, canvas.Line{{Text: "Press " + a.leaderName() + ", let go, then:", Style: muted}})
			add(line(fmt.Sprintf("1 to %d", len(a.panes)), "Go to a tile"))
			for _, x := range actions {
				add(line(byName[x.name], x.about))
			}
			add(line("PgUp, PgDn", "Scroll a tool's own CLI"))
			add(line(a.leaderName(), "Send this key itself to a tool's own CLI"))
			out = append(out, nil, canvas.Line{{Text: "In the prompt:", Style: muted}})
			add(line("Enter", "Send. While the agent works, it waits its turn"))
			add(line("Shift+Enter", "New line (also Alt+Enter and Ctrl+J)"))
			add(line("Up, Down", "Earlier messages"))
			add(line("PgUp, PgDn", "Scroll the tile, or a long question"))
			add(line("Esc", "Stop the agent"))
			add(line("y, n, s", "Answer an approval, when the prompt is empty"))
			out = append(out, nil, canvas.Line{{Text: "With the mouse:", Style: muted}})
			add(line("Click", "Go to a tile"))
			add(line("Drag", "Copy text from one tile"))
			add(line("Wheel", "Scroll"))
			return out
		},
	})
}

// actionNames are for the documentation test.
func actionNames() []string {
	var out []string
	for _, x := range actions {
		out = append(out, x.name)
	}
	sort.Strings(out)
	return out
}
