# Your own audit and live test

This is for trying Border-line on your laptop, with your own accounts, and for looking at the code.

It starts with what is known to be missing or weak. Then come installing, a test for each feature, and how to remove everything again.

## Known problems

**Tried with real accounts so far**

This was done by hand, on one laptop with Omarchy. The tests that run by themselves use stand-ins, or the real Claude Code and Codex with a small model inside the test.

- Claude Code in a tile: writing, stopping, approving a command, auto, sending to all, handing over, keep, undo, opening its own CLI, and quitting.
- The orchestrator's window: Claude Code as the one that leads, with one and with two helpers from Claude Code, until their work was in the folder. Also stopping a helper, and quitting in the middle and going on later.
- Antigravity in a tile and as a helper: it asked before it wrote a file and before each command, and did it after a yes.

**Never tried so far**

- Codex with a signed-in account: in a tile, in its own CLI, as the one that leads, or as a helper.
- The rest of the real Antigravity: a no to one of its questions, stopping it, its models, going on after quitting, and its own CLI.
- Coming back from Claude Code's own CLI to the built-in view, with a signed-in account.
- The menu entry and the shortcut in Omarchy, and the drag to copy.
- A power cut while Border-line writes. A program that is killed at that moment was tried.

**Work that can get lost or stay behind**

- What tools make again, such as `build` and `*.o`, is deleted with a copy without a question when git ignores it. [settings.md](settings.md#what-goes-with-a-copy) has the whole list. The other ignored files are asked about.
- Nothing mentions what an agent put into `git stash`. It is in your own `git stash list`.
- Commits that an agent replaced itself, by amending or with a rebase, are not noticed when its copy is deleted.
- What an agent puts into a submodule is named, but stays in the copy.
- Saved sessions in which something was said or written are only removed when you delete their files.

**Weak spots**

- When Border-line itself was killed, it finds what an agent had started by a mark in the program's environment. A few servers hide theirs, such as Redis and nginx. These go on running then, and also when a tile closes.
- The built-in view has no place for a password. A command that asks for one, such as `sudo` or `ssh`, fails at once. The agent hears why.
- Another Claude Code session on your computer can write to the one in a tile, and so begin a turn there. That is a feature of Claude Code, and Border-line leaves it on.
- When you paste another agent's work into Claude Code's own CLI, it takes a name after an `@` in that text as a file to read. Codex's own CLI takes a name after a `$` as a skill to load. The built-in views do neither.
- Codex can't end a command that it left running. To end one, Border-line starts Codex again with the same conversation.
- Border-line depends on the way the official tools talk to it. An update of one of them can break its tile. `BORDERLINE_REAL_TOOLS`, below, shows that without an account.

## Install

If `~/.local/bin/borderline`, `~/.config/borderline` or `~/.local/share/borderline` is there before you install this one for the first time, stop here. It is from another program with this name, and they would get in each other's way.

In the folder where you keep the project, such as `~/.local/src/borderline`:

```
git clone https://github.com/blightedodyssey/Hack.s-new ~/.local/src/borderline
cd ~/.local/src/borderline
go test ./...
go build -o ~/.local/bin/borderline ./cmd/borderline
borderline status
```

- `go test` needs no account. It uses stand-ins and takes a few minutes.
- `borderline status` shows what it finds, and what to do about what is missing.
- `BORDERLINE_REAL_TOOLS=PATH go test -count=1 ./internal/agents ./internal/provider/...` tries your installed Claude Code and Codex with a small model inside the test. It uses no account.

Leave `borderline setup` for the end, because it asks to change two of your Omarchy files. Nothing else does that.

## Try it

Use a small project you could lose, with git and something not committed in it. Start with `borderline` in that folder.

`Ctrl+]` is the key before all others. Press it, let go, then press the next key.

| Try | What should happen |
|---|---|
| Open it for the first time | It asks if you trust the folder. `2`, then Enter, says yes. Enter alone closes it. If the project has hooks, servers or helpers for a tool, they are listed there. `3` starts the agents without them |
| Open it full screen | Three tiles side by side. No text cut off, and each tile in colors of its own |
| Make the window half as wide, then small | Tiles stack, then show one at a time. Nothing overlaps |
| A tile says "signed out": press Enter in it | The official tool's own sign-in opens. Afterwards the tile says "ready" |
| Antigravity's tile | The built-in view, which says "asks first, in its own copy". Sign in first in a terminal: `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy` |
| Ask Claude Code and Codex to change a file | A box asks first and shows the change. `y`, `n` or `s`, then Enter, answers |
| Ask for something with a long command or a big change | A yes is refused until you have scrolled through all of it |
| Type a message while a box asks if the agent may do something, and press Enter | The message waits for the agent. Nothing is approved |
| `s` on an edit by Claude Code, then ask it to delete a file | The next edit goes through. Deleting asks again |
| Ask Claude Code to run `sleep 20` in the background and to write a long text | The text goes on while it sleeps, and the tile shows that it works again afterwards. Esc stops it |
| `Ctrl+]` `o` while Codex works in auto | It says that the turn goes on in auto. The next one asks first |
| Esc while one works | It stops, and says so |
| Ask Codex to run `sleep 300`, and press Esc while it runs | It says that Codex was started again. `pgrep -a sleep` finds nothing, and the conversation goes on |
| Ask Claude Code and Codex to start a small web server in the background | The tile says "1 still running" and names it. `Ctrl+]` `s` ends it. `Ctrl+]` `q` before that names it and asks |
| Ask Antigravity to start a small web server in the background, then press `Ctrl+]` `s` | The tile does not say that it runs, and `Ctrl+]` `q` does not name it. After `Ctrl+]` `s` it says that Antigravity was started again, `ss -ltn` no longer lists the server, and the conversation goes on |
| Ask Antigravity to run `sleep 300`, and press Esc while it runs | `pgrep -a sleep` finds nothing, and the conversation goes on |
| `Ctrl+]` `a`, a question, Enter | All three get it |
| `Ctrl+]` `v` on Claude Code, then again | Its own CLI with the same conversation, then back. The first time, that asks if you trust the folder. No is marked first, so go to Yes with the arrow before Enter |
| `Ctrl+]` `v` on Codex, then again | The same, also with a question about trust the first time. This has never been tried with a signed-in account |
| `Ctrl+]` `p`, choose OpenCode, Pi or Hermes, then "In a new tile" | Its own CLI in a new tile, in the folder of its own copy. At the bottom it says if it asks. This was tried with the real tools and a made-up model, never with a signed-in account |
| `Ctrl+]` `p`, and a second Claude Code | A tile called "Claude Code 2" with a conversation of its own. An answer in one does not show in the other |
| `Ctrl+]` `w`, "Put it aside", then `Ctrl+]` `p` | The tile goes, and comes back with the same conversation |
| `Ctrl+]` `w` on a tile with changes | It says what "Close it for good" would delete |
| `Ctrl+]` `h` | Choose who gets one agent's work. It goes there with your next message. For a tool's own CLI it is copied for you to paste, and changed files go into its copy at once |
| `Ctrl+]` `k` | Shows an agent's changes. `2`, then Enter, puts them into your folder, not committed |
| `Ctrl+]` `x` after that | Shows what it takes out again. `2`, then Enter, does it. What you changed elsewhere stays |
| Change the same line yourself, then `Ctrl+]` `k` | Nothing is written. It says which file, where the agent's version is, and how to go on |
| `Ctrl+]` `u` | It says what that deletes and asks. After a yes the agent gets a fresh copy |
| `borderline clean` and `borderline resume` in a second window | Both leave the open session alone |
| `Ctrl+]` `q`, then `borderline resume` | The same conversations are back. A half-written message is in the prompt again |
| `Ctrl+]` `m` and `o` | Choose a model. Switch between asking first and auto |
| `borderline skills starter`, then ask each agent to run the project's tests | You see all of each skill before you say yes. The agents use the script, and show only what failed. With Antigravity this was never tried |
| Add a line to `~/.agents/skills/write-a-shared-skill/SKILL.md`, then open Border-line | Before any agent starts, it says that the skill was changed, names both ways out and asks |
| `borderline mcp add` with a server you know, then ask Claude Code and Codex to use it | Both ask before each use. In another project the server is off |
| `borderline mcp on NAME --everywhere` | It shows the change to Antigravity's settings and asks. Afterwards Antigravity has the server. This was never tried with the real tool |
| Go to another window while an agent works | A notification says that it is done, needs you or has stopped. A click on it goes back to Border-line |
| Give Antigravity some work in its tile | It answers bit by bit. It asks before it writes a file and before a command, and works only in its copy. `Esc` stops it, `Ctrl+]` `m` lists its models, and the bottom of the tile says how full the context is. With the real Antigravity, only writing a file and running commands have been tried |
| Quit, `borderline resume`, and send another message to Antigravity | No old answer is there twice, it remembers what was said, and the model is the one you chose |
| Limits at the bottom of each tile | How much of your plan you have used, the same numbers as in Omarchy's panel |
| `context` at the bottom of a tile after an answer, then `Ctrl+]` `v`, one more answer, and `/context` for Claude Code or `/status` for Codex | About the same number in its own CLI. Codex says how much is left instead |
| Drag over text in a tile, wheel, click | Copies, scrolls, moves the focus. A tool that uses the mouse itself gets the drag and the wheel |
| Shift+drag over a tile whose tool uses the mouse | Your terminal should make its own selection, across all tiles. This was never tried |
| `borderline setup`, and a second time | It asks only for what is missing. The menu entry and the shortcut open Border-line. The second time it asks nothing |
| Leave three agents working and look at `btop` | Border-line itself should need little: here it was about 35 MB and 0% when idle |

Please note for each problem: what you pressed, what you saw, and the size of the window. A screenshot helps most.

## Look at the code

Start with [architecture.md](architecture.md). The parts where a mistake would hurt most:

| Question | Where |
|---|---|
| Can something be approved by accident or unseen? | `internal/answer`, `internal/ui/ask.go` |
| Can Border-line type into a tool's own CLI? | `internal/term/term.go`, `internal/ui/keys.go`, `internal/term/guard_test.go` |
| Can work be lost? | All of `internal/worktree`, above all `put.go`, `keep.go`, `had.go`, `undo.go` and `loss.go`, `internal/session/lock.go`, `internal/ui/save.go`, `internal/ui/errands.go`, `cmd/borderline/house.go` |
| What do the tools get told about asking first? | `internal/provider/claude`, `internal/provider/codex` |
| Can a shared skill or MCP server do something unasked? | `internal/skills/skills.go`, `internal/mcp/mcp.go`, `servers.go` in both adapters |
| What is changed in Antigravity's settings? | `internal/provider/antigravity`, `internal/edit` |

## Remove it again

1. `borderline clean` removes the agents' copies. It asks before it deletes work you have not put into your folder. **If you say no to one, stop here.** The other steps would delete that work, or the way back to it.
2. If you ran `borderline setup`: run `borderline setup --undo`. It shows what it takes out of your two Omarchy files. Backups of them are next to them, with `borderline-backup` in the name.
3. `borderline skills` and `borderline mcp` list what is shared. Take out each with `borderline skills remove NAME` and `borderline mcp remove NAME`, and say yes to the change of Antigravity's settings. A backup of those is next to them. Do this before the next step, because afterwards nothing knows any more what Border-line added.
4. Run `rmdir ~/.local/share/borderline/worktrees`. If it says that the folder is not empty, a copy is still there: go back to the first step.
5. Delete what is left of Border-line, and nothing else. Another program with this name can keep its own things in the same folders, also its sign-ins. [settings.md](settings.md) says what each of these is:
   - `~/.local/bin/borderline`, or the package, with `sudo pacman -R borderline-git`
   - in `~/.config/borderline`: `config.toml` and `mcp.json`
   - in `~/.local/share/borderline`: `sessions`, `servers`, `removed-skills`, `to-read`, `skills.json`, `other-skills`, `choices.json`, `desktop.json`, `antigravity-servers.json`, `antigravity-helper`, `service.log` and `trusted.json`
   - these two folders, if they are empty then
   - the folder with the source, such as `~/.local/src/borderline`
   - if you built it by hand and need Go for nothing else: `go clean -cache -modcache` before you remove Go. `rm -rf ~/go` can't delete what Go downloaded, because Go makes those files read-only

Your sign-ins belong to the official tools and stay as they are.
