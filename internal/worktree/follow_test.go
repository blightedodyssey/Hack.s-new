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
// the lines there are, so it is known which ones are the same.
type made []bool

// text writes the lines. Some of them look like others, as in real files.
func (f made) text(alike bool) string {
	text := ""
	for i, in := range f {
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
					base := like(make(made, 12))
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
				got, err := r.follow(ids[0], ids[1:1+moments], was, now, first)
				if err != nil {
					t.Fatal(err)
				}
				texts := textsIn(t, r, got)
				for c := range cases {
					text := texts[name(c)]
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
							all += fmt.Sprintf("\n%q", f.text(alike))
						}
						return all
					}
					if alike {
						// Which of the lines that look alike is meant is anybody's guess. But none
						// comes that the project does not have, or that the copy never had.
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
					want := expected(vs[0], vs[1:1+moments], vs[moments+1], vs[moments+2], vs[moments+3], kind).text(false)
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

func expected(base made, had []made, was, now, first made, kind string) made {
	want := slices.Clone(base)
	for i := range base {
		// Has the copy changed it to what the project has now?
		did, since := false, kind == "an undo" && first[i] == base[i]
		ever := first[i] == now[i]
		for _, f := range had {
			since = since || f[i] == base[i]
			did = did || since && f[i] == now[i]
			ever = ever || f[i] == now[i]
		}
		did = did || !since
		switch {
		case base[i] == now[i], kind != "any change" && was[i] == now[i]:
		case kind == "an undo" && base[i]:
			want[i] = first[i] && !did
		case kind == "an undo" && ever, did:
			want[i] = now[i]
		}
	}
	return want
}

func name(i int) string { return fmt.Sprintf("%04d", i) }

func count(text string) map[string]int {
	n := map[string]int{}
	for l := range strings.Lines(text) {
		n[l]++
	}
	return n
}

func textsIn(t *testing.T, r repo, tree string) map[string]string {
	t.Helper()
	list, err := r.ask("ls-tree", tree)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for l := range strings.Lines(list) {
		f := strings.Fields(l)
		ids[f[3]] = f[2]
	}
	all, err := r.blobs(slices.Compact(slices.Sorted(maps.Values(ids))))
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for f, id := range ids {
		texts[f] = all[id]
	}
	return texts
}

func treeOf(t *testing.T, r repo, files []made, alike bool) string {
	t.Helper()
	texts := map[string]string{}
	for i, f := range files {
		texts[name(i)] = f.text(alike)
	}
	ids, err := r.store(texts)
	if err != nil {
		t.Fatal(err)
	}
	list := ""
	for i := range files {
		list += "100644 blob " + ids[name(i)] + "\t" + name(i) + "\n"
	}
	tree, err := r.do(list, "mktree")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(tree)
}
