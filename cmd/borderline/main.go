// Command borderline shows Claude Code, Codex and Antigravity side by side in
// one terminal window, each running through its own official tool. A tile can
// also run OpenCode, Pi or Hermes.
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
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/skills"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/theme"
	"github.com/blightedodyssey/hack.s/internal/ui"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

const usage = `%[3]s shows Claude Code, Codex and Antigravity side by side.

  %[1]s [folder]              open the tiles in a folder (default: this
                                   one). In a git project each agent gets a
                                   copy of its own
  %[1]s claude [folder]       open one agent; also codex, antigravity,
                                   opencode, pi, hermes. It works directly
                                   in the folder, without a copy, except
                                   Antigravity in its built-in view
  %[1]s orchestrator [agent] [folder]
                                   open the window of an agent that leads,
                                   Claude Code unless you name another. It
                                   runs in the background, so closing it
                                   stops nothing
  %[1]s service status        say what runs in the background
  %[1]s service stop          end it, and all its windows
  %[1]s resume [id [folder]]  open the last session of this folder, or a
                                   given one, with the folder if you moved the
                                   project
  %[1]s sessions              list saved sessions

  %[1]s login [agent]         sign in with the agent's own tool
  %[1]s logout <agent>        sign out with the agent's own tool
  %[1]s status                show what is installed, signed in and set
                                   up, and what to do about the rest

  %[1]s skills                list the skills all agents share
  %[1]s skills starter        add those that come with %[3]s
  %[1]s skills add <folder>   share a skill; skills remove <name>
  %[1]s mcp                   list the MCP servers all agents share
  %[1]s mcp add <name> -- <command>, or an https address
                                   share one in this project; mcp add alone
                                   names its options. Also mcp on, off, remove
                                   and login, with its name. add, on and off
                                   take --everywhere
  %[1]s mcp update            be asked again about Antigravity's settings

  %[1]s clean                 remove copies of projects that are left
                                   over, after asking about each one that holds
                                   work or can't be checked. Also ends programs
                                   that were left running
  %[1]s setup                 get ready step by step: sign in, add
                                   %[3]s to the Omarchy menu, set a
                                   shortcut, make a settings file. Asks before
                                   each step
  %[1]s setup --undo          take the menu entry and the shortcut out
                                   again
  %[1]s version

Settings: %[2]s
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		say(os.Stderr, "%s: %v\n", brand.Name, err)
		os.Exit(1)
	}
}

// block is text of more than one row.
type block string

// say prints to the terminal. Nothing else here does, because names of files
// and folders, and errors with them, can hold codes that a terminal acts on.
// What is put into the format is cleaned, and a string becomes a single row.
func say(out io.Writer, format string, args ...any) {
	for i, a := range args {
		switch a := a.(type) {
		case string:
			args[i] = textsafe.Line(a)
		case block:
			args[i] = textsafe.Clean(string(a))
		case error:
			args[i] = textsafe.Clean(a.Error())
		}
	}
	fmt.Fprintf(out, format, args...)
}

func run(args []string) error {
	first := ""
	if len(args) > 0 {
		first = args[0]
	}
	ours := args
	if i := slices.Index(args, "--"); i >= 0 {
		ours = args[:i] // the rest is another program's
	}
	// These need no settings, so they work when the settings are broken.
	if first == "help" || slices.Contains(ours, "--help") || slices.Contains(ours, "-h") {
		say(os.Stdout, usage, brand.Name, config.Short(config.Path()), brand.Title)
		return nil
	}
	undo := slices.Equal(args, []string{"setup", "--undo"})
	switch first {
	case "version", "-v", "--version":
		say(os.Stdout, "%s %s\n", brand.Name, brand.Version)
		return nil
	case "sessions", "clean", "setup", "status":
		if len(args) > 1 && !undo {
			return fmt.Errorf("%s %s takes nothing after it, but got %q; see %s help", brand.Name, first, args[1], brand.Name)
		}
	}
	if err := config.Home(); err != nil {
		return err
	}
	switch first {
	case "sessions":
		return sessions()
	case "clean":
		return clean(os.Stdin, os.Stdout)
	case "skills":
		return skill(args[1:], os.Stdin, os.Stdout)
	case "setup":
		if undo {
			return undoSetup(os.Stdin, os.Stdout)
		}
		return setup(os.Stdin, os.Stdout)
	case "status":
		status(os.Stdout)
		return nil
	case "service":
		return serviceCommand(args[1:], os.Stdin, os.Stdout)
	}
	cfg, err := config.Load(config.Path(), agents.Rules())
	if err != nil {
		return err
	}
	switch first {
	case "login", "logout":
		return sign(cfg, first, args[1:])
	case "resume":
		return resume(cfg, args[1:])
	case "orchestrator":
		return orchestrator(args[1:])
	case "mcp":
		return server(cfg, args[1:], os.Stdin, os.Stdout)
	}
	if strings.HasPrefix(first, "-") {
		return fmt.Errorf("there is no option %s; see %s help", first, brand.Name)
	}
	var keys []string // those of the settings, or of the last window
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
// when that is the home folder or the top of the disk. The notices are for the
// start of the window.
func open(cfg config.Config, dir string, keys []string, s *session.Session, held *session.Held, notices ...string) error {
	defer held.Release()
	if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return errors.New("this needs a terminal")
	}
	dir, err := folderOf(dir)
	if err != nil {
		return err
	}
	o, err := options(cfg, dir, keys, s, held, notices)
	if err != nil {
		return err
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
	p := tea.NewProgram(app, tea.WithoutSignalHandler(), tea.WithFPS(fps))
	closing := make(chan struct{})
	go func() {
		pressed := 0
		for sig := range signals {
			select {
			case <-closing:
				if sig == syscall.SIGINT {
					if pressed++; pressed == 3 {
						// Copies are only removed after a look at each, so
						// leaving now loses no work. But files on their way
						// into the person's folder have to arrive.
						app.Abandon()
						worktree.Finish()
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
	say(os.Stdout, "Saving and tidying up… Ctrl+C three times leaves at once. ")
	lines := app.Close()
	say(os.Stdout, "\r\x1b[K")
	for _, line := range lines {
		say(os.Stdout, "%s\n", line)
	}
	return err
}

// folderOf is the folder that a window opens: dir, or the current one when dir
// is empty. It is "" when the window has to ask which one.
func folderOf(dir string) (string, error) {
	asked := dir != ""
	if dir == "" {
		dir = "."
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return "", err
	}
	home, _ := os.UserHomeDir()
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	if !asked && (dir == home || dir == "/") {
		return "", nil
	}
	return dir, nil
}

// fps is how often the screen is drawn at most. While an agent writes, a key
// waits for the next picture: at the usual 60 that was up to 17 ms, which a
// person feels. Nothing is drawn more often while nothing changes.
const fps = 120

// options are what a window of these agents opens with.
func options(cfg config.Config, dir string, keys []string, s *session.Session, held *session.Held, notices []string) (ui.Options, error) {
	cfg, err := cfg.Chosen()
	if err != nil {
		notices = append(notices, err.Error())
	}
	named := keys != nil && s == nil
	if keys == nil {
		keys = cfg.Tiles
	}
	o := ui.Options{Dir: dir, Config: cfg, Theme: theme.Warm(), Session: s, Held: held, Direct: named, Notices: notices}
	o.Desktop, o.Themes = theme.Follow(theme.OmarchyPath(), time.Tick(time.Second))
	if s != nil && procs.EndSession(s.ID) {
		o.Notices = append(o.Notices, "Something that an agent had started was still running from the last time, so it was ended.")
	}
	var warn []string
	others, agreed, err := skills.Changed()
	if err != nil {
		warn = append(warn, "It can't be told whether someone changed the shared skills. "+err.Error())
	}
	for _, e := range others {
		warn = append(warn, changed(e))
	}
	o.Warning, o.Agreed = strings.Join(warn, "\n\n"), agreed
	for _, k := range keys {
		if ag, ok := agents.Find(k); ok {
			o.Agents = append(o.Agents, ag)
		}
	}
	if len(o.Agents) == 0 {
		return o, errors.New("this session has no agents that are known here")
	}
	return o, nil
}

// resume opens a saved session: the last one of this folder, or one by its
// id. A second folder says where the project is now, if it was moved.
func resume(cfg config.Config, args []string) error {
	if len(args) > 2 {
		return fmt.Errorf("%s resume takes a session id and a folder; see %s help", brand.Name, brand.Name)
	}
	id, notices := "", []string(nil)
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
		var unsure bool
		switch id, unsure = session.Latest(dir); {
		case unsure && id == "":
			return fmt.Errorf("there is a session that can't be read, and it may be the one of this folder; %s sessions names it", brand.Name)
		case unsure:
			notices = append(notices, fmt.Sprintf("A newer session can't be read, and it may be the one you want. %s sessions names it.", brand.Name))
		case id == "":
			return fmt.Errorf("there is no saved session for this folder; %s sessions lists the others", brand.Name)
		}
	}
	first, err := session.Load(id)
	if err != nil {
		return fmt.Errorf("the session %s can't be opened: %w", id, err)
	}
	// The window of an orchestrator's session may be running in the service,
	// which then holds it. So there it is shown, not opened a second time.
	if first.Lead != "" && len(args) < 2 && inService(id) {
		return orchestrate(first.Lead, first.Dir, id)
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
	switch {
	case !isDir(s.Dir):
		err = gone(s, "the folder of this session is gone: "+s.Dir)
	case errors.Is(known(s), worktree.ErrUnknown):
		err = gone(s, "the project of this session is gone, and another one has its name now: "+config.Short(s.Dir))
	}
	if err != nil {
		held.Release()
		return err
	}
	if s.Lead != "" {
		held.Release()
		return orchestrate(s.Lead, s.Dir, s.ID)
	}
	return open(cfg, s.Dir, providers(s), s, held, notices...)
}

// providers are the agents of a session's tiles.
func providers(s *session.Session) (keys []string) {
	for _, t := range s.Tiles {
		keys = append(keys, t.Provider)
	}
	return keys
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
	if isDir(s.Dir) && known(s) == nil {
		return fmt.Errorf("the project of this session is still there, so open it without another folder: %s", config.Short(s.Dir))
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

// known returns an error when what is in the folder of a session now is not
// the project its copies came from.
func known(s *session.Session) error {
	for _, t := range s.Tiles {
		if t.Tree != nil {
			if err := t.Tree.Known(); err != nil {
				return err
			}
		}
	}
	return nil
}

func ifMoved(s *session.Session) string {
	return fmt.Sprintf("If you moved the project: %s resume %s <new folder>", brand.Name, s.ID)
}

// gone says what is left of a session whose project is not there.
func gone(s *session.Session, why string) error {
	text := why + "\n" + ifMoved(s)
	for _, t := range s.Tiles {
		if t.Tree != nil && t.Tree.Exists() {
			text += fmt.Sprintf("\nThe copy of %s is still here: %s", t.Provider, config.Short(t.Tree.Path))
		}
		for _, d := range t.Dropped {
			text += "\n" + t.Provider + ": " + d
		}
	}
	return errors.New(text)
}

func sessions() error {
	list, bad := session.List()
	for _, s := range list {
		row := "%s  %s  %s  %s\n"
		if session.Open(s.ID) {
			row = "%s  %s  %s  %s  (open)\n"
		}
		say(os.Stdout, row, s.ID, s.Updated.Format("2 Jan 15:04"), config.Short(s.Dir), s.Title)
	}
	for _, b := range bad {
		say(os.Stdout, "Can't be read: %s\n  %v\n", config.Short(b.Path), b.Err)
	}
	if len(list)+len(bad) == 0 {
		say(os.Stdout, "No saved sessions.\n")
	}
	return nil
}

// command is one for an agent's tool that doesn't belong to a project. So it runs in
// the home folder.
func command(cfg config.Config, ag agents.Agent, args []string) *exec.Cmd {
	name := config.Expand(cfg.Tools[ag.Key].Command)
	if strings.Contains(name, "/") {
		if full, err := filepath.Abs(name); err == nil {
			name = full
		}
	}
	cmd := exec.Command(name, args...)
	cmd.Env, _ = agents.Env(cfg.UseAPIKeys)
	cmd.Env, _ = agents.Folders(cmd.Env, "") // what the person set, as in a window
	cmd.Dir, _ = os.UserHomeDir()            // the settings of a project here have no say in it
	return cmd
}

// sign runs an agent's own sign-in or sign-out. Border-line takes no part in
// it.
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
	// Ctrl+C is for the tool that has the terminal. It ends one sign-in, and the
	// next agent is still offered.
	pressed := make(chan os.Signal, 1)
	signal.Notify(pressed, os.Interrupt)
	defer signal.Stop(pressed)
	// All are asked before the first sign-in opens. The Ctrl+C that ends one can
	// reach Border-line after the tool, and would cut the next question short.
	in, cut := map[string]bool{}, map[string]bool{}
	if len(args) == 0 {
		for _, ag := range todo {
			yes, err := signedIn(cfg, ag)
			in[ag.Key], cut[ag.Key] = yes, errors.Is(err, errCut)
		}
	}
	var failed []string
	for _, ag := range todo {
		do := ag.Login
		if what == "logout" {
			do = ag.Logout
		}
		var not error
		if _, err := exec.LookPath(config.Expand(cfg.Tools[ag.Key].Command)); err != nil {
			not = fmt.Errorf("%s: not installed. %s", ag.Name, ag.Install())
		} else if do == nil && ag.SignInHelp != "" && what == "login" {
			not = fmt.Errorf("%s: %s", ag.Name, ag.SignInHelp)
		} else if do == nil {
			not = fmt.Errorf("%s: %s does not do this for %s. Open %s %s and do it there.", ag.Name, brand.Title, ag.Command, brand.Name, ag.Key)
		}
		if not != nil && len(args) == 1 {
			return not // nothing of what was asked for is done
		} else if not != nil {
			say(os.Stdout, "%v\n", not)
			continue
		}
		if in[ag.Key] {
			say(os.Stdout, "%s: already signed in.\n", ag.Name)
			continue
		}
		if cut[ag.Key] { // by Ctrl+C, so not this one
			say(os.Stdout, "%s: %v\n", ag.Name, errCut)
			failed = append(failed, ag.Name)
			continue
		}
		say(os.Stdout, "%s: opening its own %s.\n", ag.Name, map[string]string{"login": "sign-in", "logout": "sign-out"}[what])
		cmd := command(cfg, ag, do)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			say(os.Stdout, "%s: %s did not finish: %v\n", ag.Name, ag.Command, err)
			failed = append(failed, ag.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("the %s did not work for %s", map[string]string{"login": "sign-in", "logout": "sign-out"}[what], strings.Join(failed, " and "))
	}
	return nil
}
