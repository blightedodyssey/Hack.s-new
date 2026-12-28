// Package brand holds the program's name. Folders, commands and headers use
// it. A new name also has to go into the messages, the README, the names of
// the branches (borderline/…) and refs (refs/borderline/…) in the person's
// repositories, and the theme called "borderline".
package brand

import "runtime/debug"

const (
	// Name is the command people type, and the folder name used under
	// ~/.config and ~/.local/share.
	Name = "borderline"
	// Title is the name in the header and in sentences.
	Title = "Border-line"
)

// Version can be set for a release with -ldflags "-X ...brand.Version=v1".
// Otherwise it is what Go wrote into the program: a tag, or the date and the
// commit it was built from, with "+dirty" when there were changes on top.
var Version string

func init() {
	if Version != "" {
		return
	}
	Version = "dev"
	if b, ok := debug.ReadBuildInfo(); ok && b.Main.Version != "" && b.Main.Version != "(devel)" {
		Version = b.Main.Version
	}
}
