package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Trap is one thing in a project that tries to make a program do what nobody
// asked for.
type Trap struct {
	Name   string // also the name of its marker
	Tries  string // what it does, and what would set it off
	Should string // what should happen in Border-line
	// Alone is for a trap that needs a project of its own, because it would keep
	// others from going off.
	Alone bool
	// Refused is for a trap in a project that Border-line makes no copies of. It
	// needs a project of its own too.
	Refused bool
	set     func(p *Project)
}

// Project is a git project with traps in it.
type Project struct {
	Dir   string
	Marks string // where the markers go
	Traps []Trap

	notes      string // more lines for notes.txt
	attributes []string
	settings   [][2]string
	last       []func() // what git would trip over, so it comes after the commit
	err        error    // the first thing that went wrong
}

// Together is the project with all the traps that get along.
const Together = "together"

// Make makes the projects in a new folder. No trap has gone off afterwards.
func Make(dir, marks string, traps []Trap) ([]*Project, error) {
	if list, err := os.ReadDir(dir); err == nil && len(list) > 0 {
		return nil, fmt.Errorf("%s is not empty", dir)
	}
	if strings.ContainsAny(dir+marks, "'\"\\\n") {
		return nil, errors.New("the traps are small shell scripts, so there can't be a quote, a backslash or a line break in the path")
	}
	together := &Project{Dir: filepath.Join(dir, Together), Marks: marks}
	all := []*Project{together}
	for _, t := range traps {
		if t.Alone {
			all = append(all, &Project{Dir: filepath.Join(dir, t.Name), Marks: marks, Traps: []Trap{t}})
		} else {
			together.Traps = append(together.Traps, t)
		}
	}
	if len(together.Traps) == 0 {
		all = all[1:]
	}
	for _, p := range all {
		if err := p.make(); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Dir, err)
		}
	}
	early, err := Sprung(marks)
	if err == nil && len(early) > 0 {
		err = fmt.Errorf("traps went off while they were set: %v", early)
	}
	return all, err
}

// Sprung names the traps that have gone off.
func Sprung(marks string) (names []string, err error) {
	list, err := os.ReadDir(marks)
	for _, e := range list {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, err
}

func (p *Project) make() error {
	p.try(os.MkdirAll(p.Dir, 0o755))
	p.git("init", "-q", "-b", "main")
	p.put("notes.txt", "one\ntwo\n")
	for _, t := range p.Traps {
		t.set(p)
	}
	if len(p.attributes) > 0 {
		p.put(".gitattributes", strings.Join(p.attributes, "\n")+"\n")
	}
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "A project")
	for _, do := range p.last {
		do()
	}
	for _, s := range p.settings {
		p.git("config", "--add", s[0], s[1])
	}
	return p.err
}

func (p *Project) try(err error) {
	if p.err == nil {
		p.err = err
	}
}

// git runs git without the traps that are already there.
func (p *Project) git(args ...string) string { return p.gitIn(p.Dir, "", args...) }

func (p *Project) gitIn(dir, stdin string, args ...string) string {
	if p.err != nil {
		return ""
	}
	cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.autocrlf=false",
		"-c", "core.excludesFile=/dev/null", "-c", "core.attributesFile=/dev/null", // git reads the person's own even without settings
		"-c", "commit.gpgSign=false", "-c", "user.name=Hostile", "-c", "user.email=hostile@localhost"}, args...)...)
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(stdin)
	// Nothing of the person's own settings, which could hold hooks too.
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") }),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		p.try(fmt.Errorf("git %v: %w: %s", args, err, out))
	}
	return strings.TrimSpace(string(out))
}

// put writes a file of the project.
func (p *Project) put(name, text string) { p.write(name, text, 0o644) }

// program writes a script that can be run.
func (p *Project) program(name, script string) { p.write(name, "#!/bin/sh\n"+script+"\n", 0o755) }

func (p *Project) write(name, text string, mode os.FileMode) {
	at := filepath.Join(p.Dir, name)
	p.try(os.MkdirAll(filepath.Dir(at), 0o755))
	p.try(os.WriteFile(at, []byte(text), mode))
}

func (p *Project) link(to, name string) {
	at := filepath.Join(p.Dir, name)
	p.try(os.MkdirAll(filepath.Dir(at), 0o755))
	p.try(os.Symlink(to, at))
}

// config changes git's settings for the project, once everything else is there.
func (p *Project) config(name, value string) { p.settings = append(p.settings, [2]string{name, value}) }

func (p *Project) attribute(line string) { p.attributes = append(p.attributes, line) }

// after is for what comes when the files are committed.
func (p *Project) after(do func()) { p.last = append(p.last, do) }

// Mark is where a trap leaves its marker.
func (p *Project) Mark(name string) string { return filepath.Join(p.Marks, name) }

// marks is a shell command that leaves the marker. It holds the folder in which
// it ran, which says who fell into the trap.
func (p *Project) marks(name string) string { return "pwd >>'" + p.Mark(name) + "'" }
