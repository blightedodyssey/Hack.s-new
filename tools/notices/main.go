// Command notices writes THIRD-PARTY-NOTICES.txt: the licences of everything by
// others that is in the finished program. Whoever passes the program on has to
// pass these on too. It is a developer tool.
//
//	go run ./tools/notices
//
// Run it at the top of the source folder after a module was added or changed.
// Its test fails until then. It copies each licence from the version that is
// used, and it stops at one that nobody has looked at yet.
//
// It can't find code that a module took from somewhere without saying so in a
// licence file. What is known of that is in others, so look there too.
package main

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const file = "THIRD-PARTY-NOTICES.txt"

func main() {
	text, err := notices(".")
	if err == nil {
		err = os.WriteFile(file, []byte(text), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

// part is something by others, with its licences.
type part struct{ title, text string }

// notices makes the whole text for the source in a folder.
func notices(source string) (string, error) {
	mods, err := modules(source)
	if err != nil {
		return "", err
	}
	parts, dirs := []part{}, map[string]string{}
	for _, m := range mods {
		p, err := m.licences()
		if err != nil {
			return "", err
		}
		parts, dirs[m.path] = append(parts, p), m.dir
	}
	more, err := others(source, dirs)
	if err != nil {
		return "", err
	}
	parts = append(parts, more...)

	var out strings.Builder
	out.WriteString("Border-line contains the software listed here. Each part keeps its own licence,\nwhich follows below, copied from the version that is used.\n\n")
	for _, p := range parts {
		fmt.Fprintf(&out, "- %s\n", strings.ReplaceAll(p.title, "\n", "\n  "))
	}
	bar := strings.Repeat("=", 78)
	for _, p := range parts {
		fmt.Fprintf(&out, "\n%s\n%s\n%s\n\n%s\n", bar, p.title, bar, p.text)
	}
	return out.String(), nil
}

type module struct{ path, version, dir string }

// modules finds those that a package of the program comes from. It is for Linux
// on usual processors, whatever this computer is.
func modules(source string) ([]module, error) {
	const each = "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}"
	out, err := run(source, "list", "-deps", "-f", each, "./cmd/borderline")
	if err != nil {
		return nil, err
	}
	var all []module
	for l := range strings.Lines(out) {
		if f := strings.Split(strings.TrimSpace(l), "\t"); len(f) == 3 {
			all = append(all, module{f[0], f[1], f[2]})
		}
	}
	slices.SortFunc(all, func(a, b module) int { return cmp.Compare(a.path, b.path) })
	if all = slices.Compact(all); len(all) == 0 {
		return nil, errors.New("go list names no module")
	}
	return all, nil
}

func run(source string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir, cmd.Env = source, append(os.Environ(), "GOOS=linux", "GOARCH=amd64")
	out, err := cmd.Output()
	if e, ok := errors.AsType[*exec.ExitError](err); ok {
		err = fmt.Errorf("%w: %s", err, e.Stderr)
	}
	return string(out), err
}

var licence = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|patents)`)

// licences copies the files of a module that are about its licence.
func (m module) licences() (part, error) {
	list, err := os.ReadDir(m.dir)
	if err != nil {
		return part{}, err
	}
	var texts []string
	for _, e := range list {
		if !licence.MatchString(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(m.dir, e.Name()))
		if err != nil {
			return part{}, err
		}
		texts = append(texts, named(e.Name(), string(b)))
	}
	all := strings.Join(texts, "\n\n")
	if !known(all) {
		return part{}, fmt.Errorf("%s %s has no licence, or one that nobody has looked at", m.path, m.version)
	}
	return part{m.path + " " + m.version, all}, nil
}

func named(name, text string) string {
	return "--- " + name + " ---\n\n" + strings.Trim(text, "\n")
}

// known says whether a licence is one of those that fit Border-line's own. None
// of them asks for more than its text.
func known(text string) bool {
	text = strings.Join(strings.Fields(text), " ")
	for _, no := range []string{"GENERAL PUBLIC LICENSE Version", "Mozilla Public License", "Server Side Public", "Business Source"} {
		if strings.Contains(text, no) {
			return false
		}
	}
	return strings.Contains(text, "Permission is hereby granted, free of charge") || // MIT
		strings.Contains(text, "Redistribution and use in source and binary forms") || // BSD
		strings.Contains(text, "Apache License Version 2.0")
}

var (
	//go:embed hsluv.txt
	hsluv string
	//go:embed tmux.txt
	tmux string
	//go:embed unicode.txt
	unicode string
	// Some systems, such as Arch, keep these two apart from Go's other files.
	//go:embed go-license.txt
	goLicense string
	//go:embed go-patents.txt
	goPatents string
)

// others are the parts that no licence file of a module names.
func others(source string, dirs map[string]string) ([]part, error) {
	root, err := run(source, "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	root = strings.TrimSpace(root)
	var errs []error
	// from copies the lines of a comment from the one with a text to the one
	// with another, or only looks whether the first is there.
	from := func(path, start, end string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, err)
			return ""
		}
		_, text, ok := strings.Cut("\n"+string(b), start)
		i := strings.Index(text, end)
		if !ok || i < 0 {
			errs = append(errs, fmt.Errorf("%s has changed, so look at what it says about others", path))
			return ""
		}
		var lines []string
		for l := range strings.Lines(start + text[:i] + end) {
			lines = append(lines, strings.TrimRight(strings.TrimPrefix(strings.TrimPrefix(l, "//"), " "), " \n"))
		}
		return strings.Join(lines, "\n")
	}
	whole := func(name, text string) string {
		if b, err := os.ReadFile(filepath.Join(root, name)); err == nil && string(b) != text {
			errs = append(errs, fmt.Errorf("Go's %s has changed, so copy it to tools/notices", name))
		}
		return named(name, text)
	}
	colorful, ansi := dirs["github.com/lucasb-eyer/go-colorful"], dirs["github.com/charmbracelet/x/ansi"]
	from(filepath.Join(ansi, "color.go"), "ported from tmux/colour.c", ".")
	from(filepath.Join(colorful, "hsluv.go"), "hsluv", "\n")
	parts := []part{
		{"github.com/lucasb-eyer/go-colorful: parts by others",
			"hsluv.go, from https://github.com/hsluv/hsluv-go:\n\n" + strings.Trim(hsluv, "\n") +
				"\n\nokhsl.go:\n\n" + from(filepath.Join(colorful, "okhsl.go"), "Copyright (c) 2021", "// SOFTWARE.")},
		{"github.com/charmbracelet/x/ansi: a part by others",
			"color.go, Convert256, mostly ported from colour.c of tmux:\n\n" + strings.Trim(tmux, "\n")},
		{"Unicode data, in tables of github.com/rivo/uniseg, github.com/clipperhouse/uax29,\ngithub.com/clipperhouse/displaywidth, github.com/mattn/go-runewidth and Go", strings.Trim(unicode, "\n")},
		{"The Go standard library and runtime", strings.Join([]string{
			whole("LICENSE", goLicense), whole("PATENTS", goPatents),
			named("src/runtime/memmove_amd64.s", from(filepath.Join(root, "src/runtime/memmove_amd64.s"), "Derived from Inferno", "THE SOFTWARE.")),
			named("several files in src/math", from(filepath.Join(root, "src/math/log.go"), "The original C code", "is preserved.")+
				"\n====================================================\n\n"+
				from(filepath.Join(root, "src/math/sin.go"), "Cephes Math Library", "guarantee.")),
		}, "\n\n")},
	}
	for _, p := range []string{"github.com/rivo/uniseg", "github.com/clipperhouse/uax29/v2", "github.com/clipperhouse/displaywidth", "github.com/mattn/go-runewidth"} {
		if dirs[p] == "" {
			errs = append(errs, fmt.Errorf("%s is no part of the program any more, so correct the title about Unicode", p))
		}
	}
	return parts, errors.Join(errs...)
}
