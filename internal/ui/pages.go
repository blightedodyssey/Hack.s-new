package ui

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/blightedodyssey/hack.s/internal/answer"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/page"
	"github.com/blightedodyssey/hack.s/internal/pick"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// This file is the mode HTML anything: an agent turns something into one page, and
// the person looks at it in their browser. internal/page checks the page, puts it
// behind a wall and keeps it on the shelf. The agent is an ordinary thread of the
// crew, apart from the lead, and works in a copy of its own. It only ever writes one
// file there. All else, the checks included, is done here.

const pagesKey = "html-anything"

func init() { plays[pagesKey] = func(a *App) play { return &maker{a: a} } }

// Where a page is.
const (
	pageMaking = "making"
	pageReady  = "ready" // there is a version to look at
	pageStuck  = "stuck" // there is none, and the agent has stopped
	pageDone   = "done"
)

// making is what the session remembers.
type making struct {
	Stage string    `json:"stage"`
	Task  int       `json:"task"` // the thread that makes it
	Page  page.Page `json:"page"`
	// Returned says that the agent has heard once what was wrong with this try.
	Returned bool `json:"returned,omitempty"`
	// Trouble is why the last try can't be shown.
	Trouble []string `json:"trouble,omitempty"`
	// Into is the file in the project that it is on its way to.
	Into string `json:"into,omitempty"`
}

// maker is the page that is being made in this window.
type maker struct {
	plainMode
	a     *App
	st    making
	from  opening
	other string // the form that would fit too
	who   fighter
	below string // where in the git project the opened folder is, or ""
	let   func() // ends the hold on the page
	busy  bool   // files are being looked at or written
	due   bool   // the box about the page waits for its turn
	news  bool   // and the page in it is new, so the light goes on
}

func (m *maker) pack() *modes.Pack { return modes.Find(pagesKey) }

// longestSource is how much of a text an agent gets for a page, in bytes.
const longestSource = 60 << 10

// begin asks what the page is about, unless that is said already.
func (m *maker) begin(from opening) tea.Cmd {
	m.from = from
	if text := strings.TrimSpace(from.text); text != "" {
		return m.about(text)
	}
	return m.sources()
}

// sources is the box that asks what should become a page.
func (m *maker) sources() tea.Cmd {
	a := m.a
	items := []choice{
		{label: "Not now"},
		{label: "A file or a folder", about: "You type its name.", value: "file"},
		{label: "A text", about: "You type or paste it.", value: "text"},
	}
	var tiles []*pane
	add := func(p *pane, what, value string) {
		items = append(items, choice{label: what, value: fmt.Sprintf("%s %d", value, len(tiles))})
		tiles = append(tiles, p)
	}
	for _, p := range a.everyone() {
		if talk(p) != "" {
			add(p, "The conversation with "+p.Name, "talk")
		}
		if p.tree != nil && p.files > 0 {
			add(p, "What "+p.Name+" changed", "change")
		}
	}
	items = append(items, choice{label: "My pages", about: "Those that were made before.", value: "shelf"})
	a.open(&dialog{title: "What should become a page?", body: a.para(m.pack().About), items: items, pick: func(c choice) tea.Cmd {
		what, _, _ := strings.Cut(c.value, " ")
		var p *pane
		var n int
		if _, err := fmt.Sscanf(c.value, what+" %d", &n); err == nil && n < len(tiles) {
			p = tiles[n]
		}
		switch what {
		case "file":
			return m.askFor("Which file or folder?", "Its name from the top of the project, such as docs/plan.md.")
		case "text":
			return m.askFor("What should be on the page?", "Your notes, or what the page should explain.")
		case "talk":
			m.st.Page.From, m.st.Page.Text = "the conversation with "+p.Name, talk(p)
			return m.startBox("board", "walk")
		case "change":
			return m.changeOf(p)
		case "shelf":
			return m.shelf()
		}
		return nil
	}})
	return nil
}

func (m *maker) askFor(title, hint string) tea.Cmd {
	m.a.open(m.a.writing(title, "", hint, "Go on", "", m.about))
	return nil
}

// talk is what was said in a tile, the end of it when it is long.
func talk(p *pane) string {
	var out []string
	for _, e := range p.log {
		switch e.Kind {
		case "you":
			out = append(out, "The person: "+e.Text)
		case "text":
			out = append(out, p.Name+": "+e.Text)
		}
	}
	text := strings.Join(out, "\n\n")
	if n := len(text) - longestSource; n > 0 {
		text = "(The beginning is left out.)\n" + strings.ToValidUTF8(text[n:], "")
	}
	return text
}

// about takes words of the person or the lead. Files that they name are the
// source. Without one, the words are.
func (m *maker) about(text string) tea.Cmd {
	text = textsafe.Clean(text)
	p := &m.st.Page
	*p = page.Page{ByLead: m.from.byLead}
	root, err := os.OpenRoot(m.a.dir)
	if err == nil {
		defer root.Close()
		look := func(name string) (fs.FileInfo, bool) {
			name = strings.TrimSuffix(name, "/")
			if name == "" || !filepath.IsLocal(name) {
				return nil, false
			}
			fi, err := root.Stat(name)
			return fi, err == nil
		}
		words := append([]string{text}, strings.Fields(text)...)
		for _, w := range words {
			w = strings.TrimSpace(strings.Trim(w, "\"'`,;:!?()"))
			// One word that is a folder's name can also just be a word.
			if fi, ok := look(w); ok && (w == text || strings.ContainsAny(w, "./")) && w != "." {
				p.Name, p.From = path.Clean(w), path.Clean(w)
				if fi.IsDir() {
					return m.startBoxFor(text, "map", "walk")
				}
				if slices.Contains([]string{".md", ".txt", ".org", ".rst"}, path.Ext(p.Name)) {
					return m.startBoxFor(text, "board", "walk")
				}
				return m.startBoxFor(text, "walk", "map")
			}
		}
	}
	p.From = "your notes"
	if m.from.byLead {
		p.From = "what the agent that leads wrote"
	}
	if len(text) > longestSource {
		text = strings.ToValidUTF8(text[:longestSource], "") + "\n(The rest is left out.)"
	}
	p.Text = text
	return m.startBoxFor("", "board", "walk")
}

// startBoxFor is startBox with what was said about the page. A form that is named
// there goes first.
func (m *maker) startBoxFor(wish, form, other string) tea.Cmd {
	if wish != m.st.Page.Name {
		m.st.Page.Wish = wish
	}
	said := " " + strings.ToLower(strings.Join(strings.Fields(cmp.Or(wish, m.st.Page.Text)), " ")) + " "
	for _, f := range [][2]string{{"map", " map "}, {"walk", " walk "}, {"walk", "step by step"}, {"board", " board "}, {"beforeafter", "before and after"}, {"play", "play with"}} {
		if strings.Contains(said, f[1]) && form != f[0] {
			form, other = f[0], form
			break
		}
	}
	return m.startBox(form, other)
}

// changeOf takes what an agent changed in its copy as the source.
func (m *maker) changeOf(p *pane) tea.Cmd {
	a := m.a
	if p.tree == nil || a.moving() {
		return nil
	}
	d, t, name := a.look(p, "What should become a page?"), *p.tree, p.Name
	return a.errands.do(func() tea.Msg {
		c, err := t.Changes()
		return ranMsg(func() tea.Cmd {
			switch {
			case a.dialog != d:
			case err != nil:
				a.found(d, dialog{body: a.para("Border-line could not look at it: " + sentence(err))})
			case c.Empty():
				a.found(d, dialog{body: a.para("There is nothing new in its copy.")})
			default:
				text := string(c.Patch)
				if len(text) > longestSource {
					text = strings.ToValidUTF8(text[:longestSource], "") + "\n(The rest is left out. All files: " + strings.Join(c.Files, ", ") + ")"
				}
				m.st.Page = page.Page{From: "what " + name + " changed", Text: text}
				return m.startBox("beforeafter", "walk")
			}
			return nil
		})
	})
}

// startBox shows the source, the form, the agent and the model. One yes starts it.
// The agent needs a copy, so it is looked first whether the project has git.
func (m *maker) startBox(form, other string) tea.Cmd {
	a := m.a
	m.st.Page.Form, m.other = form, other
	if m.who.agent.Key == "" {
		list := a.fighters()
		if len(list) == 0 {
			a.flash("No tool here has a built-in view, so none can make a page.")
			return nil
		}
		m.who = m.fits(list)
	}
	d := &dialog{title: "Make a page?", body: a.para("Looking at your folder…"), late: true}
	a.open(d)
	dir := a.dir
	return a.errands.do(func() tea.Msg {
		top, err := worktree.Root(dir)
		below := ""
		if at, wrong := filepath.EvalSymlinks(dir); err == nil && wrong == nil {
			if at, wrong = filepath.Rel(top, at); wrong == nil && at != "." && filepath.IsLocal(at) {
				below = filepath.ToSlash(at)
			}
		}
		return ranMsg(func() tea.Cmd {
			m.below = below
			if a.dialog != d {
				return nil
			}
			if err != nil {
				a.found(d, dialog{body: a.para("This needs a git project, because the page is made in a copy of its own: " + sentence(err))})
				return nil
			}
			m.fillStartBox(d)
			return nil
		})
	})
}

// fits is the agent that is suggested for a page.
func (m *maker) fits(list []fighter) fighter {
	find := func(key string) (fighter, bool) {
		i := slices.IndexFunc(list, func(f fighter) bool { return f.agent.Key == key })
		if i < 0 {
			return fighter{}, false
		}
		return list[i], true
	}
	for _, key := range m.from.agents {
		if f, ok := find(key); ok {
			return f
		}
	}
	have := map[string]pick.Plan{}
	for _, f := range list {
		have[f.agent.Key] = m.a.plan(f.agent)
	}
	if r, ok := pick.Choose(pick.Task{Kind: pick.Documents, Size: pick.Medium}, have); ok {
		if f, ok := find(r.Best.Agent); ok {
			return f
		}
	}
	return list[0]
}

func (m *maker) fillStartBox(d *dialog) {
	a, p := m.a, m.st.Page
	form, _ := page.FormOf(p.Form)
	other, _ := page.FormOf(m.other)
	say := []string{"From: " + p.From, "Form: " + form.Name + ". " + form.For, "Made by: " + m.who.label}
	if p.Wish != "" {
		by := "What was said about it: "
		if p.ByLead {
			by = "The agent that leads said about it: "
		}
		say = append(say, by+p.Wish)
	}
	if p.ByLead {
		if p.Text != "" {
			say = append(say, "", "The agent that leads wrote this for the page:", p.Text)
		}
		if m.from.reason != "" {
			say = append(say, "", "The agent that leads says: "+m.from.reason)
		}
	}
	say = append(append(say, ""), m.pack().Rules...)
	say = append(say, "", covers)
	items := []choice{{label: "Not now"}, {label: "Make the page", value: "yes", read: true},
		{label: "Rather this form: " + other.Name, about: other.For, value: "form"}}
	if len(a.fighters()) > 1 {
		items = append(items, choice{label: "Another agent or model", value: "agent"})
	}
	a.found(d, dialog{body: m.pictured("paper-note", "window-dark", say...), items: items, pick: func(c choice) tea.Cmd {
		switch c.value {
		case "yes":
			return m.start()
		case "form":
			return m.startBox(m.other, p.Form)
		case "agent":
			return m.pickAgent()
		}
		return nil
	}})
}

// pictured is a text with one or two drawings of the pack above it.
func (m *maker) pictured(left, right string, say ...string) func(w int) []canvas.Line {
	a := m.a
	return func(w int) (out []canvas.Line) {
		bg := a.theme.BgHi
		var both [2][]canvas.Line
		for i, x := range []string{left, right} {
			if x != "" {
				name, pose, _ := strings.Cut(x, "-")
				both[i] = drawn(m.pack(), m.pack().Drawing(name, pose), a.theme.Accent, bg)
			}
		}
		if w >= 2*figureW+8 {
			for i := range both[0] {
				row := both[0][i]
				if i < len(both[1]) {
					arrow := "        "
					if i == len(both[0])/2 {
						arrow = "  ━━━▶  "
					}
					row = slices.Concat(row, canvas.Line{{Text: arrow, Style: canvas.Style{Fg: a.theme.Accent}}}, both[1][i])
				}
				out = append(out, row)
			}
			out = append(out, nil)
		}
		return append(out, a.para(say...)(w)...)
	}
}

func (m *maker) pickAgent() tea.Cmd {
	list := m.a.fighters()
	var items []choice
	for i, f := range list {
		c := choice{label: f.label, value: fmt.Sprint(i)}
		if f.label == m.who.label {
			items = slices.Insert(items, 0, c)
			continue
		}
		items = append(items, c)
	}
	m.a.open(&dialog{title: "Who should make the page?", items: items, pick: func(c choice) tea.Cmd {
		var i int
		if _, err := fmt.Sscan(c.value, &i); err == nil && i < len(list) {
			m.who = list[i]
		}
		return m.startBox(m.st.Page.Form, m.other)
	}})
	return nil
}

// start gives the page out, after the person's yes.
func (m *maker) start() tea.Cmd {
	a := m.a
	if len(a.panes) >= maxTiles {
		a.flash("The page needs room for one more tile. Close one first.")
		return nil
	}
	p := page.New(a.clock())
	was := m.st.Page
	p.Dir, p.Form, p.From, p.Name, p.Text, p.Wish, p.ByLead = a.dir, was.Form, was.From, was.Name, was.Text, was.Wish, was.ByLead
	below := ""
	if m.who.agent.Locked {
		below = m.below // it starts at the top of its copy, the others in this folder
	}
	tasks := a.crew.Give([]crew.Wish{{
		Title: "page", Text: job(p, below), Agent: m.who.agent.Key, Model: m.who.model, Kind: string(pick.Documents),
		Effort: pick.Task{Kind: pick.Documents, Size: pick.Medium}.Effort(), Mode: pagesKey, Apart: true,
	}})
	if len(tasks) == 0 {
		return nil
	}
	if m.from.text != "" && !m.from.byLead && strings.TrimSpace(a.edit.String()) == m.from.text {
		a.edit.Remember(a.edit.String())
		a.edit.Clear()
	}
	m.st = making{Stage: pageMaking, Task: tasks[0], Page: *p}
	return a.modeOn(pagesKey, m)
}

// job is what the agent gets. How a page is made is in helper.md of the pack.
// below is where the project is in the agent's folder, or "" when it is all of it.
func job(p *page.Page, below string) string {
	form, _ := page.FormOf(p.Form)
	out := []string{"Make a page, in the file " + page.File + " at the top of your folder. Make " + form.Tell}
	if below != "" {
		out = append(out, "Your folder for this is "+below+". Go there first. Write the file there, and begin all paths there.")
	}
	if p.Name != "" {
		out = append(out, "It is about "+p.Name+" in this project. Read what you need. If it is too much for one page, make an overview, and say on the page what you left out.")
	}
	if p.Wish != "" {
		by := "The person said about it:\n"
		if p.ByLead {
			by = "The agent that leads said about it:\n"
		}
		out = append(out, by+p.Wish)
	}
	if p.Text != "" {
		by := "It is about these notes:\n\n"
		if p.ByLead {
			by = "It is about these notes of the agent that leads:\n\n"
		}
		out = append(out, by+p.Text)
	}
	return strings.Join(out, "\n\n")
}

// tileOfPage is the tile of the agent that makes it, or nil.
func (m *maker) tileOfPage() *pane {
	t, ok := m.a.crew.Task(m.st.Task)
	if !ok {
		return nil
	}
	return m.a.tileOf(t.Who)
}

// step looks how far the agent is.
func (m *maker) step() tea.Cmd {
	a := m.a
	var cmd tea.Cmd
	switch s := a.crew.State(m.st.Task); {
	case m.st.Stage == pageDone || m.busy:
	case s == crew.Working && m.st.Stage != pageMaking:
		// The person wrote in its tile.
		m.st.Stage, m.st.Returned, m.st.Trouble, m.due = pageMaking, false, nil, false
		a.save()
	case s == crew.Finished && m.st.Stage == pageMaking:
		cmd = m.look()
	case s == crew.Broken && m.st.Stage == pageMaking:
		t, _ := a.crew.Task(m.st.Task)
		m.settle(cmp.Or(textsafe.Line(t.Stuck), "Its agent has stopped."))
	}
	if m.due && a.free() {
		m.due = false
		return tea.Batch(cmd, m.box())
	}
	return cmd
}

// free reports whether a box can open without taking what the person types.
func (a *App) free() bool {
	return a.dialog == nil && a.edit.Empty() && !a.leader && !a.all && a.asking() == nil && !a.inCLI()
}

// settle ends a try that brought nothing to look at.
func (m *maker) settle(trouble ...string) {
	m.st.Stage, m.st.Trouble, m.due = pageStuck, trouble, true
	if len(m.st.Page.Versions) > 0 {
		m.st.Stage = pageReady
	}
	m.tell("The page could not be made")
	m.a.save()
}

func (m *maker) tell(why string) {
	if p := m.tileOfPage(); p != nil {
		m.a.tell(p, true, "needs you", why)
	}
}

// do runs f outside of the window, and then does what f returned in it, unless the
// mode is over by then.
func (m *maker) do(f func() (then func() tea.Cmd)) tea.Cmd {
	m.busy = true
	return m.a.errands.do(func() tea.Msg {
		then := f()
		return ranMsg(func() tea.Cmd {
			m.busy = false
			if m.a.modes.begun[pagesKey] != m {
				return nil
			}
			return then()
		})
	})
}

// look checks what the agent has written, and puts it on the shelf.
func (m *maker) look() tea.Cmd {
	a, p := m.a, m.tileOfPage()
	if p == nil || p.tree == nil {
		m.settle("Its copy is gone.")
		return nil
	}
	in, dir, pg, look, now := a.inCopy(p), a.dir, m.st.Page, a.pageLook(), a.clock()
	pg.Versions = slices.Clone(pg.Versions)
	last := m.st.Returned
	return m.do(func() func() tea.Cmd {
		raw, err := fromCopy(in)
		if err != nil {
			return func() tea.Cmd { return m.looked(page.Report{Broken: []string{err.Error()}}, nil, nil) }
		}
		if n := pg.Now; n > 0 {
			if was, err := pg.Raw(n); err == nil && string(was) == string(raw) {
				return func() tea.Cmd { return m.looked(page.Report{}, nil, nil) }
			}
		}
		read, done := page.Reader(dir)
		defer done()
		r := page.Check(raw, page.Source{Read: read, Text: pg.Text})
		if len(r.Broken) > 0 || len(r.Wrong) > 0 && !last {
			return func() tea.Cmd { return m.looked(r, nil, nil) }
		}
		form, _ := page.FormOf(pg.Form)
		pg.Title = cmp.Or(textsafe.Line(page.Title(raw)), "A page without a title")
		wrapped, err := page.Wrap(raw, page.About{Title: pg.Title, Form: form.Name, From: pg.From, Made: now, Wrong: r.Wrong, Look: look})
		if err == nil {
			err = pg.Add(raw, wrapped, page.Version{Made: now, Wrong: r.Wrong, Keys: r.Keys, Files: r.Files})
		}
		return func() tea.Cmd { return m.looked(r, &pg, err) }
	})
}

// looked takes what came of that. Without a page there was nothing new, or what
// was wrong goes back to the agent, once.
func (m *maker) looked(r page.Report, pg *page.Page, err error) tea.Cmd {
	a := m.a
	wrong := slices.Concat(r.Broken, r.Wrong)
	t, _ := a.crew.Task(m.st.Task)
	switch {
	case err != nil:
		m.settle(sentence(err))
	case pg != nil:
		m.st.Page, m.st.Stage, m.st.Trouble, m.st.Returned = *pg, pageReady, nil, false
		m.hold()
		m.due, m.news = true, true
		m.tell("The page is ready")
	case len(wrong) == 0:
		m.st.Stage = pageReady
		a.flash("The page is as it was.")
	case !m.st.Returned:
		m.st.Returned = true
		if p := m.tileOfPage(); p != nil {
			p.say("Border-line looked at the page and gave it back: " + textsafe.Line(strings.Join(wrong, " ")))
		}
		a.crew.Prompt(t.Who, "Border-line has looked at the page. Put this right in "+page.File+", and change nothing else:\n- "+strings.Join(wrong, "\n- "))
		a.save()
		return func() tea.Msg { return redealMsg{} }
	default:
		m.settle(r.Broken...)
	}
	a.save()
	return nil
}

// fromCopy reads the page out of the agent's copy. What is there could be anything.
func fromCopy(dir string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("Its copy is gone.")
	}
	defer root.Close()
	fi, err := root.Lstat(page.File)
	switch {
	case err != nil:
		return nil, errors.New("There is no file " + page.File + " at the top of the folder.")
	case !fi.Mode().IsRegular():
		return nil, errors.New(page.File + " is no plain file.")
	case fi.Size() > page.Largest:
		return nil, errors.New("It is larger than 5 MB.")
	}
	return root.ReadFile(page.File)
}

// pageLook is the colors of the person's own theme, for a page.
func (a *App) pageLook() page.Look {
	t := a.ownTheme()
	return page.Look{Bg: t.Bg, Raised: t.BgHi, Edge: t.Edge, Text: t.Text, Muted: t.Muted, Accent: t.Accent, Good: t.Good, Warn: t.Warn}
}

// The choices of the box about the page.
const (
	pageOpen   = "open"
	pageChange = "change"
	pageForm   = "form"
	pageBack   = "back"
	pageKeep   = "keep"
	pageInto   = "into"
	pageThrow  = "throw"
	pageGoOn   = "go on"
	pageShelf  = "shelf"
)

// box is all that the person can do with the page now.
func (m *maker) box() tea.Cmd {
	a, pg, v := m.a, m.st.Page, m.st.Page.Current()
	later := a.leaderName() + " " + a.keyFor("modes") + " brings this back."
	items := []choice{{label: "Not now", about: later}}
	d := &dialog{from: a.clock().Add(answer.Pause)}
	t, _ := a.crew.Task(m.st.Task)
	name := "The agent"
	if p := m.tileOfPage(); p != nil {
		name = p.Name
	}
	form, _ := page.FormOf(pg.Form)
	switch {
	case m.busy:
		a.flash(onTheWay)
		return nil
	case m.st.Stage == pageMaking:
		d.title = "The page is being made"
		say := []string{name + " makes it, from " + pg.From + "."}
		switch s := a.crew.State(t.N); s {
		case crew.Halted, crew.Paused, crew.CutOff:
			say = append(say, "It has stopped, and goes on when you say so.")
			items = append(items, choice{label: "Let it go on", value: pageGoOn})
		case crew.NeedsYou:
			say = append(say, "It has a question for you, in its tile.")
		}
		d.body = m.pictured("paper-note", "window-dark", say...)
	case m.st.Stage == pageStuck:
		d.title = "There is no page yet"
		d.body = m.pictured("window-dark", "", append(append([]string{m.pack().Line("stuck", 0), "", name + " could not make it:"}, m.st.Trouble...), "", "You can also write to it in its tile.")...)
		items = append(items, choice{label: "Let it try again", value: pageGoOn})
	default:
		d.title = "Open it? " + canvas.Truncate(pg.Title, 60)
		say := []string{form.Name + ", made from " + pg.From + ", " + clock(v.Made, a.clock())}
		if m.news {
			say = append([]string{m.pack().Line("ready", 0), ""}, say...)
			m.news = false
		}
		if n := len(pg.Versions); n > 1 {
			say = append(say, fmt.Sprintf("This is version %d. %s there.", v.N, map[bool]string{true: "One more is", false: fmt.Sprintf("%d more are", n-1)}[n == 2]))
		}
		if len(m.st.Trouble) > 0 {
			say = append(append(say, "", "The last try can't be shown, so this is the version before it:"), m.st.Trouble...)
		}
		if len(v.Wrong) > 0 {
			say = append(append(say, "", "This doesn't fit the source. It is marked on the page too:"), v.Wrong...)
		}
		must := len(v.Keys) > 0
		if must {
			say = append(append(say, "", "Be careful whom you send this page to:"), v.Keys...)
		}
		d.body = m.pictured("window-lit", "", say...)
		items = append(items,
			choice{label: "Open it in your browser", value: pageOpen, read: must},
			choice{label: "Say what should be different", value: pageChange},
			choice{label: "Make it in another form", value: pageForm})
		if len(pg.Versions) > 1 {
			items = append(items, choice{label: "Go back to another version", value: pageBack})
		}
		items = append(items,
			choice{label: "Keep it in my pages", about: "That ends the mode. Only you can read it there.", value: pageKeep},
			choice{label: "Put it into the project", about: "In the box that puts work into your folder, with undo as always.", value: pageInto, read: must})
	}
	if m.st.Stage != pageMaking {
		items = append(items, choice{label: "Throw it away", value: pageThrow})
	}
	d.items = append(items, choice{label: "My pages", value: pageShelf})
	d.pick = func(c choice) tea.Cmd {
		if c.value == "" || a.modes.begun[pagesKey] != m || m.busy {
			return nil
		}
		return m.does(c.value)
	}
	a.open(d)
	return nil
}

// clock is a time as people say it: today only the hour.
func clock(t, now time.Time) string {
	t = t.Local()
	if t.Format(time.DateOnly) == now.Local().Format(time.DateOnly) {
		return "today at " + t.Format("15:04")
	}
	return t.Format("2 January 2006, 15:04")
}

func (m *maker) does(what string) tea.Cmd {
	a := m.a
	pg := m.st.Page
	t, _ := a.crew.Task(m.st.Task)
	if p := m.tileOfPage(); (what == pageChange || what == pageForm) && (p == nil || p.tree == nil) {
		// A new agent would begin without the page, and without what was said.
		a.flash("Its agent is gone. End the mode and make a new page.")
		return nil
	}
	switch what {
	case pageOpen:
		return a.showPage(&pg)
	case pageChange:
		a.open(a.writing("What should be different?", "", "One sentence is enough.", "Send it", "", func(text string) tea.Cmd {
			return m.change(textsafe.Clean(text), "")
		}))
	case pageForm:
		items := []choice{{label: "Not now"}}
		for _, f := range page.Forms {
			if f.Key != pg.Form {
				items = append(items, choice{label: f.Name, about: f.For, value: f.Key})
			}
		}
		a.open(&dialog{title: "Which form?", items: items, pick: func(c choice) tea.Cmd {
			f, ok := page.FormOf(c.value)
			if !ok {
				return nil
			}
			return m.change("Make the page again in another form. Make "+f.Tell, f.Key)
		}})
	case pageBack:
		items := []choice{{label: "Keep this one"}}
		for _, v := range slices.Backward(pg.Versions) {
			if v.N != pg.Now {
				items = append(items, choice{label: fmt.Sprintf("Version %d", v.N), about: "Made " + clock(v.Made, a.clock()), value: fmt.Sprint(v.N)})
			}
		}
		a.open(&dialog{title: "Which version?", items: items, pick: func(c choice) tea.Cmd {
			var n int
			if _, err := fmt.Sscan(c.value, &n); err != nil {
				return nil
			}
			return m.goBack(n)
		}})
	case pageKeep:
		return m.leave("It is in your pages. "+a.leaderName()+" "+a.keyFor("modes")+" and HTML anything show them.", nil)
	case pageInto:
		return m.into()
	case pageThrow:
		a.open(&dialog{title: "Throw the page away?", body: a.para("All its versions go. This can't be undone."), items: []choice{{label: "No, leave it"}, {label: "Throw it away", value: "yes"}}, pick: func(c choice) tea.Cmd {
			if c.value == "" || a.modes.begun[pagesKey] != m {
				return nil
			}
			let := m.let
			m.let = nil
			return m.leave("The page is gone.", func() error {
				if let != nil {
					let()
				}
				return pg.Drop()
			})
		}})
	case pageGoOn:
		m.st.Stage, m.st.Trouble, m.st.Returned = pageMaking, nil, false
		if s := a.crew.State(t.N); s == crew.Finished {
			a.crew.Prompt(t.Who, "Make the page once more, in the file "+page.File+".")
		} else {
			a.crew.GoOn(t.Who)
		}
		a.save()
	case pageShelf:
		return m.shelf()
	}
	return nil
}

// change sends the agent what should be different, in the person's words. It goes
// on from the version that counts.
func (m *maker) change(text, form string) tea.Cmd {
	a := m.a
	if a.modes.begun[pagesKey] != m || m.busy {
		return nil
	}
	t, _ := a.crew.Task(m.st.Task)
	return m.restored(func() tea.Cmd {
		if a.crew.Write(t.Who, text) == 0 {
			a.flash("Its agent is gone. End the mode and make a new page.")
			return nil
		}
		m.st.Stage, m.st.Returned, m.st.Trouble = pageMaking, false, nil
		m.st.Page.Form = cmp.Or(form, m.st.Page.Form)
		a.save()
		return func() tea.Msg { return redealMsg{} }
	})
}

// restored puts the version that counts into the agent's copy, and takes out what
// was there for the project.
func (m *maker) restored(then func() tea.Cmd) tea.Cmd {
	pg, into, p := m.st.Page, m.st.Into, m.tileOfPage()
	if p == nil || p.tree == nil || len(pg.Versions) == 0 {
		return then()
	}
	dir := m.a.inCopy(p)
	return m.do(func() func() tea.Cmd {
		err := putPage(dir, pg, into)
		return func() tea.Cmd {
			if err != nil {
				m.a.flash("The page could not be put into the agent's copy: " + sentence(err))
				return nil
			}
			m.st.Into = ""
			return then()
		}
	})
}

func putPage(dir string, pg page.Page, into string) error {
	raw, err := pg.Raw(pg.Now)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if into != "" {
		if err := root.Remove(into); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return anew(root, page.File, raw)
}

// anew writes a file in the place of whatever is there, and never through a link.
func anew(root *os.Root, name string, data []byte) error {
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (m *maker) goBack(n int) tea.Cmd {
	if m.a.modes.begun[pagesKey] != m || m.busy || !slices.ContainsFunc(m.st.Page.Versions, func(v page.Version) bool { return v.N == n }) {
		return nil
	}
	was := m.st.Page.Now
	m.st.Page.Now, m.st.Trouble = n, nil
	if err := m.st.Page.Save(); err != nil {
		m.st.Page.Now = was
		m.a.flash("This could not be saved: " + sentence(err))
		return nil
	}
	m.a.save()
	return m.restored(m.box)
}

// into asks for a name in the project, puts the page into the agent's copy under
// it, and opens the usual box that puts work into the person's folder.
func (m *maker) into() tea.Cmd {
	a := m.a
	p := m.tileOfPage()
	if p == nil || p.tree == nil {
		a.flash("Its copy is gone, so the page can't go through the usual box. It is still in your pages.")
		return nil
	}
	name := cmp.Or(m.st.Into, slug(m.st.Page.Title)+".html")
	a.open(a.writing("Which name in the project?", "From the top of the project. Folders that aren't there are made.", "Such as docs/map.html", "Look at it", name, func(name string) tea.Cmd {
		name = path.Clean(name)
		why := ""
		switch {
		case !filepath.IsLocal(name) || path.Ext(name) != ".html" || name == page.File || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' }):
			why = "The name has to end in .html and stay in the project."
		case strings.HasPrefix(name, ".") || strings.Contains(name, "/."):
			why = "Not into a hidden folder, please."
		case a.modes.begun[pagesKey] != m || m.busy || a.moving():
			return nil
		}
		if why != "" {
			a.flash(why)
			return nil
		}
		return m.hand(p, name)
	}))
	return nil
}

// hand is the part of into after the name.
func (m *maker) hand(p *pane, name string) tea.Cmd {
	a := m.a
	pg, before, dir, project := m.st.Page, m.st.Into, a.inCopy(p), a.dir
	return m.do(func() func() tea.Cmd {
		err := func() error {
			theirs, err := os.OpenRoot(project)
			if err != nil {
				return err
			}
			defer theirs.Close()
			if _, err := theirs.Lstat(name); err == nil {
				return errors.New(name + " is in your project already")
			}
			data, err := os.ReadFile(pg.Path(pg.Now))
			if err != nil {
				return err
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				return err
			}
			defer root.Close()
			if before != "" {
				_ = root.Remove(before)
			}
			if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
				return err
			}
			if err := anew(root, name, data); err != nil {
				return err
			}
			if err := root.Remove(page.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			return nil
		}()
		return func() tea.Cmd {
			if err != nil {
				a.flash("The page could not be put there: " + sentence(err))
				return nil
			}
			m.st.Into = name
			a.save()
			return a.keep(p)
		}
	})
}

// slug makes a file name out of a title.
func slug(title string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			out.WriteRune(r)
		case out.Len() > 0 && !strings.HasSuffix(out.String(), "-"):
			out.WriteByte('-')
		}
		if out.Len() >= 40 {
			break
		}
	}
	return cmp.Or(strings.Trim(out.String(), "-"), "page")
}

// leave ends the mode, once first has worked. The agent's own file goes, so that
// its copy has nothing in it that nobody asked for, and its tile is put aside.
func (m *maker) leave(say string, first func() error) tea.Cmd {
	a, p, into := m.a, m.tileOfPage(), m.st.Into
	dir := ""
	if p != nil && p.tree != nil {
		dir = a.inCopy(p)
	}
	return m.do(func() func() tea.Cmd {
		if first != nil {
			if err := first(); err != nil {
				return func() tea.Cmd {
					a.flash("That did not work: " + sentence(err))
					return nil
				}
			}
		}
		if dir != "" {
			takeOut(dir, page.File, into)
		}
		return func() tea.Cmd {
			m.st.Stage = pageDone
			a.flash(say)
			return m.tidy(p)
		}
	})
}

// tidy puts the tile of a page that is done aside, unless the person is in it.
func (m *maker) tidy(p *pane) tea.Cmd {
	if p == nil || p == m.a.pane() || !slices.Contains(m.a.panes, p) || p.moving || p.busy() {
		return nil
	}
	return m.a.putAside(p, m.a.pane())
}

func (m *maker) kept(p *pane) tea.Cmd {
	if p != m.tileOfPage() || m.st.Into == "" {
		return nil
	}
	m.st.Stage = pageDone // its tile stays, because the undo is in it
	return nil
}

func (m *maker) over() bool { return m.st.Stage == pageDone }

func (m *maker) wakes() tea.Cmd {
	m.due = m.st.Stage == pageReady || m.st.Stage == pageStuck
	return nil
}

func (m *maker) items() []choice {
	what := "See how far the page is"
	if m.st.Stage == pageReady {
		what = "Open, change or keep the page"
	}
	return []choice{{label: what, value: "box"}}
}

func (m *maker) picked(string) tea.Cmd { return m.box() }

// pageRefuses says why an action is not for the tile that makes a page, or "", also
// while the mode is paused. What the agent wrote has no wall around it, so it goes
// into the project only from the page's own box. When the mode is over, its file is
// taken out before the rest of the copy is looked at.
func (a *App) pageRefuses(p *pane, action string) string {
	work := action == "keep" || action == "handoff"
	if !p.page || !work && action != "view" {
		return ""
	}
	m, _ := a.modes.begun[pagesKey].(*maker)
	switch {
	case m == nil || p != m.tileOfPage():
		if work && p.tree != nil {
			takeOut(a.inCopy(p), page.File)
		}
		return ""
	case action == "view":
		return p.Name + " makes the page, and that only works in its built-in view."
	}
	return "The page goes into your folder from its own box: " + a.leaderName() + " " + a.keyFor("modes") + "."
}

// inCopy is the folder in the copy of a tile that stands for the one that is opened
// here. The folder of the tile itself is the person's own one until its tool starts.
func (a *App) inCopy(p *pane) string {
	if at, err := filepath.EvalSymlinks(a.dir); err == nil {
		if sub, err := filepath.Rel(p.tree.Root, at); err == nil && filepath.IsLocal(sub) {
			return filepath.Join(p.tree.Path, sub)
		}
	}
	return p.tree.Path
}

// takeOut removes files of a page from a copy, if they are there.
func takeOut(dir string, names ...string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	for _, name := range names {
		if name != "" {
			_ = root.Remove(name)
		}
	}
}

// hold keeps other windows from throwing the page away while it is worked on here.
func (m *maker) hold() {
	if m.let == nil {
		m.let, _ = m.st.Page.Hold()
	}
}

func (m *maker) free() {
	if m.let != nil {
		m.let()
		m.let = nil
	}
}

func (m *maker) ends() {
	m.free()
	if p := m.tileOfPage(); p != nil && p.tree != nil && m.st.Stage != pageDone {
		takeOut(m.a.inCopy(p), page.File, m.st.Into)
	}
}

func (m *maker) creature(p *pane) (modes.Drawing, string) {
	if p != m.tileOfPage() {
		return nil, ""
	}
	switch m.st.Stage {
	case pageMaking:
		return m.pack().Drawing("builder", "carry"), m.pack().Line("making", 0)
	case pageStuck:
		return m.pack().Drawing("builder", "small"), m.pack().Line("stuck", 0)
	}
	return m.pack().Drawing("builder", "small"), m.pack().Line("ready", 0)
}

func (m *maker) state() any { return m.st }

func (m *maker) load(b json.RawMessage) error {
	var st making
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	_, known := page.FormOf(st.Page.Form)
	t, there := m.a.crew.Task(st.Task)
	switch {
	case !slices.Contains([]string{pageMaking, pageReady, pageStuck}, st.Stage) || !known || !there || t.Mode != pagesKey:
		return errors.New("what was saved about the page is damaged")
	case st.Into != "" && (!filepath.IsLocal(st.Into) || path.Ext(st.Into) != ".html"):
		return errors.New("what was saved about the page is damaged")
	case len(st.Page.Versions) > 0:
		// The shelf knows better, and it checks what it reads.
		pg, err := page.Load(st.Page.ID)
		if err != nil {
			return err
		}
		st.Page = *pg
	case st.Stage == pageReady:
		return page.ErrGone
	default:
		fresh := page.New(m.a.clock())
		st.Page.ID, st.Page.Now, st.Page.Dir = fresh.ID, 0, m.a.dir
	}
	m.st = st
	if len(st.Page.Versions) > 0 {
		m.hold()
	}
	m.due = st.Stage != pageMaking
	return nil
}

// showPage opens the version that counts in the person's browser.
func (a *App) showPage(pg *page.Page) tea.Cmd {
	file, env := pg.Path(pg.Now), a.env
	return a.errands.do(func() tea.Msg {
		_, err := os.Stat(file)
		if err == nil {
			err = openInBrowser(file, env)
		}
		return ranMsg(func() tea.Cmd {
			if err == nil {
				a.flash("The page opens in your browser.")
				return nil
			}
			a.open(&dialog{title: "The browser did not open", body: a.para(sentence(err), "", "The page is here. Open this file yourself:", config.Short(file)), items: []choice{{label: "Close"}}, from: a.clock().Add(answer.Pause)})
			return nil
		})
	})
}

// shelf is the box with all pages that were made.
func (m *maker) shelf() tea.Cmd {
	a := m.a
	d := &dialog{title: "My pages", body: a.para("Looking at your pages…"), late: true}
	a.open(d)
	return a.errands.do(func() tea.Msg {
		list := page.List()
		old := map[string][]string{}
		for _, p := range list {
			old[p.ID] = p.Stale()
		}
		return ranMsg(func() tea.Cmd {
			if a.dialog != d {
				return nil
			}
			if len(list) == 0 {
				a.found(d, dialog{body: a.para("There is none yet.")})
				return nil
			}
			items := []choice{{label: "Close"}}
			for i, p := range list {
				form, _ := page.FormOf(p.Form)
				about := form.Name + ", made from " + p.From + ", " + clock(p.Current().Made, a.clock())
				if n := len(old[p.ID]); n > 0 {
					about = "Out of date. " + about
				}
				items = append(items, choice{label: canvas.Truncate(p.Title, 70), about: about, value: fmt.Sprint(i)})
			}
			a.found(d, dialog{body: func(w int) []canvas.Line {
				return append(a.windows(list, old, w), a.para("", m.pack().Line("shelf", 0))(w)...)
			}, items: items, pick: func(c choice) tea.Cmd {
				var i int
				if _, err := fmt.Sscan(c.value, &i); err != nil || i >= len(list) {
					return nil
				}
				return m.onShelf(list[i], old[list[i].ID])
			}})
			return nil
		})
	})
}

// windows draws the newest pages as small windows beside each other.
func (a *App) windows(list []*page.Page, old map[string][]string, w int) []canvas.Line {
	const wide, gap = 26, 2
	n := min(len(list), (w+gap)/(wide+gap))
	if n == 0 {
		return nil
	}
	t := a.theme
	rows := make([]canvas.Line, 6)
	for _, p := range list[:n] {
		edge, in := canvas.Style{Fg: t.Edge}, wide-4
		row := func(text string, st canvas.Style) canvas.Line {
			return canvas.Line{{Text: "┃ ", Style: edge}, {Text: fit(text, in), Style: st}, {Text: " ┃", Style: edge}}
		}
		state, st := "", canvas.Style{Fg: t.Muted}
		if len(old[p.ID]) > 0 {
			state = "out of date"
		}
		dots := canvas.Line{{Text: "┃ ", Style: edge}, {Text: "■ ", Style: canvas.Style{Fg: t.Accent}}, {Text: "■ ", Style: canvas.Style{Fg: t.Good}}, {Text: fit("■", in-4), Style: st}, {Text: " ┃", Style: edge}}
		for i, l := range []canvas.Line{
			{{Text: "┏" + strings.Repeat("━", wide-2) + "┓", Style: edge}}, dots,
			row(p.Title, canvas.Style{Fg: t.Text, Bold: true}), row(p.Current().Made.Local().Format("2 Jan 15:04"), st), row(state, st),
			{{Text: "┗" + strings.Repeat("━", wide-2) + "┛", Style: edge}},
		} {
			if len(rows[i]) > 0 {
				rows[i] = append(rows[i], canvas.Span{Text: strings.Repeat(" ", gap)})
			}
			rows[i] = append(rows[i], l...)
		}
	}
	return rows
}

// onShelf is what can be done with a page that was made before.
func (m *maker) onShelf(p *page.Page, old []string) tea.Cmd {
	a, v := m.a, p.Current()
	form, _ := page.FormOf(p.Form)
	say := []string{form.Name + ", made from " + p.From + ", " + clock(v.Made, a.clock())}
	if len(old) > 0 {
		say = append(say, "", "It is out of date. These have changed since: "+textsafe.Line(strings.Join(old, ", ")))
	}
	if len(v.Wrong) > 0 {
		say = append(append(say, "", "This doesn't fit the source. It is marked on the page too:"), v.Wrong...)
	}
	must := len(v.Keys) > 0
	if must {
		say = append(append(say, "", "Be careful whom you send this page to:"), v.Keys...)
	}
	items := []choice{{label: "Close"}, {label: "Open it in your browser", value: pageOpen, read: must}}
	now, _ := a.modes.begun[pagesKey].(*maker)
	mine := now != nil && now.st.Page.ID == p.ID
	switch {
	case p.Dir != a.dir:
		say = append(say, "", "It was made in another project: "+textsafe.Line(config.Short(p.Dir)))
	case now == nil && a.leads():
		items = append(items, choice{label: "Make it again", about: "With the files as they are now. This one stays.", value: "again"})
	}
	if !mine {
		items = append(items, choice{label: "Throw it away", about: "All its versions go. This can't be undone.", value: pageThrow, read: true})
	}
	a.open(&dialog{title: canvas.Truncate(p.Title, 70), body: a.para(say...), items: items, pick: func(c choice) tea.Cmd {
		switch c.value {
		case pageOpen:
			return a.showPage(p)
		case "again":
			m.st.Page = page.Page{From: p.From, Name: p.Name, Text: p.Text, Wish: p.Wish, ByLead: p.ByLead}
			other := "walk"
			if p.Form == other {
				other = "map"
			}
			return m.startBox(p.Form, other)
		case pageThrow:
			return a.errands.do(func() tea.Msg {
				err := p.Drop()
				return ranMsg(func() tea.Cmd {
					if err != nil {
						a.flash("That did not work: " + sentence(err))
						return nil
					}
					a.flash("The page is gone.")
					return nil
				})
			})
		}
		return nil
	}})
	return nil
}
