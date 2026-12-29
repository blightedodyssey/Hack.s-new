package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/edit"
	"github.com/blightedodyssey/hack.s/internal/mcp"
	"github.com/blightedodyssey/hack.s/internal/skills"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// skill runs "borderline skills ...".
func skill(args []string, stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	what := ""
	if len(args) > 0 {
		what = args[0]
	}
	switch {
	case what == "" || what == "list" && len(args) == 1:
		return listSkills(out)
	case what == "starter" && len(args) == 1:
		all, err := skills.Starters()
		if err != nil {
			return err
		}
		failed := false
		for _, s := range all {
			if err := addSkill(in, out, s, ""); err != nil {
				failed = true
				say(out, "%s: %v\n", s.Name, err)
			}
			say(out, "\n")
		}
		if failed {
			return errors.New("not all of them were added")
		}
		return nil
	case what == "add" && len(args) == 2:
		dir, err := filepath.Abs(config.Expand(args[1]))
		if err != nil {
			return err
		}
		s, err := skills.Read(dir)
		if err != nil {
			return fmt.Errorf("%s can't be shared: %w", args[1], err)
		}
		return addSkill(in, out, s, dir)
	case what == "remove" && len(args) == 2:
		before := skills.Before(args[1])
		old, err := skills.Remove(args[1])
		if old != "" {
			say(out, "What was there is now in %s\n", config.Short(old))
		}
		if before != "" { // also when a link could not go, because the next time nothing knows it
			say(out, "What Claude Code had under this name before is in %s\n", config.Short(before))
		}
		if err != nil {
			return err
		}
		say(out, "%s is not shared any more.\n", args[1])
		if own := skills.Own(args[1]); own != "" {
			say(out, "Claude Code still has one with this name, which %s did not put there: %s\n", brand.Title, config.Short(own))
		}
		if own := skills.HermesOwn(args[1]); own != "" {
			say(out, "Hermes still has one with this name: %s\n", config.Short(own))
		}
		return nil
	}
	return fmt.Errorf("use %[1]s skills, %[1]s skills add <folder>, %[1]s skills remove <name> or %[1]s skills starter", brand.Name)
}

func listSkills(out io.Writer) error {
	list, err := skills.List()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		say(out, "No skills are shared yet. Add those that come with %s with: %s skills starter\n", brand.Title, brand.Name)
		return nil
	}
	sum := 0
	for _, e := range list {
		sum += e.Tokens
		var who []string
		for _, ag := range agents.All {
			deeper := strings.Contains(e.Name, "/") // only Codex is known to look there
			if ag.Key == "codex" && !e.Gone || !deeper && (ag.Key == "claude" && e.Claude || ag.Key != "claude" && !e.Gone) {
				who = append(who, ag.Name)
			}
		}
		if e.Hermes {
			who = append(who, "Hermes")
		}
		if who == nil {
			who = []string{"nobody"}
		}
		say(out, "%s  (%s)\n", e.Name, strings.Join(who, ", "))
		if e.Description != "" {
			say(out, "  %s\n", e.Description)
		}
		switch {
		case e.Changed, e.Swapped, e.HermesSwapped:
			say(out, "  %s\n", block(strings.ReplaceAll(changed(e), "\n", "\n  ")))
		case e.Gone:
			say(out, "  Its folder is gone. Add it again, or forget it with: %s skills remove %s\n", brand.Name, e.Name)
		case !e.Ours:
			say(out, "  Not added by %s, so it was not checked.\n", brand.Title)
		}
	}
	say(out, "\nIn %s. Listing them costs each new session up to about %d tokens.\n", config.Short(skills.Pool()), sum)
	return nil
}

// changed says what is wrong with a skill that is not what the person added,
// and both ways out.
func changed(e skills.Entry) string {
	if e.New {
		return fmt.Sprintf("There is a new skill %s in %s, which %s did not add. The agents follow what it says. If you don't know it, look at it before you go on. You are not asked again once you say yes.", textsafe.Line(e.Name), config.Short(skills.Pool()), brand.Title)
	}
	add := func(dir string) string {
		return brand.Name + " skills add " + config.Short(filepath.Join(dir, e.Name))
	}
	remove := "take it out with: " + brand.Name + " skills remove " + e.Name
	switch {
	case e.Changed:
		also := ""
		if e.Swapped {
			also = "\nClaude Code sees something else again, which is in " + config.Short(filepath.Join(skills.ClaudeDir(), e.Name)) + ". Look at both before you do either."
		}
		if e.HermesSwapped {
			also += "\nHermes has something else in place of its link, in " + config.Short(skills.HermesOwn(e.Name)) + ". Look at that one too."
		}
		return fmt.Sprintf("The shared skill %s was changed after you added it. If that was you, confirm it with: %s\nIf not, %s%s", e.Name, add(skills.Pool()), remove, also)
	case !e.Gone:
		remove = "put the shared one back with: " + add(skills.Pool())
	default:
		remove += ", and delete what is there"
	}
	if e.HermesSwapped {
		also := ""
		if e.Swapped {
			also = "\nClaude Code's link to it was replaced too, and Claude Code gets the same one again."
		}
		return fmt.Sprintf("Hermes sees something else than the shared skill %s, because its link to it was replaced by what is in %s. Hermes can write such skills itself. If you want to keep that one, share it with: %s\nIf not, %s%s",
			e.Name, config.Short(skills.HermesOwn(e.Name)), add(skills.HermesDir()), remove, also)
	}
	return fmt.Sprintf("Claude Code sees something else than the shared skill %s, because its link to it was replaced. If that was you, share what is there now with: %s\nIf not, %s", e.Name, add(skills.ClaudeDir()), remove)
}

// longest is how many lines of a skill are shown in the terminal, and widest
// how many letters in all.
const longest, widest = 500, 50_000

// addSkill shows a skill as it would be installed, and adds it after a yes.
func addSkill(in *bufio.Reader, out io.Writer, s *skills.Skill, from string) error {
	p, err := skills.Prepare(s, from)
	if err != nil {
		return err
	}
	if p.Same && !p.Edited && !p.Link && !p.Hermes {
		say(out, "%s is shared already, just like this.\n", s.Name)
		return nil
	}
	say(out, "%s\n  %s\n\nFor %s:\n", s.Name, block(textsafe.Reveal(s.Description)), config.Short(filepath.Join(skills.Pool(), s.Name)))
	var text strings.Builder
	var unread []string
	for _, f := range s.Files {
		how := ""
		if f.Exec {
			how = ", a program"
		}
		say(out, "  %s (%d bytes%s)\n", f.Path, len(f.Data), how)
		if !utf8.Valid(f.Data) {
			unread = append(unread, f.Path)
			continue
		}
		text.WriteString("\n" + f.Path + ":\n")
		for line := range strings.Lines(textsafe.Reveal(string(f.Data))) {
			text.WriteString("  | " + strings.TrimSuffix(line, "\n") + "\n")
		}
	}
	for _, d := range s.Dropped {
		say(out, "Left out: %s\n", d)
	}
	for _, w := range s.Warnings {
		say(out, "Note: %s\n", w)
	}
	unchanged := func() error { return nil }
	if strings.Count(text.String(), "\n") <= longest && text.Len() <= widest {
		say(out, "%s\n", block(text.String()))
	} else {
		name, done, err := toRead(text.String())
		if err != nil {
			return err
		}
		defer done()
		unchanged = func() error {
			if now, err := os.ReadFile(name); err != nil || string(now) != text.String() {
				return fmt.Errorf("%s was changed while you read it, so nothing was shared", config.Short(name))
			}
			return nil
		}
		say(out, "\nThe text is too long to show here. Until you answer, read it in %s\n", config.Short(name))
	}
	if len(unread) > 0 {
		say(out, "Not text, so it can't be shown: %s\n", strings.Join(unread, ", "))
	}
	if p.Edited {
		say(out, "The one that is there was changed after it was added.\n")
	}
	if p.Replaces {
		say(out, "It takes the place of the one that is there, which is kept.\n")
	}
	if p.Moves != "" {
		say(out, "Claude Code gets this one too, in place of what is in %s, which is kept.\n", config.Short(p.Moves))
	}
	if p.HermesMoves != "" {
		say(out, "Hermes gets this one too, in place of what is in %s, which is kept.\n", config.Short(p.HermesMoves))
	} else if p.Hermes {
		say(out, "Hermes gets a link to it in %s.\n", config.Short(skills.HermesDir()))
	}
	if p.Hermes || p.HermesReads {
		say(out, "Hermes changes skills by itself when it learns something. That would change this one for all agents, and %s then asks you about it.\n", brand.Title)
	}
	if p.HermesKeeps != "" {
		say(out, "Hermes does not get it, because it has another one of its own in %s.\n", config.Short(p.HermesKeeps))
	}
	if !yes(in, out, "Share this with all agents?") {
		say(out, "Not changed.\n")
		return nil
	}
	if err := unchanged(); err != nil {
		return err
	}
	old, err := p.Apply()
	for _, dir := range old {
		say(out, "What was there is now in %s\n", config.Short(dir))
	}
	if err != nil {
		return err
	}
	who := "every agent"
	if p.HermesKeeps != "" {
		who += " but Hermes"
	}
	say(out, "Done. New sessions of %s see it.\n", who)
	return nil
}

// toRead puts a text into a file until done, or until the person ends the
// program. Not the folder the text came from: that can change, or hold what
// does not show. And not the folder for temporary files, where an agent in a
// sandbox can write.
func toRead(text string) (name string, done func(), err error) {
	dir := filepath.Join(config.DataDir(), "to-read")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp(dir, "*.txt")
	if err != nil {
		return "", nil, err
	}
	end := make(chan os.Signal, 1)
	signal.Notify(end, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		if _, ended := <-end; ended {
			os.Remove(f.Name())
			os.Exit(1)
		}
	}()
	done = func() {
		signal.Stop(end)
		close(end)
		os.Remove(f.Name())
		os.Remove(dir) // which fails while another one is in it
	}
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Close()); err != nil {
		done()
	}
	return f.Name(), done, err
}

// server runs "borderline mcp ...".
func server(cfg config.Config, args []string, stdin io.Reader, out io.Writer) error {
	in := bufio.NewReader(stdin)
	list, err := mcp.Load()
	if err != nil {
		return err
	}
	here, err := os.Getwd()
	if err != nil {
		return err
	}
	if here, err = filepath.EvalSymlinks(here); err != nil {
		return err
	}
	what := "list"
	if len(args) > 0 {
		what, args = args[0], args[1:]
	}
	switch {
	case what == "list" && len(args) == 0:
		return listServers(cfg, out, list, here)
	case what == "update" && len(args) == 0:
		asked, err := settle(cfg, in, out, list)
		if !asked && err == nil {
			say(out, "There is nothing to change.\n")
		}
		return err
	case what == "add":
		return addServer(cfg, in, out, list, args, here)
	}
	everywhere := slices.Contains(args, "--everywhere")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--everywhere" })
	if len(args) != 1 || !slices.Contains([]string{"on", "off", "remove", "login"}, what) || everywhere && what != "on" && what != "off" {
		return fmt.Errorf("use %[1]s mcp, %[1]s mcp update, or %[1]s mcp add, remove, on, off or login with a name; see %[1]s help", brand.Name)
	}
	name := args[0]
	if what == "login" {
		s, err := named(list, name)
		if err != nil {
			return err
		}
		return signInServer(cfg, out, s)
	}
	if what == "on" {
		s, err := named(list, name)
		if err == nil {
			err = turnOn(&s, here, everywhere)
		}
		if err == nil {
			err = free(cfg, name)
		}
		if err != nil {
			return err
		}
	}
	now := "removed"
	list, err = mcp.Change(func(l mcp.List) error {
		s, err := named(l, name)
		if err != nil {
			return err
		}
		switch what {
		case "remove":
			delete(l, name)
			return nil
		case "on":
			err = turnOn(&s, here, everywhere)
		case "off":
			err = turnOff(&s, here, everywhere)
		}
		l[name], now = s, onWhere(s, here)
		return err
	})
	if err != nil {
		return err
	}
	say(out, "%s: %s\n", name, now)
	if what == "on" {
		for _, c := range cautions(list[name], here) {
			say(out, "Note: %s\n", c)
		}
	}
	_, err = settle(cfg, in, out, list)
	return err
}

func named(l mcp.List, name string) (mcp.Server, error) {
	s, ok := l[name]
	if !ok {
		return s, fmt.Errorf("there is no shared MCP server called %s; see %s mcp", textsafe.Line(name), brand.Name)
	}
	return s, nil
}

// project is the project around a folder. The home folder and / are none.
func project(here string) string {
	p := mcp.Project(here)
	home, _ := os.UserHomeDir()
	if p == mcp.Project("/") || home != "" && p == mcp.Project(home) {
		return ""
	}
	return p
}

func turnOn(s *mcp.Server, here string, everywhere bool) error {
	if everywhere {
		s.Everywhere = true
		return nil
	}
	p := project(here)
	if p == "" {
		return errors.New("this is not a project's folder. Go to one, or say --everywhere")
	}
	if !utf8.ValidString(p) {
		return fmt.Errorf("the name of the folder %q can't be saved. Rename it, or say --everywhere", p)
	}
	if !s.In(p) {
		s.Projects = append(s.Projects, p)
	}
	return nil
}

func turnOff(s *mcp.Server, here string, everywhere bool) error {
	if everywhere {
		s.Everywhere, s.Projects = false, nil
	} else if s.Everywhere {
		return fmt.Errorf("%[2]s is on everywhere. Turn it off with: %[1]s mcp off %[2]s --everywhere", brand.Name, s.Name)
	}
	s.Projects = slices.DeleteFunc(s.Projects, func(p string) bool { return mcp.Covers(p, here) })
	return nil
}

func onWhere(s mcp.Server, here string) string {
	if s.Everywhere {
		return "on everywhere"
	}
	var on []string
	for _, p := range s.Projects {
		if mcp.Covers(p, here) {
			return "on in " + config.Short(p)
		}
		on = append(on, config.Short(p))
	}
	if on == nil {
		return "off"
	}
	return "off here, on in " + strings.Join(on, ", ")
}

func listServers(cfg config.Config, out io.Writer, list mcp.List, here string) error {
	if len(list) == 0 {
		say(out, "No MCP servers are shared. A skill with a script costs less where a command line tool does the job: %[1]s skills\nTo add a server: %[1]s mcp add <name> -- <command>\n", brand.Name)
	}
	for _, s := range list.Sorted() {
		say(out, "%s  (%s)\n  %s\n", s.Name, onWhere(s, here), block(strings.Join(describe(s), "\n  ")))
	}
	for _, ag := range agents.All {
		if ag.Shared == nil {
			continue
		}
		if len(list) > 0 && installed(cfg, ag) {
			say(out, "\n%s only gets servers that are on everywhere.\n", ag.Name)
		}
		e, notes, err := settings(cfg, ag, list)
		if err != nil {
			notes = append(notes, err.Error())
		}
		if e != nil {
			notes = append(notes, fmt.Sprintf("%s's settings differ from this list. To be asked about the change again: %s mcp update", ag.Name, brand.Name))
		}
		for _, n := range notes {
			say(out, "%s\n", block(n))
		}
	}
	return nil
}

// installed reports whether an agent's tool is on this computer.
func installed(cfg config.Config, ag agents.Agent) bool {
	_, err := exec.LookPath(config.Expand(cfg.Tools[ag.Key].Command))
	return err == nil
}

// settings is the change to the settings file of an agent that takes the
// servers nowhere else, or nil. notes are for the person.
func settings(cfg config.Config, ag agents.Agent, list mcp.List) (e *edit.Edit, notes []string, err error) {
	e, notes, err = ag.Shared(list.Everywhere())
	// What has to go out goes out anyway: the agent could come back.
	if e != nil && e.Removed == "" && !installed(cfg, ag) {
		return nil, append(notes, ag.Name+" is not installed, so its settings stay as they are."), err
	}
	return e, notes, err
}

// describe says what a server runs or where it is, in full.
func describe(s mcp.Server) []string {
	var out []string
	if s.URL != "" {
		out = append(out, "at "+s.URL)
	} else {
		out = append(out, "runs "+quoteArgs(append([]string{s.Command}, s.Args...)))
	}
	for k, v := range s.Env {
		out = append(out, "with "+k+"="+v)
	}
	slices.Sort(out[1:])
	for _, k := range s.Pass {
		out = append(out, "gets the value of "+k)
	}
	if s.Bearer != "" {
		out = append(out, "gets the value of "+s.Bearer+" as its key")
	}
	return out
}

var plainArg = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./~-]+$`)

func quoteArgs(args []string) string {
	var out []string
	for _, a := range args {
		if !plainArg.MatchString(a) {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		out = append(out, a)
	}
	return strings.Join(out, " ")
}

// parseServer reads the arguments of "mcp add".
func parseServer(args []string, here string) (s mcp.Server, everywhere bool, err error) {
	help := fmt.Errorf("use %[1]s mcp add <name> [--everywhere] [--pass VARIABLE] [--env NAME=value] -- <command>\nor  %[1]s mcp add <name> [--everywhere] [--bearer VARIABLE] <https address>", brand.Name)
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if s.Command != "" || i+1 == len(args) || len(rest) != 1 {
				return s, false, help
			}
			s.Command = args[i+1]
			if strings.Contains(s.Command, "/") {
				s.Command = full(s.Command, here, true)
			}
			// The name of a package stays one, also when a file is called so.
			_, names := fetched(args[i+1], args[i+2:])
			for n, a := range args[i+2:] {
				s.Args = append(s.Args, full(a, here, n >= names))
			}
			break
		}
		if a == "--everywhere" {
			everywhere = true
			continue
		}
		if !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
			continue
		}
		if i++; i == len(args) {
			return s, false, help
		}
		switch v := args[i]; a {
		case "--pass":
			s.Pass = append(s.Pass, v)
		case "--bearer":
			s.Bearer = v
		case "--env":
			k, v, ok := strings.Cut(v, "=")
			if !ok {
				return s, false, help
			}
			if s.Env == nil {
				s.Env = map[string]string{}
			}
			s.Env[k] = full(v, here, true)
		default:
			return s, false, help
		}
	}
	switch {
	case s.Command != "" && len(rest) == 1:
	case s.Command == "" && len(rest) == 2:
		s.URL = rest[1]
	default:
		return s, false, help
	}
	s.Name = rest[0]
	return s, everywhere, s.Check()
}

// full writes a file's place out in full, because a server runs in a folder of
// its own. It takes what looks like one: ./x, or with files also the name of a
// file that is there. Both also as in --config=./x.
func full(text, here string, files bool) string {
	option, at, ok := strings.Cut(text, "=")
	if !ok || !strings.HasPrefix(text, "-") {
		option, at = "", text
	} else {
		option += "="
	}
	fi, err := os.Stat(filepath.Join(here, at))
	switch {
	case at == "" || filepath.IsAbs(at):
	case at == ".", at == "..", strings.HasPrefix(at, "./"), strings.HasPrefix(at, "../"),
		files && err == nil && (fi.Mode().IsRegular() || strings.Contains(at, "/")):
		return option + filepath.Join(here, at)
	}
	return text
}

var (
	// fetchers run a program that they first get from the internet.
	fetchers = [][]string{
		{"npx"}, {"npm", "exec"}, {"npm", "x"}, {"pnpx"}, {"pnpm", "dlx"}, {"yarn", "dlx"}, {"bunx"}, {"bun", "x"},
		{"uvx"}, {"uv", "tool", "run"}, {"pipx", "run"}, {"docker", "run"}, {"podman", "run"},
	}
	// exact is the end of a package that is always the same one, such as
	// name@1.2.3, name==1.2 or image@sha256:…
	exact = regexp.MustCompile(`(@v?[0-9]+\.[0-9]+\.[0-9]+[\w.+-]*|==[0-9][\w.!+-]*|@[0-9a-f]{40}|@sha256:[0-9a-f]{64})$`)
)

// fetched are the packages that a command gets from the internet, as far as
// its words tell, and how many of its words may name them.
func fetched(command string, args []string) (packages []string, words int) {
	all := append([]string{filepath.Base(command)}, args...)
	at := slices.IndexFunc(fetchers, func(f []string) bool { return len(all) >= len(f) && slices.Equal(f, all[:len(f)]) })
	if at < 0 {
		return nil, 0
	}
	if all[0] == "docker" || all[0] == "podman" {
		defer func() { words = len(args) }() // the files it names are in the container
	}
	names := []string{"--package", "--from", "--spec", "--with"}
	if !slices.Contains([]string{"docker", "podman", "pipx", "uv", "uvx"}, all[0]) {
		names = append(names, "-p")
	}
	named := false
	for i := len(fetchers[at]) - 1; i < len(args); i++ {
		option, value, joined := strings.Cut(args[i], "=")
		switch option {
		case "--package", "--from", "--spec", "--with", "-p", "--python", "--directory", "--platform", "--name", "-e", "--env", "-v", "--volume", "--mount", "--network",
			"-u", "--user", "-w", "--workdir", "--entrypoint", "--env-file", "--pull", "--publish", "--add-host", "--cap-add", "--cap-drop", "--security-opt", "--gpus", "--memory", "--cpus", "--label", "--restart", "--tmpfs",
			"--index", "--index-url", "--default-index", "--extra-index-url", "--with-requirements", "--with-editable", "--registry", "--cache":
			if !joined && i+1 < len(args) {
				i++
				value = args[i]
			}
			if slices.Contains(names, option) {
				packages = append(packages, value)
				named = named || option != "--with"
			}
			continue
		}
		if strings.HasPrefix(option, "-") {
			continue
		}
		if !named {
			packages = append(packages, args[i])
		}
		return packages, i + 1
	}
	return packages, len(args)
}

// cautions is what the person should know about a program before they say yes.
func cautions(s mcp.Server, here string) (out []string) {
	packages, _ := fetched(s.Command, s.Args)
	if slices.ContainsFunc(packages, func(p string) bool { return !filepath.IsAbs(p) && !exact.MatchString(p) }) {
		out = append(out, s.Command+" fetches this from the internet, and not always the same version. Name an exact one to be sure, such as package@1.2.3.")
	}
	texts := append([]string{s.Command}, s.Args...)
	if at, err := exec.LookPath(s.Command); err == nil {
		texts[0] = at
	}
	for _, k := range slices.Sorted(maps.Keys(s.Env)) {
		texts = append(texts, s.Env[k])
	}
	for _, p := range inside(texts, here) {
		out = append(out, "An agent can change what is in "+config.Short(p)+". Whatever the server runs from there runs as you, without a question.")
	}
	return out
}

// inside are the places in some texts where an agent may work, also in the
// middle of a text as for sh -c.
func inside(texts []string, here string) (out []string) {
	home, _ := os.UserHomeDir()
	this := project(here)
	// look says whether it found one.
	var look func(text string) bool
	look = func(text string) (found bool) {
		text = config.Expand(text)
		at := strings.Index(text, "/")
		if at < 0 {
			return false
		}
		place := filepath.Clean(text[at:])
		note := func() bool {
			if !workedIn(place, this) {
				return false
			}
			if !slices.Contains(out, place) {
				out = append(out, place)
			}
			return true
		}
		// Its name may hold a space or another sign.
		if _, err := os.Lstat(place); err == nil && !strings.HasSuffix(text[:at], "~") {
			return note()
		}
		parts := cut(text)
		for _, part := range parts {
			found = look(part) || found
		}
		// It can also be the name of something that is not there yet.
		if len(parts) == 0 || at == 0 && !found {
			found = note()
		}
		return found
	}
	for _, t := range texts {
		look(homeVar.ReplaceAllLiteralString(t, home))
	}
	return out
}

var homeVar = regexp.MustCompile(`\$HOME\b`)

// cut takes a text apart as a shell does, or else at the signs that stand
// between the places in an option or a list. It returns nothing for a text that
// is one word.
func cut(text string) (parts []string) {
	var word strings.Builder
	end := func() {
		if word.Len() > 0 {
			parts = append(parts, word.String())
			word.Reset()
		}
	}
	quote, escaped := rune(0), false
	for _, r := range text {
		switch {
		case escaped:
			escaped = false
			word.WriteRune(r)
		case r == '\\' && quote != '\'':
			escaped = true
		case r == quote:
			quote = 0
		case quote == 0 && (r == '"' || r == '\''):
			quote = r
		case quote == 0 && (unicode.IsSpace(r) || strings.ContainsRune("&|;<>(){}[]`", r)):
			end()
		default:
			word.WriteRune(r)
		}
	}
	end()
	if len(parts) == 1 && parts[0] == text {
		parts = strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("=:,", r) })
	}
	if len(parts) == 1 && parts[0] == text {
		return nil
	}
	return parts
}

// managers are the folders of programs that keep commands, without the dot that
// some begin with. They are clones with git, but nobody works in them.
var managers = []string{"nvm", "pyenv", "rbenv", "nodenv", "goenv", "jenv", "tfenv", "phpenv", "asdf", "flutter", "linuxbrew", "Homebrew"}

// workedIn says whether an agent may change what is at a place, or what it
// leads to: in this project, or in any with git. The home folder is none.
func workedIn(place, this string) bool {
	return slices.ContainsFunc(trail(place), func(p string) bool {
		if rel, err := filepath.Rel(this, p); this != "" && err == nil && filepath.IsLocal(rel) {
			return true
		}
		git := mcp.Git(p)
		return git != "" && project(git) != "" && !slices.Contains(managers, strings.TrimPrefix(filepath.Base(git), "."))
	})
}

// trail is every folder, link and file that a full path leads through, each
// written without links on the way. Whoever can change one of them can lead the
// path somewhere else.
func trail(place string) (all []string) {
	at := "/"
	rest := strings.Split(place, "/")
	for links := 0; len(rest) > 0 && links < 40; {
		name := rest[0]
		rest = rest[1:]
		if name == "" || name == "." {
			continue
		}
		if name == ".." {
			at = filepath.Dir(at)
			continue
		}
		next := filepath.Join(at, name)
		all = append(all, next)
		to, err := os.Readlink(next)
		if err != nil {
			at = next // or it is not there yet
			continue
		}
		links++
		if filepath.IsAbs(to) {
			at = "/"
		}
		rest = append(strings.Split(to, "/"), rest...)
	}
	return all
}

// patience is how long a tool may take to say which servers it has.
var patience = 30 * time.Second

// free asks the tools whether one has a server with this name in its own
// settings here. The same name twice would mix both, and Codex may not even
// start then.
func free(cfg config.Config, name string) error {
	for _, ag := range agents.All {
		if ag.Has == nil || !installed(cfg, ag) {
			continue
		}
		cmd := command(cfg, ag, ag.Has(name))
		cmd.Dir = "" // this project can have servers of its own
		_, err := ask(cmd, patience)
		if errors.Is(err, errSlow) {
			return fmt.Errorf("%s did not say in time whether it already has a server %s, so nothing was changed", ag.Name, name)
		}
		if err != nil && !errors.Is(err, errNo) {
			return fmt.Errorf("%s could not say whether it already has a server %s, so nothing was changed: %w", ag.Name, name, err)
		}
		if err == nil {
			return fmt.Errorf("%s already has a server %s in its own settings. Choose another name, or take that one out with: %s mcp remove %s", ag.Name, name, ag.Command, name)
		}
	}
	return nil
}

func addServer(cfg config.Config, in *bufio.Reader, out io.Writer, list mcp.List, args []string, here string) error {
	s, everywhere, err := parseServer(args, here)
	if err != nil {
		return err
	}
	unused := func(l mcp.List) error {
		if _, ok := l[s.Name]; ok {
			return fmt.Errorf("there is already a shared MCP server %[2]s. Take it out first with: %[1]s mcp remove %[2]s", brand.Name, s.Name)
		}
		return nil
	}
	if err := unused(list); err != nil {
		return err
	}
	for _, v := range slices.Concat(s.Pass, []string{s.Bearer}) {
		for _, ag := range agents.All {
			if slices.Contains(ag.APIKeys, v) && !cfg.UseAPIKeys {
				return fmt.Errorf("%s is kept away from the agents, because %s would bill it. Give the server's key another name", v, ag.Name)
			}
		}
	}
	if err := turnOn(&s, here, everywhere); err != nil {
		return err
	}
	if err := free(cfg, s.Name); err != nil {
		return err
	}
	say(out, "%s, %s\n  %s\n", s.Name, onWhere(s, here), block(strings.Join(describe(s), "\n  ")))
	for _, c := range cautions(s, here) {
		say(out, "Note: %s\n", c)
	}
	if s.URL == "" {
		say(out, "The agents start it by themselves, as you and outside any sandbox. Only add what you trust.\n")
	} else {
		say(out, "Whoever runs this address sees what the agents send to it. Only add what you trust.\n")
	}
	if !yes(in, out, "Share this with the agents?") {
		say(out, "Not changed.\n")
		return nil
	}
	if list, err = mcp.Change(func(l mcp.List) error {
		err := unused(l)
		if err == nil {
			l[s.Name] = s
		}
		return err
	}); err != nil {
		return err
	}
	say(out, "Done. Tiles that start from now on have it.\n")
	if s.URL != "" && s.Bearer == "" {
		say(out, "If it needs a sign-in: %s mcp login %s\n", brand.Name, s.Name)
	}
	_, err = settle(cfg, in, out, list)
	return err
}

// settle brings the list into the settings of agents that take it nowhere
// else, after showing the change and a yes. asked says if there was any.
func settle(cfg config.Config, in *bufio.Reader, out io.Writer, list mcp.List) (asked bool, err error) {
	for _, ag := range agents.All {
		if ag.Shared == nil {
			continue
		}
		e, notes, err := settings(cfg, ag, list)
		for _, n := range notes {
			say(out, "%s\n", block(n))
		}
		if err != nil {
			return asked, err
		}
		if e == nil {
			continue
		}
		asked = true
		before := e.Before
		e.Before = func() error {
			list, err := mcp.Load()
			if err != nil {
				return err
			}
			if now, _, err := ag.Shared(list.Everywhere()); err != nil || now == nil || !bytes.Equal(now.Result, e.Result) {
				return errors.Join(err, fmt.Errorf("the shared MCP servers were changed meanwhile, so %s's settings stay as they are. To be asked again: %s mcp update", ag.Name, brand.Name))
			}
			return before()
		}
		say(out, "\n")
		if err := offer(in, out, "Change "+ag.Name+"'s settings?", e); err != nil {
			return asked, err
		}
	}
	return asked, nil
}

func signInServer(cfg config.Config, out io.Writer, s mcp.Server) error {
	switch {
	case s.URL == "":
		return fmt.Errorf("%s runs on this computer, so there is nothing to sign in to", s.Name)
	case s.Bearer != "":
		return fmt.Errorf("%s takes its key from %s, so there is nothing to sign in to", s.Name, s.Bearer)
	}
	var failed error
	for _, ag := range agents.All {
		switch {
		case !installed(cfg, ag):
			say(out, "%s is not installed.\n", ag.Name)
			continue
		case ag.Shared != nil && !s.Everywhere:
			say(out, "%s does not get it, because it is not on everywhere.\n", ag.Name)
			continue
		case ag.SignIn == nil:
			say(out, "%s: in a tile with its own CLI, where the server is on, type /mcp and choose %s.\n", ag.Name, s.Name)
			continue
		}
		say(out, "%s: opening its own sign-in.\n", ag.Name)
		cmd := command(cfg, ag, ag.SignIn(s))
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, os.Stderr
		if err := cmd.Run(); err != nil {
			failed = fmt.Errorf("the sign-in of %s did not finish: %w", ag.Name, err)
		}
	}
	return failed
}
