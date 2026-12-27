package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

func yes(in *bufio.Reader, out io.Writer, question string) bool {
	fmt.Fprintf(out, "%s [y/N] ", question)
	line, _ := in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

// clean removes copies that sessions left behind. A copy with work in it is
// shown and only removed after a yes. Copies of an open window are left alone.
func clean(stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	found := 0
	list, bad := session.List()
	for _, b := range bad {
		fmt.Fprintf(out, "Can't be read: %s\n  %v\n", config.Short(b.Path), b.Err)
	}
	var known []worktree.Tree
	for _, s := range list {
		for _, t := range s.Tiles {
			if t.Tree != nil {
				known = append(known, *t.Tree)
			}
		}
	}
	for _, s := range list {
		held, err := session.Lock(s.ID)
		if err != nil {
			fmt.Fprintf(out, "Left alone: the session %s in %s\n  %v\n", s.ID, config.Short(s.Dir), err)
			found++
			continue
		}
		// It may have changed while a window still had it.
		if now, err := session.Load(s.ID); err == nil {
			s = now
		}
		empty := true
		for _, t := range s.Tiles {
			empty = empty && t.ID == "" && !t.Used && len(t.Log) == 0
			if t.Tree == nil || !t.Tree.Left() {
				continue
			}
			found++
			about := fmt.Sprintf("%s, from %s, in %s", t.Provider, s.Updated.Format("2 Jan 15:04"), config.Short(s.Dir))
			if !tidy(in, out, *t.Tree, about) {
				empty = false
			}
		}
		if empty {
			_ = s.Delete()
		}
		held.Release()
	}
	for _, t := range worktree.Strays(config.DataDir(), known) {
		found++
		// Its folder is named after the session. A window that was opened a
		// moment ago is not in the list above.
		held, err := session.Lock(filepath.Base(filepath.Dir(t.Path)))
		if err != nil {
			fmt.Fprintf(out, "Left alone: %s\n  %v\n", config.Short(t.Path), err)
			continue
		}
		tidy(in, out, t, "A copy that belongs to no saved session: "+config.Short(t.Path))
		held.Release()
	}
	if found == 0 {
		fmt.Fprintln(out, "Nothing is left over.")
	}
	return nil
}

// tidy removes one copy, after a question if it holds work. It reports
// whether the copy is gone.
func tidy(in *bufio.Reader, out io.Writer, t worktree.Tree, about string) bool {
	where := config.Short(t.Path)
	err := t.Remove(false)
	if err == nil {
		fmt.Fprintf(out, "Removed, it held nothing new: %s\n", where)
		return true
	}
	var l *worktree.Loss
	if !errors.As(err, &l) || l.Err != nil {
		fmt.Fprintf(out, "Left alone, because it can't be checked or removed: %s\n  %v\n", where, err)
		return false
	}
	fmt.Fprintf(out, "\n%s\n  %s\n", about, where)
	list := func(files []string, what string) {
		for n, f := range files {
			if n == 20 {
				fmt.Fprintf(out, "  and %d more\n", len(files)-n)
				break
			}
			fmt.Fprintf(out, "  %s%s\n", textsafe.Line(f), what)
		}
	}
	list(l.Files, "")
	list(l.Ignored, "  (git ignores it)")
	list(l.Repos, "  (a git repository of its own)")
	if l.Commits > 0 {
		fmt.Fprintf(out, "  commits: %d\n", l.Commits)
	}
	if !yes(in, out, "Delete this work for good?") {
		return false
	}
	if err := t.Remove(true); err != nil {
		fmt.Fprintf(out, "Left alone: %v\n", err)
		return false
	}
	return true
}

// edit shows a change to one of the person's files, and makes it after a yes.
func edit(in *bufio.Reader, out io.Writer, what string, e *omarchy.Edit) error {
	if e.Removed != "" {
		fmt.Fprintf(out, "This takes out of %s:\n\n%s\n\n", config.Short(e.Path), e.Removed)
	} else {
		fmt.Fprintf(out, "This adds to %s:\n\n%s\n\n", config.Short(e.Path), e.Added)
	}
	if !yes(in, out, what) {
		fmt.Fprintln(out, "Not changed.")
		return nil
	}
	backup, err := e.Apply()
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Done.")
	if backup != "" {
		fmt.Fprintf(out, "The file as it was: %s\n", config.Short(backup))
	}
	return nil
}

// undoSetup takes out what setup added, and nothing else.
func undoSetup(stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	edits, problem := omarchy.Undo()
	for _, e := range edits {
		if err := edit(in, out, "Take it out?", e); err != nil {
			return err
		}
	}
	if len(edits) == 0 && problem == nil {
		fmt.Fprintln(out, "There is nothing of "+brand.Name+" in your Omarchy files.")
	}
	return problem
}

// setup shows both changes to the person's Omarchy files, and makes each one
// after a yes.
func setup(stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	if !omarchy.Installed() {
		return fmt.Errorf("this computer does not seem to run Omarchy, so there is nothing to set up")
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if !strings.Contains(":"+os.Getenv("PATH")+":", ":"+dir+":") {
			fmt.Fprintf(out, "Note: %s is not in your PATH, so the menu can't start %s yet.\n\n", config.Short(dir), brand.Name)
		}
	}
	menu, err := omarchy.MenuEdit()
	switch {
	case err != nil:
		fmt.Fprintln(out, err)
	case menu == nil:
		fmt.Fprintln(out, "The Omarchy menu already has an entry.")
	default:
		if err := edit(in, out, "Add the menu entry?", menu); err != nil {
			return err
		}
	}
	fmt.Fprintln(out)
	taken, err := omarchy.Keybindings()
	if err != nil {
		return fmt.Errorf("Omarchy did not list its shortcuts, so no shortcut was added: %w", err)
	}
	bind, key, err := omarchy.BindingEdit(taken)
	switch {
	case err != nil:
		return err
	case bind == nil:
		fmt.Fprintf(out, "There is already a shortcut: %s\n", key)
	default:
		return edit(in, out, "Add the shortcut "+key+"?", bind)
	}
	return nil
}
