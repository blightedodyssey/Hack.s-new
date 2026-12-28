package worktree

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// made is a file for this test. Each of its lines has a place of its own among all
// the lines there are, so it is known which ones are the same. The last one is no
// line, it says whether the file can be run.
type made []bool

func (f made) lines() made { return f[:len(f)-1] }
func (f made) runs() bool  { return f[len(f)-1] }

// any reports whether there is such a file. One without a line is none.
func (f made) any() bool { return slices.Contains(f.lines(), true) }

// text writes the lines. Some of them look like others, as in real files.
func (f made) text(alike bool) string {
	text := ""
	for i, in := range f.lines() {
		switch {
		case in && alike && i%3 == 0:
			text += "}\n"
		case in:
			text += fmt.Sprintf("w%d\n", i)
		}
	}
	return text
}

// TestFollow makes up hundreds of files with their versions in a copy and in the
// project, and compares what follow makes of them with its rules, told once more
// for lines that are easy to tell apart.
func TestFollow(t *testing.T) {
	t.Parallel()
	r, err := open(project(t))
	if err != nil {
		t.Fatal(err)
	}
	const cases, moments = 400, 3
	for _, alike := range []bool{false, true} {
		for _, kind := range []string{"any change", "a keep", "an undo"} {
			t.Run(fmt.Sprint(kind, alike), func(t *testing.T) {
				rnd := rand.New(rand.NewPCG(7, uint64(len(kind))))
				like := func(f made) made {
					f = slices.Clone(f)
					for i := range f {
						if rnd.IntN(5) == 0 {
							f[i] = !f[i]
						}
					}
					return f
				}
				// The order is base, had, was, now, first.
				trees := make([][]made, moments+4)
				for range cases {
					base := like(make(made, 13))
					was := like(base)
					now, first := like(was), like(base)
					trees[0] = append(trees[0], base)
					had := first
					if rnd.IntN(3) == 0 {
						had = like(base) // its folder was made again
					}
					for m := range moments {
						trees[1+m] = append(trees[1+m], had)
						had = like([]made{had, base, was, now}[rnd.IntN(4)])
					}
					for i, f := range []made{was, now, first} {
						trees[1+moments+i] = append(trees[1+moments+i], f)
					}
				}
				var ids []string
				for _, files := range trees {
					ids = append(ids, treeOf(t, r, files, alike))
				}
				was, now, first := ids[moments+1], ids[moments+2], ids[moments+3]
				switch kind {
				case "any change":
					was, first = "", ""
				case "a keep":
					first = ""
				}
				got, err := r.follow(ids[0], momentsOf(ids[1:1+moments]...), was, now, first)
				if err != nil {
					t.Fatal(err)
				}
				texts, canRun := textsIn(t, r, got)
				for c := range cases {
					text, is := texts[name(c)]
					var vs []made
					for _, files := range trees {
						vs = append(vs, files[c])
					}
					had := slices.Clone(vs[1 : 1+moments])
					if kind == "an undo" {
						had = append(had, vs[moments+3])
					}
					about := func() string {
						all := ""
						for _, f := range vs {
							all += fmt.Sprintf("\n%q %v", f.text(alike), f.runs())
						}
						return all
					}
					if is && text == "" && !vs[0].any() {
						t.Errorf("an empty file came from nowhere, of%s", about())
					}
					if alike {
						// Which of the lines that look alike is meant is anybody's guess. But none
						// comes that the project does not have, or that the copy never had.
						if !vs[moments+2].any() {
							continue // that is about whole files, and the same in both rounds
						}
						for l, n := range count(text) {
							most := count(vs[0].text(alike))[l]
							ever := make(made, len(vs[0]))
							for _, f := range had {
								for i, in := range f {
									ever[i] = ever[i] || in
								}
							}
							if n > most+min(count(ever.text(alike))[l], count(vs[moments+2].text(alike))[l]) {
								t.Errorf("%d times %q in %q of%s", n, l, text, about())
							}
						}
						continue
					}
					file := expected(vs[0], vs[1:1+moments], vs[moments+1], vs[moments+2], vs[moments+3], kind)
					want := file.text(false)
					if is && canRun[name(c)] != file.runs() {
						t.Errorf("that it can be run is %v, want %v of%s", !file.runs(), file.runs(), about())
					}
					if !maps.Equal(count(text), count(want)) {
						t.Errorf("it is %q, want %q of%s", text, want, about())
					}
					// Lines that were in the same file at some time keep their order.
					for _, f := range append([]made{vs[0], vs[moments+2]}, had...) {
						inF := count(f.text(false))
						in := func(text string) (all []string) {
							for l := range strings.Lines(text) {
								if inF[l] > 0 {
									all = append(all, l)
								}
							}
							return all
						}
						if !slices.Equal(in(text), in(want)) {
							t.Errorf("the order is %q, want %q of%s", text, want, about())
						}
					}
				}
			})
		}
	}
}

func expected(base made, had []made, was, now, first made, kind string) (want made) {
	only := made.lines
	hadLines := []made{}
	for _, f := range had {
		hadLines = append(hadLines, only(f))
	}
	want = slices.Clone(expectedLines(only(base), hadLines, only(was), only(now), only(first), kind))
	if !now.any() {
		return append(want, slices.Equal(want, only(base)) && base.runs() || !slices.Equal(want, only(base)) && first.runs())
	}
	// Whether it can be run is like a line in a place of its own. No file can't be.
	runs := func(f made) made { return made{f.any() && f.runs()} }
	var hadRuns []made
	for _, f := range had {
		hadRuns = append(hadRuns, runs(f))
	}
	before := runs(was)
	if !was.any() {
		before[0] = !now.runs() // it is new, so this is too
	}
	return append(want, byLines(runs(base), hadRuns, before, runs(now), runs(first), kind)...)
}

func expectedLines(base made, had []made, was, now, first made, kind string) made {
	some := func(f made) bool { return slices.Contains(f, true) }
	if w := whole(base, had, was, now, first, kind); !some(now) || !some(base) && slices.Equal(w, now) {
		return w // no file has no lines, and a new one that is the same is just that
	}
	want := byLines(base, had, was, now, first, kind)
	if kind == "an undo" && !some(first) {
		for i := range want {
			if want[i] && now[i] {
				return want
			}
		}
		return make(made, len(base)) // two files are not the same one because of their name
	}
	return want
}

// byLines tells the rules for lines.
func byLines(base made, had []made, was, now, first made, kind string) made {
	undo, want := kind == "an undo", slices.Clone(base)
	changed := func(i int) bool { return base[i] != now[i] && (kind == "any change" || was[i] != now[i]) }
	// at returns when the copy first had line i as in the base, and whether it has
	// changed that later to what the project has now.
	at := func(i, from int) (first int, did bool) {
		first = -1
		for m := from; m < len(had); m++ {
			if had[m][i] == base[i] && first < 0 {
				first, did = m, false
			} else if had[m][i] == now[i] {
				did = true
			}
		}
		return first, did
	}
	for begin := 0; begin < len(base); {
		// What is between two lines that did not change belongs together.
		end := begin
		for end < len(base) && !(base[end] && now[end]) {
			end++
		}
		from := 0
		for i := begin; i < end; i++ {
			if first, did := at(i, 0); changed(i) && !did {
				from = max(from, first)
			}
		}
		for i := begin; i < end; i++ {
			_, did := at(i, from)
			ever := first[i] == now[i] || slices.ContainsFunc(had, func(f made) bool { return f[i] == now[i] })
			switch {
			case !changed(i):
			case undo:
				if ever {
					want[i] = now[i]
				}
			case did:
				want[i] = now[i]
			}
		}
		begin = end + 1
	}
	return want
}

// whole is expected for a file that only changes as a whole.
func whole(base made, had []made, was, now, first made, kind string) made {
	same := func(as made) func(made) bool { return func(f made) bool { return slices.Equal(f, as) } }
	switch since := slices.IndexFunc(had, same(base)) + 1; {
	case same(now)(base), kind != "any change" && same(now)(was):
		return base
	case slices.ContainsFunc(had[since:], same(now)):
		return now
	case kind != "an undo":
		return base
	case same(now)(first), slices.ContainsFunc(had, same(now)):
		return now
	case slices.Contains(was, true):
		return first
	}
	return base
}

func momentsOf(files ...string) (all []moment) {
	for _, f := range files {
		all = append(all, moment{files: f})
	}
	return all
}

func name(i int) string { return fmt.Sprintf("%04d", i) }

func count(text string) map[string]int {
	n := map[string]int{}
	for l := range strings.Lines(text) {
		n[l]++
	}
	return n
}

func textsIn(t *testing.T, r repo, tree string) (texts map[string]string, canRun map[string]bool) {
	t.Helper()
	list, err := r.ask("ls-tree", tree)
	if err != nil {
		t.Fatal(err)
	}
	ids, canRun := map[string]string{}, map[string]bool{}
	for l := range strings.Lines(list) {
		f := strings.Fields(l)
		ids[f[3]], canRun[f[3]] = f[2], f[0] == "100755"
	}
	all, err := r.blobs(slices.Compact(slices.Sorted(maps.Values(ids))))
	if err != nil {
		t.Fatal(err)
	}
	texts = map[string]string{}
	for f, id := range ids {
		texts[f] = all[id]
	}
	return texts, canRun
}

func treeOf(t *testing.T, r repo, files []made, alike bool) string {
	t.Helper()
	texts := map[string]string{}
	for i, f := range files {
		if f.any() {
			texts[name(i)] = f.text(alike)
		}
	}
	ids, err := r.store(texts)
	if err != nil {
		t.Fatal(err)
	}
	list := ""
	for i, f := range files {
		if f.any() {
			mode := "100644"
			if f.runs() {
				mode = "100755"
			}
			list += mode + " blob " + ids[name(i)] + "\t" + name(i) + "\n"
		}
	}
	tree, err := r.do(list, "mktree")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(tree)
}

// one makes a tree with one file. Its lines are words here, a star in front says
// that it can be run, > that it is a link, ~ that it is no text and - that there is
// none. After an exclamation mark at the end there is no line end.
func one(t *testing.T, r repo, text string) string {
	t.Helper()
	mode := "100644"
	rest, runs := strings.CutPrefix(text, "*")
	if runs {
		mode = "100755"
	} else if strings.HasPrefix(rest, ">") {
		mode = link
	}
	list := ""
	if rest != "-" {
		rest = strings.NewReplacer(" ", "\n", "~", "\x00").Replace(rest + " ")
		ids, err := r.store(map[string]string{"x": strings.TrimSuffix(rest, "!\n")})
		if err != nil {
			t.Fatal(err)
		}
		list = mode + " blob " + ids["x"] + "\tx\n"
	}
	tree, err := r.do(list, "mktree")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(tree)
}

// TestFollowOneFile has the cases that TestFollow does not make up.
func TestFollowOneFile(t *testing.T) {
	t.Parallel()
	r, err := open(project(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ about, base, had, was, now, first, want string }{
		// A line that looks like others stands for only one of them. Otherwise the copy
		// would offer to take out one that its agent never had.
		{"one of its own, next to different lines later", "a b", "a b|a } b|a p } b", "a b", "a } p } b", "", "a p } b"},
		{"one from the base", "a } b", "a } b|a p } b", "a } b", "a } p } b", "", "a } p b"},
		{"one from the base that is gone by now", "a } b", "a } b|a b|a b p }", "a } b", "a b p }", "", "a b p }"},
		{"two of its own", "a b", "a b|a } b }", "a b", "a } b } c", "", "a } b }"},
		{"two at different times", "a b", "a b|a } b|a b|a b }", "a b", "a } b }", "", "a } b }"},

		{"no text", "~a", "~a|~b", "~a", "~b", "", "~b"},
		{"no text, and only the project has it", "~a", "~a|~c", "~a", "~b", "", "~a"},
		{"no text, from before the base", "~a", "~b|~a", "~a", "~b", "", "~a"},
		{"no text, out again", "~b", "~a|~b", "~b", "~a", "~a", "~a"},
		{"no text, and the person changed it while an undo ran", "~b", "~a|~b", "~b", "~c", "~a", "~a"},
		{"no text, and the project had it all along", "~a", "~a|~b", "~b", "~b", "", "~a"},
		{"no text, back to what the copy had in between", "~c", "~a|~b|~c", "~c", "~b", "~a", "~b"},
		{"no text, back to what it began with, long ago", "~c", "~c", "~c", "~a", "~a", "~a"},
		{"a new one, out again", "~b", "-|~b", "~b", "-", "-", "-"},
		{"text that becomes something else", "a b", "a b|~b", "a b", "~b", "", "~b"},

		{"can be run", "a b", "a b|*a b", "a b", "*a b", "", "*a b"},
		{"can be run in the project only", "a b", "a b|a b c", "a b", "*a b c", "", "a b c"},
		{"can be run, and more lines", "a b", "a b|*a b", "a b", "*a b c", "", "*a b"},
		{"can no longer be run after an undo", "*a b c", "a b|*a b c", "*a b c", "a b", "a b", "a b"},
		{"a new one that can no longer be run after an undo", "*a b", "-|*a b", "*a b", "a b", "-", "a b"},
		{"new, and it can be run only in the copy", "-", "-|*a", "-", "a", "", "a"},
		{"it could be run from the beginning, and after an undo no longer", "*a b", "*a b", "*a b", "a b", "*a b", "*a b"},
		{"back after an undo, and can be run now", "a b", "a b", "-", "*a b", "a b", "a b"},
		{"no text, and can be run in the project only", "~a", "~a|~b", "~a", "*~b", "", "~b"},
		{"a link in between", "a b", "a b|>x|*a b", "a b", "*a b", "", "*a b"},
		{"a link before, and a file that can be run now", "a b", "a b|a c", ">x", "*a c", "", "a b c"},
		{"new, and can be run in the project", "-", "-|a", "-", "*a", "", "a"},
		{"new, and can be run in both", "-", "-|*a|a", "-", "*a", "", "*a"},
		{"new, no text, and can be run in the project", "-", "-|~a", "-", "*~a", "", "~a"},
		{"new for the copy, which can't run it after an undo either", "a b", "-|a b", "a b", "*a b", "-", "a b"},

		// The project goes back to a version that the copy had before this one.
		{"back to an older line", "a y b", "a b|a x b|a y b", "a y b", "a x b", "", "a y b"},
		{"back to older lines", "a y b", "a y b|a x b|a b|a y b", "a y b", "a x b", "", "a x b"},
		{"back to an older line, and the copy has taken out the next one", "a y w b", "a w b|a x w b|a x b|a y b", "a y w b", "a x b", "", "a y b"},
		{"back to an older line that the copy put back itself", "a y b", "a y b|a x b|a y b", "a y b", "a x b", "", "a x b"},

		{"no line end, and then more", "a b!", "a b!|a b!", "a b!", "a b c", "", "a b!"},
		{"no line end, and a line of its own after it", "a b!", "a b!|a b c", "a b!", "a x b c", "", "a b c"},
		{"no line end, and only what comes after it", "a!", "a!|c", "x", "x c", "", "a c"},
		{"a new file of both", "-", "-|a b", "-", "a b c", "", "a b"},
		{"two new files that have only a bracket in common", "-", "-|a }", "-", "b }", "", "-"},
		{"a new file with nothing but a bracket", "-", "-|}", "-", "}", "", "}"},
		{"a new one, and an undo leaves only lines of others", "a b", "-|a b", "a b c", "c", "-", "-"},
		{"a new one, and an undo leaves a part of it", "a b", "-|a b", "a b c", "a c", "-", "a"},
		{"a new empty file that the copy never had", "-", "-", "-", "!", "", "-"},
		{"a new empty file next to one with something in it", "-", "-|a", "-", "!", "", "-"},
		{"a new empty file of both", "-", "-|!", "-", "!", "", "!"},
		{"an undo leaves an empty file", "a", "-|a", "a", "!", "-", "-"},
		{"empty in both", "a", "a|!", "a", "!", "", "!"},
		{"empty in the project only", "a", "a|a b", "a", "!", "", "a"},
		{"deleted by both", "a b", "a b|-", "a b", "-", "", "-"},
		{"deleted in the project only", "a b", "a b|a c", "a b", "-", "", "a b"},
		{"deleted by the copy, with less left in the project", "a b", "a b|-", "a b", "a", "", "a"},
		{"back after an undo", "-", "a b|-", "-", "a b", "a b", "a b"},
		{"back after an undo, with a line of the person", "-", "a b|-", "-", "a m b", "a b", "a b"},
	} {
		var had []string
		for _, h := range strings.Split(c.had, "|") {
			had = append(had, one(t, r, h))
		}
		first := ""
		if c.first != "" {
			first = one(t, r, c.first)
		}
		got, err := r.follow(one(t, r, c.base), momentsOf(had...), one(t, r, c.was), one(t, r, c.now), first)
		if err != nil {
			t.Fatal(err)
		}
		if want := one(t, r, c.want); got != want {
			ds, _ := r.diff(want, got)
			texts, _ := textsIn(t, r, got)
			t.Errorf("%s: want %q, and it differs by %v with %q", c.about, c.want, ds, texts)
		}
	}
}
