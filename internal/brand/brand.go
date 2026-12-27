// Package brand holds the program's name in one place, so renaming it is a
// one-line change.
package brand

const (
	// Name is the command people type, and the folder name used under
	// ~/.config and ~/.local/share.
	Name = "harness"
	// Title is the name shown in the header.
	Title = "harness"
)

// Version is set at build time with -ldflags "-X ...brand.Version=...".
var Version = "dev"
