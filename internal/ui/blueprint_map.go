package ui

import (
	"errors"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/blightedodyssey/hack.s/internal/blueprint"
	"github.com/blightedodyssey/hack.s/internal/canvas"
	"github.com/blightedodyssey/hack.s/internal/modes"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
)

// The map on the screen: a box for each part, below those that it needs. How a part
// stands shows in the outline and in words too, so nothing depends on a color alone.

const (
	boxH    = 5  // rows of a box
	boxMin  = 26 // cells
	boxMax  = 38
	gapW    = 4 // between two boxes, for the lines
	gapH    = 2
	mostCol = 5
	drawFor = 900 * time.Millisecond // how long the paper, or a part, is drawn
)

// show opens the map in part on, with the box of part sel marked.
func (m *mapMode) show(on, sel int) {
	a, x := m.a, m.theMap()
	if x == nil {
		return
	}
	if on != 0 && !x.Holds(on) {
		on = 0
	}
	m.on = on
	parts := inOrder(x.On(on))
	var items []choice
	at := 0
	for i, p := range parts {
		if p.N == sel || sel == 0 && p.N == x.Next {
			at = i
		}
		items = append(items, choice{label: p.Name, value: "part " + strconv.Itoa(p.N)})
	}
	loose := false
	if on == 0 && m.s.Step == living {
		s := m.stateOf(0)
		loose = !s.Fits() || s.Is != "" || len(s.Noted) > 0
	}
	if loose {
		items = append(items, choice{label: "no part", value: "part 0"})
	}
	d := &dialog{wide: true, inBody: len(items), sel: at}
	add := func(label, about, value string) {
		items = append(items, choice{label: label, about: about, value: value, read: value == "yes"})
	}
	switch {
	case on != 0:
		add("Back to the whole map", "", "up")
		add("About "+x.Part(on).Name, "", "about")
	default:
		add("Close", "", "")
		if m.s.Step == looks && len(x.Errors()) == 0 && m.files != nil {
			about := "You can still change it later. No file changes, and nothing starts."
			add("Yes, this is the map of my project", about, "yes")
		}
	}
	if !m.viewed && m.s.Step != drawing && on == 0 {
		add("Change something, in your own words", "The agent draws up the change, and you say yes or no.", "words")
		add("Save it as a file in your project", "", "file")
	}
	d.items = items
	title := "The map of " + textsafe.Line(baseName(m.s.Root))
	if on != 0 {
		title = "The map of " + x.Part(on).Name
	}
	if m.viewed {
		title += ". Another window has it open, so here you can only look"
	}
	d.title = title
	now := a.clock()
	paper := !m.drawn
	fills := m.fills
	whole := false
	if m.s.Step == living && len(fills) > 0 {
		built, of, _ := x.Count(a.sess.ID, m.facts())
		whole = built == of
	}
	m.drawn, m.fills, m.from = true, nil, now
	d.moves = func() bool { return (paper || len(fills) > 0) && a.clock().Sub(now) < drawFor+2*tick }
	done := func() float64 { return min(1, float64(a.clock().Sub(now))/float64(drawFor)) }
	var cells [][2]int // the column and the row of each box, for the keys
	d.body = func(w int) []canvas.Line {
		paint := &mapPaint{m: m, parts: parts, loose: loose, sel: d.sel, fills: fills, whole: whole, done: done(), paper: paper}
		var rows []canvas.Line
		rows, cells = paint.rows(w)
		d.seen = paint.seen
		return rows
	}
	d.step = func(key string) bool {
		switch key { // one after the other, whatever lies where
		case "tab", "ctrl+n":
			d.sel = min(d.sel+1, len(d.items)-1)
			return true
		case "shift+tab", "ctrl+p":
			d.sel = max(d.sel-1, 0)
			return true
		}
		by := map[string][2]int{"left": {-1, 0}, "right": {1, 0}, "up": {0, -1}, "down": {0, 1}}[key]
		if by == [2]int{} {
			return false
		}
		if d.sel < d.inBody && len(cells) >= d.inBody {
			if to := nearest(cells[:d.inBody], d.sel, by); to >= 0 {
				d.sel = to
				return true
			}
		}
		switch {
		case key == "down" && d.sel < d.inBody:
			d.sel = min(d.inBody, len(d.items)-1)
		case key == "up" && d.sel == d.inBody && d.inBody > 0:
			d.sel = d.inBody - 1
		case key == "down":
			d.sel = min(d.sel+1, len(d.items)-1)
		case key == "up":
			d.sel = max(d.sel-1, 0)
		}
		return true
	}
	d.cancel = func() tea.Cmd {
		if on != 0 {
			m.show(x.Part(on).In, on)
		}
		return nil
	}
	d.pick = func(c choice) tea.Cmd { return m.pickOnMap(on, c.value) }
	m.box = d
	a.open(d)
}

func (m *mapMode) pickOnMap(on int, value string) tea.Cmd {
	a, x := m.a, m.theMap()
	if x == nil {
		return nil
	}
	if n, ok := strings.CutPrefix(value, "part "); ok {
		n, _ := strconv.Atoi(n)
		if x.Holds(n) {
			m.show(n, 0)
		} else {
			m.part(n)
		}
		return nil
	}
	switch value {
	case "up":
		m.show(x.Part(on).In, on)
	case "about":
		m.part(on)
	case "yes":
		return m.agree()
	case "words":
		a.open(a.writing("Change the map", "Say in your own words what is to be different.", "What to change", "Go on", "", func(text string) tea.Cmd {
			lead := a.tileOf("lead")
			if lead == nil || !m.mine() {
				return nil
			}
			return a.tellAsker(lead, "Change the map: "+text)
		}))
	case "file":
		if lead := a.tileOf("lead"); lead != nil {
			a.savePage(lead, "project map", m.page())
		}
	}
	return nil
}

// agree makes the draft the map of the project.
func (m *mapMode) agree() tea.Cmd {
	a, x := m.a, m.s.Draft
	if !m.mine() || m.s.Step != looks {
		return nil
	}
	if list := x.Errors(); len(list) > 0 || m.files == nil {
		a.flash("Not yet. " + strings.Join(list, " "))
		return nil
	}
	lock, err := blueprint.Take(m.s.Root)
	if err != nil {
		a.flash("The map can't be saved now: " + err.Error() + ".")
		return nil
	}
	old, err := blueprint.Read(m.s.Root)
	switch {
	case errors.Is(err, blueprint.ErrNewer):
		lock.Release()
		a.flash("The map can't be saved now: " + err.Error() + ".")
		return nil
	case old != nil && old.ID != m.s.Known:
		lock.Release()
		m.another(old)
		return nil
	case old != nil || err != nil:
		if err := blueprint.SetAside(m.s.Root, a.clock()); err != nil {
			lock.Release()
			a.flash("The map could not be saved: " + err.Error())
			return nil
		}
	}
	x.Agree(m.files)
	x.ID = strconv.FormatInt(a.clock().UnixNano(), 36)
	if err := x.Save(); err != nil {
		lock.Release()
		a.flash("The map could not be saved: " + err.Error())
		return nil
	}
	m.lock, m.m, m.shut = lock, x, ""
	m.s.Step, m.s.Draft, m.s.From = living, nil, ""
	x.Look(a.sess.ID, m.facts())
	m.noteBuilt()
	if lead := a.tileOf("lead"); lead != nil {
		lead.say("You said yes to the map. Pick a part on it to have it built.")
	}
	a.save()
	m.show(0, x.Next)
	return nil
}

// another asks about a map that somebody has said yes to while this one was drawn.
func (m *mapMode) another(old *blueprint.Map) {
	m.a.open(&dialog{
		title: "This project has got another map meanwhile",
		body:  m.a.para("It has " + plural(len(old.Parts), "part") + ", and another window made it after this one was begun. Your yes would put this one in its place. Border-line keeps the file of the other one."),
		items: []choice{{label: "Not now"}, {label: "Put this one in its place", value: "yes", read: true}},
		pick: func(c choice) tea.Cmd {
			if c.value == "" {
				return nil
			}
			m.s.Known = old.ID
			return m.agree()
		},
	})
}

// refresh draws the map or the box again when it is open and something has changed.
func (m *mapMode) refresh() {
	d := m.a.dialog
	if d == nil || d != m.box || m.theMap() == nil {
		return
	}
	value, scroll, from := "", d.scroll, d.from
	if d.sel < len(d.items) {
		value = d.items[d.sel].value
	}
	m.show(m.on, 0)
	now := m.a.dialog
	now.scroll, now.from = scroll, from
	now.sel = max(0, slices.IndexFunc(now.items, func(c choice) bool { return c.value == value }))
}

// page is the map as a file that people can read.
func (m *mapMode) page() string {
	x := m.theMap()
	var b strings.Builder
	b.WriteString("# Project map\n")
	for _, p := range x.Parts {
		b.WriteString("\n## " + strconv.Itoa(p.N) + ". " + strings.TrimLeft(p.Name, "# ") + "\n\n")
		for l := range strings.SplitSeq(x.Say(p), "\n") {
			if !strings.HasSuffix(l, ": none") && !strings.HasPrefix(l, "Name: ") && l != "On: the whole map" {
				b.WriteString("- " + l + "\n")
			}
		}
	}
	if list := x.Uncovered(); len(list) > 0 {
		b.WriteString("\n## Decisions that no part follows\n\n")
		for _, d := range list {
			b.WriteString("- Decision " + strconv.Itoa(d.N) + ". " + textsafe.Line(d.Text) + "\n")
		}
	}
	return b.String()
}

// inOrder puts parts after those that they need, and otherwise leaves their order.
func inOrder(list []blueprint.Part) []blueprint.Part {
	deep := depths(list)
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b blueprint.Part) int { return deep[a.N] - deep[b.N] })
	return out
}

// depths is how many parts have to come before each one, in a row. A circle, which a
// draft can have, ends the count.
func depths(list []blueprint.Part) map[int]int {
	deep := map[int]int{}
	for range list {
		for _, p := range list {
			for _, n := range p.Needs {
				deep[p.N] = min(len(list), max(deep[p.N], deep[n]+1))
			}
		}
	}
	return deep
}

// nearest is the box that one gets to from box i in a direction, or -1.
func nearest(cells [][2]int, i int, by [2]int) int {
	best, at := 1<<30, -1
	for j, c := range cells {
		dx, dy := c[0]-cells[i][0], c[1]-cells[i][1]
		ahead, side := dx*by[0]+dy*by[1], dx*by[1]+dy*by[0]
		if ahead <= 0 || by[0] != 0 && dy != 0 {
			continue
		}
		if far := ahead*100 + side*side; far < best {
			best, at = far, j
		}
	}
	return at
}

// mapPaint draws the map once.
type mapPaint struct {
	m     *mapMode
	parts []blueprint.Part
	loose bool // a box more, for the files that belong to no part
	sel   int
	fills map[int]bool // parts that are filled in now, block by block
	whole bool         // all of it is built since the last look
	done  float64      // how far the drawing is, 0 to 1
	paper bool         // the lines of the paper are drawn now
	seen  [2]int
}

func (d *mapPaint) rows(w int) (rows []canvas.Line, cells [][2]int) {
	m, t := d.m, d.m.a.theme
	x := m.theMap()
	text, muted := canvas.Style{Fg: t.Text}, canvas.Style{Fg: t.Muted}
	head := m.says(nil)
	if m.s.Step != living {
		head = plural(len(x.Parts), "part") + ", and no yes yet"
	}
	line := canvas.Line{{Text: head, Style: canvas.Style{Fg: t.Accent, Bold: true}}}
	if m.s.Step == living {
		line = append(line, canvas.Span{Text: "   █ built   ▒ in progress   ┌┐ there or in a copy   ╌ missing   ╱╱ doesn't fit", Style: muted})
	}
	rows = append(rows, line)
	if m.noLook != "" {
		rows = append(rows, wrap(canvas.Line{{Text: m.noLook, Style: canvas.Style{Fg: t.Warn}}}, w, 0)...)
	} else if m.files == nil && m.s.Step != drawing {
		rows = append(rows, canvas.Line{{Text: "Looking at your folder…", Style: muted}})
	}
	if m.s.Step == looks {
		for _, e := range x.Errors() {
			rows = append(rows, wrap(canvas.Line{{Text: e, Style: canvas.Style{Fg: t.Warn}}}, w, 0)...)
		}
		for _, u := range x.Uncovered() {
			rows = append(rows, wrap(canvas.Line{{Text: "No part follows decision " + strconv.Itoa(u.N) + ": " + textsafe.Line(u.Text), Style: canvas.Style{Fg: t.Accent}}}, w, 2)...)
		}
	}
	rows = append(rows, nil)
	top := len(rows)
	cols := min(mostCol, (w+gapW)/(boxMin+gapW))
	if cols < 2 || m.a.h < 26 {
		body, at := d.list(w)
		for i := range at {
			cells = append(cells, [2]int{0, i})
		}
		if d.sel < len(at) {
			d.seen = [2]int{top + at[d.sel][0], top + at[d.sel][1]}
		}
		rows = append(rows, body...)
	} else {
		body, at := d.grid(w, cols)
		cells = at
		if d.sel < len(at) {
			y := at[d.sel][1] * (boxH + gapH)
			d.seen = [2]int{top + y, top + y + boxH + gapH}
		}
		rows = append(rows, body...)
	}
	// What the marked box is about, always in as many rows, so that nothing jumps.
	about := []canvas.Line{nil, nil, nil}
	if d.sel < len(d.parts) {
		p := d.parts[d.sel]
		s := p.For
		if p.Unsure != "" {
			s = strings.TrimSpace("Not sure: " + p.Unsure + " " + s)
		}
		if p.N == x.Next {
			s = "The agent would build this one next: " + x.Why
		}
		copy(about, wrap(canvas.Line{{Text: textsafe.Line(p.Name) + ". ", Style: canvas.Style{Fg: t.Text, Bold: true}}, {Text: textsafe.Line(s), Style: text}}, w, 0))
	}
	return append(append(rows, nil), about...), cells
}

// look is what a box says, and how it is drawn.
type boxLook struct {
	name, says, more string
	is               blueprint.Is
	off              bool
	live             bool
}

func (d *mapPaint) boxOf(i int) boxLook {
	m := d.m
	if i >= len(d.parts) {
		s := m.stateOf(0)
		b := boxLook{name: "no part", says: string(s.Is), off: !s.Fits(), live: true, is: s.Is}
		if b.off {
			b.more = s.Lights[0].Why
		} else if len(s.Noted) > 0 && b.says == "" {
			b.says = "left, with a note"
		}
		return b
	}
	p := d.parts[i]
	b := boxLook{name: p.Name, live: m.s.Step == living}
	var needs []string
	for _, n := range p.Needs {
		if o := m.theMap().Part(n); o != nil {
			needs = append(needs, o.Name)
		}
	}
	if len(needs) > 0 {
		b.more = "needs " + strings.Join(needs, ", ")
	}
	if p.Unsure != "" {
		b.more = "not sure"
	}
	switch {
	case !b.live && m.theMap().Holds(p.N):
		b.says = plural(len(m.theMap().On(p.N)), "part") + " in it ▸"
	case !b.live:
		b.says = "part " + strconv.Itoa(p.N)
	default:
		s := m.stateOf(p.N)
		b.is, b.off, b.says = s.Is, !s.Fits(), string(s.Is)
		if s.Of > 0 {
			b.says = strconv.Itoa(s.Built) + " of " + strconv.Itoa(s.Of) + " built ▸"
		}
		switch {
		case b.off:
			b.more, b.says = s.Lights[0].Why, "doesn't fit"
		case s.Is == blueprint.Built && s.Proof != nil && s.Proof.Mine:
			b.more = "you said so"
		case s.Is == blueprint.Built && s.Proof != nil:
			b.more = "its check passed"
		case s.Failed != "":
			b.more = s.Failed
		case p.N == m.theMap().Next:
			b.more = "next, says the agent"
		}
	}
	return b
}

func (d *mapPaint) count() int {
	if d.loose {
		return len(d.parts) + 1
	}
	return len(d.parts)
}

// list is the map where there is no room for boxes: the same in rows.
func (d *mapPaint) list(w int) (rows []canvas.Line, at [][2]int) {
	t := d.m.a.theme
	marks := map[blueprint.Is]string{blueprint.Missing: "╌", blueprint.Building: "▒", blueprint.Waiting: "□", blueprint.Unchecked: "□", blueprint.Built: "█"}
	for i := range d.count() {
		b := d.boxOf(i)
		mark, st := marks[b.is], canvas.Style{Fg: t.Text}
		if mark == "" {
			mark = "·"
		}
		if b.off {
			mark, st.Fg = "╱", t.Warn
		}
		lead := "  "
		if i == d.sel {
			lead, st.Bold = "› ", true
			if !b.off {
				st.Fg = t.Accent
			}
		}
		from := len(rows)
		rows = append(rows, wrap(canvas.Line{{Text: lead + mark + " " + textsafe.Line(b.name) + "  ", Style: st}, {Text: b.says, Style: canvas.Style{Fg: t.Muted}}}, w, 4)...)
		if b.more != "" {
			rows = append(rows, wrap(canvas.Line{{Text: "    " + textsafe.Line(b.more), Style: canvas.Style{Fg: t.Muted}}}, w, 4)...)
		}
		at = append(at, [2]int{from, len(rows)})
	}
	return rows, at
}

// grid draws the boxes in rows, each below those that it needs.
func (d *mapPaint) grid(w, cols int) (rows []canvas.Line, cells [][2]int) {
	t := d.m.a.theme
	deep := depths(d.parts)
	col, row, last := 0, 0, 0
	for i := range d.count() {
		now := last
		if i < len(d.parts) {
			now = deep[d.parts[i].N]
		}
		if i > 0 && (now != last || col == cols) {
			col, row = 0, row+1
		}
		cells, col, last = append(cells, [2]int{col, row}), col+1, now
	}
	used := 1
	for _, c := range cells {
		used = max(used, c[0]+1)
	}
	boxW := min(boxMax, (w+gapW)/used-gapW)
	h := (row+1)*(boxH+gapH) + 1
	c := canvas.New(w, h, t.Text, t.BgHi)
	grid := theme.Mix(t.BgHi, t.Text, 0.22)
	until := h
	if d.paper {
		until = int(d.done * float64(h))
	}
	for y := range until {
		for x := range w {
			if x%8 == 0 && y%2 == 0 {
				c.Text(x, y, 1, "·", canvas.Style{Fg: grid, Bg: t.BgHi})
			}
		}
	}
	place := func(i int) canvas.Rect {
		return canvas.Rect{X: gapW/2 + cells[i][0]*(boxW+gapW), Y: 1 + cells[i][1]*(boxH+gapH), W: boxW, H: boxH}
	}
	d.lines(c, place)
	for i := range d.count() {
		d.box(c, place(i), i)
	}
	return cellRows(c, w, h), cells
}

// lines goes from each part to those that need it. Those of the marked box are drawn
// last and bright, because lines can share their way.
func (d *mapPaint) lines(c *canvas.Canvas, place func(int) canvas.Rect) {
	t := d.m.a.theme
	marked := map[[2]int]int{}
	rest := map[[2]int]int{}
	at := map[int]int{}
	for i, p := range d.parts {
		at[p.N] = i
	}
	for i, p := range d.parts {
		for _, n := range p.Needs {
			j, ok := at[n]
			if !ok {
				continue
			}
			from, to := place(j), place(i)
			cells := rest
			if i == d.sel || j == d.sel {
				cells = marked
			}
			x, y := from.X+from.W/2, from.Y+from.H
			toX, toY := to.X+to.W/2, to.Y-1
			points := [][2]int{{x, y}, {toX, y}, {toX, toY}}
			if toY-y > gapH { // past the rows between them, in the gap beside the box
				side := to.X - gapW/2
				points = [][2]int{{x, y}, {side, y}, {side, toY}, {toX, toY}}
			}
			if toY < y {
				continue // a circle, which only a draft can have
			}
			cells[points[0]] |= goUp
			cells[points[len(points)-1]] |= goDown
			for k := 1; k < len(points); k++ {
				walk(cells, points[k-1], points[k])
			}
		}
	}
	draw := func(cells map[[2]int]int, col color.Color) {
		for p, ways := range cells {
			c.Text(p[0], p[1], 1, strokes[ways], canvas.Style{Fg: col, Bg: t.BgHi})
		}
	}
	draw(rest, t.Muted)
	draw(marked, t.Accent)
}

// walk notes the ways of a straight line between two cells.
func walk(cells map[[2]int]int, a, b [2]int) {
	for a != b {
		next, out, in := a, 0, 0
		switch {
		case a[0] < b[0]:
			next[0], out, in = a[0]+1, goRight, goLeft
		case a[0] > b[0]:
			next[0], out, in = a[0]-1, goLeft, goRight
		case a[1] < b[1]:
			next[1], out, in = a[1]+1, goDown, goUp
		default:
			next[1], out, in = a[1]-1, goUp, goDown
		}
		cells[a] |= out
		cells[next] |= in
		a = next
	}
}

func (d *mapPaint) box(c *canvas.Canvas, r canvas.Rect, i int) {
	t := d.m.a.theme
	b := d.boxOf(i)
	marked := i == d.sel
	edge := canvas.Style{Fg: t.Text, Bg: t.BgHi, Bold: marked}
	if marked {
		edge.Fg = t.Accent
	}
	name, says := canvas.Style{Fg: t.Text, Bg: t.BgHi, Bold: true}, canvas.Style{Fg: t.Muted, Bg: t.BgHi}
	c.Fill(r, t.Text, t.BgHi)
	inner, x := r.W-4, r.X+2
	mark := ""
	switch {
	case b.off:
		edge.Fg = t.Warn
		d.crooked(c, r, edge)
		inner, x = r.W-8, r.X+4
		says.Fg, mark = t.Warn, "!"
	case b.live && b.is == blueprint.Missing:
		edge.Fg = t.Muted
		if marked {
			edge.Fg = t.Accent
		}
		dashed(c, r, edge)
	case b.live && b.is == blueprint.Built:
		c.Border(r, edge)
		part := 1.0
		if i < len(d.parts) && (d.fills[d.parts[i].N] || d.whole) {
			part = d.done
		}
		full := canvas.Rect{X: r.X + 1, Y: r.Y + 1, W: int(part * float64(r.W-2)), H: r.H - 2}
		c.Fill(full, t.Bg, t.Text)
		if part == 1 {
			name = canvas.Style{Fg: t.Bg, Bg: t.Text, Bold: true}
			says = canvas.Style{Fg: t.Bg, Bg: t.Text}
			mark = "✓"
		}
	case b.live && b.is == blueprint.Building:
		c.Border(r, edge)
		half := canvas.Style{Fg: theme.Mix(t.BgHi, t.Text, 0.35), Bg: t.BgHi}
		for y := r.Y + 1; y < r.Y+r.H-1; y++ {
			c.Text(r.X+1, y, r.W/2, strings.Repeat("▒", r.W/2), half)
		}
		pack := modes.Find(mapKey)
		if small := pack.Drawing("builder", "tiny"); small != nil && r.W >= boxMin {
			for y, l := range drawn(pack, small, t.Accent, t.BgHi) {
				c.Line(r.X+r.W-1-len(small[0]), r.Y+1+y, len(small[0]), l)
			}
			inner -= len(small[0])
		}
	default:
		c.Border(r, edge)
		if b.is == blueprint.Waiting {
			says = canvas.Style{Fg: t.Accent, Bg: t.BgHi, Bold: true}
		}
	}
	say := func(y int, s string, st canvas.Style) {
		c.Text(x, r.Y+y, inner, canvas.Truncate(textsafe.Line(s), inner), st)
	}
	title := b.name
	if marked {
		title = "› " + title
	}
	if mark != "" {
		c.Text(x+inner-1, r.Y+1, 1, mark, name)
		inner -= 2
	}
	say(1, title, name)
	if b.off { // why, in two rows: the outline and the mark say the rest
		list := wrap(canvas.Line{{Text: textsafe.Line(b.more)}}, inner, 0)
		for i, l := range list[:min(2, len(list))] {
			row := ""
			for _, x := range l {
				row += x.Text
			}
			say(2+i, row, says)
		}
		return
	}
	say(2, b.says, says)
	say(3, b.more, says)
}

func dashed(c *canvas.Canvas, r canvas.Rect, st canvas.Style) {
	c.Text(r.X, r.Y, r.W, "┌"+strings.Repeat("╌", r.W-2)+"┐", st)
	c.Text(r.X, r.Y+r.H-1, r.W, "└"+strings.Repeat("╌", r.W-2)+"┘", st)
	for y := r.Y + 1; y < r.Y+r.H-1; y++ {
		c.Text(r.X, y, 1, "╎", st)
		c.Text(r.X+r.W-1, y, 1, "╎", st)
	}
}

// crooked leans the outline to the side.
func (d *mapPaint) crooked(c *canvas.Canvas, r canvas.Rect, st canvas.Style) {
	w := r.W - 3
	c.Text(r.X+3, r.Y, w, "┌"+strings.Repeat("─", w-2)+"┐", st)
	for i, off := range []int{2, 1, 1} {
		c.Text(r.X+off, r.Y+1+i, 1, "╱", st)
		c.Text(r.X+off+w-1, r.Y+1+i, 1, "╱", st)
	}
	c.Text(r.X, r.Y+r.H-1, w, "└"+strings.Repeat("─", w-2)+"┘", st)
}

// cellRows turns a canvas into rows for a box.
func cellRows(c *canvas.Canvas, w, h int) (rows []canvas.Line) {
	for y := range h {
		var row canvas.Line
		for x := range w {
			if cell := c.At(x, y); cell != nil && cell.Content != "" {
				s := cell.Style
				row = append(row, canvas.Span{Text: cell.Content, Style: canvas.Style{Fg: s.Fg, Bg: s.Bg, Bold: s.Attrs&uv.AttrBold != 0}})
			}
		}
		rows = append(rows, row)
	}
	return rows
}
