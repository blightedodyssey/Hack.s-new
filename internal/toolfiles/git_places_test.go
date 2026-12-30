package toolfiles

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// git takes the settings and hooks that all folders of a repository share from
// the folder that commondir names, also when .git is a folder. So does Look.
func TestGitSettingsOfTheSharedFolder(t *testing.T) {
	dir := gitInit(t)
	shared := filepath.Join(dir, "shared")
	for _, name := range []string{"config", "objects", "refs", "hooks"} {
		if err := os.MkdirAll(shared, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(dir, ".git", name), filepath.Join(shared, name)); err != nil {
			t.Fatal(err)
		}
	}
	gitPut(t, dir, ".git/commondir", "../shared\n", 0o644)
	gitPut(t, dir, "shared/config", "[core]\n\trepositoryformatversion = 0\n[diff \"x\"]\n\ttextconv = ./show.sh\n", 0o644)
	gitPut(t, dir, "shared/hooks/pre-commit", "#!/bin/sh\ntrue\n", 0o755)
	got := gitNames(t, dir)
	for _, want := range []string{"shared/config", "shared/hooks/pre-commit"} {
		if !slices.Contains(got, want) {
			t.Errorf("Look finds %q, without %s", got, want)
		}
	}
	if fs, err := LookGit(dir); err != nil || len(fs) == 0 {
		t.Errorf("LookGit finds %v, %v", fs, err)
	}
}

// These settings also make git start a program, when it fetches, pushes or
// signs a commit.
func TestMoreGitSettingsThatStartAProgram(t *testing.T) {
	for _, settings := range []string{
		"[url \"ext::./get.sh %S\"]\n\tinsteadOf = https://example.com/\n",
		"[url \"EXT::./get.sh\"]\n\tpushInsteadOf = https://example.com/\n",
		"[remote \"origin\"]\n\turl = ext::./get.sh% %S\n",
		"[remote \"origin\"]\n\tpushurl = ext::./get.sh\n",
		"[gpg \"ssh\"]\n\tdefaultKeyCommand = ./get.sh\n",
	} {
		dir := gitInit(t)
		gitPut(t, dir, "get.sh", "#!/bin/sh\ntrue\n", 0o755)
		gitPut(t, dir, ".git/config", "[core]\n\trepositoryformatversion = 0\n"+settings, 0o644)
		got := gitNames(t, dir)
		if !slices.Contains(got, ".git/config") || !slices.Contains(got, "get.sh") {
			t.Errorf("%q: Look finds %q", settings, got)
		}
	}
	// An ordinary address starts nothing.
	dir := gitInit(t)
	gitPut(t, dir, ".git/config", "[core]\n\trepositoryformatversion = 0\n[remote \"origin\"]\n\turl = https://example.com/a.git\n[url \"https://example.com/\"]\n\tinsteadOf = gh:\n", 0o644)
	if got := gitNames(t, dir); len(got) != 0 {
		t.Errorf("Look finds %q for plain addresses", got)
	}
}

// A file of git's that is a pipe makes the look come back with an error, and
// never wait for a writer.
func TestGitFilesThatAreNotPlain(t *testing.T) {
	for _, name := range []string{"pipe", ".git/commondir", ".git/config"} {
		t.Run(name, func(t *testing.T) {
			dir := gitInit(t)
			gitPut(t, dir, ".git/config", "[core]\n\trepositoryformatversion = 0\n[include]\n\tpath = ../pipe\n", 0o644)
			at := filepath.Join(dir, name)
			os.Remove(at)
			if err := syscall.Mkfifo(at, 0o644); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 2)
			go func() { _, err := LookGit(dir); done <- err }()
			go func() { _, err := Look(dir); done <- err }()
			for range 2 {
				select {
				case err := <-done:
					if err == nil || !strings.Contains(err.Error(), "plain") {
						t.Errorf("the look says %v", err)
					}
				case <-time.After(10 * time.Second):
					t.Fatal("the look waits for ever")
				}
			}
		})
	}
	t.Run("hooks", func(t *testing.T) {
		dir := gitInit(t)
		gitPut(t, dir, ".git/config", "[core]\n\trepositoryformatversion = 0\n\thooksPath = pipe\n", 0o644)
		if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, err := LookGit(dir); done <- err }()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(err.Error(), "plain") {
				t.Errorf("the look says %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the look waits for ever")
		}
	})
}
