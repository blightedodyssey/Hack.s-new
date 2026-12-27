# Hack.s

> **Unfinished, and not safe for real work yet.** The first audit, on 27 December 2026, found serious faults: work could get lost, and an agent could do more than you had said yes to. The fixes are being added piece by piece. This note stays until a second audit has passed. Until then, only try it on a project you could lose.

One terminal window for three coding agents: Claude, ChatGPT and Antigravity. Made for Omarchy on Linux.

The command is `harness`.

- **Three tiles, all visible.** Side by side in a wide window, stacked in a narrow one, one at a time in a small one.
- **Two kinds of view.** The built-in view is drawn by harness. The other is the tool's own CLI, running for real inside the tile. One key switches Claude or ChatGPT between them without losing the conversation.
- **A copy of the project for each agent** (a git worktree), so they can't overwrite each other. You choose what goes into your folder.
- **Send one message to all, hand work over, resume later.**
- **You approve.** Agents ask before they change files or run commands, unless you turn on auto for one of them. An answer is typed and sent with Enter, and a yes only counts when you have had all of the command or change on your screen.

## What it never does

- It never types into a tool's own CLI. Only your keys and pastes get there. Antigravity only ever runs that way. It is the careful choice: people have reported suspended accounts after driving it from other programs.
- It never reads, copies or stores a sign-in token. Signing in happens in each official tool.
- It has no switch to approve everything, no account switching, no telemetry and no background service.

## Needs

- Linux, and a terminal with 24-bit color. Omarchy's Alacritty is what it is made for.
- `git` 2.40 or newer, for the copies.
- The official tools you want to use: Claude Code (`claude`), Codex (`codex`), Antigravity CLI (`agy`). A missing one only shows how to install it.
- Go 1.27, to build it.

## Install

```
go build -o ~/.local/bin/harness ./cmd/harness
harness setup
```

`setup` offers a menu entry and a shortcut in Omarchy. It shows both edits first and keeps a backup of each file. `harness setup --undo` takes them out again.

## Use

| Command | What it does |
|---|---|
| `harness` | Open the tiles in this folder. In a git project each agent gets its own copy |
| `harness claude` | Open one agent. It works **directly in the folder**, without a copy |
| `harness resume` | Open the last session of this folder again |
| `harness resume ID FOLDER` | The same after you moved the project |
| `harness sessions` | List saved sessions, and which are open |
| `harness login`, `logout`, `status` | Sign in and out with the official tools, and see where you stand |
| `harness clean` | Remove copies that are left over. Asks before it deletes work, and leaves open windows alone |

Press `Ctrl+]`, let go, then `?` for all keys. They are also in [docs/settings.md](docs/settings.md).

## Good to know

**The copies**

- A copy starts with your files as they are, including edits you have not committed. Files that git ignores, such as `.env` and installed packages, are not in it.
- `Ctrl+]` `k` puts an agent's changes into your folder as edits that are not committed. If something doesn't fit, nothing is written.
- New files that git ignores stay in the copy. harness names them, and does not delete such a copy without a yes. Folders that tools make again, such as `node_modules`, `build`, `dist`, `target` and `.venv`, don't count.
- Submodules and other git repositories inside your project are empty in the copies. What an agent puts there is named, but stays in the copy too.
- After you kept one agent's work, the others don't have it. `Ctrl+]` `u` gives an agent a fresh copy.
- When you quit, a copy that holds nothing new is removed. One with work stays, and harness says where.
- Without git, or before the first commit, there are no copies. Then one agent works in your folder, and the others wait until you start them.
- Copies are stored as git worktrees with branches called `harness/…`. To make them, harness stores your uncommitted and new files in the project's `.git`, but not files that git ignores. git clears them away about two weeks after they are no longer needed.
- If the computer stops in the middle of putting changes into your folder, your files as they were are still in git. `git for-each-ref refs/harness/before-keep` shows the name, and `git restore --source=<name> --worktree -- .` brings them back. New files that were already added stay.

**The tools' own CLIs**

- "Send to all" can't reach a tool's own CLI. It copies the text for you to paste there.
- What is said there is remembered by the tool, but the built-in view does not show it.
- Copying with a tool's own shortcut inside a tile does not reach your clipboard. Drag over the text instead.
- ChatGPT looks around without a question, inside a sandbox that can only read. It has to ask before it changes a file or uses the network. Codex has no setting that asks before every command.
- When a tile closes, everything its tool started ends too, such as a development server in the background. Only a browser stays open.
- In a tile, the tools don't use the background services that all their windows can share. Codex runs with `--no-daemon`, and Claude Code without its agent view.

## For developers

- [docs/architecture.md](docs/architecture.md): the parts and the rules between them
- [docs/adding-an-agent.md](docs/adding-an-agent.md): how to add a fourth one
- [docs/settings.md](docs/settings.md): settings and keys

```
go test -race ./...
HARNESS_REAL_TOOLS=PATH go test -count=1 ./internal/agents ./internal/provider/...
```

The first line uses stand-ins for the official tools. The second uses the real, installed ones, with a small model inside the test, to see whether they still do what harness expects. Run it after an update of those tools. Neither uses an account. The real Codex may still contact OpenAI by itself, as it does whenever it starts.

## Whose tools these are

This is a personal project. It is not made, checked or endorsed by Anthropic, OpenAI or Google. Claude Code, Codex and Antigravity are their products. harness starts the unchanged official tools you installed, and you sign in to each with your own account, under its own terms.
