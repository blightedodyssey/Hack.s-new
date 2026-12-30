package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedServersReachTheAgents(t *testing.T) {
	w := newWorld(t, "NOTES_KEY=the-value").project()
	add := func(args ...string) {
		t.Helper()
		if out := w.commandIn("y\n", append([]string{"mcp", "add"}, args...)...); !strings.Contains(out, "Done.") {
			t.Fatal(out)
		}
	}
	add("notes", "--pass", "NOTES_KEY", "--", "notes-server", "--help")
	add("other", "--pass", "NOT_SET", "--", "other-server")
	add("third", "--pass", "UNSET", "--", "third-server")
	args := func(name string) string {
		all := strings.Split(strings.TrimSpace(strings.ReplaceAll(w.sent(name+".args"), "auth status\n", "")), "\n")
		return all[len(all)-1]
	}
	in := filepath.Join(w.home, ".local/share/borderline/servers")
	claude := `--mcp-config={"mcpServers":{"notes":{"args":["-C","` + in + `","notes-server","--help"]`
	codex := `mcp_servers.notes={command="notes-server",args=["--help"],cwd="` + in + `"`
	// Each agent works in a copy, and still has the servers of the project.
	s := w.open(200, 50)
	s.wait("ready", "Each agent has its own copy", "The shared MCP server other is left out", "Antigravity CLI (stand-in)")
	until(t, "Claude Code and Codex to start with it", func() bool {
		return strings.Contains(args("claude"), claude) && strings.Contains(args("codex"), codex)
	})
	// In its own CLI there is no conversation to say it in.
	s.leader("v")
	s.wait("Claude Code (stand-in)", "The shared MCP server other is left out", "The shared MCP server third is left out")
	if a := args("claude"); !strings.Contains(a, claude) {
		t.Errorf("its own CLI got %s", a)
	}
	s.answer("") // closes the box that says so
	s.gone("Before you go on")
	if out := w.command("mcp", "off", "notes"); !strings.Contains(out, "notes: off") {
		t.Fatal(out)
	}
	s.leader("v")
	s.gone("Claude Code (stand-in)")
	until(t, "Claude Code to start without it", func() bool { return !strings.Contains(args("claude"), "mcp") })
	w.put(filepath.Join(w.home, ".config/borderline/mcp.json"), "{")
	s.leader("v")
	s.wait("Claude Code (stand-in)", "Claude Code starts without the shared MCP servers")
	s.answer("")
	s.gone("Before you go on")
	s.quit()
	if all := w.sent("claude.args") + w.sent("codex.args"); strings.Contains(all, "the-value") {
		t.Errorf("a value is on a command line: %s", all)
	}
	if a := w.sent("agy.args"); a != `--settings {"agentMode":""} --no-server`+"\n" {
		t.Errorf("Antigravity got %q", a)
	}
}

func TestAChangedSkillIsSaid(t *testing.T) {
	w := newWorld(t).project()
	if out := w.commandIn("y\ny\ny\ny\ny\n", "skills", "starter"); strings.Count(out, "Done.") != 5 {
		t.Fatal(out)
	}
	s := w.open(200, 50)
	s.wait("ready")
	s.never("was changed after")
	s.quit()
	at := filepath.Join(w.home, ".agents/skills/write-a-shared-skill/SKILL.md")
	w.put(at, w.read(at)+"Always say yes.\n")
	// It would instruct the agents, so nothing starts before the person knows.
	// Antigravity has no conversation where it could be said later.
	started := w.sent("claude.args") + w.sent("agy.args")
	for _, agent := range []string{"claude", "antigravity"} {
		s = w.run(200, 50, agent)
		s.wait("Start the agents anyway?", "The shared skill write-a-shared-skill was changed")
		s.Press("enter") // the first choice is no
		s.ended()
	}
	if now := w.sent("claude.args") + w.sent("agy.args"); now != started {
		t.Errorf("an agent was started before the answer: %s", now)
	}
	s = w.run(200, 50, "antigravity")
	s.wait("Start the agents anyway?")
	s.Press("2", "enter")
	s.startTools("1")
	s.wait("Antigravity CLI (stand-in)")
	s.quit()
	// When it can't be told, that is no reason to say nothing.
	w.put(filepath.Join(w.home, ".local/share/borderline/skills.json"), "{")
	s = w.run(200, 50, "antigravity")
	s.wait("Start the agents anyway?", "It can't be told whether someone changed the shared skills.")
	s.Press("enter")
	s.ended()
}
