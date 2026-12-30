package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/colorprofile"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/skills"
	"github.com/blightedodyssey/hack.s/internal/ui"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// finding is what a check says about one part.
type finding struct {
	about string
	say   []string // lines
	todo  []string // what the person can do about it
	out   bool     // signed out
}

func (f *finding) does(line, todo string) {
	if line != "" {
		f.say = append(f.say, line)
	}
	if todo != "" {
		f.todo = append(f.todo, todo)
	}
}

// status shows what Border-line needs and what of it is there. It changes
// nothing. It names no projects, and writes the home folder as ~, so it can be
// shown to others.
func status(out io.Writer) {
	cfg, err := readSettings()
	found := look(cfg, err)
	list(out, found)
	say(out, "\n")
	if !next(out, "What to do:", found) {
		say(out, "Nothing is missing.\n")
	}
}

// readSettings reads the settings. When there is a mistake in them, it returns
// the usual ones and says what is wrong.
func readSettings() (config.Config, error) {
	cfg, err := config.Load(config.Path(), agents.Rules())
	if err == nil {
		err = ui.CheckKeys(cfg)
	}
	if err != nil {
		return config.Default(agents.Rules()), err
	}
	return cfg, nil
}

// plainly writes an error with the home folder as ~.
func plainly(err error) string { return config.ShortIn(err.Error()) }

// look makes all checks at the same time, because the tools need a moment to
// answer. One that takes too long, such as git with a project on a network
// drive that is gone, does not keep the others from being shown.
func look(cfg config.Config, wrong error) []finding {
	type check struct {
		about string
		do    func(*finding)
	}
	checks := []check{
		{brand.Name, self},
		{"Settings", func(f *finding) { file(f, wrong) }},
		{"Terminal", terminal},
		{"Omarchy", desktop},
		{"git", repositories},
	}
	for _, ag := range agents.All {
		checks = append(checks, check{ag.Name, func(f *finding) {
			checkTool(f, cfg, ag)
			if !slices.Contains(cfg.Tiles, ag.Key) {
				f.todo, f.out = nil, false // the person does not use it
			}
		}})
	}
	checks = append(checks, check{"Shared", func(f *finding) { shared(f, cfg) }}, check{"Copies", leftovers})

	// A tool is asked two questions, and ending one that hangs takes a while.
	limit, cancel := context.WithTimeout(context.Background(), 3*moment)
	defer cancel()
	answers := make([]chan finding, len(checks))
	for i, c := range checks {
		answers[i] = make(chan finding, 1)
		go func() {
			f := finding{about: c.about}
			c.do(&f)
			answers[i] <- f
		}()
	}
	var found []finding
	for i, c := range checks {
		select {
		case f := <-answers[i]:
			found = append(found, f)
		case <-limit.Done():
			f := finding{about: c.about}
			f.does("This took too long to find out.", "Try again later, because "+c.about+" could not be checked: "+brand.Name+" status")
			found = append(found, f)
		}
	}
	return found
}

func list(out io.Writer, found []finding) {
	for _, f := range found {
		name := f.about
		for _, line := range f.say {
			say(out, "%-12s %s\n", name, line)
			name = ""
		}
	}
}

// next lists what the person can do, and reports whether there is anything.
func next(out io.Writer, title block, found []finding) bool {
	n := 0
	for _, f := range found {
		for _, do := range f.todo {
			if n++; n == 1 {
				say(out, "%s\n", title)
			}
			say(out, "  %d. %s\n", n, do)
		}
	}
	return n > 0
}

func self(f *finding) {
	exe, err := os.Executable()
	if err != nil {
		f.does(brand.Version, "")
		return
	}
	f.does(brand.Version+", "+config.Short(exe), "")
	found, err := exec.LookPath(brand.Name)
	if err != nil {
		dir := config.Short(filepath.Dir(exe))
		f.does("Its folder is not in your PATH.", "Add "+dir+" to your PATH, so that the menu and the shell find "+brand.Name+".")
		return
	}
	mine, err := os.Stat(exe)
	first, err2 := os.Stat(found)
	if err == nil && err2 == nil && !os.SameFile(mine, first) {
		f.does("The menu and the shell start another one: "+config.Short(found), "")
	}
}

func file(f *finding, wrong error) {
	path := config.Short(config.Path())
	_, err := os.Stat(config.Path())
	switch {
	case wrong != nil:
		f.does("There is a mistake in them, so "+brand.Title+" does not start. What follows goes by the usual ones.", "Correct the settings: "+plainly(wrong))
	case err != nil:
		f.does("The usual ones. There is no "+path+".", "")
	default:
		f.does(path, "")
	}
}

func terminal(f *finding) {
	text := cmp.Or(os.Getenv("TERM"), "It has no name")
	if off, _ := strconv.ParseBool(os.Getenv("NO_COLOR")); off {
		f.does(text+". NO_COLOR is set, so "+brand.Title+" shows no colors.", "Take NO_COLOR out of your environment to see the colors.")
		return
	}
	// The window finds it out in the same way.
	if colorprofile.Detect(io.Discard, append(os.Environ(), "TTY_FORCE=1")) == colorprofile.TrueColor {
		f.does(text+", 24-bit color", "")
	} else {
		f.does(text+", without 24-bit color", "Use a terminal with 24-bit color, such as Alacritty. In this one the tiles are hard to tell apart.")
	}
}

// desktop checks what setup adds to Omarchy.
func desktop(f *finding) {
	if !omarchy.Installed() {
		f.does("Not found. "+brand.Title+" works without it, but has no menu entry and no shortcut then.", "")
		return
	}
	version, err := ask(exec.Command("omarchy-version"), moment)
	if err != nil || version == "" {
		version = "Installed"
	}
	menu, noMenu := omarchy.MenuEdit()
	bind, key, noBind := bindingEdit()
	var has, lacks, todo []string
	for _, part := range []struct {
		what, known string
		there       bool
		err         error
	}{
		{"a menu entry", "a menu entry", menu == nil, noMenu},
		{"a shortcut", shortcut(key), bind == nil, noBind},
	} {
		switch {
		case part.err != nil:
			lacks = append(lacks, part.what)
			f.does("", "Look at why "+brand.Name+" setup can't add "+part.what+": "+plainly(part.err))
		case part.there:
			has = append(has, part.known)
		default:
			lacks = append(lacks, part.what)
			todo = append(todo, part.what)
		}
	}
	text := version
	if len(has) > 0 {
		text += ", with " + strings.Join(has, " and ")
	}
	if len(lacks) > 0 {
		text += ", without " + strings.Join(lacks, " and ")
	}
	f.does(text, "")
	if len(todo) > 0 {
		f.does("", "Get "+strings.Join(todo, " and ")+": "+brand.Name+" setup")
	}
}

// bindingEdit adds the shortcut. It returns nil when one is already there. Only
// to find a free one does Omarchy have to list its own.
func bindingEdit() (*edit.Edit, string, error) {
	if e, key, err := omarchy.BindingEdit(""); e == nil {
		return nil, key, err
	}
	taken, err := omarchy.Keybindings()
	if err != nil {
		return nil, "", fmt.Errorf("Omarchy did not list its shortcuts: %w", err)
	}
	return omarchy.BindingEdit(taken)
}

// shortcut names a shortcut that is there. The person can have written it in a
// way that Border-line can't read.
func shortcut(key string) string {
	if key == "" {
		return "a shortcut"
	}
	return "the shortcut " + key
}

func repositories(f *finding) {
	const oldest = worktree.OldestGit
	said, err := ask(exec.Command("git", "--version"), moment)
	v := number.FindString(said)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		f.does("Not found, so the agents get no copies of a project.", "Install git "+oldest+" or newer.")
	case err != nil:
		f.does(plainly(err)+", so the agents may get no copies of a project", "Find out what is wrong with git. Try: git --version")
	case v == "":
		f.does("It does not say its version.", "")
	case older(v, oldest):
		f.does(v+", which is too old for the agents' copies of a project", "Update git to "+oldest+" or newer.")
	default:
		f.does(v, "")
	}
}

// checkTool checks one agent. Of a tool that Border-line must not drive it only
// looks whether it is there.
// bubblewrap is the program that locks Antigravity's built-in view in. It is
// the same path as in internal/provider/acp. A test names one that is not there.
var bubblewrap = "/usr/bin/bwrap"

func checkTool(f *finding, cfg config.Config, ag agents.Agent) {
	set := cfg.Tools[ag.Key].Command
	path, err := exec.LookPath(config.Expand(set))
	switch {
	case err != nil && set != ag.Command:
		f.does(config.Short(set)+", from your settings, can't be started", "Correct tools."+ag.Key+".command in the settings.")
		return
	case err != nil:
		f.does("not installed", ag.Install())
		return
	}
	where := config.Short(path)
	in, err := signedIn(cfg, ag)
	switch {
	case ag.Status == nil:
		f.does("installed. "+brand.Title+" does not ask it if you are signed in. Its own CLI shows that.", "")
	case err != nil:
		f.does(plainly(err), "Find out what is wrong with "+ag.Name+". Try: "+config.Short(set)+" "+strings.Join(ag.Status, " "))
		f.does(where, "")
		return
	case in:
		f.does("signed in", "")
	default:
		login := brand.Name + " login " + ag.Key
		f.does("signed out. Sign in with: "+login, "Sign in to "+ag.Name+": "+login)
		f.out = true
	}
	// Antigravity's built-in view only starts inside Bubblewrap. A plain Arch
	// has none, and the tile would only say so once it is opened.
	if ag.Key == "antigravity" && cfg.Tools[ag.Key].View == "built-in" {
		if _, err := os.Stat(bubblewrap); err != nil {
			f.does("Its built-in view can't start: there is no "+bubblewrap+".", "Install Bubblewrap for Antigravity's built-in view. On Arch: sudo pacman -S bubblewrap")
		}
	}
	if len(ag.Tested) == 0 {
		f.does(where+", which "+brand.Title+" was never tested with", "")
		return
	}
	said, _ := ask(command(cfg, ag, []string{"--version"}), moment)
	first, last := ag.Tested[0], ag.Tested[len(ag.Tested)-1]
	switch v := number.FindString(said); {
	case v == "":
		f.does(where+". It does not say its version", "")
	case older(v, first):
		f.does(where+", "+v+". That is older than anything "+brand.Title+" was tested with",
			"Update "+ag.Name+". "+brand.Title+" was tested with "+first+" to "+last+".")
	case older(last, v):
		f.does(where+", "+v+". "+brand.Title+" was last tested with "+last, "")
	default:
		f.does(where+", "+v, "")
	}
}

// shared tells about the skills and MCP servers that all agents share, but only
// when something is wrong with them.
func shared(f *finding, cfg config.Config) {
	all, err := skills.Look()
	if err != nil {
		f.does("It can't be told whether someone changed the skills.", "Look at why the shared skills can't be checked: "+plainly(err))
	}
	changed, gone := 0, 0
	for _, e := range all {
		switch {
		case e.Changed, e.Swapped, e.HermesSwapped:
			changed++
		case e.Gone:
			gone++
		}
	}
	if changed > 0 {
		f.does(fmt.Sprintf("Skills that are not what you added any more: %d", changed), "Look at the shared skills, because someone changed them: "+brand.Name+" skills")
	}
	if gone > 0 {
		f.does(fmt.Sprintf("Skills whose folder is gone: %d", gone), "Add them again or forget them: "+brand.Name+" skills")
	}
	servers, err := mcp.Load()
	if err != nil {
		// The error can quote a project, or a key that does not belong there.
		f.does("There is a mistake in the list of MCP servers, or it can't be read.", "Correct the list of MCP servers. This says what is wrong with it: "+brand.Name+" mcp")
		return
	}
	for _, ag := range agents.All {
		if ag.Shared == nil {
			continue
		}
		e, _, err := settings(cfg, ag, servers)
		if !installed(cfg, ag) || !slices.Contains(cfg.Tiles, ag.Key) {
			// The person does not use it. So it only matters whether something
			// is still in there that should not be.
			if e != nil && e.Removed == "" {
				e = nil
			}
			if err != nil {
				_, _, err = ag.Shared(nil)
			}
		}
		switch {
		case err != nil:
			f.does("It can't be told which MCP servers "+ag.Name+" has.", "Look at "+ag.Name+"'s settings: "+plainly(err))
		case e != nil:
			f.does(ag.Name+"'s settings differ from the list of MCP servers.", "Look at the change to "+ag.Name+"'s settings: "+brand.Name+" mcp update")
		}
	}
}

// leftovers counts the copies of projects that no open window uses.
func leftovers(f *finding) {
	saved, bad := session.List()
	var known, free []worktree.Tree
	for _, s := range saved {
		open := session.Open(s.ID)
		for _, t := range s.Tiles {
			if t.Tree == nil {
				continue
			}
			known = append(known, *t.Tree)
			if !open {
				free = append(free, *t.Tree)
			}
		}
	}
	n := len(worktree.Left(free))
	for _, t := range worktree.Strays(config.DataDir(), "*", known) {
		if !session.Open(filepath.Base(filepath.Dir(t.Path))) { // the folder of its session
			n++
		}
	}
	if n > 0 {
		f.does(fmt.Sprintf("%d kept from earlier sessions, because they may hold work. %s clean goes through them.", n, brand.Name), "")
	}
	if len(bad) > 0 {
		f.does(fmt.Sprintf("Saved sessions that can't be read: %d. %s sessions names them.", len(bad), brand.Name), "")
	}
}

// signedIn asks the official tool. One without a command for it is not asked.
// The error says that the tool did not get to answer.
func signedIn(cfg config.Config, ag agents.Agent) (bool, error) {
	if ag.Status == nil {
		return false, nil
	}
	_, err := ask(command(cfg, ag, ag.Status), moment)
	if errors.Is(err, errNo) {
		return false, nil
	}
	return err == nil, err
}

var (
	moment  = 10 * time.Second // is what a tool gets to answer most questions
	errSlow = errors.New("it does not answer")
	errNo   = errors.New("it ended with an error")
	errCut  = errors.New("the question was cut short")
)

// ask runs a command that only tells something, and returns what it printed.
// The error is errNo when the command says no, by the code it ends with, and
// otherwise why there is no answer: errCut when a signal ended the question.
//
// When Border-line is told to end meanwhile, what the tool has started would
// stay behind. So that ends first, and then Border-line as it would have. What
// it ignores, as with nohup, it goes on ignoring.
func ask(cmd *exec.Cmd, limit time.Duration) (said string, err error) {
	told := make(chan os.Signal, 1)
	for _, sig := range []os.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM} {
		if !signal.Ignored(sig) {
			signal.Notify(told, sig)
		}
	}
	var sig os.Signal
	defer func() {
		signal.Stop(told)
		select {
		case sig = <-told:
		default:
		}
		if sig != nil {
			// Several questions can be open. Border-line ends with the last of
			// them. The system can take a moment, and until then nothing may go
			// on.
			_ = syscall.Kill(os.Getpid(), sig.(syscall.Signal))
			time.Sleep(time.Second)
			err = errCut // for who takes Ctrl+C itself, also when the tool ended first
		}
	}()
	var out beginning
	cmd.Stdout, cmd.WaitDelay = &out, time.Second
	tool := procs.Mark(cmd)
	if err := tool.StartHere(); errors.Is(err, exec.ErrNotFound) {
		return "", err
	} else if err != nil {
		return "", fmt.Errorf("it does not run: %w", err)
	}
	var end error
	done := make(chan struct{})
	go func() { end = cmd.Wait(); close(done) }()
	select {
	case <-done:
	case sig = <-told:
		tool.Stop(syscall.SIGTERM, done, 0)
		return "", errCut
	case <-time.After(limit):
		tool.Stop(syscall.SIGTERM, done, 0)
		return "", errSlow
	}
	said = strings.TrimSpace(string(out))
	if code, ok := errors.AsType[*exec.ExitError](end); ok {
		// A shell and env end like this when they can't start the program.
		if c := code.ExitCode(); c == -1 || c == 126 || c == 127 {
			return said, fmt.Errorf("it does not run: %w", end)
		}
		return said, errNo
	}
	// Anything else is about its output. Something that the tool started can
	// go on and hold that.
	return said, nil
}

// beginning keeps the start of what is written to it.
type beginning []byte

func (b *beginning) Write(p []byte) (int, error) {
	*b = append(*b, p[:min(len(p), 4096-len(*b))]...)
	return len(p), nil
}

var number = regexp.MustCompile(`\d+(\.\d+)+`)

// older compares two version numbers.
func older(a, b string) bool {
	parts := func(s string) (n []int) {
		for _, p := range strings.Split(s, ".") {
			x, _ := strconv.Atoi(p)
			n = append(n, x)
		}
		return n
	}
	return slices.Compare(parts(a), parts(b)) < 0
}
