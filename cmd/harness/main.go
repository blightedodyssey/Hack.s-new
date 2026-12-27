// Command harness shows Claude, ChatGPT and Antigravity side by side in one
// terminal window, each running through its own official tool.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/ui"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

const usage = `%[1]s shows Claude, ChatGPT and Antigravity side by side.

  %[1]s [folder]              open the tiles in a folder (default: this one)
                              In a git project each agent gets its own copy
  %[1]s claude [folder]       open one agent; also chatgpt, antigravity
                              It works directly in the folder, without a copy
  %[1]s resume [id] [folder]  open the last session of this folder, or a given
                              one, with the folder if you moved the project
  %[1]s sessions              list saved sessions

  %[1]s login [agent]         sign in with the agent's own tool
  %[1]s logout <agent>        sign out with the agent's own tool
  %[1]s status                show which agents are installed and signed in

  %[1]s clean                 remove copies of projects that are left over,
                              after asking about each one that holds work
  %[1]s setup                 add %[1]s to the Omarchy menu and a shortcut
  %[1]s setup --undo          take both out again
  %[1]s version

Settings: %[2]s
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, brand.Name+": "+err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	// These need no settings, so they work when the settings are broken.
	if first == "help" || slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		fmt.Printf(usage, brand.Name, config.Short(config.Path()))
		return nil
	}
	undo := slices.Equal(args, []string{"setup", "--undo"})
	switch first {
	case "version", "-v", "--version":
		fmt.Println(brand.Name, brand.Version)
		return nil
	case "sessions", "clean", "setup", "status":
		if len(args) > 1 && !undo {
			return fmt.Errorf("%s %s takes nothing after it, but got %q; see %s help", brand.Name, first, args[1], brand.Name)
		}
	}
	switch first {
	case "sessions":
		return sessions()
	case "clean":
		return clean(os.Stdin, os.Stdout)
	case "setup":
		if undo {
			return undoSetup(os.Stdin, os.Stdout)
		}
		return setup(os.Stdin, os.Stdout)
	}
	cfg, err := config.Load(config.Path(), agents.Rules())
	if err != nil {
		return err
	}
	switch first {
	case "login", "logout":
		return sign(cfg, first, args[1:])
	case "status":
		return status(cfg)
	case "resume":
		return resume(cfg, args[1:])
	}
	if strings.HasPrefix(first, "-") {
		return fmt.Errorf("there is no option %s; see %s help", first, brand.Name)
	}
	keys := cfg.Tiles
	if ag, ok := agents.Find(first); ok {
		keys, args = []string{ag.Key}, args[1:]
	}
	if len(args) > 1 {
		return fmt.Errorf("one folder at a time; see %s help", brand.Name)
	}
	dir := ""
	if len(args) == 1 {
		dir = args[0]
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			return fmt.Errorf("%s is not a folder or a command; see %s help", dir, brand.Name)
		}
	}
	return open(cfg, dir, keys, nil, nil)
}

// open runs the window. An empty dir means the current folder, or a choice
// when that is the home folder or the top of the disk.
func open(cfg config.Config, dir string, keys []string, s *session.Session, held *session.Held) error {
	defer held.Release()
	if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return errors.New("this needs a terminal")
	}
	asked := dir != ""
	if dir == "" {
		dir = "."
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	if !asked && (dir == home || dir == "/") {
		dir = ""
	}
	o := ui.Options{Dir: dir, Config: cfg, Theme: theme.Warm(), Session: s, Held: held}
	if cfg.Theme == "omarchy" {
		t, ok := theme.Omarchy(theme.OmarchyPath())
		if ok {
			o.Theme = t
		} else {
			o.Notices = append(o.Notices, "The Omarchy theme could not be read, so this is the built-in one.")
		}
	}
	for _, k := range keys {
		if ag, ok := agents.Find(k); ok {
			o.Agents = append(o.Agents, ag)
		}
	}
	if len(o.Agents) == 0 {
		return errors.New("this session has no agents that are known here")
	}
	app, err := ui.New(o)
	if err != nil {
		return err
	}
	// Signals come from outside, for example when the terminal is closed. They
	// end the window like quitting does, and while it saves and tidies up they
	// must not cut that short. Ctrl+C is a key press in the window. It only
	// comes as a signal while a sign-in has the terminal, and is meant for that.
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)
	p := tea.NewProgram(app, tea.WithoutSignalHandler())
	closing := make(chan struct{})
	go func() {
		pressed := 0
		for sig := range signals {
			select {
			case <-closing:
				if sig == syscall.SIGINT {
					if pressed++; pressed == 3 {
						// Copies are only removed after a look at each, so
						// leaving now loses no work.
						app.Abandon()
						os.Exit(1)
					}
				}
			default:
				if sig != syscall.SIGINT {
					p.Quit()
				}
			}
		}
	}()
	_, err = p.Run()
	close(closing)
	fmt.Print("Saving and tidying up… ")
	lines := app.Close()
	fmt.Print("\r\x1b[K")
	for _, line := range lines {
		fmt.Println(line)
	}
	return err
}

// resume opens a saved session: the last one of this folder, or one by its
// id. A second folder says where the project is now, if it was moved.
func resume(cfg config.Config, args []string) error {
	if len(args) > 2 {
		return fmt.Errorf("%s resume takes a session id and a folder; see %s help", brand.Name, brand.Name)
	}
	id := ""
	if len(args) > 0 {
		id = args[0]
	} else {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		last := session.Latest(dir)
		if last == nil {
			return fmt.Errorf("there is no saved session for this folder; %s sessions lists the others", brand.Name)
		}
		id = last.ID
	}
	if _, err := session.Load(id); err != nil {
		return fmt.Errorf("the session %s can't be opened: %w", id, err)
	}
	held, err := session.Lock(id)
	if errors.Is(err, session.ErrOpen) {
		return fmt.Errorf("the session %s is open in another window; %s sessions lists the others", id, brand.Name)
	}
	if err != nil {
		return err
	}
	// Only now nobody else can change it any more.
	s, err := session.Load(id)
	if err == nil && len(args) == 2 {
		err = moved(s, args[1])
	}
	if err != nil {
		held.Release()
		return err
	}
	if !isDir(s.Dir) {
		held.Release()
		return gone(s)
	}
	var keys []string
	for _, t := range s.Tiles {
		keys = append(keys, t.Provider)
	}
	return open(cfg, s.Dir, keys, s, held)
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// moved points a session at the new place of its project.
func moved(s *session.Session, dir string) error {
	dir, err := filepath.Abs(dir)
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return err
	}
	if !isDir(dir) {
		return fmt.Errorf("%s is not a folder", dir)
	}
	if dir == s.Dir {
		return nil
	}
	if isDir(s.Dir) {
		return fmt.Errorf("the folder of this session is still there, so open it without another one: %s", config.Short(s.Dir))
	}
	for i, t := range s.Tiles {
		if t.Tree == nil {
			continue
		}
		root, err := worktree.Root(dir)
		if err != nil {
			return fmt.Errorf("the copies of this session don't belong to %s: %w", config.Short(dir), err)
		}
		at, err := t.Tree.Moved(root)
		if err != nil {
			return fmt.Errorf("the copy %s could not be joined to %s: %w", config.Short(t.Tree.Path), config.Short(root), err)
		}
		s.Tiles[i].Tree = &at
	}
	s.Dir = dir
	return s.Save()
}

// gone says what is left of a session whose project folder is not there.
func gone(s *session.Session) error {
	var b strings.Builder
	fmt.Fprintf(&b, "the folder of this session is gone: %s\nIf you moved it: %s resume %s <new folder>", s.Dir, brand.Name, s.ID)
	for _, t := range s.Tiles {
		if t.Tree != nil && t.Tree.Exists() {
			fmt.Fprintf(&b, "\nThe copy of %s is still here: %s", t.Provider, config.Short(t.Tree.Path))
		}
	}
	return errors.New(b.String())
}

func sessions() error {
	list, bad := session.List()
	for _, s := range list {
		open := ""
		if held, err := session.Lock(s.ID); errors.Is(err, session.ErrOpen) {
			open = "  (open)"
		} else {
			held.Release()
		}
		fmt.Printf("%s  %s  %s  %s%s\n", s.ID, s.Updated.Format("2 Jan 15:04"), config.Short(s.Dir), textsafe.Line(s.Title), open)
	}
	for _, b := range bad {
		fmt.Printf("Can't be read: %s\n  %v\n", config.Short(b.Path), b.Err)
	}
	if len(list)+len(bad) == 0 {
		fmt.Println("No saved sessions.")
	}
	return nil
}

func command(cfg config.Config, ag agents.Agent, args []string) *exec.Cmd {
	cmd := exec.Command(config.Expand(cfg.Tools[ag.Key].Command), args...)
	cmd.Env, _ = agents.Env(cfg.UseAPIKeys)
	return cmd
}

// sign runs an agent's own sign-in or sign-out. harness takes no part in it.
func sign(cfg config.Config, what string, args []string) error {
	var todo []agents.Agent
	switch {
	case len(args) == 1:
		ag, ok := agents.Find(args[0])
		if !ok {
			return fmt.Errorf("there is no agent called %s", args[0])
		}
		todo = []agents.Agent{ag}
	case len(args) == 0 && what == "login":
		todo = agents.All
	default:
		return fmt.Errorf("say which agent, such as: %s %s claude", brand.Name, what)
	}
	var failed []string
	for _, ag := range todo {
		do := ag.Login
		if what == "logout" {
			do = ag.Logout
		}
		tool := config.Expand(cfg.Tools[ag.Key].Command)
		if _, err := exec.LookPath(tool); err != nil {
			fmt.Printf("%s: not installed. %s\n", ag.Name, ag.Missing)
			continue
		}
		if do == nil {
			fmt.Printf("%s: %s only does this inside its own CLI. Open %s %s and do it there.\n", ag.Name, ag.Command, brand.Name, ag.Key)
			continue
		}
		if len(args) == 0 && signedIn(cfg, ag) {
			fmt.Printf("%s: already signed in.\n", ag.Name)
			continue
		}
		fmt.Printf("%s: opening its own %s.\n", ag.Name, map[string]string{"login": "sign-in", "logout": "sign-out"}[what])
		cmd := command(cfg, ag, do)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Printf("%s: %s did not finish: %v\n", ag.Name, ag.Command, err)
			failed = append(failed, ag.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("the %s did not work for %s", map[string]string{"login": "sign-in", "logout": "sign-out"}[what], strings.Join(failed, " and "))
	}
	return nil
}

func signedIn(cfg config.Config, ag agents.Agent) bool {
	cmd := command(cfg, ag, ag.Status)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	return ag.Status != nil && cmd.Run() == nil
}

func status(cfg config.Config) error {
	for _, ag := range agents.All {
		cmd := config.Expand(cfg.Tools[ag.Key].Command)
		path, err := exec.LookPath(cmd)
		say := ""
		switch {
		case err != nil:
			say = "not installed. " + ag.Missing
		case ag.Status == nil:
			say = "installed. Only its own CLI knows if you are signed in."
		case signedIn(cfg, ag):
			say = "signed in"
		default:
			say = fmt.Sprintf("signed out. Sign in with: %s login %s", brand.Name, ag.Key)
		}
		fmt.Printf("%-12s %s\n", ag.Name, say)
		if err == nil {
			fmt.Printf("%-12s %s\n", "", config.Short(path))
		}
	}
	return nil
}
