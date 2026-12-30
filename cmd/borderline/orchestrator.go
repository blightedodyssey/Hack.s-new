package main

import (
	"bufio"
	"context"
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

	"github.com/charmbracelet/x/term"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/service"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/ui"
)

// defaultLead leads when nobody else is named.
const defaultLead = "claude"

// orchestrator opens the window of an agent that leads.
func orchestrator(args []string) error {
	lead := ""
	if len(args) > 0 {
		if ag, ok := agents.Find(args[0]); ok {
			if !ag.Leads {
				return fmt.Errorf("%s can't lead yet. Claude Code and Codex can", ag.Name)
			}
			lead, args = ag.Key, args[1:]
		}
	}
	if len(args) > 1 {
		return fmt.Errorf("one folder at a time; see %s help", brand.Name)
	}
	dir := ""
	if len(args) == 1 {
		dir = args[0]
		if !isDir(dir) {
			return fmt.Errorf("%s is not a folder; see %s help", dir, brand.Name)
		}
	}
	dir, err := folderOf(dir)
	if err != nil {
		return err
	}
	return orchestrate(lead, dir, "")
}

// socket is where the service of these settings listens.
func socket() (string, error) {
	s, err := service.Socket(config.DataDir())
	if err != nil {
		return "", fmt.Errorf("there is no folder for the service: %w", err)
	}
	return s, nil
}

// serviceLog is where the service writes what goes wrong with it.
func serviceLog() string { return filepath.Join(config.DataDir(), "service.log") }

// orchestrate shows a window of the service, and starts the service when
// there is none.
func orchestrate(lead, dir, id string) error {
	if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return errors.New("this needs a terminal")
	}
	at, err := socket()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	res, err := service.Attach(at, service.Open{Version: brand.Version, Dir: dir, Lead: lead, Session: id},
		func() error { return service.Start(serviceLog(), self, "service") })
	for _, line := range res.Lines {
		say(os.Stdout, "%s\n", line)
	}
	if err == nil && res.Left {
		say(os.Stdout, "All in the window goes on. Open it again with: %s orchestrator\n", brand.Name)
	}
	return err
}

// inService reports whether a window of the service has this session.
func inService(id string) bool {
	at, err := socket()
	if err != nil {
		return false
	}
	list, _, err := service.Windows(at)
	return err == nil && slices.ContainsFunc(list, func(s service.Status) bool { return s.Session == id })
}

// served is a window as the service keeps it.
type served struct{ *ui.App }

func (s served) Status() service.Status {
	dir, id, atWork, needYou := s.App.Status()
	return service.Status{Dir: dir, Session: id, AtWork: atWork, NeedYou: needYou}
}

// window makes the window that the service was asked for.
func window(o service.Open, t service.Terminal) (service.Window, error) {
	cfg, err := config.Load(config.Path(), agents.Rules())
	if err != nil {
		return nil, err
	}
	id, lead := o.Session, o.Lead
	if id == "" && o.Dir != "" {
		// What was led here before is what is opened again, unless another
		// agent was asked for.
		last, led := session.LatestLead(o.Dir)
		if lead == "" || lead == led {
			id, lead = last, led
		}
	}
	var s *session.Session
	var held *session.Held
	var notices []string
	if id != "" {
		switch held, err = session.Lock(id); {
		case errors.Is(err, session.ErrOpen) && o.Session == "":
			notices = append(notices, "The last session of this folder is open in another window, so this is a new one.")
		case err != nil:
			return nil, fmt.Errorf("the session %s can't be opened: %w", id, err)
		default:
			if s, err = session.Load(id); err == nil {
				err = known(s)
			}
			if err != nil {
				held.Release()
				return nil, fmt.Errorf("the session %s can't be opened, and %s resume %s says more: %w", id, brand.Name, id, err)
			}
		}
	}
	if lead == "" {
		lead = defaultLead
	}
	dir, keys := o.Dir, []string{lead}
	if s != nil {
		dir, keys, lead = s.Dir, providers(s), s.Lead
	}
	opt, err := options(cfg, dir, keys, s, held, notices)
	if err != nil {
		held.Release()
		return nil, err
	}
	opt.Direct, opt.Lead, opt.Host = false, lead, t
	opt.Helpers = helpers(cfg)
	app, err := ui.New(opt)
	if err != nil {
		held.Release()
		return nil, err
	}
	return served{app}, nil
}

// helpers are the agents that a task can be given to: those that have a
// built-in view and are installed.
func helpers(cfg config.Config) []agents.Agent {
	var out []agents.Agent
	for _, ag := range agents.Every() {
		if ag.Start == nil {
			continue
		}
		if _, err := exec.LookPath(config.Expand(cfg.Tools[ag.Key].Command)); err == nil {
			out = append(out, ag)
		}
	}
	return out
}

// serviceCommand runs the service, or asks it what it does, or ends it.
func serviceCommand(args []string, stdin io.Reader, out io.Writer) error {
	what := ""
	if len(args) > 0 {
		what = args[0]
	}
	if len(args) > 1 || what != "" && what != "status" && what != "stop" {
		return fmt.Errorf("%s service takes status or stop, but got %q; see %s help", brand.Name, strings.Join(args, " "), brand.Name)
	}
	at, err := socket()
	if err != nil {
		return err
	}
	if what == "" {
		return serve(at)
	}
	list, running, err := service.Windows(at)
	if err != nil {
		return err
	}
	if !running {
		say(out, "Nothing runs in the background.\n")
		return nil
	}
	busy := false
	for _, w := range list {
		busy = busy || w.AtWork+w.NeedYou > 0
	}
	if what == "status" || busy {
		listWindows(out, list)
	}
	if what == "status" {
		return nil
	}
	if busy && !yes(bufio.NewReader(stdin), out, "Stop it all anyway?") {
		say(out, "Nothing was stopped.\n")
		return nil
	}
	_, lines, _, err := service.Stop(at)
	if err != nil {
		return err
	}
	for _, line := range lines {
		say(out, "%s\n", line)
	}
	say(out, "The service has ended.\n")
	return nil
}

func listWindows(out io.Writer, list []service.Status) {
	if len(list) == 0 {
		say(out, "The service runs, without a window.\n")
		return
	}
	say(out, "The service runs these windows:\n")
	for _, w := range list {
		where := "a folder not chosen yet"
		if w.Dir != "" {
			where = config.Short(w.Dir)
		}
		shown := "nobody looks at it"
		if w.Watched {
			shown = "open in a terminal"
		}
		say(out, "  %s: agents at work: %d, waiting for you: %d, %s\n", where, w.AtWork, w.NeedYou, shown)
	}
}

// serve is the service itself. It ends when its last window has, or when it
// is told to.
func serve(at string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	// Closing a terminal is no reason to end. It is taken note of rather than
	// ignored, because the tools would ignore it too then.
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP)
	defer signal.Stop(hangup)
	err := service.Serve(ctx, at, brand.Version, window)
	if errors.Is(err, service.ErrRunning) {
		return nil
	}
	return err
}
