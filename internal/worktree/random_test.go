package worktree

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Agents and the person do things in any order here, and after each keep, undo
// and new copy no work may be gone without a word. Every edit writes a word of its
// own, such as b7, so it can be found again.
//
// A move is a line of text. After a slash comes what the person does between
// looking and saying yes:
//
//	a line x 5 a3      agent a writes a3 into line 5 of x. Without a word, what was there
//	me new n/k m4      the person makes a file, in the place of whatever is there
//	b del d
//	a ins x 4 a2       a new line after line 4, and cut x 4 takes that one out
//	a bin q a3         a file that is not text
//	a run x            it can be run then, or no longer
//	a noend x          its last line has no end
//	a hide i a4        a file that git ignores, and that a adds anyway
//	a commit           also amend, reset, softreset, restore, stage
//	a give b
//	a collect 1        what a has now is handed over later, with b receive 1
//	a keep / me line x 1 m5
//	a undo
//	a back             a keep and an undo right after it
//	a fresh            gets a new copy
//	a gone             somebody deletes the folder. With pruned, git forgets it too

// These once lost work, or said something wrong.
var sequences = map[string]string{
	"taken out by its maker, still with the other one": `
		a new n/k a1
		a give b
		a del n/k
		a line x 5 a2
		a keep
		b line x 9 b3
		b keep`,
	"begun with it, and got it too": `
		a line x 5 a1
		a keep
		b fresh
		a give b
		a undo
		b line x 1 b2
		b keep`,
	"begun with it, and got it after it was taken out": `
		a line x 5 a1
		a keep
		b fresh
		a undo
		a give b
		b line x 1 b2
		b keep`,
	"an undo after the folder was made again": `
		a line x 1 a1
		a keep
		a line x 5 a2
		a keep
		a line x 9 a3
		a keep
		a gone
		a undo
		a undo
		a undo`,
	"taken out by a third one": `
		a line x 5 a1
		a new n a2
		a give b
		a give c
		a keep
		b line x 5
		b del n
		b keep
		a line x 1 a3
		a keep
		c line x 9 c4
		c keep`,
	"two versions of a file that is not text": `
		a bin q a1
		a give b
		b bin q b2
		b give c
		a keep`,
	"a file that is not text, and another one with its name": `
		a bin q a1
		a give b
		c bin q c2
		c keep`,
	"an ignored file, and then more work": `
		a hide i a1
		a give b
		c line x 1 c2
		c give b`,
	"out again, and left in a commit": `
		b line x 1 b1
		b commit
		b give a
		a keep
		b line x 9 b2
		b keep
		b line x 1
		a undo
		c line x 5 c3
		c give b
		c keep`,
	"taken out, next to a line that came after it": `
		a ins x 4 a1
		a give b
		b cut x 4
		a line x 5 a4
		b keep`,
	"replaced, with a new line of another one before it": `
		a line x 1 a2
		a give b
		b ins x 0 b3
		b keep
		a line x 1 a6`,
	"put back, with a new line of its maker before it": `
		a line x 1 a2
		a give b
		b line x 1
		a ins x 0 a3
		a keep`,
	"put back, with a new line of its maker at the end": `
		a ins x 9 a1
		a give b
		a ins x 9 a4
		a keep
		b restore`,
	"the whole file taken out, with a new line of another one": `
		a line x 5 a1
		a give b
		b ins x 4 b3
		a del x
		b keep`,
	"a file that is not text can be run, and goes": `
		a bin o a1
		a give b
		a keep
		b keep / me run o
		a undo`,
	"from a commit after the folder was made again, and the file goes": `
		a line x 1 a2
		a commit
		a give b
		a gone
		a del x
		a give c
		b keep`,
	"a last line without an end, and another version of it": `
		a line x 9 a1
		a give b
		b noend x
		a line x 9 a3
		b keep`,
	"a last line without an end, and one after it": `
		a noend x
		a give b
		b keep
		a ins x 9 a3
		a give b
		a keep`,
	"two versions of a last line, and it loses its end during a keep": `
		a line x 9 a1
		a give b
		a line x 9 a4
		b keep
		b keep / me noend x
		c give a`,
	"made again without a commit, and taken out": `
		a line x 1 a2
		a commit
		a give b
		b gone
		b line x 1
		b give c
		a keep`,
	"back out: a line, and the other one took it out": `
		a line x 5 a1
		a give b
		b cut x 5
		a back`,
	"back out: a line at another place": `
		a cut x 5
		a ins x 0 5
		a give b
		a back
		b back`,
	"back out: a file that is gone": `
		a del x
		a give b
		a back
		b back`,
	"back out: a file with another name": `
		a mv x y
		a give b
		b ins y 3 b1
		a back
		b back`,
	"back out: a file that is not text": `
		me bin q m1
		a fresh
		b fresh
		a bin q a2
		a give b
		b del q
		c bin q c3
		a back
		b back`,
	"back out: a file that is not text, and gone": `
		me bin q m1
		a fresh
		b fresh
		a del q
		a give b
		a back`,
	"back out: a file that can be run": `
		me run x
		a fresh
		b fresh
		a run x
		a give b
		b line x 1 b1
		a back
		b back`,
	"kept, and then from a commit after the folder was made again": `
		a line x 1 a1
		a give b
		b keep
		a fresh
		a reset
		a gone`,
	"back, with a line changed again since an earlier keep": `
		a line x 5 a1
		a give b
		a keep
		a line x 5 a2
		a give b
		b cut x 5
		a back`,
	"back, with a file changed again since an earlier keep": `
		a new n a1
		a give b
		a keep
		a new n a2
		a give b
		b del n
		a back`,
	"back, with a line taken out again since an earlier keep": `
		a ins x 5 a1
		a give b
		a keep
		a cut x 6
		a give b
		a back`,
	"back, with a line moved since an earlier keep": `
		a line x 5 a1
		a give b
		a keep
		a cut x 5
		a ins x 0 a1
		a give b
		a back`,
	"back, with a file that can be run since an earlier keep": `
		a run x
		a give b
		a keep
		a run x
		a give b
		a back`,
	"back, with a file taken out that is not text": `
		a bin q a1
		a give b
		a keep
		a del q
		a give b
		a back`,
	"back, with a line that was in again for a while": `
		a cut x 5
		a give b
		a keep
		a ins x 4 5
		a keep
		a cut x 5
		a back`,
	"back, with a file that was in again for a while": `
		me new n m1
		a fresh
		b fresh
		a del n
		a give b
		a keep
		a new n m1
		a keep
		a del n
		a back`,
	"back, after more came from somebody else": `
		a line x 5 a1
		a new q a2
		c new n c1
		a give b
		a keep
		c give b
		c keep
		b del q
		b back`,
	"back, with a line that the person has taken out too": `
		me cut x 5
		a cut x 5
		a new q a1
		a back`,
	"back, after a line of the project was handed over": `
		a line x 1 a1
		a give b
		b line x 1 b2
		a keep
		b give a
		b back`,
	"back, with a folder that the person has replaced too": `
		a new d a1
		me del d
		a back`,
	"back, with a file that the person has made run too": `
		a line x 1 a1
		a give b
		me run x
		b run x
		b back`,
	"back, when the person has done all of it too": `
		me line x 5 m1
		me cut x 1
		a cut x 1
		a back`,
	"back, when the person has done all of it too, after an earlier keep": `
		a line x 9 a1
		a keep
		me line x 5 m2
		me cut x 1
		a cut x 1
		a back
		a undo`,
	"back, when another one's keep and the person have done all of it": `
		a line x 1 a2
		me line x 5 m6
		me cut x 1
		a give c
		c keep / me del n
		a back
		c undo`,
	"back, with a file that the person has made run too, and nothing else": `
		me ins x 5 m4
		a run x
		me run x
		a back`,
	"the project goes back to an older line of both": `
		a line x 1 a1
		a commit
		a give b
		b line x 1 b2
		b give a
		a restore
		b keep
		a keep
		a undo`,
	"the project goes back to an older version of a new file": `
		a new n a1
		a commit
		a give b
		b new n b2
		b give a
		a restore
		b keep
		a keep`,
	"a line that it began with and took out, brought back by another one": `
		a line x 5 a1
		a commit
		a keep
		b fresh
		b cut x 5
		b keep
		b give a
		a restore
		a keep`,
	"taken out by the person, kept once more, and undone": `
		a line x 1 a2
		a give b
		a keep
		me line x 1
		me line x 9 m3
		me cut x 4
		a cut x 4
		a keep
		a undo
		a keep
		a undo`,
	"a version that is not text, and that it never had": `
		a bin o a1
		a give b
		b noend o
		b keep
		a new o a5`,
	"a version that is not text, and it goes back to the first one": `
		a bin o a1
		a give b
		b noend o
		b keep
		a restore`,
}

func TestSequences(t *testing.T) {
	t.Parallel()
	for name, moves := range sequences {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if wrong, at := play(t, strings.Split(strings.TrimSpace(moves), "\n"), 3); wrong != "" {
				t.Errorf("after move %d: %s", at+1, wrong)
			}
		})
	}
}

// An agent thinks again about what it has handed over. After each hand-over the
// other copy has the same as this one, apart from q, and offered is what they all
// offer in the end.
func TestChangesOfMind(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ moves, offered string }{
		"a line comes back in a new file": {`
			a write n a1/a2/
			a give b
			a write n a2/
			a give b
			a write n a1/a2/a3/
			a give b
			a keep`, ""},
		"a line at another place": {`
			a ins x 1 a1
			a give b
			a cut x 2
			a ins x 8 a1
			a give b
			b keep`, ""},
		"a file with another name": {`
			a new n a1
			a give b
			a mv n m
			a give b`, "a +m a1, b +m a1"},
		"a line, another one, and the first one again": {`
			a new q a9
			a line x 5 a1
			a give b
			a line x 5 a2
			a give b
			a line x 5 a1
			a give b
			b keep`, ""},
		"a file taken out and put back": {`
			a del x
			a give b
			a restore
			a give b
			b new q b1
			b keep`, ""},
		"a line put back, handed to a third one, and a new one": {`
			a line x 5 a1
			a give b
			a line x 5
			a give c
			a line x 5 a3
			a give b`, "a -x 5, a +x a3, b -x 5, b +x a3"},
		"a line put back after the folder was made again": {`
			a line x 5 a1
			a give b
			b commit
			b gone
			a line x 5
			a give b`, ""},
		"a hand-over that arrives after another one left": {`
			a ins x 5 a1
			a ins x 0 a2
			a collect 1
			b give c
			b receive 1
			a cut x 7
			a give b`, "a +x a2, b +x a2"},
		"a new line, the old one, and the new one once more": {`
			a line x 5 a1
			a new q a9
			a give b
			a keep
			a line x 5
			a give b
			a keep
			a line x 5 a1
			a keep`, ""},
		"a line taken out, put back and taken out once more": {`
			a cut x 5
			a new q a9
			a give b
			a keep
			a ins x 4 5
			a give b
			a keep
			a cut x 5
			a keep`, ""},
		"a line that a hand-over took out, and an undo": {`
			b new q b1
			b keep
			a ins x 5 a1
			a give b
			a give c
			a cut x 6
			a give b
			a ins x 5 a1
			a keep
			a cut x 6
			a keep
			a undo`, "a -x a1"},
		"a line taken back by the first one, and two undos": {`
			a line x 1 a1
			a commit
			a give b
			b keep
			a reset
			a keep
			b undo
			a undo
			b line x 1 b2`, "a -x a1, a +x 1, b -x a1, b +x b2"},
		"a line taken out, and a keep taken back and done again": {`
			b ins x 5 b1
			b keep
			a fresh
			a cut x 6
			a collect 1
			b undo
			b keep`, "a -x b1"},
		"the same with two keeps, and after one of its own": {`
			b ins x 5 b1
			b keep
			b ins x 0 b2
			b keep
			a fresh
			a new q a9
			a keep
			a cut x 7
			a cut x 1
			a collect 1
			b undo
			b undo
			b keep`, "a -x b1, a -x b2"},
		"a file taken out, and a keep taken back and done again": {`
			b new n b1
			b keep
			a fresh
			a del n
			a collect 1
			b undo
			b keep`, "a -n b1"},
		"a line taken out, kept, and written again by a third one": {`
			b ins x 5 b1
			b keep
			a fresh
			a cut x 6
			a collect 1
			b undo
			b keep
			a keep
			c ins x 5 b1
			c keep`, ""},
		"the same, and the undo was about something else": {`
			b ins x 5 b1
			b keep
			a fresh
			b new q b2
			b give a
			b keep
			b undo
			a cut x 6
			a keep
			c ins x 5 b1
			c keep`, ""},
		"a line put back after an undo of something else": {`
			b new q b1
			b give a
			b keep
			b undo
			a line x 5 a1
			a give b
			a keep
			b line x 5 5
			b keep`, ""},
		"a file taken out after an undo of something else": {`
			b new q b1
			b give a
			b keep
			b undo
			a new n a1
			a give b
			a keep
			b del n
			b keep`, ""},
		"a hand-over while another one is on its way": {`
			a ins x 0 a1
			a collect 1
			b ins x 5 b1
			b give c
			b cut x 6
			b receive 1
			b give c`, "a +x a1, b +x a1, c +x a1"},
		"a new file while another hand-over is on its way": {`
			a ins x 0 a1
			a collect 1
			b new n b1
			b give c
			b receive 1
			b del n
			b give c`, "a +x a1, b +x a1, c +x a1"},
		"a better version from a third one": {`
			b line x 5 b1
			b give a
			b give c
			c line x 5 c1
			c give a
			b keep
			a keep
			c new q c9`, "c +q c9"},
		"a new file, and a better one from a third": {`
			b new n b1
			b give a
			b give c
			c new n c1
			c give a
			b keep
			a keep`, ""},
		"another name from a third one": {`
			b new n b1
			b give a
			b give c
			c mv n m
			c give a
			b keep
			a keep`, ""},
		"a line taken out after a hand-over, and an undo": {`
			a line x 5 a1
			a give b
			b cut x 5
			a keep
			a undo`, "a -x 5, a +x a1, b -x 5"},
		"a line handed over, and an undo": {`
			a line x 5 a1
			a give b
			a keep
			a undo`, "a -x 5, a +x a1, b -x 5, b +x a1"},
		"a line moved, handed over, and an undo": {`
			a cut x 5
			a ins x 0 5
			a give b
			a keep
			a undo`, "a -x 5, a +x 5, b -x 5, b +x 5"},
		"a file that is out again, and an undo": {`
			a new n a1
			a new q a9
			a give b
			a keep
			a del n
			a give b
			a keep
			a undo`, "a -n a1, b -n a1"},
		"a line back in, out, and back again by an undo": {`
			a cut x 5
			a keep
			b fresh
			b ins x 4 5
			b keep
			b cut x 5
			b keep
			b undo`, "b -x 5"},
		"a line that another one put back, and an undo": {`
			a ins x 5 a1
			a give b
			a keep
			b cut x 6
			b keep
			b ins x 5 a1
			b keep
			b undo`, "b +x a1"},
		"a line that the person has taken out, and an undo": {`
			a ins x 5 a1
			a new q a2
			a give b
			a keep
			me cut x 6
			a undo`, "a +q a2, a +x a1, b +q a2, b +x a1"},
		"a line that a third one has taken out, and an undo": {`
			a line x 5 a1
			a new q a2
			a give b
			a give c
			a keep
			c line x 5
			c keep
			a undo`, "a -x 5, a +q a2, a +x a1, b +q a2, c +q a2"},
		"a line changed again since an earlier keep, and an undo": {`
			a line x 5 a1
			a give b
			a keep
			a line x 5 a2
			a give b
			b cut x 5
			a keep
			a undo`, "a -x a1, a +x a2, b -x a1"},
		"a file that a third one took out, and both undone": {`
			b new n b1
			b give a
			b give c
			b keep
			a del n
			a collect 1
			c del n
			c keep
			a new n b1
			a keep
			c undo
			a undo`, "a +n b1, b +n b1"},
		"a line that a third one took out, and both undone": {`
			b ins x 5 b1
			b give a
			b give c
			b keep
			a cut x 6
			a collect 1
			c cut x 6
			c keep
			a ins x 5 b1
			a keep
			c undo
			a undo`, "a +x b1, b +x b1"},
		"a file that a third one took out before it got a new copy, and an undo": {`
			b new n b1
			b give a
			b give c
			b keep
			a del n
			a collect 1
			c del n
			c keep
			a new n b1
			a keep
			c undo
			c fresh
			a undo`, "a +n b1, b +n b1"},
		"a better version, and the first one goes back to its own": {`
			a line x 1 a1
			a commit
			a give b
			b line x 1 b2
			b give a
			b keep
			a restore
			a keep`, ""},
		"the same, and an undo": {`
			a line x 1 a1
			a commit
			a give b
			b line x 1 b2
			b give a
			b keep
			a restore
			a keep
			a undo`, "a -x b2, a +x a1"},
		"a keep that has nothing to write, and an undo of the other one's": {`
			a line x 1 a2
			me line x 5 m6
			me cut x 1
			a give c
			c keep
			a keep
			c undo`, "a +x a2, c +x a2"},
		"a line that the person has taken out, kept once more, and an undo": {`
			a line x 1 a2
			a give b
			a keep
			me line x 1
			a undo
			a keep
			a undo`, "a -x 1, a +x a2, b -x 1, b +x a2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := players(t, 3)
			for m := range strings.Lines(strings.TrimSpace(c.moves)) {
				if wrong, _ := p.move(strings.TrimSpace(m)); wrong != "" {
					t.Fatal(m, wrong)
				}
				if f := strings.Fields(m); f[1] == "give" {
					from, to := textsOf(p.trees[slices.Index(p.names, f[0])].Path), textsOf(p.trees[slices.Index(p.names, f[2])].Path)
					delete(from, "q")
					delete(to, "q")
					same(t, f[2]+" has not got everything", from, to)
				}
			}
			var offered []string
			for i, tr := range p.trees {
				minus, plus := shown(changes(t, tr).Patch)
				for _, l := range slices.Sorted(maps.Keys(minus)) {
					offered = append(offered, p.names[i]+" -"+l)
				}
				for _, l := range slices.Sorted(maps.Keys(plus)) {
					offered = append(offered, p.names[i]+" +"+l)
				}
			}
			if got := strings.Join(offered, ", "); got != c.offered {
				t.Errorf("they offer %q", got)
			}
		})
	}
}

// TestRandom makes up a few of these. With BORDERLINE_RANDOM=20m it goes on for
// as long as that, with other ones each time, and says what it found as short
// as it can.
func TestRandom(t *testing.T) {
	t.Parallel()
	long, _ := time.ParseDuration(os.Getenv("BORDERLINE_RANDOM"))
	seed := uint64(1)
	if long > 0 {
		seed = uint64(time.Now().UnixNano())
	}
	for w := range 4 {
		t.Run(strconv.Itoa(w), func(t *testing.T) {
			t.Parallel()
			end, n := time.Now().Add(long), 0
			for ; n == 0 || time.Now().Before(end); n++ {
				r := rand.New(rand.NewPCG(seed+uint64(w), uint64(n)))
				copies := 2 + r.IntN(2)
				moves := madeUp(r, copies, 8+r.IntN(12))
				wrong, at := play(t, moves, copies)
				if wrong == "" {
					continue
				}
				moves, wrong = shorter(t, moves[:at+1], copies, wrong)
				t.Errorf("%d copies: %s\n\t%s", copies, wrong, strings.Join(moves, "\n\t"))
			}
			t.Log(n, "sequences")
		})
	}
}

// shorter leaves out all moves without which the same kind of thing goes wrong.
func shorter(t *testing.T, moves []string, copies int, wrong string) ([]string, string) {
	kind, _, _ := strings.Cut(wrong, ":")
	for i := len(moves) - 1; i >= 0; i-- {
		less := slices.Delete(slices.Clone(moves), i, i+1)
		if s, at := play(t, less, copies); strings.HasPrefix(s, kind+":") {
			moves, wrong = less[:at+1], s
			i = len(moves)
		}
	}
	return moves, wrong
}

// madeUp makes up some moves. It begins with work that goes from a to b.
func madeUp(r *rand.Rand, copies, n int) []string {
	words := 0
	word := func(who string) string {
		words++
		return who[:1] + strconv.Itoa(words)
	}
	pick := func(of ...string) string { return of[r.IntN(len(of))] }
	edit := func(who string) string {
		if r.IntN(2) == 0 {
			switch k := r.IntN(10); {
			case k < 3:
				return who + " ins x " + pick("0", "1", "4", "5", "9") + " " + word(who)
			case k < 5:
				return who + " ins n " + pick("0", "1") + " " + word(who)
			case k < 7:
				return who + " cut x " + pick("1", "4", "5", "6", "9")
			case k < 8:
				return who + " run " + pick("x", "n", "q", "o")
			case k < 9:
				return who + " noend " + pick("x", "n", "o")
			}
			return who + " bin " + pick("q", "o") + " " + word(who)
		}
		switch k := r.IntN(10); {
		case k < 4:
			return who + " line x " + pick("1", "5", "9") + " " + word(who)
		case k < 5:
			return who + " line x " + pick("1", "5", "9")
		case k < 8:
			return who + " new " + pick("n", "n/k", "d", "d/e", "o") + " " + word(who)
		}
		return who + " del " + pick("n", "n/k", "d", "d/e", "o", "x")
	}
	between := func(chance int) string {
		if r.IntN(chance) == 0 {
			return " / " + edit("me")
		}
		return ""
	}
	moves := []string{edit("a"), "a line x 1 " + word("a")}
	if r.IntN(2) == 0 {
		moves = append(moves, "a commit")
	}
	moves = append(moves, "a give b", edit("b"))
	if r.IntN(2) == 0 {
		moves = append(moves, "b commit")
	}
	names := []string{"a", "b", "c"}[:copies]
	for len(moves) < n {
		i := r.IntN(copies)
		who := names[i]
		switch k := r.IntN(100); {
		case k < 30:
			moves = append(moves, edit(who))
		case k < 40:
			moves = append(moves, edit("me"))
		case k < 48:
			moves = append(moves, who+" commit")
		case k < 52:
			moves = append(moves, who+" "+pick("amend", "reset", "softreset", "restore", "stage"))
		case k < 65:
			to := names[(i+1+r.IntN(copies-1))%copies]
			if r.IntN(3) > 0 {
				moves = append(moves, who+" give "+to)
				continue
			}
			nth := strconv.Itoa(len(moves))
			moves = append(moves, who+" collect "+nth, edit(names[r.IntN(copies)]), names[r.IntN(copies)]+" "+pick("keep", "undo", "commit"), to+" receive "+nth)
		case k < 72:
			moves = append(moves, who+" back")
		case k < 82:
			moves = append(moves, who+" keep"+between(4))
		case k < 94:
			moves = append(moves, who+" undo"+between(6))
		default:
			moves = append(moves, who+" "+pick("fresh", "fresh", "gone", "pruned"))
		}
	}
	return moves
}

type player struct {
	root, data string
	names      []string
	trees      []Tree
	gifts      map[string]Work
	// began has the words that were in the files of each copy from its beginning,
	// with their file. They came from the project, and are no work of that copy.
	began []map[string]bool
	// had has all words that were in the files of each copy, and now has those since
	// its folder was made again.
	had, now []map[string]bool
	// taken has the words that a hand-over took out of each copy. If its agent writes one
	// again, and takes it out before anything notes what the copy has, that shows nowhere.
	taken []map[string]bool
	// notes has the files of each copy at the moments when Border-line notes them.
	notes [][]map[string]string
	// replaced has the words in commits of each copy, with their file, for which a
	// later version was kept.
	replaced []map[string]bool
	// before is what the project had before a move, or since the person did something
	// in the middle of it.
	before map[string]string
	seen
	// kept has what the person had seen before each keep of a copy that can be undone.
	kept [][]seen
	// undone is the last of those when the move was an undo.
	undone *seen
}

// seen is what the person knows of, by copy. So that copy need not offer it.
type seen struct {
	// out has the words that left the project because the person did that, or was
	// shown it.
	out []map[string]bool
	// over has the words that came into the project after the person had seen the copy's
	// own version there, see overruled. The number is that of its notes by then.
	over []map[string]int
}

func (s seen) clone() (c seen) {
	for i := range s.out {
		c.out, c.over = append(c.out, maps.Clone(s.out[i])), append(c.over, maps.Clone(s.over[i]))
	}
	return c
}

// play makes the moves, and returns what is wrong after which one.
func play(t *testing.T, moves []string, copies int) (wrong string, at int) {
	t.Helper()
	p := players(t, copies)
	defer os.RemoveAll(p.data)
	defer os.RemoveAll(p.root)
	for i, m := range moves {
		wrong, look := p.move(strings.TrimSpace(m))
		if wrong != "" {
			return wrong, i
		}
		if !look && i < len(moves)-1 {
			continue // looking takes long
		}
		if wrong := p.check(); wrong != "" {
			return wrong, i
		}
	}
	return "", 0
}

// players makes a project and copies of it.
func players(t *testing.T, copies int) *player {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &player{root: filepath.Join(dir, "p"), data: filepath.Join(dir, "data"), gifts: map[string]Work{}}
	put(t, p.root, "x", "1\n}\n3\n4\n5\n}\n7\n8\n9\n")
	put(t, p.root, "d/e", "e\n")
	put(t, p.root, "o", "o\n")
	put(t, p.root, ".gitignore", "i\n")
	run(t, p.root, "init", "-q", "-b", "main")
	run(t, p.root, "add", "-A")
	run(t, p.root, "commit", "-qm", "first")
	base, err := Start(p.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b", "c"}[:copies] {
		tr, err := Create(p.root, base, p.data, session, name)
		if err != nil {
			t.Fatal(err)
		}
		p.names, p.trees = append(p.names, name), append(p.trees, tr)
		p.began, p.had, p.replaced = append(p.began, nil), append(p.had, nil), append(p.replaced, nil)
		p.now, p.taken = append(p.now, nil), append(p.taken, nil)
		p.notes, p.kept = append(p.notes, nil), append(p.kept, nil)
		p.out, p.over = append(p.out, map[string]bool{}), append(p.over, nil)
		p.begin(len(p.trees) - 1)
	}
	return p
}

// begin forgets what was there of a copy that is new now.
func (p *player) begin(i int) {
	p.began[i], p.had[i], p.replaced[i] = map[string]bool{}, map[string]bool{}, map[string]bool{}
	p.now[i], p.taken[i] = map[string]bool{}, map[string]bool{}
	p.notes[i], p.kept[i], p.over[i] = nil, nil, map[string]int{}
	p.noted(i)
	for w, of := range wordsIn(textsOf(p.trees[i].Path)) {
		for _, f := range of {
			p.began[i][w+" "+f] = true
		}
	}
}

// move makes one. It also says if there is something to look at after it.
func (p *player) move(m string) (wrong string, look bool) {
	wrong, look = p.make(m)
	for i, tr := range p.trees {
		for w := range wordsIn(textsOf(tr.Path)) {
			p.had[i][w] = true
			if !p.taken[i][w] {
				p.now[i][w] = true
			}
		}
	}
	return wrong, look
}

// noted says that there is a note now of what a copy has.
func (p *player) noted(i int) {
	texts := textsOf(p.trees[i].Path)
	p.notes[i] = append(p.notes[i], texts)
	for w := range wordsIn(texts) {
		delete(p.taken[i], w)
	}
}

func (p *player) make(m string) (wrong string, look bool) {
	m, between, _ := strings.Cut(m, " / ")
	f := append(strings.Fields(m), "", "", "")
	p.before, p.undone = textsOf(p.root), nil
	if f[0] == "me" {
		change(p.root, f[1:])
	} else {
		i := slices.Index(p.names, f[0])
		tr := p.trees[i]
		git := func(args ...string) { _, _ = try(tr.Path, args...) }
		switch f[1] {
		case "line", "new", "del", "ins", "cut", "bin", "run", "noend", "write", "mv":
			change(tr.Path, f[1:])
		case "hide":
			change(tr.Path, append([]string{"new"}, f[2:]...))
			git("add", "-f", f[2])
		case "commit":
			git("add", "-A")
			git("commit", "-qm", "work")
		case "amend":
			git("add", "-A")
			git("commit", "-q", "--amend", "-m", "amended")
		case "stage":
			git("add", "-A")
		case "restore":
			git("checkout", "-q", "HEAD", "--", ".")
		case "reset":
			git("reset", "-q", "--hard", "HEAD~1")
		case "softreset":
			git("reset", "-q", "HEAD~1")
		case "give":
			w, err := tr.Work()
			if err != nil {
				return "error: work: " + err.Error(), false
			}
			p.noted(i)
			wrong, look = p.receive(slices.Index(p.names, f[2]), w), true
		case "collect":
			w, err := tr.Work()
			if err != nil {
				return "error: work: " + err.Error(), false
			}
			p.noted(i)
			p.gifts[f[2]] = w
		case "receive":
			if w, ok := p.gifts[f[2]]; ok { // not when a shorter list has no collect
				wrong, look = p.receive(i, w), true
			}
		case "keep":
			wrong, look = p.keep(i, between), true
		case "undo":
			wrong, _ = p.undo(i, between)
			look = true
		case "back":
			wrong, look = p.back(i), true
		case "fresh":
			wrong, look = p.fresh(i), true
		case "gone", "pruned":
			wrong, look = p.again(i, f[1] == "pruned"), true
		default:
			return "error: what is " + m, false
		}
		if wrong != "" {
			return wrong, false
		}
	}
	p.see(slices.Index(p.names, f[0]), textsOf(p.root))
	return "", look
}

// see notes what a move changed in the project, which has these files now. The person
// did that, or was shown it. who is the copy whose keep or undo it was.
//
// After an undo, everybody offers again what they did before the keep. The work of that
// copy counts as new again in any case.
func (p *player) see(who int, texts map[string]string) {
	before, after := wordsIn(p.before), wordsIn(texts)
	for i := range p.trees {
		for w := range before {
			if len(after[w]) == 0 {
				p.out[i][w] = p.undone == nil || i != who && p.undone.out[i][w]
			}
		}
		for w, of := range after {
			if len(before[w]) == 0 && p.undone != nil {
				p.over[i][w] = p.undone.over[i][w]
			} else if len(before[w]) == 0 {
				delete(p.over[i], w)
				if slices.ContainsFunc(of, func(f string) bool { return p.overruled(i, w, f, texts[f]) }) {
					p.over[i][w] = len(p.notes[i])
				}
			}
			delete(p.out[i], w)
		}
	}
	p.before, p.undone = texts, nil
}

// overruled reports whether a word comes into a file of the project after the person
// has seen there what a copy has instead. Then that one does not offer its version once
// more:
//
//   - The word comes in the place of a line that the copy still has, and got later than
//     the word. So the project goes back to an older version of the copy.
//   - The copy began with the word and took it out, and the person has seen it leave the
//     project.
//
// As everywhere, only what is noted of a copy counts.
func (p *player) overruled(i int, word, file, text string) bool {
	has := func(files map[string]string) bool { return slices.Contains(wordsIn(files)[word], file) }
	// again reports whether the copy got the word once more after it was without.
	again := func(notes []map[string]string) bool { return did(notes, has) }
	if p.out[i][word] && has(p.notes[i][0]) && !again(p.notes[i]) {
		return true
	}
	for _, at := range places(p.before[file], text) {
		if !slices.ContainsFunc(at.came, func(l string) bool { return slices.Contains(aWord.FindAllString(l, -1), word) }) {
			continue
		}
		for _, l := range at.gone {
			lacks := func(files map[string]string) bool { return !slices.Contains(strings.Split(files[file], "\n"), l) }
			got := slices.IndexFunc(p.notes[i], func(files map[string]string) bool { return !lacks(files) })
			if says(l) && got >= 0 && !slices.ContainsFunc(p.notes[i][got:], lacks) && !again(p.notes[i][got:]) {
				return true
			}
		}
	}
	return false
}

// settled reports whether a copy need not offer to take a word out of the project.
func (p *player) settled(i int, word string, of []string) bool {
	if at := p.over[i][word]; at > 0 && !slices.ContainsFunc(p.notes[i][at:], func(files map[string]string) bool { return len(wordsIn(files)[word]) > 0 }) {
		return true
	}
	// A file that is not text only counts as a whole. This one is of somebody else.
	return slices.ContainsFunc(of, func(f string) bool {
		now := contents(p.before[f])
		return strings.Contains(now, "\x00") && !slices.ContainsFunc(p.notes[i], func(files map[string]string) bool { return contents(files[f]) == now })
	})
}

func (p *player) receive(i int, w Work) (wrong string) {
	had := textsOf(p.trees[i].Path)
	before := wordsIn(had)
	err := p.trees[i].Give(w, all)
	if _, ok := errors.AsType[*Conflict](err); err != nil && !ok {
		return "error: give: " + err.Error()
	}
	if err == nil {
		p.notes[i] = append(p.notes[i], had)
	}
	after := wordsIn(textsOf(p.trees[i].Path))
	for w := range before {
		if len(after[w]) == 0 {
			delete(p.now[i], w) // this agent has not taken it out
			p.taken[i][w] = true
		}
	}
	if err == nil {
		p.noted(i)
	}
	return ""
}

func (p *player) keep(i int, between string) (wrong string) {
	tr := p.trees[i]
	c, err := tr.Changes()
	if err != nil {
		return "error: changes: " + err.Error()
	}
	missing := tr.Missing(c.Files)
	if w, err := tr.Waiting(); err != nil || !slices.Equal(w, missing) {
		return fmt.Sprintf("waiting: it says %q %v, and %q is missing", w, err, missing)
	}
	if between != "" {
		if wrong, _ := p.move(between); wrong != "" {
			return wrong
		}
	}
	if len(missing) == 0 {
		return "" // the window had no such choice
	}
	before := textsOf(p.root)
	k, err := tr.Keep(c, all)
	if wrong, ok := done(p.root, before, c.Patch, err); !ok {
		return wrong
	}
	if k.After != nil {
		return "error: after a keep: " + k.After.Error()
	}
	nothing := maps.Equal(before, textsOf(p.root))
	if nothing != (k.Files == 0) {
		return fmt.Sprintf("miscounted: the keep says that it wrote %d files", k.Files)
	}
	if !nothing {
		p.kept[i] = append(p.kept[i], p.clone())
	}
	for _, f := range c.paths() {
		now, err := try(p.root, "show", c.To+":"+f)
		if err != nil {
			now = "" // git's words about that can have any other word in them
		}
		for w := range p.committed(tr) {
			if word, of, _ := strings.Cut(w, " "); of == f && !strings.Contains(now, word) {
				p.replaced[i][w] = true
			}
		}
	}
	p.trees[i] = k.Tree
	p.noted(i)
	if c, err := k.Tree.Changes(); err != nil || !c.Empty() {
		return fmt.Sprintf("not done: after the keep there is still %q %v", c.Files, err)
	}
	return ""
}

func (p *player) undo(i int, between string) (wrong string, undone bool) {
	others := slices.Delete(slices.Clone(p.trees), i, i+1)
	l, err := p.trees[i].Last(others...)
	if err != nil {
		return "error: last: " + err.Error(), false
	}
	if n := len(p.kept[i]); l.Empty() != (n == 0) {
		return fmt.Sprintf("undo: there are %d keeps of %s to take back, and it offers %q", n, p.names[i], l.Files), false
	} else if n == 0 {
		return "", false
	}
	if between != "" {
		if wrong, _ := p.move(between); wrong != "" {
			return wrong, false
		}
	}
	before := textsOf(p.root)
	u, err := l.Undo(all)
	if wrong, ok := done(p.root, before, l.Patch, err); !ok {
		return wrong, false
	}
	for n, s := range l.Steps {
		p.trees[slices.Index(p.trees, s.Was)] = u.Trees[n]
	}
	last := len(p.kept[i]) - 1
	p.undone, p.kept[i] = &p.kept[i][last], p.kept[i][:last]
	return "", true
}

// back keeps an agent's work and takes that back. Then each copy offers again what it
// did before. When the project had all of it already, the keep writes nothing. Then
// there is nothing to take back, and an undo would be about the keep before that one.
func (p *player) back(i int) (wrong string) {
	offered := func() (all []string) {
		for _, tr := range p.trees {
			c, err := tr.Changes()
			all = append(all, fmt.Sprint(string(c.Patch), err))
		}
		return all
	}
	before, was, had := offered(), p.trees[i], textsOf(p.root)
	if wrong := p.keep(i, ""); wrong != "" || p.trees[i] == was {
		return wrong
	}
	if maps.Equal(had, textsOf(p.root)) {
		return ""
	}
	if wrong, undone := p.undo(i, ""); wrong != "" || !undone {
		return cmp.Or(wrong, "no undo: right after a keep")
	}
	for n, now := range offered() {
		if now != before[n] {
			return fmt.Sprintf("not as before: %s offered\n%s\nand now\n%s", p.names[n], before[n], now)
		}
	}
	return ""
}

func (p *player) fresh(i int) (wrong string) {
	tr := p.trees[i]
	l := tr.Loss()
	if wrong := p.commits(i, l); wrong != "" {
		return wrong
	}
	if err := tr.Remove(l); err != nil {
		return "error: remove: " + err.Error()
	}
	base, err := Start(p.root)
	if err == nil {
		p.trees[i], err = Create(p.root, base, p.data, session, p.names[i])
	}
	if err != nil {
		return "error: a fresh copy: " + err.Error()
	}
	p.begin(i)
	return ""
}

func (p *player) again(i int, pruned bool) (wrong string) {
	tr := p.trees[i]
	_ = os.RemoveAll(tr.Path)
	if pruned {
		_, _ = try(p.root, "worktree", "prune")
	}
	if wrong := p.commits(i, tr.Loss()); wrong != "" {
		return wrong
	}
	if err := tr.Again(); err != nil {
		return "error: again: " + err.Error()
	}
	p.now[i], p.taken[i] = map[string]bool{}, map[string]bool{}
	return ""
}

// done looks at the project after a keep or an undo, and reports whether that
// was done. If not, nothing may have changed. Otherwise the person was shown all
// that did.
func done(root string, before map[string]string, patch []byte, err error) (wrong string, ok bool) {
	gone, came := lines(before, textsOf(root))
	if err != nil {
		if len(gone)+len(came) > 0 {
			return fmt.Sprintf("half done: %v, and yet -%q +%q", err, gone, came), false
		}
		if _, ok := errors.AsType[*Conflict](err); !ok && !strings.Contains(err.Error(), "has just changed") {
			return "error: " + err.Error(), false
		}
		return "", false
	}
	minus, plus := shown(patch)
	named := func(l string) bool { f, _, _ := strings.Cut(l, " "); return onlyNamed(patch, f) }
	gone, came = slices.DeleteFunc(gone, named), slices.DeleteFunc(came, named)
	for _, l := range gone {
		if !minus[l] {
			return fmt.Sprintf("not shown: %q is gone", l), false
		}
	}
	for _, l := range came {
		if !plus[l] {
			return fmt.Sprintf("not shown: %q has come", l), false
		}
	}
	return "", true
}

// check looks for work that would go away with a copy, or come back into the
// project, and nobody says so.
func (p *player) check() (wrong string) {
	in := wordsIn(textsOf(p.root))
	for i, tr := range p.trees {
		l := tr.Loss()
		if l.Err != nil {
			return "error: loss: " + l.Err.Error()
		}
		l.Files = tr.Missing(l.Files) // of the others the window says that they are in the folder
		if wrong := p.commits(i, l); wrong != "" {
			return wrong
		}
		c, err := tr.Changes()
		if err != nil {
			return "error: changes: " + err.Error()
		}
		minus, plus := shown(c.Patch)
		goes, comes := wordsOf(minus), wordsOf(plus)
		here := wordsIn(textsOf(tr.Path))
		for w, of := range here {
			if len(in[w]) > 0 || p.out[i][w] {
				continue
			}
			for _, f := range of {
				if p.began[i][w+" "+f] {
					continue
				}
				if !comes[w] && !onlyNamed(c.Patch, f) {
					return fmt.Sprintf("not offered: %s in %s of %s is not in the project, and Changes has %q", w, f, p.names[i], c.Files)
				}
				if !slices.ContainsFunc(l.Files, func(named string) bool { return named[2:] == f }) {
					return fmt.Sprintf("lost: %s in %s of %s is not in the project, and Loss says %s: %q", w, f, p.names[i], l, l.Files)
				}
			}
		}
		for w := range goes {
			if !p.had[i][w] {
				return fmt.Sprintf("never had: %s would take out %s", p.names[i], w)
			}
		}
		for w := range p.now[i] {
			if len(here[w]) == 0 && len(in[w]) > 0 && !goes[w] && !p.settled(i, w, in[w]) && !slices.ContainsFunc(in[w], func(f string) bool { return onlyNamed(c.Patch, f) }) {
				return fmt.Sprintf("taken out: %s is not in %s any more, but in the project, and Changes has only %q", w, p.names[i], c.Files)
			}
		}
	}
	return ""
}

// commits looks for work that is only in a commit of a copy.
func (p *player) commits(i int, l Loss) (wrong string) {
	if l.Any() {
		return ""
	}
	in := wordsIn(textsOf(p.root))
	for w := range p.committed(p.trees[i]) {
		if word, _, _ := strings.Cut(w, " "); len(in[word]) == 0 && !p.out[i][word] && !p.began[i][w] && !p.replaced[i][w] {
			return fmt.Sprintf("lost: %s is only in a commit of %s, and Loss says nothing", w, p.names[i])
		}
	}
	return ""
}

// committed returns the words that came with the commits of a copy, each with its
// file.
func (p *player) committed(tr Tree) map[string]bool {
	words := map[string]bool{}
	r, err := open(p.root)
	if err != nil {
		return words
	}
	c, err := r.copyAt(tr.Path)
	known := err == nil
	if !known {
		c = r
	}
	ends, _ := tr.ends(c.from(p.root), known)
	if len(ends) == 0 {
		return words
	}
	args := append([]string{"log", "-p", "-m", "--text", "--format=", "--no-renames", "--no-color"}, ends...)
	out, _ := try(p.root, append(args, "--not", tr.First)...)
	_, plus := shown([]byte(out))
	for l := range plus {
		f, text, _ := strings.Cut(l, " ")
		for _, w := range aWord.FindAllString(text, -1) {
			words[w+" "+f] = true
		}
	}
	return words
}

// wordsOf returns the words in some lines.
func wordsOf(lines map[string]bool) map[string]bool {
	words := map[string]bool{}
	for l := range lines {
		_, text, _ := strings.Cut(l, " ")
		for _, w := range aWord.FindAllString(text, -1) {
			words[w] = true
		}
	}
	return words
}

var aWord = regexp.MustCompile(`\b[abcm]\d+\b`)

// wordsIn returns the files that each word is in.
func wordsIn(files map[string]string) map[string][]string {
	in := map[string][]string{}
	for f, text := range files {
		for _, w := range aWord.FindAllString(text, -1) {
			in[w] = append(in[w], f)
		}
	}
	return in
}

// textsOf reads all files of a folder. One that can be run has a line more.
func textsOf(dir string) map[string]string {
	all := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			b, _ := os.ReadFile(p)
			name, _ := filepath.Rel(dir, p)
			all[name] = string(b)
			if fi, err := d.Info(); err == nil && fi.Mode()&0o100 != 0 {
				all[name] += "\n" + canRun
			}
		}
		return nil
	})
	return all
}

const canRun = "can be run"

// contents is a file of textsOf without that line.
func contents(text string) string { return strings.TrimSuffix(text, "\n"+canRun) }

// spot is a place where two texts differ, with the lines of both.
type spot struct{ gone, came []string }

// places finds them, by the longest list of lines that both have.
func places(old, now string) (all []spot) {
	a, b := strings.Split(contents(old), "\n"), strings.Split(contents(now), "\n")
	same := make([][]int, len(a)+1) // how many from there on
	for i := range same {
		same[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for k := len(b) - 1; k >= 0; k-- {
			if same[i][k] = max(same[i+1][k], same[i][k+1]); a[i] == b[k] {
				same[i][k] = same[i+1][k+1] + 1
			}
		}
	}
	var at spot
	i, k := 0, 0
	for i < len(a) || k < len(b) {
		switch {
		case i < len(a) && k < len(b) && a[i] == b[k]:
			all, at = append(all, at), spot{}
			i, k = i+1, k+1
		case k == len(b) || i < len(a) && same[i+1][k] >= same[i][k+1]:
			at.gone = append(at.gone, a[i])
			i++
		default:
			at.came = append(at.came, b[k])
			k++
		}
	}
	return append(all, at)
}

func change(dir string, f []string) {
	p := filepath.Join(dir, f[1])
	switch f[0] {
	case "line":
		b, err := os.ReadFile(p)
		all := strings.Split(string(b), "\n")
		n, _ := strconv.Atoi(f[2])
		if err == nil && n < len(all) {
			all[n-1] = cmp.Or(f[3], f[2])
			_ = os.WriteFile(p, []byte(strings.Join(all, "\n")), 0o644)
		}
	case "new":
		if fi, err := os.Lstat(filepath.Dir(p)); err == nil && !fi.IsDir() {
			_ = os.Remove(filepath.Dir(p))
		}
		_ = os.RemoveAll(p)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(f[2]+"\n"), 0o644)
	case "del":
		_ = os.RemoveAll(p)
	case "write":
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(strings.ReplaceAll(f[2], "/", "\n")), 0o644)
	case "mv":
		_ = os.Rename(p, filepath.Join(dir, f[2]))
	case "ins", "cut":
		b, err := os.ReadFile(p)
		all := strings.SplitAfter(string(b), "\n")
		n, _ := strconv.Atoi(f[2])
		if err != nil || strings.Contains(string(b), "\x00") || n >= len(all) {
			return
		}
		if f[0] == "ins" {
			all = slices.Insert(all, n, f[3]+"\n")
		} else {
			all = slices.Delete(all, n-1, n)
		}
		_ = os.WriteFile(p, []byte(strings.Join(all, "")), 0o644)
	case "bin":
		_ = os.RemoveAll(p)
		_ = os.WriteFile(p, []byte("\x00 "+f[2]+"\n"), 0o644)
	case "run":
		if fi, err := os.Lstat(p); err == nil && !fi.IsDir() {
			_ = os.Chmod(p, fi.Mode()^0o111)
		}
	case "noend":
		if b, err := os.ReadFile(p); err == nil && len(b) > 1 {
			_ = os.WriteFile(p, []byte(strings.TrimSuffix(string(b), "\n")), 0o644)
		}
	}
}

// lines returns those that left and those that came, each after the name of its
// file.
func lines(before, after map[string]string) (gone, came []string) {
	only := func(a, b map[string]string) (all []string) {
		for f, text := range a {
			others := strings.Split(b[f], "\n")
			for _, l := range strings.Split(text, "\n") {
				if l != "" && !slices.Contains(others, l) {
					all = append(all, f+" "+l)
				}
			}
		}
		return all
	}
	return only(before, after), only(after, before)
}

// onlyNamed reports whether a patch names a file without its lines, because it is
// not text.
func onlyNamed(patch []byte, f string) bool {
	return bytes.Contains(patch, []byte("\nBinary files a/"+f+" and ")) || bytes.Contains(patch, []byte(" and b/"+f+" differ\n"))
}

// shown returns the lines with a minus and those with a plus, each after the name
// of its file.
func shown(patch []byte) (minus, plus map[string]bool) {
	minus, plus = map[string]bool{}, map[string]bool{}
	var from, to string
	for l := range strings.Lines(string(patch)) {
		l = strings.TrimSuffix(l, "\n")
		switch {
		case strings.HasPrefix(l, "diff --git "):
			f := strings.Fields(l)
			from, to = strings.TrimPrefix(f[2], "a/"), strings.TrimPrefix(f[3], "b/")
		case l == "old mode 100755", l == "deleted file mode 100755":
			minus[from+" "+canRun] = true
		case l == "new mode 100755", l == "new file mode 100755":
			plus[to+" "+canRun] = true
		case strings.HasPrefix(l, "--- "), strings.HasPrefix(l, "+++ "):
		case strings.HasPrefix(l, "-"):
			minus[from+" "+l[1:]] = true
		case strings.HasPrefix(l, "+"):
			plus[to+" "+l[1:]] = true
		}
	}
	return minus, plus
}
