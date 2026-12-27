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
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/provider"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/ui"
)

const usage = `%[1]s shows Claude, ChatGPT and Antigravity side by side.

  %[1]s [folder]              open the tiles in a folder (default: this one)
  %[1]s claude [folder]       open one agent; also chatgpt, antigravity
  %[1]s resume [id]           open the last session of this folder, or a given one
  %[1]s sessions              list saved sessions

  %[1]s login [agent]         sign in with the agent's own tool
  %[1]s logout <agent>        sign out with the agent's own tool
  %[1]s status                show which agents are installed and signed in

  %[1]s clean                 remove copies of projects that are left over
  %[1]s setup                 add %[1]s to the Omarchy menu and a shortcut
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
	cfg, err := config.Load(config.Path(), agents.Rules())
	if err != nil {
		return err
	}
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	switch first {
	case "help", "-h", "--help":
		fmt.Printf(usage, brand.Name, config.Short(config.Path()))
		return nil
	case "version", "-v", "--version":
		fmt.Println(brand.Name, brand.Version)
		return nil
	case "login", "logout":
		return sign(cfg, first, args[1:])
	case "status":
		return status(cfg)
	case "sessions":
		return sessions()
	case "resume":
		return resume(cfg, args[1:])
	case "clean":
		return clean(os.Stdin, os.Stdout)
	case "setup":
		return setup(os.Stdin, os.Stdout)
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
	return open(cfg, dir, keys, nil)
}

// open runs the window. An empty dir means the current folder, or a choice
// when that is the home folder or the top of the disk.
func open(cfg config.Config, dir string, keys []string, s *session.Session) error {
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
	o := ui.Options{Dir: dir, Config: cfg, Theme: theme.Warm(), Session: s}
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
	p := tea.NewProgram(app)
	// Closing the terminal window sends SIGHUP. End the agents and save.
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	go func() {
		<-hup
		p.Quit()
	}()
	_, err = p.Run()
	for _, line := range app.Close() {
		fmt.Println(line)
	}
	if errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	return err
}

func resume(cfg config.Config, args []string) error {
	var s *session.Session
	if len(args) > 0 {
		var err error
		if s, err = session.Load(args[0]); err != nil {
			return fmt.Errorf("the session %s can't be opened: %w", args[0], err)
		}
	} else {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		if s = session.Latest(dir); s == nil {
			return fmt.Errorf("there is no saved session for this folder; %s sessions lists the others", brand.Name)
		}
	}
	if fi, err := os.Stat(s.Dir); err != nil || !fi.IsDir() {
		return fmt.Errorf("the folder of this session is gone: %s", s.Dir)
	}
	var keys []string
	for _, t := range s.Tiles {
		keys = append(keys, t.Provider)
	}
	return open(cfg, s.Dir, keys, s)
}

func sessions() error {
	list := session.List()
	if len(list) == 0 {
		fmt.Println("No saved sessions.")
		return nil
	}
	for _, s := range list {
		fmt.Printf("%s  %s  %s  %s\n", s.ID, s.Updated.Format("2 Jan 15:04"), config.Short(s.Dir), s.Title)
	}
	return nil
}

func command(cfg config.Config, ag agents.Agent, args []string) *exec.Cmd {
	cmd := exec.Command(config.Expand(cfg.Tools[ag.Key].Command), args...)
	cmd.Env, _ = provider.Env(cfg.UseAPIKeys)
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
	for _, ag := range todo {
		do := ag.Login
		if what == "logout" {
			do = ag.Logout
		}
		if do == nil {
			fmt.Printf("%s: %s only does this inside its own CLI. Open %s %s and do it there.\n", ag.Name, ag.Command, brand.Name, ag.Key)
			continue
		}
		if _, err := exec.LookPath(config.Expand(cfg.Tools[ag.Key].Command)); err != nil {
			fmt.Printf("%s: not installed. %s\n", ag.Name, ag.Missing)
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
			return fmt.Errorf("%s did not finish: %w", ag.Command, err)
		}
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
