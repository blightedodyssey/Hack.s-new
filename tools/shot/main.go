// Command shot runs a program in a test terminal, follows a small script and
// saves pictures of the screen as SVG files. It is a developer tool.
//
//	shot -w 200 -h 50 -- 'wait:Claude Code' 'press:ctrl+]' 'press:z' 'shot:a.svg' -- borderline ~/code/my-app
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/blightedodyssey/hack.s/internal/e2e"
)

func main() {
	w := flag.Int("w", 200, "columns")
	h := flag.Int("h", 50, "rows")
	wait := flag.Duration("wait", 60*time.Second, "timeout for wait and gone steps")
	dump := flag.Bool("dump", false, "print the last screen as text")
	flag.Parse()
	if *wait <= 0 {
		fmt.Fprintln(os.Stderr, "-wait must be positive")
		os.Exit(2)
	}
	args := flag.Args()
	i := slices.Index(args, "--")
	if i < 0 || i == len(args)-1 {
		fmt.Fprintln(os.Stderr, "usage: shot [-w cols] [-h rows] [-wait duration] steps... -- command args...")
		os.Exit(2)
	}
	steps, argv := args[:i], args[i+1:]
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	s, err := e2e.Open(cmd, *w, *h)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := 0
	for _, st := range steps {
		if err := run(s, st, *wait); err != nil {
			fmt.Fprintf(os.Stderr, "step %q: %v\n", st, err)
			code = 1
			break
		}
	}
	if *dump {
		fmt.Println(s.Text())
	}
	s.Close()
	os.Exit(code)
}

func run(s *e2e.Screen, step string, waitTimeout time.Duration) error {
	k, v, _ := strings.Cut(step, ":")
	switch k {
	case "wait":
		return s.Wait(waitTimeout, v)
	case "gone":
		return s.Gone(waitTimeout, v)
	case "press":
		s.Press(strings.Fields(v)...)
	case "type":
		s.Type(v)
	case "paste":
		s.Paste(v)
	case "click":
		x, y, ok := s.Find(v)
		if !ok {
			return fmt.Errorf("%q is not on the screen", v)
		}
		s.Click(x, y)
	case "sleep":
		d, err := time.ParseDuration(v)
		if err != nil {
			return err
		}
		time.Sleep(d)
	case "size":
		a, b, _ := strings.Cut(v, "x")
		s.W, _ = strconv.Atoi(a)
		s.H, _ = strconv.Atoi(b)
		s.T.Resize(s.W, s.H)
	case "shot":
		return os.WriteFile(v, []byte(s.SVG()), 0o644)
	default:
		return fmt.Errorf("unknown step")
	}
	return nil
}
