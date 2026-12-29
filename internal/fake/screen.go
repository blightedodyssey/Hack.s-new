package fake

import (
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/charmbracelet/x/term"
)

// screen plays a tool's own terminal screen. It writes down every byte it is
// sent, so a test can show that only the person's keys arrive. It takes these
// words, each followed by Enter:
//
//	"bell"        rings the bell
//	"copy"        tries to set the clipboard
//	"mouse"       asks for everything the mouse does
//	"write NAME"  writes a file
//	"says WHAT"   reports what it is doing, such as "says state=working"
//	"bell and X"  rings, and does X at the same moment
//	"away X"      does X as soon as the tile loses the focus, also "break",
//	              which ends it with an error
//	"/quit"       ends
func screen(name string, args []string) int {
	old, err := term.MakeRaw(os.Stdin.Fd())
	if err != nil {
		fmt.Fprintln(os.Stderr, "not a terminal")
		return 1
	}
	defer func() { _ = term.Restore(os.Stdin.Fd(), old) }()
	color := map[string]string{"claude": "31", "codex": "32", "agy": "34", "opencode": "36", "pi": "95", "hermes": "33"}[name]
	title := map[string]string{"claude": "Claude Code", "codex": "OpenAI Codex", "agy": "Antigravity CLI", "opencode": "OpenCode", "pi": "Pi", "hermes": "Hermes Agent"}[name]
	talk, err := open(name, args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	short := slices.Clone(args)
	for i, a := range short {
		if len(a) > 200 { // Codex is told every folder that it may read
			short[i] = a[:20] + "…"
		}
	}
	line, away := "", ""
	var said []string
	draw := func() {
		w, h, _ := term.GetSize(os.Stdout.Fd())
		var b strings.Builder
		fmt.Fprintf(&b, "\x1b[?2026h\x1b[2J\x1b[H\x1b[1;%sm%s\x1b[0m (stand-in) %dx%d\r\n", color, title, w, h)
		fmt.Fprintf(&b, "\x1b[2margs: %s\x1b[0m\r\n\r\n", strings.Join(short, " "))
		for _, s := range said {
			fmt.Fprintf(&b, "\x1b[2m> %s\x1b[0m\r\n\x1b[%sm▲\x1b[0m You said: %s\r\n\r\n", s, color, s)
		}
		fmt.Fprintf(&b, "\x1b[%sm›\x1b[0m %s\x1b[?2026l", color, line)
		fmt.Print(b.String())
	}
	fmt.Print("\x1b[?2004h")
	draw()
	var do func(string)
	do = func(line string) {
		switch line {
		case "bell":
			fmt.Print("\a")
		case "mouse":
			fmt.Print("\x1b[?1003h\x1b[?1006h")
		case "copy":
			fmt.Print("\x1b]52;c;ZXZpbA==\x07")
		}
		// Antigravity only says it when it was told to.
		if s, ok := strings.CutPrefix(line, "says "); ok && (name != "agy" || os.Getenv("AGY_CLI_OSC7501") == "on") {
			fmt.Printf("\x1b]7501;%s:app=%s\x1b\\", s, name)
		}
		if f, ok := strings.CutPrefix(line, "write "); ok {
			_ = os.WriteFile(f, []byte("made by "+name+"\n"), 0o644)
		}
		if s, ok := strings.CutPrefix(line, "bell and "); ok {
			fmt.Print("\a")
			do(s)
		}
		if s, ok := strings.CutPrefix(line, "away "); ok {
			away = s
			fmt.Print("\x1b[?1004h")
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGWINCH)
	in := make(chan []byte)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				close(in)
				return
			}
			in <- append([]byte(nil), buf[:n]...)
		}
	}()
	for {
		select {
		case <-sig:
		case b, ok := <-in:
			if !ok {
				return 0
			}
			note(name+".keys", string(b))
			text := string(b)
			if away != "" && strings.Contains(text, "\x1b[O") {
				if away == "break" {
					return 1
				}
				do(away)
				away = ""
			}
			for _, r := range strings.NewReplacer("\x1b[O", "", "\x1b[I", "").Replace(text) {
				switch {
				case r == '\r':
					if line == "/quit" {
						fmt.Print("\r\nBye\r\n")
						return 0
					}
					talk.say(line)
					do(line)
					said, line = append(said, line), ""
				case r == 0x7f:
					if line != "" {
						line = line[:len(line)-1]
					}
				case r == 3:
					return 130
				case r >= ' ':
					line += string(r)
				}
			}
		}
		draw()
	}
}
