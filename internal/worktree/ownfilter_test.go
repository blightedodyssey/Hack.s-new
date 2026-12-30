package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A filter in a project's own git settings stops copies and keep, and the
// message names the setting and where it can go instead. git-lfs, and a filter
// in the person's own settings, do not.
func TestAProjectsOwnFilterStopsCopies(t *testing.T) {
	root := project(t, ".gitattributes", "*.txt filter=x\n")
	run(t, root, "config", "filter.x.clean", "cat")
	_, err := Start(root)
	var f *FilterError
	if !errors.As(err, &f) || f.Setting != "filter.x.clean" || !strings.Contains(err.Error(), "~/.gitconfig") || !strings.Contains(err.Error(), "filter.x.clean") {
		t.Fatalf("%v", err)
	}
	if _, err := GoesIn(root); !errors.As(err, &f) {
		t.Errorf("nothing stops a look into the folder: %v", err)
	}

	// Also from a file of the project that the settings include.
	run(t, root, "config", "--unset", "filter.x.clean")
	put(t, root, "team.gitconfig", "[filter \"x\"]\n\tsmudge = cat\n")
	run(t, root, "config", "include.path", "../team.gitconfig")
	if _, err := Start(root); !errors.As(err, &f) || f.Setting != "filter.x.smudge" {
		t.Errorf("a filter from an included file: %v", err)
	}
	run(t, root, "config", "--unset", "include.path")
	run(t, root, "config", "filter.x.clean", "cat")

	// The same filter in the person's own settings.
	run(t, root, "config", "--unset", "filter.x.clean")
	global := filepath.Join(t.TempDir(), "gitconfig")
	run(t, root, "config", "--file", global, "filter.x.clean", "cat")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	if _, err := Start(root); err != nil {
		t.Errorf("a filter of the person's own: %v", err)
	}

	// git-lfs as it sets itself up in a project.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	standIn(t, newLFS, "cat")
	run(t, root, "config", "filter.lfs.clean", "git-lfs clean -- %f")
	run(t, root, "config", "filter.lfs.smudge", "git-lfs smudge -- %f")
	run(t, root, "config", "filter.lfs.process", "git-lfs filter-process")
	run(t, root, "config", "filter.lfs.required", "true")
	if _, err := Start(root); err != nil {
		t.Errorf("git-lfs: %v", err)
	}
	// A program of the project under that name is none.
	run(t, root, "config", "filter.lfs.clean", "./clean.sh")
	if _, err := Start(root); !errors.As(err, &f) || f.Setting != "filter.lfs.clean" {
		t.Errorf("a program called lfs: %v", err)
	}
}
