package blueprint

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Is says how a part stands.
type Is string

const (
	Unseen    Is = "not looked at yet"   // nobody knows what is in the folder
	Missing   Is = "missing"             // nothing is in the folder
	Building  Is = "in progress"         // a helper is on it
	Waiting   Is = "waits for your look" // done in a copy, and not in the folder
	Unchecked Is = "not checked"         // in the folder, and nothing shows that it is done
	Built     Is = "built"               // in the folder, and checked since its last change
)

// Light is one reason why something doesn't fit. Its key changes when the reason
// does, so a note about an old one says nothing about a new one.
type Light struct {
	Key   string
	Part  int    // or 0 for files that belong to no part
	Kind  string // "files", "helper", "gone" or "changed"
	Why   string // in one line
	Files []string
}

// Copy is what is known of the copy of a work.
type Copy struct {
	Busy    bool     // its thread is not through
	Failed  string   // the thread came to nothing, and why
	Waits   []string // files of it that are not in the folder
	Unknown bool     // nobody has looked at it yet
}

// Facts are what the states come from.
type Facts struct {
	Files  map[string]string // in the folder, with the id of what is in each. Nil when nobody has looked
	Copies map[int]Copy      // of the threads in this window, by their numbers
}

// State is how a part stands.
type State struct {
	Is     Is
	Lights []Light // that are on
	Noted  []Light // that the person has left, with a note
	Proof  *Proof  // that holds now
	Failed string  // what happened to its last helper
	Work   *Work   // of this window
	Of     int     // how many parts the smaller map in it has, or 0
	Built  int     // and how many of these are built
}

// Fits reports whether no light is on.
func (s State) Fits() bool { return len(s.Lights) == 0 }

// Look takes in what the folder holds now. It is called each time that somebody has
// looked, and after that State says how each part stands.
func (m *Map) Look(session string, f Facts) {
	if f.Files == nil {
		return
	}
	for i := range m.Works {
		w := &m.Works[i]
		if c, ok := f.Copies[w.Thread]; ok && w.Session == session && !c.Busy && c.Failed == "" && !c.Unknown {
			w.In = len(c.Waits) == 0 && len(w.Touched) > 0
		}
	}
	for i := range m.Parts {
		p := &m.Parts[i]
		if m.Holds(p.N) {
			continue
		}
		print := m.Print(p.N, f.Files)
		if print != "" {
			p.There = true
			for j := range p.Proofs {
				p.Proofs[j].Held = p.Proofs[j].Held || p.Proofs[j].Print == print
			}
		}
	}
	m.forget(session, f)
}

// TakenOut notes that the person took the work on a part out of the folder again. So
// what the folder lacks then is no fault.
func (m *Map) TakenOut(n int) {
	if p := m.Part(n); p != nil {
		p.There = false
		for i := range p.Proofs {
			p.Proofs[i].Held = false
		}
	}
}

// forget drops what was said about lights whose reason is over, because the same can
// happen again. While a part is worked on nobody can tell.
func (m *Map) forget(session string, f Facts) {
	on, open := map[string]bool{}, map[string]bool{}
	take := func(n int, s State) {
		if s.Is == Building || s.Is == Waiting {
			open[strconv.Itoa(n)] = true
		}
		for _, l := range slices.Concat(s.Lights, s.Noted) {
			on[l.Key] = true
		}
	}
	take(0, m.LooseFiles(session, f))
	for _, p := range m.Parts {
		if !m.Holds(p.N) {
			take(p.N, m.State(p.N, session, f))
		}
	}
	for _, said := range []map[string]string{m.Notes, m.Said} {
		maps.DeleteFunc(said, func(key, _ string) bool {
			part, _, _ := strings.Cut(key, " ")
			return !on[key] && !open[part] && !strings.HasPrefix(key, looseNote)
		})
	}
}

func (m *Map) copy(part int, session string, f Facts) (*Work, Copy) {
	w := m.Work(part)
	if w == nil || w.Session != session {
		return nil, Copy{}
	}
	c, ok := f.Copies[w.Thread]
	if !ok {
		return nil, Copy{}
	}
	return w, c
}

// State says how a part stands.
func (m *Map) State(n int, session string, f Facts) (s State) {
	if m.Holds(n) {
		return m.together(n, session, f)
	}
	p := m.Part(n)
	if p == nil {
		return State{Is: Missing}
	}
	print := m.Print(n, f.Files)
	w, c := m.copy(n, session, f)
	s.Work, s.Failed = w, p.Failed
	for i := range p.Proofs {
		if p.Proofs[i].Print == print {
			s.Proof = &p.Proofs[i]
		}
	}
	switch {
	case w != nil && c.Busy:
		s.Is = Building
	case f.Files == nil:
		s.Is, s.Proof = Unseen, nil
		return s
	case w != nil && c.Failed == "" && (len(c.Waits) > 0 || c.Unknown):
		s.Is = Waiting
	case print == "":
		s.Is = Missing
	case s.Proof != nil:
		s.Is = Built
	default:
		s.Is = Unchecked
	}
	if c.Failed != "" {
		s.Failed = c.Failed
	}
	light := func(kind, about, why string, files ...string) {
		m.light(&s, Light{Part: n, Kind: kind, Why: why, Files: files}, about)
	}
	for i := range m.Works {
		x := &m.Works[i]
		// In the newest copy, or in the folder. There it stays a fault when the copy is gone.
		if x.Part != n || !x.In && (x != w || c.Busy || c.Failed != "" || c.Unknown) {
			continue
		}
		if list := m.strayed(i); len(list) > 0 {
			var of []string
			for _, f := range list {
				if name := m.Part(m.Owner(f)).Name; !slices.Contains(of, name) {
					of = append(of, name)
				}
			}
			light("helper", x.Session+strconv.Itoa(x.Thread), "Its helper also changed files of "+strings.Join(of, ", ")+".", list...)
		}
	}
	switch s.Is {
	case Missing:
		if p.There {
			light("gone", "", "Its files are gone from your folder.")
		}
	case Unchecked:
		if slices.ContainsFunc(p.Proofs, func(x Proof) bool { return x.Held }) {
			light("changed", print, "It has changed since it was checked.")
		}
	}
	return s
}

// light puts one on, unless the person has left it with a note.
func (m *Map) light(s *State, l Light, about string) {
	list := append([]string{l.Kind + "\x00", strconv.Itoa(l.Part) + "\x00", about + "\x00"}, l.Files...)
	l.Key = strconv.Itoa(l.Part) + " " + digest(list)
	if m.Notes[l.Key] != "" {
		s.Noted = append(s.Noted, l)
		return
	}
	s.Lights = append(s.Lights, l)
}

// strayed are the files that a helper has changed and that belong to another part. Once
// a later one has changed the same file in the folder, that is no news any more.
func (m *Map) strayed(work int) (list []string) {
	w := m.Works[work]
	for _, f := range w.Touched {
		later := slices.ContainsFunc(m.Works[work+1:], func(x Work) bool { return x.In && slices.Contains(x.Touched, f) })
		if o := m.Owner(f); o != 0 && o != w.Part && w.Part != 0 && !later {
			list = append(list, f)
		}
	}
	return list
}

// LooseFiles are the ones in the folder that belong to no part, and that the person
// doesn't know of yet, as a light. It has a State of its own, for the work on them.
func (m *Map) LooseFiles(session string, f Facts) (s State) {
	known, list := map[string]bool{}, []string(nil)
	for _, x := range m.Loose {
		known[x] = true
	}
	left := map[string][]string{} // by the note
	for _, x := range m.sort(f.Files).loose {
		if !known[x] {
			list = append(list, x)
		} else if note := m.Notes[looseNote+x]; note != "" {
			left[note] = append(left[note], x)
		}
	}
	for _, note := range slices.Sorted(maps.Keys(left)) {
		s.Noted = append(s.Noted, Light{Key: looseNote + left[note][0], Kind: "files", Why: "Belongs to no part: " + strings.Join(left[note], ", "), Files: left[note]})
	}
	w, c := m.copy(0, session, f)
	s.Work = w
	switch {
	case w == nil:
	case c.Busy:
		s.Is = Building
	case c.Failed != "":
		s.Failed = c.Failed
	case len(c.Waits) > 0 || c.Unknown:
		s.Is = Waiting
	}
	if len(list) > 0 {
		why := "A new file belongs to no part."
		if len(list) > 1 {
			why = strconv.Itoa(len(list)) + " new files belong to no part."
		}
		m.light(&s, Light{Kind: "files", Why: why, Files: list}, "")
	}
	return s
}

// together is the state of a part that has a smaller map in it.
func (m *Map) together(n int, session string, f Facts) (s State) {
	is := map[Is]int{}
	for _, p := range m.leaves(n) {
		x := m.State(p.N, session, f)
		s.Of++
		is[x.Is]++
		if x.Is == Built && x.Fits() {
			s.Built++
		}
		s.Lights, s.Noted = append(s.Lights, x.Lights...), append(s.Noted, x.Noted...)
	}
	switch {
	case is[Building] > 0:
		s.Is = Building
	case is[Unseen] > 0:
		s.Is = Unseen
	case is[Waiting] > 0:
		s.Is = Waiting
	case is[Built] == s.Of:
		s.Is = Built
	case is[Missing] == s.Of:
		s.Is = Missing
	default:
		s.Is = Unchecked
	}
	return s
}

// Count says how many parts there are in all, how many are built, and how many
// things don't fit.
func (m *Map) Count(session string, f Facts) (built, of, off int) {
	s := m.together(0, session, f)
	return s.Built, s.Of, len(s.Lights) + len(m.LooseFiles(session, f).Lights)
}

// Lacks are the parts that have to be there before this one can begin, and are not.
func (m *Map) Lacks(n int, session string, f Facts) (list []Part) {
	for p := m.Part(n); p != nil; p = m.Part(p.In) { // what its box needs, it needs too
		for _, x := range p.Needs {
			if !m.there(x, session, f) {
				list = append(list, *m.Part(x))
			}
		}
	}
	return list
}

func (m *Map) there(n int, session string, f Facts) bool {
	if m.Holds(n) {
		return !slices.ContainsFunc(m.leaves(n), func(p Part) bool { return !m.there(p.N, session, f) })
	}
	return m.Print(n, f.Files) != ""
}

// looseNote begins the key of a note about one file of no part.
const looseNote = "file "

// Leave turns a light off, with what the person says about it.
func (m *Map) Leave(l Light, note string) {
	if m.Notes == nil {
		m.Notes = map[string]string{}
	}
	m.Notes[l.Key] = note
	if l.Kind == "files" {
		delete(m.Notes, l.Key) // each file has it from now on, for others can join them
		m.Loose = append(m.Loose, l.Files...)
		for _, f := range l.Files {
			m.Notes[looseNote+f] = note
		}
	}
}

// Explain notes what the agent that leads says about the lights of a part, or with 0
// of the files of no part. They stay on.
func (m *Map) Explain(lights []Light, text string) {
	if m.Said == nil {
		m.Said = map[string]string{}
	}
	for _, l := range lights {
		m.Said[l.Key] = text
	}
}
