package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/session"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
	"github.com/blightedodyssey/hack.s/internal/worktree"
)

// yes asks a question. What was typed before it was there to read is not an
// answer to it, so the terminal has to forget that. A pipe or a file does not,
// and there this changes nothing.
func yes(in *bufio.Reader, out io.Writer, question string) bool {
	_ = unix.IoctlSetInt(int(os.Stdin.Fd()), unix.TCFLSH, unix.TCIFLUSH)
	say(out, "%s [y/N] ", question)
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
	unread := map[string]bool{}
	for _, b := range bad {
		found++
		unread[b.ID] = true
		say(out, "Can't be read: %s\n  %v\n", config.Short(b.Path), b.Err)
	}
	var copies []worktree.Tree
	var roots []string
	if dir, err := os.Getwd(); err == nil {
		if root, err := worktree.Root(dir); err == nil {
			roots = append(roots, root)
		}
	}
	for _, s := range list {
		for _, t := range s.Tiles {
			if t.Tree != nil {
				copies = append(copies, *t.Tree)
				roots = append(roots, t.Tree.Root)
			}
		}
	}
	slices.Sort(roots)
	for _, root := range slices.Compact(roots) {
		found += forget(in, out, root)
	}
	for _, s := range list {
		held, err := session.Lock(s.ID)
		if err != nil {
			say(out, "Left alone: the session %s in %s\n  %v\n", s.ID, config.Short(s.Dir), err)
			found++
			continue
		}
		// It may have changed while a window still had it.
		if now, err := session.Load(s.ID); err == nil {
			s = now
		}
		if procs.EndSession(s.ID) {
			found++
			say(out, "Ended what an agent had left running: the session %s in %s\n", s.ID, config.Short(s.Dir))
		}
		empty := true
		for _, t := range s.Tiles {
			empty = empty && t.Empty()
			about := block(textsafe.Line(fmt.Sprintf("%s, from %s, in %s", t.Provider, s.Updated.Format("2 Jan 15:04"), config.Short(s.Dir))))
			for _, d := range t.Dropped {
				found++
				say(out, "%s\n  %s\n", about, d)
			}
			if t.Tree == nil || !t.Tree.Left() {
				continue
			}
			found++
			if t.Tree.Known() != nil {
				about += block("\n  " + ifMoved(s))
			}
			if !tidy(in, out, *t.Tree, about) {
				empty = false
			}
		}
		if empty {
			_ = s.Delete()
		}
		held.Release()
	}
	for _, t := range worktree.Strays(config.DataDir(), "*", copies) {
		found++
		id := filepath.Base(filepath.Dir(t.Path)) // the folder is named after the session
		if unread[id] || unread[""] {
			say(out, "Left alone, because its session can't be read: %s\n", config.Short(t.Path))
			continue
		}
		// A window that was opened a moment ago is not in the list above.
		held, err := session.Lock(id)
		if err != nil {
			say(out, "Left alone: %s\n  %v\n", config.Short(t.Path), err)
			continue
		}
		tidy(in, out, t, "A folder beside the copies that belongs to no saved session")
		held.Release()
	}
	for _, r := range worktree.Rubbish(config.DataDir(), "*") {
		found++
		say(out, "%s\n", r)
	}
	session.Tidy()
	if found == 0 {
		say(out, "Nothing is left over.\n")
	}
	return nil
}

// forget removes what is left of keeps and hand-offs that were cut off, after
// a question when some files may be half changed. It returns how many there were.
func forget(in *bufio.Reader, out io.Writer, root string) int {
	cut, _ := worktree.CutOffs(root) // what is wrong with git is said with the copies
	for _, c := range cut {
		if c.Ref != "" {
			say(out, "\n%v\n", c)
			if !yes(in, out, "Delete the files as they were for good, because everything is right again?") {
				continue
			}
		}
		if err := c.Remove(); err != nil {
			say(out, "Left alone: %v\n", err)
			continue
		}
		say(out, "Removed what was left of putting changes into %s\n", config.Short(c.Dir))
	}
	return len(cut)
}

// tidy removes one copy, after a question if it holds work. It reports
// whether the copy is gone.
func tidy(in *bufio.Reader, out io.Writer, t worktree.Tree, about block) bool {
	where := t.Where()
	err := t.Remove(worktree.Loss{})
	if err == nil {
		say(out, "Removed, it held nothing new: %s\n", where)
		return true
	}
	var l *worktree.Loss
	if !errors.As(err, &l) {
		say(out, "Left alone, because it can't be removed: %s\n  %v\n", where, err)
		return false
	}
	say(out, "\n%s\n  %s\n", about, where)
	list := func(files []string, row string) {
		for n, f := range files {
			if n == 20 {
				say(out, "  and %d more\n", len(files)-n)
				break
			}
			say(out, row, f)
		}
	}
	missing := t.Missing(l.Files)
	list(missing, "  %s\n")
	if n := len(l.Files) - len(missing); n > 0 {
		say(out, "  changed files that are already in your folder: %d\n", n)
	}
	list(l.Ignored, "  %s  (git ignores it)\n")
	list(l.Repos, "  %s  (a git repository of its own)\n")
	list(l.Unread, "  %s  (can't be read)\n")
	if l.Commits > 0 {
		say(out, "  commits: %d\n", l.Commits)
	}
	question := "Delete this work for good?"
	if l.Err != nil {
		say(out, "  harness can't tell all that is in it: %v\n", l.Err)
		question = "Delete it anyway, for good?"
	}
	if !yes(in, out, question) {
		return false
	}
	say(out, "Deleting it…\n")
	switch err = t.Remove(*l); {
	case err == nil:
		say(out, "Deleted: %s\n", where)
		return true
	case errors.As(err, &l):
		say(out, "Left alone, because it changed after you were asked. To look again: %s clean\n", brand.Name)
	default:
		say(out, "Left alone: %v\n", err)
	}
	return false
}

// offer shows a change to one of the person's files, and makes it after a yes.
func offer(in *bufio.Reader, out io.Writer, what string, e *edit.Edit) error {
	if e.Removed != "" {
		say(out, "This takes out of %s:\n\n%s\n\n", config.Short(e.Path), block(e.Removed))
	}
	if e.Added != "" {
		say(out, "This adds to %s:\n\n%s\n\n", config.Short(e.Path), block(e.Added))
	}
	if !yes(in, out, what) {
		say(out, "Not changed.\n")
		return nil
	}
	backup, err := e.Apply()
	if err == nil {
		say(out, "Done.\n")
	}
	if backup != "" {
		say(out, "The file as it was: %s\n", config.Short(backup))
	}
	return err
}

// undoSetup takes out what setup added, and nothing else.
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

// setup shows both changes to the person's Omarchy files, and makes each one
// after a yes.
func setup(stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	if !omarchy.Installed() {
		return fmt.Errorf("this computer does not seem to run Omarchy, so there is nothing to set up")
	}
	if _, err := exec.LookPath(brand.Name); err != nil {
		say(out, "Note: no folder in your PATH has %s in it, so the menu can't start it yet.\n\n", brand.Name)
	}
	menu, err := omarchy.MenuEdit()
	switch {
	case err != nil:
		say(out, "%v\n", err)
	case menu == nil:
		say(out, "The Omarchy menu already has an entry.\n")
	default:
		if err := offer(in, out, "Add the menu entry?", menu); err != nil {
			return err
		}
	}
	say(out, "\n")
	taken, err := omarchy.Keybindings()
	if err != nil {
		return fmt.Errorf("Omarchy did not list its shortcuts, so no shortcut was added: %w", err)
	}
	bind, key, err := omarchy.BindingEdit(taken)
	switch {
	case err != nil:
		return err
	case bind == nil:
		say(out, "There is already a shortcut: %s\n", key)
	default:
		return offer(in, out, "Add the shortcut "+key+"?", bind)
	}
	return nil
}
