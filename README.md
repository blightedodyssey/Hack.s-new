# Hack.s

> **Unfinished, and not safe for real work yet.** The first audit, on 27 December 2026, found serious faults: work could get lost, and an agent could do more than you had said yes to. The fixes are being added piece by piece. This note stays until a second audit has passed. Until then, only try it on a project you could lose.

One terminal window for three coding agents: Claude, ChatGPT and Antigravity. Made for Omarchy on Linux.

The command is `harness`.

- **Three tiles, all visible.** Side by side in a wide window, stacked in a narrow one, one at a time in a small one.
- **Two kinds of view.** The built-in view is drawn by harness. The other is the tool's own CLI, running for real inside the tile. One key switches Claude or ChatGPT between them without losing the conversation.
- **A copy of the project for each agent** (a git worktree), so they can't overwrite each other. You choose what goes into your folder.
- **Send one message to all, hand work over, resume later.**
- **You approve.** Agents ask before they change files or run commands, unless you turn on auto for one of them.

## What it never does

- It never types into a tool's own CLI. Only your keys and pastes get there. Antigravity only ever runs that way. It is the careful choice: people have reported suspended accounts after driving it from other programs.
- It never reads, copies or stores a sign-in token. Signing in happens in each official tool.
- It has no switch to approve everything, no account switching, no telemetry and no background service.

## Needs

- Linux, and a terminal with 24-bit color. Omarchy's Alacritty is what it is made for.
- `git`, for the copies.
- The official tools you want to use: Claude Code (`claude`), Codex (`codex`), Antigravity CLI (`agy`). A missing one only shows how to install it.
- Go 1.27, to build it.

## Install

```
go build -o ~/.local/bin/harness ./cmd/harness
harness setup
```

`setup` offers a menu entry and a shortcut in Omarchy. It shows both edits first and keeps a backup of each file.

## Use

| Command | What it does |
|---|---|
| `harness` | Open the tiles in this folder |
| `harness claude` | Open one agent |
| `harness resume` | Open the last session of this folder again |
| `harness sessions` | List saved sessions |
| `harness login`, `logout`, `status` | Sign in and out with the official tools, and see where you stand |
| `harness clean` | Remove copies that are left over. Asks before it deletes work |

Press `Ctrl+]`, let go, then `?` for all keys. They are also in [docs/settings.md](docs/settings.md).

## Good to know

- A copy starts with your files as they are, including edits you have not committed. Files that git ignores, such as `.env` and installed packages, are not in it.
- `Ctrl+]` `k` puts an agent's changes into your folder as edits that are not committed.
- "Send to all" can't reach a tool's own CLI. It copies the text for you to paste there.
- What is said in a tool's own CLI is remembered by the tool, but the built-in view does not show it.
- Copying with a tool's own shortcut inside a tile does not reach your clipboard. Drag over the text instead.
- Codex's own CLI has no setting that asks before every command. There, harness starts it with a read-only sandbox instead, so it has to ask before it changes anything.

## For developers

- [docs/architecture.md](docs/architecture.md): the parts and the rules between them
- [docs/adding-an-agent.md](docs/adding-an-agent.md): how to add a fourth one
- [docs/settings.md](docs/settings.md): settings and keys

```
go test -race ./...
HARNESS_REAL_TOOLS=PATH go test ./internal/agents ./internal/provider/codex
```

The first line uses stand-ins for the official tools and needs no account. The second asks the real, installed tools whether they still accept what harness gives them. Run it after an update of those tools.

## Whose tools these are

This is a personal project. It is not made, checked or endorsed by Anthropic, OpenAI or Google. Claude Code, Codex and Antigravity are their products. harness starts the unchanged official tools you installed, and you sign in to each with your own account, under its own terms.
