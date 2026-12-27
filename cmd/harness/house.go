package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/omarchy"
	"github.com/blightedodyssey/hack.s/internal/session"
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

// clean removes copies that sessions left behind. A copy with changes in it
// is shown and only removed after a yes.
func clean(stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	found := 0
	for _, s := range session.List() {
		changed := false
		for i := range s.Tiles {
			t := s.Tiles[i].Tree
			if t == nil || !t.Exists() {
				continue
			}
			found++
			where := config.Short(t.Path)
			if !t.Unsaved() {
				if err := t.Remove(false); err != nil {
					fmt.Fprintf(out, "Left alone: %s\n  %v\n", where, err)
					continue
				}
				fmt.Fprintf(out, "Removed, it held nothing new: %s\n", where)
				changed = true
				continue
			}
			c, err := t.Changes()
			if err != nil {
				fmt.Fprintf(out, "Left alone, because it can't be read: %s\n  %v\n", where, err)
				continue
			}
			fmt.Fprintf(out, "\n%s, from %s, in %s\n", s.Tiles[i].Provider, s.Updated.Format("2 Jan 15:04"), config.Short(s.Dir))
			for n, f := range c.Files {
				if n == 20 {
					fmt.Fprintf(out, "  and %d more\n", len(c.Files)-n)
					break
				}
				fmt.Fprintf(out, "  %s\n", f)
			}
			if n, _ := t.Commits(); n > 0 {
				fmt.Fprintf(out, "  %d commits\n", n)
			}
			if !yes(in, out, "Delete this work for good?") {
				continue
			}
			if err := t.Remove(true); err != nil {
				fmt.Fprintf(out, "Left alone: %v\n", err)
				continue
			}
			changed = true
		}
		if changed && !s.Worth() {
			_ = s.Delete()
		}
	}
	if found == 0 {
		fmt.Fprintln(out, "Nothing is left over.")
	}
	return nil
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
	apply := func(what string, e *omarchy.Edit) error {
		fmt.Fprintf(out, "This adds to %s:\n\n%s\n\n", config.Short(e.Path), e.Added)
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
	menu, err := omarchy.MenuEdit()
	switch {
	case err != nil:
		fmt.Fprintln(out, err)
	case menu == nil:
		fmt.Fprintln(out, "The Omarchy menu already has an entry.")
	default:
		if err := apply("Add the menu entry?", menu); err != nil {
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
		return apply("Add the shortcut "+key+"?", bind)
	}
	return nil
}
