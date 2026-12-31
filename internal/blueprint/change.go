package blueprint

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// Edit is what an agent wants for one part. What it leaves out stays as it is.
type Edit struct {
	Part    int       `json:"part"` // or 0 for a new one
	Name    *string   `json:"name"`
	For     *string   `json:"for"`
	Files   *[]string `json:"files"`
	Needs   *[]string `json:"needs"` // names or numbers, also of new ones
	Done    *string   `json:"done_when"`
	Check   *string   `json:"check"`
	Follows *[]int    `json:"follows"`
	Unsure  *string   `json:"not_sure"`
	In      *string   `json:"inside"` // a name or a number, or "" for the whole map
}

// Change returns the map with all of these edits, or says why it can't be. bad says
// what is wrong with a command.
func (m *Map) Change(edits []Edit, out []int, bad func(line string) string) (*Map, error) {
	if len(edits)+len(out) == 0 {
		return nil, errors.New("Name at least one part to set or to take out.")
	}
	c := m.Copy()
	for _, n := range out {
		if c.Part(n) == nil {
			return nil, fmt.Errorf("There is no part %d.", n)
		}
		c.takeOut(n)
	}
	at := make([]int, len(edits))
	for i, e := range edits {
		if e.Part == 0 {
			c.Made++
			c.Parts = append(c.Parts, Part{N: c.Made})
			e.Part = c.Made
		}
		p := c.Part(e.Part)
		if p == nil {
			return nil, fmt.Errorf("There is no part %d.", e.Part)
		}
		at[i] = e.Part
		for _, x := range []struct {
			to   *string
			from *string
		}{{&p.Name, e.Name}, {&p.For, e.For}, {&p.Done, e.Done}, {&p.Unsure, e.Unsure}} {
			if x.from != nil {
				*x.to = textsafe.Line(*x.from)
			}
		}
		if e.Check != nil {
			if p.Check = strings.TrimSpace(*e.Check); p.Check != "" {
				if why := bad(p.Check); why != "" {
					return nil, errors.New(why)
				}
			}
		}
		if e.Files != nil {
			p.Files = nil
			for _, f := range *e.Files {
				if f = path.Clean(strings.TrimSpace(f)); !slices.Contains(p.Files, f) {
					p.Files = append(p.Files, f)
				}
			}
		}
		if e.Follows != nil {
			p.Follows = slices.Compact(slices.Sorted(slices.Values(*e.Follows)))
			for _, n := range p.Follows {
				if !slices.ContainsFunc(c.Decisions, func(d Decision) bool { return d.N == n }) {
					return nil, fmt.Errorf("The answer sheet has no decision %d.", n)
				}
			}
		}
	}
	// Names can be of parts that come later in the list.
	for i, e := range edits {
		p := c.Part(at[i])
		if e.In != nil {
			p.In = 0
			if strings.TrimSpace(*e.In) != "" {
				if p.In = c.find(*e.In); p.In == 0 {
					return nil, fmt.Errorf("There is no part %q to put %q into.", *e.In, p.Name)
				}
			}
		}
		if e.Needs != nil {
			p.Needs = nil
			for _, x := range *e.Needs {
				n := c.find(x)
				if n == 0 {
					return nil, fmt.Errorf("%q needs %q, and there is no such part.", p.Name, x)
				}
				if !slices.Contains(p.Needs, n) {
					p.Needs = append(p.Needs, n)
				}
			}
		}
	}
	// A box with a smaller map in it has no files of its own.
	for i := range c.Parts {
		if p := &c.Parts[i]; c.Holds(p.N) {
			p.Files, p.Check, p.Proofs, p.There = nil, "", nil, false
		}
	}
	return c, c.sound()
}

// find is the number of the part that is named so, or 0.
func (m *Map) find(name string) int {
	name = textsafe.Line(name)
	for _, p := range m.Parts {
		if strings.EqualFold(p.Name, name) {
			return p.N
		}
	}
	if n, err := strconv.Atoi(name); err == nil && m.Part(n) != nil {
		return n
	}
	return 0
}

// takeOut removes a part with the smaller map in it, and the lines to it.
func (m *Map) takeOut(n int) {
	for _, p := range m.On(n) {
		m.takeOut(p.N)
	}
	m.Parts = slices.DeleteFunc(m.Parts, func(p Part) bool { return p.N == n })
	for i := range m.Parts {
		m.Parts[i].Needs = slices.DeleteFunc(m.Parts[i].Needs, func(x int) bool { return x == n })
	}
	if m.Next == n {
		m.Next, m.Why = 0, ""
	}
}

// TakeOut returns the map without a part.
func (m *Map) TakeOut(n int) *Map {
	c := m.Copy()
	c.takeOut(n)
	return c
}

// Rename gives a part another name.
func (m *Map) Rename(n int, name string) error {
	c := m.Copy()
	p := c.Part(n)
	if p == nil {
		return errors.New("That part is not on the map any more.")
	}
	p.Name = textsafe.Line(name)
	if err := c.sound(); err != nil {
		return err
	}
	m.Part(n).Name = p.Name
	return nil
}

// Take takes the parts over from a map that was drawn up earlier. How they stand has
// gone on since then, so that stays.
func (m *Map) Take(from *Map) {
	parts := slices.Clone(from.Parts)
	for i := range parts {
		p := &parts[i]
		p.Proofs, p.There, p.Failed = nil, false, ""
		if old := m.Part(p.N); old != nil && !from.Holds(p.N) {
			p.Proofs, p.There, p.Failed = old.Proofs, old.There, old.Failed
			if !slices.Equal(p.Files, old.Files) {
				p.Proofs, p.There = nil, false // other files are another part
			} else if p.Done != old.Done || p.Check != old.Check {
				p.Proofs = nil // what was checked is not what it has to do now
			}
		}
	}
	m.Parts, m.Made = parts, max(m.Made, from.Made)
}

// Difference says what a change does, as before and after, one block for each part.
func (m *Map) Difference(to *Map) string {
	var b strings.Builder
	for _, p := range m.Parts {
		if to.Part(p.N) == nil {
			fmt.Fprintf(&b, "Takes out part %d, %s\n\n", p.N, p.Name)
		}
	}
	for _, p := range to.Parts {
		old := m.Part(p.N)
		if old == nil {
			fmt.Fprintf(&b, "New: part %d\n%s\n", p.N, indent(to.Say(p)))
			continue
		}
		was, is := strings.Split(m.Say(*old), "\n"), strings.Split(to.Say(p), "\n")
		var rows []string
		for i := range is {
			if was[i] != is[i] {
				label, before, _ := strings.Cut(was[i], ": ")
				_, after, _ := strings.Cut(is[i], ": ")
				rows = append(rows, "  "+label+"\n    before: "+before+"\n    after:  "+after)
			}
		}
		if len(rows) > 0 {
			fmt.Fprintf(&b, "Changes part %d, %s\n%s\n\n", p.N, old.Name, strings.Join(rows, "\n"))
		}
	}
	return strings.TrimSpace(b.String())
}

func indent(s string) string { return "  " + strings.ReplaceAll(s, "\n", "\n  ") + "\n" }

// Say is all of a part in plain lines, always the same number of them.
func (m *Map) Say(p Part) string {
	names := func(list []int) string {
		var s []string
		for _, n := range list {
			if x := m.Part(n); x != nil {
				s = append(s, x.Name)
			}
		}
		return orNone(strings.Join(s, ", "))
	}
	in := "the whole map"
	if x := m.Part(p.In); x != nil {
		in = "the map of " + x.Name
	}
	return strings.Join([]string{
		"Name: " + p.Name,
		"What it's for: " + orNone(p.For),
		"Files: " + orNone(strings.Join(p.Files, ", ")),
		"Needs first: " + names(p.Needs),
		"Done when: " + orNone(p.Done),
		"Command that checks it: " + orNone(p.Check),
		"Decisions: " + orNone(Numbers(p.Follows)),
		"Not sure: " + orNone(p.Unsure),
		"On: " + in,
	}, "\n")
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// Text is the whole map in plain lines, with what state says about each part.
func (m *Map) Text(state func(n int) string) string {
	var b strings.Builder
	for _, p := range m.Parts {
		fmt.Fprintf(&b, "Part %d", p.N)
		if s := state(p.N); s != "" {
			b.WriteString(" (" + s + ")")
		}
		b.WriteString("\n")
		for l := range strings.SplitSeq(m.Say(p), "\n") {
			if !strings.HasSuffix(l, ": none") && l != "On: the whole map" {
				b.WriteString("  " + l + "\n")
			}
		}
	}
	return strings.TrimSpace(b.String())
}
