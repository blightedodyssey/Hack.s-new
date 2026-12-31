package ui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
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
	{"stop", "s", "Stop the agent, or what it left running"},
	{"model", "m", "Choose the model"},
	{"mode", "o", "Switch between asking first and auto, where the agent works by itself"},
	{"handoff", "h", "Hand this agent's work to another"},
	{"keep", "k", "Put this agent's changes into your folder"},
	{"undo", "x", "Take this agent's last changes back out of your folder"},
	{"fresh", "u", "Give this agent a fresh copy of your folder as it is now"},
	{"copy", "y", "Copy the last reply"},
	{"expand", "e", "Show more or less detail in the log"},
	{"new", "n", "Start a new conversation"},
	{"restart", "r", "Restart the tool, keeping the conversation"},
	{"tool", "p", "Pick a tool, for a new tile or in place of this one"},
	{"close", "w", "Close this tile, or put it aside for later"},
	{"trust", "t", "Decide again if this project's own programs may run"},
	{"wider", ">", "Make this tile larger (also right and down)"},
	{"narrower", "<", "Make this tile smaller (also left and up)"},
	{"even", "=", "Make all tiles the same size"},
	{"colors", "c", "Follow your Omarchy theme, or not"},
	{"helpers", "g", "Choose how many helpers work at once"},
	{"help", "?", "Show all keys"},
	{"quit", "q", "Quit"},
}

// offered are the actions with those of the modes that are on, before help.
// With every mode off, they are actions as they are.
func offered(c config.Config) []action {
	out := slices.Clone(actions)
	for _, name := range c.Modes {
		pack, err := modes.Load(name)
		if err != nil {
			continue
		}
		at := slices.IndexFunc(out, func(x action) bool { return x.name == "help" })
		out = slices.Insert(out, at, action{pack.Name, pack.Key, pack.About})
	}
	return out
}

// CheckKeys says what is wrong with the keys in the settings, if anything.
func CheckKeys(c config.Config) error {
	var err error
	if c.Leader, err = leaderKey(c.Leader); err != nil {
		return err
	}
	_, err = bindings(c)
	return err
}

func bindings(c config.Config) (map[string]string, error) {
	out := map[string]string{}
	all := offered(config.Config{Modes: modes.Names()}) // a key for a mode that is off is fine
	for name := range c.Keys {
		if !slices.ContainsFunc(all, func(x action) bool { return x.name == name }) {
			var names []string
			for _, x := range all {
				names = append(names, x.name)
			}
			return nil, fmt.Errorf("the settings file has a key for %q, but there are only: %s", name, strings.Join(names, ", "))
		}
	}
	for _, x := range offered(c) {
		k := x.key
		if c.Keys[x.name] != "" {
			var ok bool
			if k, ok = keyNamed(c.Keys[x.name]); !ok {
				return nil, fmt.Errorf("the settings file has the key %q for %s, which is not the name of a key. Good names are x, ?, f5, tab and alt+x", c.Keys[x.name], x.name)
			}
		}
		if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
			return nil, fmt.Errorf("the settings file uses %s for %s, but numbers choose a tile", k, x.name)
		}
		if k == c.Leader {
			return nil, fmt.Errorf("the settings file uses %s for %s, but that is the leader key", k, x.name)
		}
		if other, ok := out[k]; ok {
			return nil, fmt.Errorf("the settings file uses the key %s for both %s and %s", k, other, x.name)
		}
		out[k] = x.name
	}
	return out, nil
}

// leaderKey checks the leader from the settings file.
func leaderKey(name string) (string, error) {
	k, ok := keyNamed(name)
	mods, last := "", k
	if i := strings.LastIndex(strings.TrimSuffix(k, "+"), "+"); i >= 0 {
		mods, last = k[:i], k[i+1:]
	}
	switch {
	case !ok:
		return "", fmt.Errorf("the leader key %q is not the name of a key. A good one is ctrl+]", name)
	case !strings.Contains(mods, "ctrl") && !strings.Contains(mods, "alt") && !(last[0] == 'f' && len(last) > 1):
		return "", fmt.Errorf("the leader key is %q, but it needs ctrl or alt, such as ctrl+], or has to be a function key. Otherwise you could not type it any more", name)
	case k == "ctrl+c":
		return "", errors.New("the leader key can't be ctrl+c, which stops an agent and quits")
	}
	return k, nil
}

var named = []string{"tab", "enter", "space", "backspace", "delete", "insert", "esc", "up", "down", "left", "right", "home", "end", "pgup", "pgdown"}

// keyNamed brings the name of a key into the form that key presses have:
// lower case, with ctrl before alt before shift. It reports whether there is
// such a key.
func keyNamed(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	parts := strings.Split(s, "+")
	if s == "+" || strings.HasSuffix(s, "++") { // the plus key itself
		parts = append(strings.Split(strings.TrimSuffix(strings.TrimSuffix(s, "+"), "+"), "+"), "+")
		if s == "+" {
			parts = []string{"+"}
		}
	}
	last := parts[len(parts)-1]
	mods := map[string]bool{}
	for _, m := range parts[:len(parts)-1] {
		if mods[m] || (m != "ctrl" && m != "alt" && m != "shift") {
			return "", false
		}
		mods[m] = true
	}
	number, err := strconv.Atoi(strings.TrimPrefix(last, "f"))
	function := err == nil && strings.HasPrefix(last, "f") && number >= 1 && number <= 20
	if !function && !slices.Contains(named, last) && (len(chars(last)) != 1 || unicode.IsSpace([]rune(last)[0])) {
		return "", false
	}
	out := ""
	for _, m := range []string{"ctrl", "alt", "shift"} {
		if mods[m] {
			out += m + "+"
		}
	}
	return out + last, true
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

func (a *App) leaderName() string {
	s := strings.NewReplacer("ctrl+", "Ctrl+", "alt+", "Alt+", "shift+", "Shift+").Replace(a.cfg.Leader)
	i := strings.LastIndex(s[:len(s)-1], "+") + 1
	return s[:i] + strings.ToUpper(s[i:i+1]) + s[i+1:]
}

func (a *App) key(k tea.KeyPressMsg) tea.Cmd {
	name := keyName(k)
	if a.dialog != nil {
		return a.dialogKey(k)
	}
	p := a.pane()
	if a.leader {
		a.leader = false
		if name == a.cfg.Leader {
			if p.cli && p.tile != nil && !a.forAll() {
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
	if p.cli && !a.forAll() {
		if p.tile != nil && !p.tile.Exited() {
			p.lastKey = time.Now()
			p.bell = false
			p.tile.Key(k)
			if name != "enter" {
				return nil
			}
			if !p.used {
				p.used = true
				a.save() // so that a crash of this computer can't lose it
			}
			return a.lookAgain(p)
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
	page := max(1, p.body.H-2)
	switch name {
	case "enter":
		return a.submit()
	case "esc":
		switch {
		case a.duel != nil && a.duel.typing != "":
			a.dropTyping()
		case a.all:
			a.setAll(false)
		case p.state == working, len(p.waits()) > 0:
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
	a.types()
	before := a.edit.String()
	a.edit.Key(k)
	changed := a.edit.String() != before
	if changed {
		a.edited = a.typing
	}
	if before == "" && !a.edit.Empty() {
		a.begins(a.asking())
	}
	if changed && !a.edit.Empty() && !a.forAll() {
		return a.use(p)
	}
	return nil
}

// begins notes that text comes into the empty prompt, and what it answers.
func (a *App) begins(k *ask) {
	if k != nil && k.question != nil && k.stopped {
		k = nil // it takes no answer
	}
	a.begun, a.replyTo, a.oldText = a.typing, k, false
}

// Keys can wait while the window is busy, and nothing says when they were
// pressed. So those that come one right after the other count as from when the
// first of them came, and those that come right after the window stood still as
// from before.
const (
	oneRun     = 100 * time.Millisecond
	stoodStill = 4 * tick
)

// arrives notes whether the window has stood still until now.
func (a *App) arrives() {
	now := a.clock()
	if a.ticking && now.Sub(a.beat) >= stoodStill {
		a.beat, a.stood = now, now
		if d := a.dialog; d != nil && !d.from.IsZero() {
			d.from = now.Add(answer.Pause)
		}
	}
}

// types notes when what comes into the prompt now can have been typed.
func (a *App) types() {
	now := a.clock()
	if now.Sub(a.lastKey) >= oneRun {
		a.typing = now
	}
	if !a.stood.IsZero() && now.Sub(a.stood) < answer.Pause {
		a.typing = time.Time{}
	}
	a.lastKey = now
}

func (a *App) scroll(p *pane, n int) {
	if k := p.ask(); k != nil && !p.cli && (k.more > 0 || k.scroll > 0) {
		// Never further than what is visible, so no row is skipped.
		most := max(1, k.visible-1)
		k.scroll = max(0, k.scroll-max(-most, min(n, most)))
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
		} else {
			d.write(m.Content, a.clock())
		}
		return nil
	}
	a.leader = false
	p := a.pane()
	if p.cli && !a.forAll() {
		if m.Content == "" {
			return nil
		}
		switch {
		case p.state == asleep || p.state == starting || p.state == waiting:
			a.flash("Starting " + p.Name + ". Paste again when it shows its prompt.")
			cmd := a.use(p)
			if p.state == missing { // nobody had looked for it yet
				a.flash("Not pasted: " + p.Name + " is not installed.")
			}
			return cmd
		case p.state == missing:
			a.flash("Not pasted: " + p.Name + " is not installed.")
			return nil
		case !p.canPaste():
			if p.runsCLI() {
				a.flash("Wait for " + p.Name + " to show a prompt before pasting.")
			} else {
				a.flash("The tool is not running. Paste again when ready.")
			}
			return nil
		case !p.tile.Bracketed() && strings.ContainsAny(m.Content, "\r\n"):
			a.flash("Not pasted: " + p.Name + " would take line breaks as Enter right now.")
			return nil
		default:
			p.bell = false
			p.tile.Paste(m)
			return nil
		}
	}
	a.types()
	if a.edit.Empty() {
		a.begins(a.asking())
	}
	if m.Content != "" {
		a.edited = a.typing
	}
	a.edit.Insert(m.Content)
	a.syncSecret()
	if !a.forAll() && m.Content != "" {
		return a.use(p)
	}
	return nil
}

// forAll reports whether the prompt belongs to no single tile: it writes to
// all, or it takes what a Showdown needs.
func (a *App) forAll() bool { return a.all || a.duel != nil && a.duel.typing != "" }

func (a *App) setAll(on bool) {
	a.all = on
	if t := a.pane().tile; t != nil {
		t.Focus(!a.forAll() && a.focused)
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
	if len(a.panes) == 1 && (act == "zoom" || act == "all") {
		a.flash("There is only one agent.")
		return nil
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
		if a.roomForOne() {
			a.zoom = false
			a.flash("This window only has room for one tile at a time.")
			return nil
		}
		a.zoom = !a.zoom
	case "all":
		a.setAll(!a.all)
	case "view":
		return a.switchView(p)
	case "stop":
		return a.interrupt(p)
	case "model", "mode":
		// A locked tool has no mode to switch, so nothing is started for that.
		never := act == "mode" && p.Locked
		if !never && !p.cli && (p.state == asleep || p.state == waiting || p.state == starting) {
			p.onReady = act
			return a.use(p)
		}
		if act == "mode" {
			return a.switchMode(p)
		}
		a.pickModel(p)
	case "handoff":
		return a.handOff(p)
	case "keep":
		return a.keep(p)
	case "undo":
		return a.undo(p)
	case "fresh":
		return a.fresh(p)
	case "copy":
		if s := p.lastReply(); s != "" && !p.cli {
			a.flash("Copied " + p.Name + "'s last reply.")
			return a.copyText(textsafe.Clean(s)) // as it is on the screen
		}
		a.flash("There is no reply to copy here. Drag over text to copy it.")
	case "expand":
		p.long = !p.long
		p.scroll = 0
	case "new":
		return a.newConversation(p)
	case "restart":
		return a.restart(p)
	case "tool":
		return a.pickTool()
	case "close":
		return a.closeTile(p)
	case "trust":
		return a.decideAgain()
	case "wider", "narrower":
		a.resize(act == "wider")
	case "even":
		for i := range a.share {
			a.share[i] = 1
		}
	case "helpers":
		a.chooseHelpers()
	case "showdown":
		if a.pack != nil {
			return a.showdownKey()
		}
	case "colors":
		return a.otherColors()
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
	a.open(&dialog{
		title: "Keys",
		body: func(w int) []canvas.Line {
			t := a.theme
			key := canvas.Style{Fg: t.Accent, Bold: true}
			say := canvas.Style{Fg: t.Text}
			muted := canvas.Style{Fg: t.Muted}
			line := func(k, what string) canvas.Line {
				return canvas.Line{{Text: k + strings.Repeat(" ", max(1, 13-canvas.Width(k))), Style: key}, {Text: what, Style: say}}
			}
			var out []canvas.Line
			add := func(l canvas.Line) { out = append(out, wrap(l, w, 13)...) }
			out = append(out, wrap(canvas.Line{{Text: a.whereLong(), Style: muted}}, w, 0)...)
			out = append(out, nil)
			out = append(out, canvas.Line{{Text: "Press " + a.leaderName() + ", let go, then:", Style: muted}})
			if n := len(a.panes); n > 1 {
				add(line(fmt.Sprintf("1 to %d", min(9, n)), "Go to a tile"))
			}
			for _, x := range offered(a.cfg) {
				add(line(a.keyFor(x.name), x.about))
			}
			add(line("PgUp, PgDn", "Scroll a tool's own CLI"))
			add(line(a.leaderName(), "Send this key itself to a tool's own CLI"))
			out = append(out, nil, canvas.Line{{Text: "In the prompt:", Style: muted}})
			add(line("Enter", "Send. While the agent works, it waits its turn"))
			add(line("Shift+Enter", "New line (also Alt+Enter and Ctrl+J)"))
			add(line("Up, Down", "Earlier messages"))
			add(line("PgUp, PgDn", "Scroll the tile, or a long question"))
			add(line("Esc", "Stop the agent, or take back a message that waits"))
			add(line("Ctrl+C", "Empty the prompt, then stop the agent. Twice to quit"))
			add(line("y, n, s", "Yes, no, or yes for this session, then Enter. This answers an approval, once all of it was on the screen"))
			out = append(out, nil, canvas.Line{{Text: "With the mouse:", Style: muted}})
			add(line("Click", "Go to a tile"))
			add(line("Drag", "Copy text from one tile"))
			add(line("Wheel", "Scroll"))
			out = append(out, nil, canvas.Line{{Text: "In a tile:", Style: muted}})
			add(line("context 62%", "How full the conversation is. When it is nearly full, a new one is better"))
			add(line("5h 6%", "You have used 6% of your plan's limit for 5 hours. 7d is the same for 7 days"))
			add(line("Trust?", "A tool's own CLI can ask once more if you trust the folder. In Claude Code, No is marked first"))
			return out
		},
	})
}
