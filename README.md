<h1 align="center">Border-line</h1>

<p align="center">
  <b>Claude Code, Codex and Antigravity, side by side in one terminal.</b><br>
  One writes it, another checks it, and you keep what you like.
</p>

<p align="center">
  <img src="docs/border-line.png" width="880" alt="Three agents in one window. Claude Code has added a line to a file, Codex has got that work and tests it, and Antigravity asks before it runs a command.">
  <br><sub>The real window, with stand-ins for the agents.</sub>
</p>

One agent can also lead: `borderline orchestrator` opens a window in which it splits your work into threads, and other agents do them, each in a copy of its own. Nothing starts before your yes, and you look at all of it before it reaches your folder. It is being built, and [the handbook](docs/handbook/9-giving-out-work.md) shows how it goes.

Made for Omarchy on Linux, where it wears your theme. You need Go 1.27 and the tools you want to use.

```
git clone https://github.com/blightedodyssey/Hack.s-new ~/.agentop/borderline
cd ~/.agentop/borderline
go build -o ~/.local/bin/borderline ./cmd/borderline
borderline setup
```

On a plain Arch, add `~/.local/bin` to your `PATH` first. Antigravity's tile also needs `bubblewrap`. [Everything else](docs/README.md#needs) says more, and how to update it.

**It is early, and not safe for real work yet.** Try it on a project you could lose.

[Handbook](docs/handbook/README.md) · [Everything else](docs/README.md) · [Apache 2.0](LICENSE)

<sub>A personal project, not made or endorsed by Anthropic, OpenAI or Google.</sub>
