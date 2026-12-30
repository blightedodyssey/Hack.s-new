// Command soak runs Border-line for a long time, or with a lot to do, and measures
// what that takes: memory, processor time, open files, threads, and programs
// that are still there afterwards. Like tools/shot it uses stand-ins for the
// official tools, so it needs no account. It is a developer tool.
//
//	go run ./tools/soak -out /tmp/soak idle
//	go run ./tools/soak -out /tmp/soak -for 5m busy
//	go run ./tools/soak -out /tmp/soak -n 500 messages
//
// Run it inside the source folder, because it builds Border-line and the stand-ins.
// It makes a home folder and a project of its own in the folder for temporary
// files, and deletes both at the end, also after Ctrl+C. A program counts as left
// behind when it still runs five seconds after Border-line has closed.
//
// The cases:
//
//	idle      three tiles, and nobody does anything (1h)
//	busy      three tiles that write without a pause (30m)
//	messages  many messages in one conversation (500), and then opening that
//	          session again, five times
//	resize    a window that keeps changing its size (5m), with 100 messages in
//	          one tile and a full history of 5000 lines in another
//	large     a project with many files (100000)
//	typing    how long a key takes until it is on the screen (100 keys each time),
//	          with nobody at work and with one, two and three agents that write
//	orchestra the orchestrator's window and its service: how long it takes to
//	          come up, a key in the lead's tile (100 keys each time), and what the
//	          lead and two helpers take while the helpers work (2m)
//
// For each it writes CASE.csv with a row for every look at every program, a
// few rows for each case into summary.csv, and CASE.log with what happened when.
// With -profile it builds a Border-line that also writes down where its memory and
// its time go. The program in the repository has nothing for that.
package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

type options struct {
	out      string
	length   time.Duration // 0: what suits the case
	n        int           // the same
	every    time.Duration
	w, h     int
	profile  bool
	program  string
	size     int
	word     time.Duration
	longRest time.Duration
	copied   string        // the project to work in a copy of
	look     time.Duration // of a profile of the processor
}

var cases = []struct {
	name string
	run  func(*bench) error
}{
	{"idle", idle}, {"busy", busy}, {"messages", messages}, {"resize", resize}, {"large", large}, {"typing", typing}, {"orchestra", orchestra},
}

func main() {
	if writes() {
		writeOn() // as the stand-in of a tool that never pauses
		return
	}
	var o options
	flag.StringVar(&o.out, "out", ".", "folder for the results")
	flag.DurationVar(&o.length, "for", 0, "how long idle, busy and resize take")
	flag.IntVar(&o.n, "n", 0, "how many messages, files for large, or keys for typing")
	flag.DurationVar(&o.every, "every", 0, "time between two looks (default: a 1000th of the run, 200ms to 5s)")
	flag.IntVar(&o.w, "w", 200, "columns")
	flag.IntVar(&o.h, "h", 50, "rows")
	flag.DurationVar(&o.word, "word", 0, "pause of the stand-ins after each word (default: 1ms, much faster than a real model, and 20ms for typing)")
	flag.IntVar(&o.size, "size", 1000, "characters in each message")
	flag.DurationVar(&o.longRest, "rest", 30*time.Second, "how long to look on when the work is done")
	flag.BoolVar(&o.profile, "profile", false, "also write profiles of memory and time")
	flag.DurationVar(&o.look, "profile-for", 10*time.Second, "how long each profile of the processor takes")
	flag.StringVar(&o.copied, "project", "", "for typing: a git repository to work in a copy of")
	flag.StringVar(&o.program, "borderline", "", "a Border-line to measure, instead of building one")
	flag.Parse()
	if err := soak(o, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "soak:", err)
		os.Exit(1)
	}
}

func soak(o options, names []string) error {
	var all []string
	for _, c := range cases {
		all = append(all, c.name)
	}
	if len(names) == 0 {
		return fmt.Errorf("name one or more of these: %s", strings.Join(all, ", "))
	}
	for _, n := range names {
		if !slices.Contains(all, n) {
			return fmt.Errorf("there is no case %q, only %s", n, strings.Join(all, ", "))
		}
	}
	if err := os.MkdirAll(o.out, 0o755); err != nil {
		return err
	}
	bin, err := build(o)
	if bin != "" {
		defer os.RemoveAll(bin)
	}
	if err != nil {
		return err
	}
	for _, n := range names {
		i := slices.Index(all, n)
		if err := one(o, bin, n, cases[i].run); err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
	}
	return nil
}
