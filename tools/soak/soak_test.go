package main

import (
	"encoding/csv"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if writes() { // then this is the third tile of one of the cases
		writeOn()
		return
	}
	os.Exit(m.Run())
}

// What Linux says about this very program has to come out right.
func TestRead(t *testing.T) {
	big := make([]byte, 64<<20)
	for i := range big {
		big[i] = 1
	}
	files := []*os.File{}
	own := worked(t)
	before, ok := read(os.Getpid())
	if !ok {
		t.Fatal("this program is not there")
	}
	for range 10 {
		f, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	for worked(t) < own+300*time.Millisecond { // however long that takes here
	}
	after, _ := read(os.Getpid())
	if before.rss < 64 || before.anon < 64 || before.peak < before.rss-1 || before.threads < 2 {
		t.Errorf("too little for a program with 64 MB: %+v", before)
	}
	if n := after.fds - before.fds; n != len(files) {
		t.Errorf("%d more open files, but there are %d", n, len(files))
	}
	if d := after.cpu - before.cpu; d < 0.25 {
		t.Errorf("only %.2fs of work, but it was 0.3s", d)
	}
	if big[len(big)-1] != 1 {
		t.Error("the memory is gone")
	}
	for _, f := range files {
		f.Close()
	}
	if _, ok := read(1 << 30); ok {
		t.Error("found a program that can't be there")
	}
}

// worked is the processor time that this program has used, asked in another way.
func worked(t *testing.T) time.Duration {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

// A program that is left behind has to be found, or "none" means nothing.
func TestLeft(t *testing.T) {
	mark := "BORDERLINE_SOAK=" + t.TempDir()
	m := newMeter(mark, "", nil)
	if p := marked(m.mark); len(p) != 0 {
		t.Fatalf("found %v before there was any", p)
	}
	cmd := exec.Command("sleep", "3600")
	cmd.Env = append(os.Environ(), mark)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := m.left()
	if len(p) != 1 || p[0].pid != cmd.Process.Pid || p[0].parent != os.Getpid() || p[0].name != "sleep" || p[0].line != "sleep 3600" {
		t.Errorf("found %v, not the one with the number %d", p, cmd.Process.Pid)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if p := m.left(); len(p) != 0 {
		t.Errorf("found %v after it was gone", p)
	}
}

// 100 looks at a program that grows by 1 MB and works for half of the time.
func TestRows(t *testing.T) {
	var looks []look
	for i := range 100 {
		looks = append(looks, look{at: float64(i), stage: "run", who: "other", n: 1, rss: 1},
			look{at: float64(i), stage: "run", who: "borderline", n: 1, rss: float64(i), cpu: float64(i) / 2, children: 3, fds: 7, threads: 9})
	}
	got := rows("x", looks, 2)
	want := "x run borderline 99.0 100 2.0 49.0 97.0 99.0 50.0 50.0 50.0 50.0 0.0 7 7 7 9 9 9 1 1 1 2"
	if len(got) != 2 || strings.Join(got[0], " ") != want {
		t.Errorf("got  %v\nwant %s", got, want)
	}
	if len(got[0]) != len(head) {
		t.Errorf("%d columns with %d names", len(got[0]), len(head))
	}
	// A program that ends takes its time with it. That is no work undone.
	if p := percent([]look{{at: 0, cpu: 5}, {at: 1, cpu: 1}, {at: 2, cpu: 2}}); p != 50 {
		t.Errorf("%v%% of a processor, not 50", p)
	}
}

// Every case, made short. What it measures is not looked at here, because it
// depends on the computer.
func TestCases(t *testing.T) {
	out := t.TempDir()
	o := options{out: out, length: 2 * time.Second, n: 5, w: 160, h: 45, size: 200, longRest: 600 * time.Millisecond, profile: true, look: 300 * time.Millisecond}
	if err := soak(o, []string{"nothing"}); err == nil {
		t.Error("took a case that is not there")
	}
	var names []string
	for _, c := range cases {
		names = append(names, c.name)
	}
	for _, n := range names {
		t.Run(n, func(t *testing.T) {
			t.Parallel()
			o := o
			o.out = filepath.Join(out, n)
			if err := soak(o, []string{n}); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(filepath.Join(o.out, "summary.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			all, err := csv.NewReader(f).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			run := slices.IndexFunc(all, func(r []string) bool { return r[1] == "run" && r[2] == "borderline" })
			if run < 0 {
				t.Fatalf("nothing about Border-line: %v", all)
			}
			at := func(name string) float64 {
				v, _ := strconv.ParseFloat(all[run][slices.Index(head, name)], 64)
				return v
			}
			if at("rss_mb_end") < 5 || at("files_end") < 5 || at("threads_end") < 2 || at("programs_end") != 1 {
				t.Errorf("that can't be Border-line: %v", all[run])
			}
			if n == "orchestra" && !slices.ContainsFunc(all, func(r []string) bool { return r[1] == "run" && r[2] == "service" }) {
				t.Errorf("nothing about the service: %v", all)
			}
			if at("left_behind") != 0 {
				t.Errorf("%v programs were left behind", at("left_behind"))
			}
			for _, kind := range []string{"heap", "cpu", "stats", "goroutines"} {
				if files, _ := filepath.Glob(filepath.Join(o.out, n+"-*."+kind)); len(files) == 0 {
					t.Errorf("no profile: %s", kind)
				}
			}
		})
	}
}
