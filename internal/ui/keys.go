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
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// action is something that a key does.
type action struct{ name, key, about, words string }

// this stands for the agent with the keyboard.
const this = "this agent"

// Actions are everything that a key after the leader can do. The names are used
// in the [keys] part of the settings file. The words help to find an action in
// the list of all of them.
var actions = []action{
	{"actions", "space", "Show all actions, and find one by its name", "commands menu"},
	{"next", "tab", "Go to the next tile", ""},
	{"previous", "shift+tab", "Go to the tile before", "previous"},
	{"zoom", "z", "Zoom this tile, or show all again", "full screen maximize big"},
	{"all", "a", "Write the next message to every agent", "send broadcast everyone"},
	{"view", "v", "Switch " + this + " between the built-in view and its own CLI", "terminal"},
	{"stop", "s", "Stop what " + this + " is doing", "cancel interrupt esc"},
	{"model", "m", "Choose the model of " + this, "change switch"},
	{"mode", "o", "Switch " + this + " between asking first and auto, where it works by itself", "permission approve"},
	{"handoff", "h", "Hand the work of " + this + " to another", "over give"},
	{"keep", "k", "Put the changes of " + this + " into your folder", "save apply merge diff"},
	{"undo", "x", "Take the last changes of " + this + " back out of your folder", "revert"},
	{"fresh", "u", "Give " + this + " a fresh copy of your folder as it is now", "update reset"},
	{"copy", "y", "Copy the last reply of " + this, "clipboard"},
	{"expand", "e", "Show more or less detail in the log", "output"},
	{"new", "n", "Start a new conversation with " + this, "clear reset"},
	{"restart", "r", "Restart " + this + ", keeping the conversation", ""},
	{"tool", "p", "Pick a tool, for a new tile or in place of this one", "open add cli opencode pi hermes"},
	{"close", "w", "Close this tile, or put it aside for later", "remove exit"},
	{"trust", "t", "Decide again if this project's own programs may run", "folder security"},
	{"wider", ">", "Make this tile larger (also right and down)", "resize wider"},
	{"narrower", "<", "Make this tile smaller (also left and up)", "resize narrower"},
	{"even", "=", "Make all tiles the same size", "resize"},
	{"colors", "c", "Follow your Omarchy theme, or not", "colours theme look"},
	{"threads", "l", "Show all threads, and go to one", "list board"},
	{"waiting", "g", "Go to the next one that needs you", "question approve answer"},
	{"halt", "!", "Stop the orchestrator and all threads", "everything cancel"},
	{"help", "?", "Show all keys", "shortcuts"},
	{"quit", "q", "Quit", "close exit"},
}

// direct are the actions that need no leader, only Alt. Besides them, Alt+0
// goes to the orchestrator, and each agent has a letter for its tile. They must
// not be keys of Omarchy, or of the prompt. TestDirectKeys has the lists.
var direct = map[string]string{
	"k": "actions", "n": "waiting", "m": "model", "l": "threads", "z": "zoom", "e": "all", "q": "quit",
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
	for name := range c.Keys {
		if !slices.ContainsFunc(actions, func(x action) bool { return x.name == name }) {
			var all []string
			for _, x := range actions {
				all = append(all, x.name)
			}
			return nil, fmt.Errorf("the settings file has a key for %q, but there are only: %s", name, strings.Join(all, ", "))
		}
	}
	taken := func(k string) bool {
		for name := range c.Keys {
			if own, _ := keyNamed(c.Keys[name]); own == k {
				return true
			}
		}
		return false
	}
	for _, x := range actions {
		k := x.key
		if taken(k) && slices.Contains([]string{"actions", "threads", "waiting", "halt", "tool", "close", "trust", "colors"}, x.name) {
			k = "alt+" + k // these came later than the settings of some people
		}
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

// press says in a text how to do something: with Alt, or after the leader.
func (a *App) press(name string) string {
	for k, act := range direct {
		if act == name && a.isDirect("alt+"+k) {
			return "Alt+" + strings.ToUpper(k)
		}
	}
	return a.leaderName() + " " + a.keyFor(name)
}

// isDirect reports whether a key does something by itself. The person may have
// made one of them the leader.
func (a *App) isDirect(name string) bool {
	k, ok := strings.CutPrefix(name, "alt+")
	return ok && k != "" && name != a.cfg.Leader && (direct[k] != "" || k == "0" && a.orch != nil ||
		slices.ContainsFunc(a.members(), func(p *pane) bool { return p.Letter == k }))
}

// goKey is the key, together with Alt, that goes to a tile, or "".
func (a *App) goKey(p *pane) string {
	if p == nil {
		return ""
	}
	k := p.Letter
	if p.role == planner {
		k = "0"
	}
	if p.role == worker || !a.isDirect("alt+"+k) {
		return ""
	}
	return strings.ToUpper(k)
}

// goThere goes to a place in the window. When the keyboard is there already,
// it goes to the next one that shares the place.
func (a *App) goThere(p *pane) { a.goTo(a.turnTo(a.slot(p))) }

// directly does what a key with Alt stands for.
func (a *App) directly(name string) tea.Cmd {
	k := strings.TrimPrefix(name, "alt+")
	if k == "0" && a.orch != nil {
		a.goTo(a.orch)
		return nil
	}
	for _, p := range a.members() {
		if p.Letter == k {
			a.goThere(p)
			return nil
		}
	}
	return a.act(direct[k])
}

func (a *App) leaderName() string {
	s := strings.NewReplacer("ctrl+", "Ctrl+", "alt+", "Alt+", "shift+", "Shift+").Replace(a.cfg.Leader)
	i := strings.LastIndex(s[:len(s)-1], "+") + 1
	return s[:i] + strings.ToUpper(s[i:i+1]) + s[i+1:]
}

func (a *App) key(k tea.KeyPressMsg) tea.Cmd {
	name := keyName(k)
	if a.dialog != nil {
		if a.dialog.actions && a.isDirect(name) { // it shows these keys, so they work
			a.dialog = nil
			return a.directly(name)
		}
		return a.dialogKey(k)
	}
	p := a.pane()
	inTile := p.cli && !a.all
	if a.leader {
		a.leader = false
		switch {
		case name == a.cfg.Leader, a.isDirect(name) && a.keys[name] == "" && inTile:
			if inTile && p.tile != nil {
				p.tile.Key(k)
			}
			return nil
		case a.isDirect(name) && a.keys[name] == "":
			return a.directly(name)
		}
		return a.command(name, k)
	}
	if name == a.cfg.Leader {
		a.leader = true
		return nil
	}
	// The model in a tool's own CLI is for the tool to choose, so it gets that
	// key.
	if a.isDirect(name) && !(inTile && direct[strings.TrimPrefix(name, "alt+")] == "model") {
		return a.directly(name)
	}
	if inTile {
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
		case a.all:
			a.setAll(false)
		case p.state == working, slices.ContainsFunc(p.queue, func(m message) bool { return m.from == nil }):
			return a.interrupt(p)
		case p.role == worker && p.th.owes():
			return a.interrupt(p) // it has not begun, or waits for its own threads
		default:
			a.flashText, p.scroll = "", 0
			cmd, _ := a.leaveIt(p, lastTurnID)
			return cmd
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
	if a.edit.String() != before {
		a.edited = a.typing
	}
	if before == "" && !a.edit.Empty() {
		a.begins(a.asking())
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
	if p.cli && !a.all {
		if p.tile != nil {
			p.bell = false
			p.tile.Paste(m)
		}
		return nil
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
	if len(name) == 1 && name[0] >= '0' && name[0] <= '9' {
		if i := int(name[0] - '1'); name == "0" && a.orch != nil {
			a.goTo(a.orch)
		} else if name != "0" && i < len(a.members()) {
			a.goThere(a.members()[i])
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
			a.flash("Nothing is on that key. " + a.press("actions") + " shows them all.")
			return nil
		}
	}
	return a.act(act)
}

// act does one of the actions.
func (a *App) act(act string) tea.Cmd {
	p := a.pane()
	if len(a.panes) == 1 && (act == "zoom" || act == "all") {
		a.flash("There is only one agent.")
		return nil
	}
	switch act {
	case "actions":
		a.showActions()
	case "next", "previous":
		d := 1
		if act == "previous" {
			d = len(a.front) - 1
		}
		a.goTo(a.front[(a.slot(p)+d)%len(a.front)])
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
	case "model":
		a.pickModel(p)
	case "mode":
		return a.switchMode(p)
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
			return tea.SetClipboard(textsafe.Clean(s)) // as it is on the screen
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
	case "colors":
		return a.otherColors()
	case "threads":
		a.showThreads()
	case "waiting":
		a.nextWaiting()
	case "halt":
		return a.haltAll()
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
	i := a.slot(a.pane())
	s := a.share[i]
	if more {
		s = min(3, s*1.15)
	} else {
		s = max(0.4, s/1.15)
	}
	a.share[i] = s
}

// fits reports whether an action is worth a row in the list for this tile. The
// keys for the others still say why they do nothing.
func (a *App) fits(act string, p *pane) bool {
	switch act {
	case "actions", "waiting": // the list itself, and what is on top of it
		return false
	case "threads", "halt":
		return a.orch != nil
	case "view", "mode":
		return p.role == member && p.Start != nil && (act == "view" || !p.cli)
	case "keep", "undo", "fresh", "handoff":
		return p.role != planner
	case "model":
		return !p.cli && p.role != planner // who leads is in the list already
	case "stop", "copy", "expand":
		return !p.cli
	}
	return true
}

// showActions lists everything there is to do, to choose from or to search
// through. So nobody has to know a key.
func (a *App) showActions() {
	p := a.pane()
	var all []choice
	add := func(c choice) { all = append(all, c) }
	add(choice{label: "Go to the next one that needs you", key: a.press("waiting"), value: "waiting", words: "question approve answer"})
	for _, x := range append([]*pane{a.orch}, a.members()...) {
		if x == nil {
			continue
		}
		c := choice{label: "Go to " + x.title(), value: "go " + x.tag(), words: "tile"}
		if k := a.goKey(x); k != "" {
			c.key = "Alt+" + k
		}
		add(c)
	}
	if a.orch != nil {
		c := choice{label: "Choose who orchestrates, and on which model", value: "lead", words: "swap change switch leads leader gpt opus claude codex"}
		if p == a.orch {
			c.key = a.press("model")
		}
		add(c)
	}
	last := []string{"next", "previous", "wider", "narrower", "even", "help", "quit"} // of the least use here
	for _, late := range []bool{false, true} {
		for _, x := range actions {
			if a.fits(x.name, p) && slices.Contains(last, x.name) == late {
				add(choice{label: strings.ReplaceAll(x.about, this, p.title()), key: a.press(x.name), value: x.name, words: x.words})
			}
		}
	}
	d := &dialog{title: "What do you want to do?", hint: "Type to search, such as model, stop or keep", actions: true}
	d.find = func(s string) []choice { return matching(all, s) }
	d.pick = func(c choice) tea.Cmd {
		tag, tile := strings.CutPrefix(c.value, "go ")
		switch {
		case tile:
			for _, x := range a.panes {
				if x.tag() == tag {
					a.goTo(x)
				}
			}
			return nil
		case c.value == "lead":
			a.pickLead()
			return nil
		}
		return a.act(c.value)
	}
	a.open(d)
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
			out = append(out, canvas.Line{{Text: "Hold the left Alt key, and press:", Style: muted}})
			for _, k := range []string{"k", "0", "tiles", "n", "m", "l", "z", "e", "q"} {
				what := ""
				switch {
				case k == "tiles":
					for _, p := range a.members() {
						if k := a.goKey(p); k != "" {
							add(line(k, "Go to "+p.Name+map[bool]string{true: ". Again: to its next thread"}[a.orch != nil && p.Start != nil]))
						}
					}
				case k == "0" && a.orch != nil:
					what = "Go to the orchestrator"
				case k == "m" && a.orch != nil:
					what = "Choose the model, and for the orchestrator also who that is"
				default:
					for _, x := range actions {
						if x.name == direct[k] && (x.name != "threads" || a.orch != nil) {
							what = strings.ReplaceAll(x.about, this, "an agent")
						}
					}
				}
				if what != "" && a.isDirect("alt+"+k) {
					add(line(strings.ToUpper(k), what))
				}
			}
			out = append(out, nil, canvas.Line{{Text: "Or press " + a.leaderName() + ", let go, then:", Style: muted}})
			if n := len(a.members()); a.orch != nil {
				add(line(fmt.Sprintf("0 to %d", min(9, n)), "Go to the orchestrator (0) or a tile. The same number again shows the next thread there"))
			} else if n > 1 {
				add(line(fmt.Sprintf("1 to %d", min(9, n)), "Go to a tile"))
			}
			for _, x := range actions {
				if a.orch == nil && (x.name == "threads" || x.name == "halt") {
					continue
				}
				add(line(a.keyFor(x.name), x.about))
			}
			add(line("PgUp, PgDn", "Scroll a tool's own CLI"))
			add(line(a.leaderName(), "Send this key itself to a tool's own CLI. The keys with Alt above also go there after it"))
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
