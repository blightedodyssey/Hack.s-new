// Package blueprint is the map of a project: its parts, which part needs which,
// which files belong to each, and how we know that one is done. It says how each
// part really stands from facts alone: the files in the person's folder, the copies
// of the helpers, and the checks that ran. What an agent says is never a fact here.
//
// It knows no window, no agent and no git. Whoever uses it brings the facts.
package blueprint

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blightedodyssey/hack.s/internal/sheet"
)

const (
	// Most is how many boxes one map has. A box can hold a smaller map with more.
	Most     = 12
	mostAll  = 150 // parts in all
	maxName  = 40  // characters
	maxText  = 400 // the same
	maxFiles = 60  // paths of one part
	maxDeep  = 4   // maps in maps
	keptWork = 200
	kept     = 5 // proofs of one part
)

// Part is one box on the map.
type Part struct {
	N     int      `json:"n"` // never given twice
	Name  string   `json:"name"`
	For   string   `json:"for,omitempty"`   // one sentence
	Files []string `json:"files,omitempty"` // and folders, from the top of the project
	Needs []int    `json:"needs,omitempty"` // the parts that have to be there first
	Done  string   `json:"done,omitempty"`  // how we know that it is done
	Check string   `json:"check,omitempty"` // a command that tests that, or ""
	// Follows are the numbers of the decisions on the answer sheet that it follows.
	Follows []int `json:"follows,omitempty"`
	// Unsure says why the agent doesn't know what old code is for.
	Unsure string `json:"unsure,omitempty"`
	In     int    `json:"in,omitempty"` // the part whose smaller map this one is on

	Proofs []Proof `json:"proofs,omitempty"`
	There  bool    `json:"there,omitempty"`  // it had files in the folder when that was last looked at
	Failed string  `json:"failed,omitempty"` // what happened to its last helper or check, in one line
}

// Proof is why a part counts as built. It holds for just the files that Print
// stands for.
type Proof struct {
	Mine  bool      `json:"mine,omitempty"` // the person said so
	Line  string    `json:"line,omitempty"` // or this command passed
	At    time.Time `json:"at"`
	Print string    `json:"print"`
	Held  bool      `json:"held,omitempty"` // the folder had these files at some time
}

// Work is a helper's thread for a part, or for the files of no part when Part is 0.
type Work struct {
	Part    int      `json:"part"`
	Session string   `json:"session"`
	Thread  int      `json:"thread"`
	Step    string   `json:"step,omitempty"`    // what comes next once it is done, see the window
	Touched []string `json:"touched,omitempty"` // files that it has changed in its copy
	Passed  bool     `json:"passed,omitempty"`  // the check of its part passed on them
	In      bool     `json:"in,omitempty"`      // they are in the person's folder
}

// Map is the map of one project.
type Map struct {
	Format    int        `json:"format"`
	Root      string     `json:"root"`
	ID        string     `json:"id,omitempty"` // another one with each yes to a new map
	Made      int        `json:"made"`         // the highest number of a part so far
	Parts     []Part     `json:"parts"`
	Decisions []Decision `json:"decisions,omitempty"` // of the answer sheet that it came from
	// Loose are the files that belong to no part, and that the person knows of.
	Loose []string `json:"loose,omitempty"`
	Works []Work   `json:"works,omitempty"`
	// Notes are what the person said about a light that they left on, and Said what
	// the agent that leads said, by the key of the light.
	Notes map[string]string `json:"notes,omitempty"`
	Said  map[string]string `json:"said,omitempty"`
	Next  int               `json:"next,omitempty"` // the part that the agent would build next
	Why   string            `json:"why,omitempty"`

	sorted *sorted // see sort
}

// Decision is one of the answer sheet.
type Decision struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

// New is an empty map. s is the answer sheet that it begins from, or nil. What the
// sheet leaves out of this version needs no part.
func New(root string, s *sheet.Sheet) *Map {
	m := &Map{Format: format, Root: root}
	if s != nil {
		for _, d := range slices.Concat(s.Mine, s.Picks) {
			m.Decisions = append(m.Decisions, Decision{d.N, d.Question + " " + d.Answer})
		}
	}
	return m
}

// Copy is one that can be changed without changing this one.
func (m *Map) Copy() *Map {
	c := *m
	c.sorted = nil
	c.Parts = slices.Clone(m.Parts)
	for i := range c.Parts {
		p := &c.Parts[i]
		p.Files, p.Needs, p.Follows, p.Proofs = slices.Clone(p.Files), slices.Clone(p.Needs), slices.Clone(p.Follows), slices.Clone(p.Proofs)
	}
	c.Works, c.Loose = slices.Clone(m.Works), slices.Clone(m.Loose)
	return &c
}

// Part finds one by its number, or returns nil.
func (m *Map) Part(n int) *Part {
	if i := slices.IndexFunc(m.Parts, func(p Part) bool { return p.N == n }); n > 0 && i >= 0 {
		return &m.Parts[i]
	}
	return nil
}

// On are the parts of the map in part n, or with 0 of the whole one.
func (m *Map) On(n int) (list []Part) {
	for _, p := range m.Parts {
		if p.In == n {
			list = append(list, p)
		}
	}
	return list
}

// Holds reports whether a part has a smaller map in it. Only its parts have files
// and are built then.
func (m *Map) Holds(n int) bool {
	return n > 0 && slices.ContainsFunc(m.Parts, func(p Part) bool { return p.In == n })
}

// leaves are the parts that are built, below n.
func (m *Map) leaves(n int) (list []Part) {
	for _, p := range m.On(n) {
		if m.Holds(p.N) {
			list = append(list, m.leaves(p.N)...)
		} else {
			list = append(list, p)
		}
	}
	return list
}

// Owner is the number of the part that a file belongs to, or 0. When more than one
// names it, the one that says it most exactly has it.
func (m *Map) Owner(file string) int {
	best, owner := -1, 0
	for _, p := range m.Parts {
		for _, f := range p.Files {
			if (file == f || strings.HasPrefix(file, f+"/")) && len(f) > best {
				best, owner = len(f), p.N
			}
		}
	}
	return owner
}

// Errors are what keeps a map from being the one of the project.
func (m *Map) Errors() (list []string) {
	for _, p := range m.Parts {
		if !m.Holds(p.N) {
			if p.Done == "" {
				list = append(list, "“"+p.Name+"” does not say when it is done.")
			}
			if len(p.Files) == 0 {
				list = append(list, "“"+p.Name+"” has no files or folders.")
			}
		}
	}
	if len(m.Parts) == 0 {
		list = append(list, "There is no part on it yet.")
	}
	if c := m.circle(); len(c) > 0 {
		var names []string
		for _, n := range c {
			names = append(names, "“"+m.Part(n).Name+"”")
		}
		list = append(list, "These wait for each other in a circle, so none could begin: "+strings.Join(names, " needs ")+".")
	}
	return list
}

// circle finds parts that wait for each other. The last one is the first one again.
func (m *Map) circle() []int {
	const (
		on = iota + 1
		over
	)
	seen := map[int]int{}
	var path []int
	var walk func(n int) []int
	walk = func(n int) []int {
		switch seen[n] {
		case over:
			return nil
		case on:
			return append(slices.Clone(path[slices.Index(path, n):]), n)
		}
		seen[n], path = on, append(path, n)
		if p := m.Part(n); p != nil {
			for _, x := range p.Needs {
				if c := walk(x); c != nil {
					return c
				}
			}
		}
		seen[n], path = over, path[:len(path)-1]
		return nil
	}
	for _, p := range m.Parts {
		if c := walk(p.N); c != nil {
			return c
		}
	}
	return nil
}

// Uncovered are the decisions of the answer sheet that no part follows.
func (m *Map) Uncovered() (list []Decision) {
	for _, d := range m.Decisions {
		if !slices.ContainsFunc(m.Parts, func(p Part) bool { return slices.Contains(p.Follows, d.N) }) {
			list = append(list, d)
		}
	}
	return list
}

// sound checks what always has to hold, also of a map that is not whole yet.
func (m *Map) sound() error {
	if len(m.Parts) > mostAll {
		return fmt.Errorf("That is more than %d parts.", mostAll)
	}
	names, at, owned := map[string]bool{}, map[int]int{}, map[string]string{}
	for i, p := range m.Parts {
		key := strings.ToLower(p.Name)
		switch {
		case p.N < 1 || p.N > m.Made || slices.IndexFunc(m.Parts, func(x Part) bool { return x.N == p.N }) != i:
			return errors.New("The numbers of the parts don't fit together.")
		case !short(p.Name, maxName) || p.Name == "":
			return fmt.Errorf("A part needs a name of at most %d characters.", maxName)
		case names[key]:
			return fmt.Errorf("Two parts have the name %q.", p.Name)
		case !short(p.For, maxText) || !short(p.Done, maxText) || !short(p.Unsure, maxText):
			return fmt.Errorf("What %q says is too long: at most %d characters for each thing.", p.Name, maxText)
		case p.For == "" && p.Unsure == "":
			return fmt.Errorf("Say in one sentence what %q is for, or why you are not sure.", p.Name)
		case len(p.Files) > maxFiles:
			return fmt.Errorf("%q names more than %d files. Name folders.", p.Name, maxFiles)
		case p.In != 0 && m.Part(p.In) == nil:
			return fmt.Errorf("%q is on the map of a part that isn't there.", p.Name)
		}
		names[key] = true
		if at[p.In]++; at[p.In] > Most {
			return fmt.Errorf("One map has at most %d boxes. Put parts that belong together into a smaller map: name the box that they are in.", Most)
		}
		deep := 0
		for x := p.In; x != 0; x = m.Part(x).In {
			if deep++; deep >= maxDeep || m.Part(x) == nil {
				return fmt.Errorf("%q is on a map in a map in a map. That is too deep.", p.Name)
			}
		}
		for _, n := range p.Needs {
			x := m.Part(n)
			switch {
			case x == nil:
				return fmt.Errorf("%q needs a part that isn't there.", p.Name)
			case x.In != p.In:
				return fmt.Errorf("%q needs %q, which is on another map. Draw that line between the boxes that hold them.", p.Name, x.Name)
			}
		}
		for _, f := range p.Files {
			if !within(f) {
				return fmt.Errorf("%q names %q, which is no file or folder in the project.", p.Name, f)
			}
			if owned[f] != "" {
				return fmt.Errorf("%q and %q both have %s.", owned[f], p.Name, f)
			}
			owned[f] = p.Name
		}
	}
	return nil
}

func short(s string, most int) bool { return len([]rune(s)) <= most }

// within reports whether this is the plain name of something in the project.
func within(f string) bool {
	return f != "" && f != "." && f != ".." && !strings.HasPrefix(f, "../") && !path.IsAbs(f) && path.Clean(f) == f && !strings.ContainsFunc(f, func(r rune) bool { return r < ' ' || r == 0x7f })
}

// Print stands for the files of a part as they are in files, which has the id of
// what is in each. It is "" when there are none.
func (m *Map) Print(n int, files map[string]string) string {
	return m.sort(files).prints[n]
}

// sorted is what the files of the folder say about each part. The window asks for that
// each time it draws, and a project can have many files, so it is only worked out
// again when the files or the parts are others.
type sorted struct {
	files  map[string]string
	size   int
	parts  string
	prints map[int]string
	loose  []string // those of no part, in order
}

func (m *Map) sort(files map[string]string) *sorted {
	var b strings.Builder
	for _, p := range m.Parts {
		b.WriteString(strconv.Itoa(p.N) + "\x00" + strings.Join(p.Files, "\x00") + "\x00\x00")
	}
	parts := b.String()
	if s := m.sorted; s != nil && s.parts == parts && s.size == len(files) && reflect.ValueOf(s.files).Pointer() == reflect.ValueOf(files).Pointer() {
		return s
	}
	owners := map[string]int{}
	for _, p := range m.Parts {
		for _, f := range p.Files {
			owners[f] = p.N
		}
	}
	s := &sorted{files: files, size: len(files), parts: parts, prints: map[int]string{}}
	lists := map[int][]string{}
	for f, id := range files {
		n := 0
		for at := f; n == 0 && at != "." && at != "/"; at = path.Dir(at) {
			n = owners[at]
		}
		if n == 0 {
			s.loose = append(s.loose, f)
		} else {
			lists[n] = append(lists[n], f+"\x00"+id+"\x00")
		}
	}
	slices.Sort(s.loose)
	for n, list := range lists {
		s.prints[n] = digest(list)
	}
	m.sorted = s
	return s
}

func digest(list []string) string {
	slices.Sort(list)
	h := sha256.Sum256([]byte(strings.Join(list, "")))
	return hex.EncodeToString(h[:12])
}

// Work returns the newest one for a part, or nil.
func (m *Map) Work(part int) *Work {
	for i := len(m.Works) - 1; i >= 0; i-- {
		if m.Works[i].Part == part {
			return &m.Works[i]
		}
	}
	return nil
}

// Begin notes that a thread works on a part now.
func (m *Map) Begin(part int, session string, thread int) {
	m.Works = append(m.Works, Work{Part: part, Session: session, Thread: thread})
	if len(m.Works) > keptWork {
		m.Works = slices.Clone(m.Works[len(m.Works)-keptWork:])
	}
	if m.Next == part {
		m.Next, m.Why = 0, ""
	}
}

// Prove notes why a part counts as built, for the files that print stands for.
func (m *Map) Prove(part int, p Proof) {
	if x := m.Part(part); x != nil && p.Print != "" {
		x.Proofs = append(slices.DeleteFunc(x.Proofs, func(o Proof) bool { return o.Print == p.Print }), p)
		x.Proofs = x.Proofs[max(0, len(x.Proofs)-kept):]
	}
}

// Agree makes it the map of the project. What belongs to no part by now is known.
func (m *Map) Agree(files map[string]string) {
	m.Loose = slices.Clone(m.sort(files).loose)
}

// Mark stands for what the parts say. It changes when one of them does.
func (m *Map) Mark() string {
	return digest([]string{m.ID, strconv.Itoa(m.Made), m.Text(func(int) string { return "" })})
}

// Numbers says "3" or "3 and 5".
func Numbers(list []int) string {
	var s []string
	for _, n := range list {
		s = append(s, strconv.Itoa(n))
	}
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}
