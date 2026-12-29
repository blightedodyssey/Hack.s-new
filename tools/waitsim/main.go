// Command waitsim plays the rules for tasks that wait for a plan's limit, for
// another task or for the person. Nothing in it is real: no tool is started,
// no plan is used, and weeks pass in a moment.
// It leaves with 1 when something is wrong.
//
//	go run ./tools/waitsim              every odd case, with what happens when
//	go run ./tools/waitsim -random 9999 so many worlds in which anything can happen
//	go run ./tools/waitsim -break       one rule switched off at a time
//	go run ./tools/waitsim -seed 17     one of those worlds, line by line
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// rules that can be switched off, and what happens then.
var switches = [][2]string{
	{"gate", "tasks start although their plan is used up"},
	{"probe", "after the reset all start at once"},
	{"intent", "a start is sent first and saved later"},
	{"places", "there is no limit on tasks at the same time"},
	{"order", "a task does not wait for the ones before it"},
	{"sleep", "nobody is asked after a long sleep"},
	{"backoff", "a late reset is tried every minute"},
	{"retry", "a late reset is not tried again"},
	{"count", "a task goes on without end"},
	{"far", "nobody is asked about a wait of days"},
	{"money", "credits are used without a word"},
	{"line", "what was cut off has to wait behind what is new"},
	{"whole", "a model's own limit is all that its tasks look at"},
	{"first", "nobody looks before the first start"},
	{"hang", "looks and tries can take for ever"},
	{"number", "a message about an old turn counts for the new one"},
	{"again", "a report that may have arrived does not say so"},
	{"reopen", "a new window goes on by itself"},
	{"together", "each task reports on its own"},
	{"known", "a task that failed at once is told to go on, not what to do"},
	{"text", "a task that goes on gets the whole task again"},
	{"pass", "the first try is not passed on when its task has to wait for its model"},
	{"old", "a question stays when a new time is known"},
	{"rounds", "a limit that always names a new time is tried for ever"},
	{"early", "nobody looks when a limit was lifted early"},
	{"clock", "only the clock on the wall counts"},
	{"post", "a report that fails or has no answer blocks all others"},
}

func main() {
	random := flag.Int("random", 0, "how many random worlds")
	from := flag.Int("from", 1, "the first of the random worlds")
	breaks := flag.Bool("break", false, "switch off one rule at a time")
	seed := flag.Uint64("seed", 0, "show one random world")
	off := flag.String("off", "", "the rule to switch off")
	flag.Parse()
	bad := 0
	switch {
	case *seed > 0:
		w := chanceLoud(*seed, *off)
		fmt.Println(strings.Join(w.log, "\n"))
		fmt.Println("wrong:", w.broken)
	case *breaks:
		bad = breakAll(os.Stdout, max(*random, 1000))
	case *random > 0:
		s := many(*from, *random, *off)
		fmt.Println(s)
		bad = s.bad
	default:
		for i, c := range cases {
			w := c.play(*off)
			fmt.Printf("%d. %s\n%s\n", i+1, c.name, c.about)
			fmt.Println("   " + strings.Join(w.log, "\n   "))
			if w.broken != "" {
				bad++
				fmt.Println("   WRONG:", w.broken)
			} else {
				fmt.Println("   as it should be")
			}
			fmt.Println()
		}
		fmt.Printf("%d cases, %d wrong\n", len(cases), bad)
	}
	if bad > 0 {
		os.Exit(1)
	}
}

type sum struct {
	runs, bad                      int
	tasks, starts, refused, report int64
	ends                           int64
	first                          string
}

func (s sum) String() string {
	out := fmt.Sprintf("%d random worlds, %d wrong\n%d tasks, %d starts, %d of them refused by a limit\n%d ends of tasks in %d reports", s.runs, s.bad, s.tasks, s.starts, s.refused, s.ends, s.report)
	if s.first != "" {
		out += "\nfirst: " + s.first
	}
	return out
}

// many plays random worlds on all processors.
func many(from, n int, off string) sum {
	var next atomic.Int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	s := sum{runs: n}
	low, end := int64(from+n), int64(from+n)
	next.Store(int64(from) - 1)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := next.Add(1); i < end; i = next.Add(1) {
				w := chance(uint64(i), off)
				mu.Lock()
				s.report += int64(w.reports)
				s.ends += int64(w.ends)
				s.refused += int64(w.refused)
				for _, t := range w.b.Tasks {
					s.tasks++
					s.starts += int64(t.Sent)
				}
				if w.broken != "" {
					if s.bad++; i < low {
						low, s.first = i, fmt.Sprintf("seed %d: %s", i, w.broken)
					}
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return s
}

// breakAll switches off one rule after the other. A simulation that notices
// nothing then would prove nothing.
func breakAll(out *os.File, n int) (missed int) {
	for _, s := range switches {
		found := []string{}
		for i, c := range cases {
			if w := c.play(s[0]); w.broken != "" {
				found = append(found, fmt.Sprint(i+1))
			}
		}
		r := many(1, n, s[0])
		if len(found) == 0 && r.bad == 0 {
			missed++
		}
		fmt.Fprintf(out, "%-9s %s\n          wrong in cases %s, and in %d of %d random worlds. %s\n", s[0], s[1], strings.Join(found, " "), r.bad, n, r.first)
	}
	fmt.Fprintf(out, "%d rules switched off, %d of them unnoticed\n", len(switches), missed)
	return missed
}
