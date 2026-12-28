package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/signal"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
)

// setup goes through what is needed, one question after the other. What is
// there already is not asked for, so it can be run again at any time. A step
// that does not work is no reason to leave out the others.
func setup(stdin io.Reader, out io.Writer) error {
	cfg, wrong := readSettings()
	say(out, "Looking at what is there...\n\n")
	in := bufio.NewReader(stdin)
	found := look(cfg, wrong)
	list(out, found)
	say(out, "\n")
	well := true
	for _, ag := range agents.All {
		for _, f := range found {
			if f.about == ag.Name && f.out && yes(in, out, "Sign in to "+ag.Name+" now? Its own tool does that.") {
				if err := signIn(cfg, ag); err != nil {
					say(out, "%v\n", err)
					well = false
				}
				say(out, "\n")
			}
		}
	}
	well = addToOmarchy(in, out) && well
	well = offerSettings(in, out) && well
	if !next(out, "\nWhat is left to do:", look(cfg, wrong)) && well {
		say(out, "\nAll is ready. Go to a project and type: %s\n", brand.Name)
	}
	if !well {
		return errors.New("not every step worked, see above")
	}
	return nil
}

// signIn runs an agent's own sign-in. Ctrl+C there ends only that, and not
// the setup as well.
func signIn(cfg config.Config, ag agents.Agent) error {
	// Not signal.Ignore, because the tool would ignore it too then.
	pressed := make(chan os.Signal, 1)
	signal.Notify(pressed, os.Interrupt)
	defer signal.Stop(pressed)
	return sign(cfg, "login", []string{ag.Key})
}

// addToOmarchy shows both changes to the person's Omarchy files, and makes each
// one after a yes. It reports whether all of that worked.
func addToOmarchy(in *bufio.Reader, out io.Writer) bool {
	if !omarchy.Installed() {
		say(out, "This computer does not seem to run Omarchy, so there is no menu entry or shortcut to add.\n")
		return true
	}
	well := true
	failed := func(what string, err error) {
		say(out, "%s: %s\n", what, plainly(err))
		well = false
	}

	const noEntry = "No menu entry was added"
	menu, err := omarchy.MenuEdit()
	switch {
	case err != nil:
		failed(noEntry, err)
	case menu == nil:
		say(out, "The Omarchy menu already has an entry.\n")
	default:
		if err := offer(in, out, "Add the menu entry?", menu); err != nil {
			failed(noEntry, err)
		}
	}
	say(out, "\n")

	const noShortcut = "No shortcut was added"
	bind, key, err := bindingEdit()
	switch {
	case err != nil:
		failed(noShortcut, err)
	case bind == nil:
		say(out, "There is already %s.\n", shortcut(key))
	default:
		if err := offer(in, out, "Add the shortcut "+key+"?", bind); err != nil {
			failed(noShortcut, err)
		}
	}
	return well
}

// offerSettings makes a settings file to look through, if there is none. It
// reports whether that worked.
func offerSettings(in *bufio.Reader, out io.Writer) bool {
	path := config.Path()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return true
	}
	say(out, "\n")
	if !yes(in, out, "Make a settings file to look through? Every setting in it is switched off, so nothing changes.") {
		return true
	}
	// Not over one that was made while the question was open.
	sample := edit.Edit{Path: path, Result: []byte(config.Sample), Perm: 0o600}
	if _, err := sample.Apply(); err != nil {
		say(out, "No settings file was made: %s\n", plainly(err))
		return false
	}
	say(out, "Done: %s\n", config.Short(path))
	return true
}

// undoSetup takes out of the Omarchy files what setup added, and nothing else.
func undoSetup(stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	edits, problem := omarchy.Undo()
	for _, e := range edits {
		if err := offer(in, out, "Take it out?", e); err != nil {
			return err
		}
	}
	if len(edits) == 0 && problem == nil {
		say(out, "There is nothing of %s in your Omarchy files.\n", brand.Name)
	}
	return problem
}
