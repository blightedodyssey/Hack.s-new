package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// look is what one program, or several of one kind, took at one moment.
type look struct {
	at           float64 // seconds since the first look
	stage, who   string
	n            int     // how many programs
	rss, anon    float64 // MB in memory, and the part of it that is not a file
	peak         float64 // the most that a program of this kind ever had, in MB
	cpu          float64 // seconds of processor time so far
	children     float64 // the same for programs it started that have ended
	fds, threads int
	drew         float64 // MB written to the terminal so far, only for Border-line
}

// meter looks at every program that has the mark in its environment.
type meter struct {
	mark []byte
	drew *atomic.Int64
	path string

	mu    sync.Mutex
	pid   int // Border-line, or 0
	now   string
	first time.Time
	looks []look
	stop  chan struct{}
	ended sync.WaitGroup
}

func newMeter(mark, path string, drew *atomic.Int64) *meter {
	return &meter{mark: []byte(mark + "\x00"), path: path, drew: drew, now: "start", stop: make(chan struct{})}
}

func (m *meter) start(every time.Duration) {
	m.first = time.Now()
	m.ended.Go(func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-m.stop:
				return
			case <-t.C:
				m.look()
			}
		}
	})
}

func (m *meter) stage(s string) { m.mu.Lock(); m.now = s; m.mu.Unlock() }

// end asks Border-line to end.
func (m *meter) end() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pid != 0 {
		_ = syscall.Kill(m.pid, syscall.SIGTERM)
	}
}

// closing is the stage in which the window of the present one closes.
func (m *meter) closing()      { m.mu.Lock(); m.now += "-quit"; m.mu.Unlock() }
func (m *meter) watch(pid int) { m.mu.Lock(); m.pid = pid; m.mu.Unlock() }
func (m *meter) unwatch()      { m.watch(0) }

func (m *meter) look() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pid == 0 {
		return
	}
	at := time.Since(m.first).Seconds()
	kinds := map[string]*look{}
	all := marked(m.mark)
	// The orchestrator's window runs in a service, which starts the agents.
	windows := []int{m.pid}
	for _, p := range all {
		if p.name == "borderline" && strings.HasSuffix(p.line, " service") {
			windows = append(windows, p.pid)
		}
	}
	for _, p := range all {
		who := "other" // git, and what an agent started
		switch {
		case p.pid == m.pid:
			who = "borderline"
		case p.pid != windows[0] && slices.Contains(windows, p.pid):
			who = "service"
		case slices.Contains(windows, p.parent) && slices.Contains([]string{"claude", "codex", "agy"}, p.name):
			who = p.name
		}
		l, ok := read(p.pid)
		if !ok {
			continue // it has just ended
		}
		k := kinds[who]
		if k == nil {
			k = &look{at: at, stage: m.now, who: who}
			kinds[who] = k
		}
		k.n++
		k.rss += l.rss
		k.anon += l.anon
		k.peak = max(k.peak, l.peak)
		k.cpu += l.cpu
		k.children += l.children
		k.fds += l.fds
		k.threads += l.threads
	}
	for _, k := range kinds {
		if k.who == "borderline" {
			k.drew = float64(m.drew.Load()) / (1 << 20)
		}
		m.looks = append(m.looks, *k)
	}
}

type program struct {
	pid, parent int
	name, line  string
}

// marked finds the programs that have a text in their environment.
func marked(mark []byte) []program {
	var out []program
	all, _ := filepath.Glob("/proc/[0-9]*/environ")
	for _, p := range all {
		b, err := os.ReadFile(p)
		if err != nil || !bytes.Contains(b, mark) {
			continue
		}
		dir := filepath.Dir(p)
		pid, _ := strconv.Atoi(filepath.Base(dir))
		name, _ := os.ReadFile(filepath.Join(dir, "comm"))
		line, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		parent := 0
		if s := stat(dir); len(s) > 1 {
			parent, _ = strconv.Atoi(string(s[1]))
		}
		out = append(out, program{pid, parent, strings.TrimSpace(string(name)), strings.TrimSpace(strings.ReplaceAll(string(line), "\x00", " "))})
	}
	return out
}

// left gives programs five seconds to end, and returns those that don't.
func (m *meter) left() []program {
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if p := marked(m.mark); len(p) == 0 || time.Now().After(end) {
			return p
		}
	}
}

// stat is what Linux says about a program after its name, which comes second and
// can hold spaces. So the first is its state, and the second its parent.
func stat(dir string) [][]byte {
	b, _ := os.ReadFile(filepath.Join(dir, "stat"))
	return bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:])
}

const ticks = 100 // USER_HZ, the same on every Linux that Go runs on

// read looks at one program. It is false when that has ended.
func read(pid int) (look, bool) {
	dir := fmt.Sprintf("/proc/%d/", pid)
	var l look
	f, err := os.Open(dir + "status")
	if err != nil {
		return l, false
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		k, v, _ := strings.Cut(sc.Text(), ":")
		n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(v, "kB")))
		switch k {
		case "VmRSS":
			l.rss = float64(n) / 1024
		case "RssAnon":
			l.anon = float64(n) / 1024
		case "VmHWM":
			l.peak = float64(n) / 1024
		case "Threads":
			l.threads = n
		}
	}
	s := stat(dir)
	if len(s) < 15 {
		return l, false
	}
	sum := func(i, j int) float64 {
		a, _ := strconv.Atoi(string(s[i]))
		b, _ := strconv.Atoi(string(s[j]))
		return float64(a+b) / ticks
	}
	l.cpu, l.children = sum(11, 12), sum(13, 14)
	fds, _ := os.ReadDir(dir + "fd")
	l.fds = len(fds)
	return l, true
}

// close writes the looks down.
func (m *meter) close() error {
	close(m.stop)
	m.ended.Wait()
	f, err := os.Create(m.path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	_ = w.Write([]string{"seconds", "stage", "who", "programs", "rss_mb", "anon_mb", "peak_mb", "cpu_s", "ended_children_cpu_s", "open_files", "threads", "drawn_mb"})
	for _, l := range m.looks {
		_ = w.Write([]string{dec(l.at), l.stage, l.who, strconv.Itoa(l.n), dec(l.rss), dec(l.anon), dec(l.peak), fmt.Sprintf("%.2f", l.cpu), fmt.Sprintf("%.2f", l.children), strconv.Itoa(l.fds), strconv.Itoa(l.threads), dec(l.drew)})
	}
	w.Flush()
	return errors.Join(w.Error(), f.Close())
}

func dec(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) }

// window is what a part of a run was like.
type window struct {
	rss, cpu     float64 // MB, and percent of one processor
	fds, threads int
	programs     int
}

// part sums up one twentieth of the looks, at least three. The middle value of
// each stands for all, because Go's memory goes up and down between two of its
// collections.
func part(l []look, at float64) window {
	n := min(len(l), max(3, len(l)/20))
	from := int(at * float64(len(l)-n))
	l = l[from : from+n]
	mid := func(of func(look) float64) float64 {
		var v []float64
		for _, x := range l {
			v = append(v, of(x))
		}
		slices.Sort(v)
		return v[len(v)/2]
	}
	w := window{
		rss: mid(func(x look) float64 { return x.rss }), fds: int(mid(func(x look) float64 { return float64(x.fds) })),
		threads: int(mid(func(x look) float64 { return float64(x.threads) })), programs: int(mid(func(x look) float64 { return float64(x.n) })),
	}
	w.cpu = percent(l)
	return w
}

// percent is how much of one processor was used. A program that ends takes its
// time out of the sum, so only what is added counts.
func percent(l []look) float64 {
	used, span := 0.0, l[len(l)-1].at-l[0].at
	for i := 1; i < len(l); i++ {
		used += max(0, l[i].cpu-l[i-1].cpu)
	}
	if span <= 0 {
		return 0
	}
	return 100 * used / span
}

// rows sums up every stage and kind of program: at its start, in its middle and
// at its end.
func rows(name string, looks []look, left int) [][]string {
	type key struct{ stage, who string }
	var order []key
	by := map[key][]look{}
	for _, l := range looks {
		k := key{l.stage, l.who}
		if by[k] == nil {
			order = append(order, k)
		}
		by[k] = append(by[k], l)
	}
	stages := map[string]int{}
	for _, k := range order {
		if _, ok := stages[k.stage]; !ok {
			stages[k.stage] = len(stages)
		}
	}
	rank := func(who string) int {
		return slices.Index([]string{"borderline", "service", "claude", "codex", "agy", "other"}, who)
	}
	slices.SortStableFunc(order, func(a, b key) int {
		return cmp.Or(cmp.Compare(stages[a.stage], stages[b.stage]), cmp.Compare(rank(a.who), rank(b.who)))
	})
	var out [][]string
	for _, k := range order {
		l := by[k]
		a, b, c := part(l, 0), part(l, 0.5), part(l, 1)
		most := 0.0
		for _, x := range l {
			most = max(most, x.rss)
		}
		r := []string{name, k.stage, k.who, dec(l[len(l)-1].at - l[0].at), strconv.Itoa(len(l)), dec(a.rss), dec(b.rss), dec(c.rss), dec(most), dec(a.cpu), dec(b.cpu), dec(c.cpu), dec(percent(l)), dec(max(0, l[len(l)-1].children-l[0].children))}
		for _, v := range []int{a.fds, b.fds, c.fds, a.threads, b.threads, c.threads, a.programs, b.programs, c.programs, left} {
			r = append(r, strconv.Itoa(v))
		}
		out = append(out, r)
	}
	return out
}

var head = []string{
	"case", "stage", "who", "seconds", "looks", "rss_mb_start", "rss_mb_middle", "rss_mb_end", "rss_mb_most",
	"cpu_percent_start", "cpu_percent_middle", "cpu_percent_end", "cpu_percent_whole", "ended_children_cpu_s", "files_start", "files_middle", "files_end",
	"threads_start", "threads_middle", "threads_end", "programs_start", "programs_middle", "programs_end", "left_behind",
}

// summarize adds the rows of a case to a file that can hold those of others.
func summarize(path, name string, m *meter, left int) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	if fi, err := f.Stat(); err == nil && fi.Size() == 0 {
		_ = w.Write(head)
	}
	_ = w.WriteAll(rows(name, m.looks, left))
	return errors.Join(w.Error(), f.Close())
}
