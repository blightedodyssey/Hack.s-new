# Border-line

> **Unfinished, and not safe for real work yet.** The first audit, on 27 December 2026, found serious faults: work could get lost, and an agent could do more than you had said yes to. The fixes are being added piece by piece. This note stays until a second audit has passed. Until then, only try it on a project you could lose.

One terminal window for three coding agents: Claude Code, Codex and Antigravity. Made for Omarchy on Linux.

The command is `borderline`.

- **Three tiles, all visible.** Side by side in a wide window, stacked in a narrow one, one at a time in a small one.
- **Two kinds of view.** The built-in view is drawn by Border-line. The other is the tool's own CLI, running for real inside the tile. One key switches the tile of Claude Code or Codex between them without losing the conversation.
- **Any of your tools in any tile.** `Ctrl+]` `p` also opens OpenCode, Pi or Hermes in its own CLI, or a second tile with the same tool. A tile can be put aside and brought back.
- **A copy of the project for each agent** (a git worktree), so they can't overwrite each other. You choose what goes into your folder.
- **Send one message to all, hand work over, resume later.**
- **Or one agent leads.** In the [orchestrator's window](orchestrator.md) it splits your work into threads for the others, after your yes, and you look at all of it once before it goes into your folder. It is being built.
- **One set of skills for all three, and one list of MCP servers**, each on only in the projects that need it. [docs/sharing.md](sharing.md) says how, and what each costs.
- **You can look away.** A notification says when an agent is done or needs you.
- **You approve.** Claude Code, Codex and OpenCode ask before they change files or run commands that do more than read, unless you turn on auto for one of them. Antigravity asks before commands and tools, but **it writes files without asking**, so it only works in its own copy, inside a lock. Pi never asks and Hermes only sometimes, and their tiles say so. An answer is typed and sent with Enter, and a yes only counts when you have had all of the command or change on your screen.

## What it never does

- It never types into a tool's own CLI. Only your keys, your pastes and your mouse get there.
- It never reads, copies or stores a sign-in token. Signing in happens in each official tool.
- It has no switch to approve everything, no account switching and no telemetry.
- Nothing runs in the background after you quit, unless you use the [orchestrator's window](orchestrator.md). That one goes on when you close its terminal, and says so.

**A warning about Antigravity.** People have reported suspended accounts after driving it from other programs. Its built-in view does that, through the tool's own `agy acp`. With the real one, only a helper that ran a command has been tried so far. If you don't want the risk, set `view = "cli"` under `[tools.antigravity]`, and only you type to it.

## Needs

- Linux, and a terminal with 24-bit color. Omarchy's Alacritty is what it is made for.
- `git` 2.40 or newer, for the copies (on Arch: `sudo pacman -S git`).
- The official tools you want to use: Claude Code (`claude`), Codex (`codex`), Antigravity CLI (`agy`, 1.6 or newer), OpenCode (`opencode`), Pi (`pi`), Hermes (`hermes`). A missing one only shows how to install it.
- For Antigravity's built-in view, which is one of the three tiles at the start: Bubblewrap at `/usr/bin/bwrap` (on Arch: `sudo pacman -S bubblewrap`) and Linux 6.12 or newer. Without them that tile does not start, and `borderline status` says so.
- Go 1.27, to build it (on Arch: `sudo pacman -S go`).

## Install

If you already have another program called `borderline`, with files at `~/.local/bin/borderline`, `~/.config/borderline` or `~/.local/share/borderline`, don't install this one next to it. They would get in each other's way.

```
git clone https://github.com/blightedodyssey/Hack.s-new ~/.local/src/borderline
cd ~/.local/src/borderline
go build -o ~/.local/bin/borderline ./cmd/borderline
borderline setup
```

On a plain Arch, `~/.local/bin` is not in your `PATH`, so the last line says `command not found`. Before it, add `export PATH="$HOME/.local/bin:$PATH"` to `~/.bashrc` and open a new terminal. If you have run it already, do that and run `borderline setup` again. Omarchy has it there already.

On Arch and Omarchy you can build a package instead, which also brings a manual page and completions for bash, zsh and fish: run `sudo pacman -S --needed base-devel` once, because `makepkg` needs `fakeroot` and `gcc` from it, then `makepkg -si` in `packaging/arch/borderline-git`, then `borderline setup`. It takes what is on GitHub now. Delete `~/.local/bin/borderline` if you have built that before, or your shell may go on starting it.

`setup` first shows what is there and what is missing. Then it asks, one question after the other: to sign in to Claude Code and Codex, to add a menu entry and a shortcut to Omarchy, and to make a settings file. It shows each edit of your Omarchy files before it makes it, and keeps a backup. What is there already it skips, so you can run it again at any time. `borderline setup --undo` takes the menu entry and the shortcut out again.

For Antigravity, `setup` asks nothing. Sign in once in a terminal with `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy`, because its built-in view can only read a sign-in that is kept in a file.

If something does not work, `borderline status` shows the same check, with what to do about it. It names none of your projects, so you can show it to someone who helps you.

## Update

Quit Border-line first. A window that is open goes on with the old version until you quit it.

The source is kept out of the folders that Border-line offers as projects, so that no agent works on it by mistake. If yours is in `~/.agentop/borderline`, as an earlier README said, move it first: `mkdir -p ~/.local/src && mv ~/.agentop/borderline ~/.local/src/`.

- Built by hand: `cd ~/.local/src/borderline && git pull && go build -o ~/.local/bin/borderline ./cmd/borderline`
- The package: `cd ~/.local/src/borderline && git pull`, then `makepkg -si` in `packaging/arch/borderline-git` again.

Then read what [CHANGELOG.md](../CHANGELOG.md) says first under the newest heading. Saved sessions open in the new version. An older version can't open those that a newer one saved.

## Remove

[Remove it again](live-test.md#remove-it-again) lists the steps. Begin with `borderline clean`, so that no work is lost.

## Use

| Command | What it does |
|---|---|
| `borderline` | Open the tiles in this folder. In a git project each agent gets its own copy |
| `borderline claude` | Open one agent, or `codex`, `antigravity`, `opencode`, `pi` or `hermes`. It works **directly in the folder**, without a copy, except Antigravity in its built-in view, which always gets one. One that can change files without asking, such as Pi, needs your yes to that first |
| `borderline orchestrator` | Open the [window of an agent that leads](orchestrator.md), Claude Code unless you name another. It runs in the background, so closing it stops nothing |
| `borderline service status`, `service stop` | See what runs in the background, or end it |
| `borderline resume` | Open the last session of this folder again, also with what you had written and not sent when you quit |
| `borderline resume ID FOLDER` | The same after you moved the project or renamed your home folder. It asks again if you trust the folder, and MCP servers that were on there are off until you turn them on again |
| `borderline sessions` | List saved sessions, and which are open |
| `borderline status` | See what is installed, signed in and set up, and what to do about the rest |
| `borderline login`, `logout` | Sign in and out with the official tools |
| `borderline skills` | List the skills all agents share. `skills starter` adds five to begin with, `skills add FOLDER` and `skills remove NAME` do the rest |
| `borderline mcp` | List the MCP servers all agents share, and where they are on. `mcp add NAME` shares one in this project, and `mcp on`, `off`, `remove` and `login` do the rest |
| `borderline clean` | Remove copies that are left over, and what is left when changing files in a folder was cut off. End programs that were left behind when Border-line was killed. Asks before it deletes work or something it can't check, and leaves open windows alone |

Press `Ctrl+]`, let go, then `?` for all keys. They are also in [docs/settings.md](settings.md).

## Good to know

**The copies**

- A copy starts with your files as they are, including edits you have not committed. Files that git ignores, such as `.env` and installed packages, are not in it. What you changed in a folder that can't be read isn't either, and Border-line says so. A single file that can't be read keeps the copies from being made at all, and the tile names it.
- A link that leads into your project by a full path leads into the copy there, so the agent does not change your files through it. In your folder it stays as you wrote it. A link to somewhere outside your project still leads there.
- `Ctrl+]` `k` puts an agent's changes into your folder as edits that are not committed. If something doesn't fit, nothing is written.
- `Ctrl+]` `x` takes an agent's last changes back out, also while it works. Pressed again, it goes one step further back. What you changed since then stays, and if something doesn't fit, nothing is written. It works for as long as that copy is there: until the agent gets a fresh one, or you quit and the copy holds nothing new.
- If two agents made the same change and you take it back for one, it counts as new for the other again too.
- An agent can work on with what another one handed to it. What your folder has of that already is not new, and keeping the second agent's work puts the rest there too, whoever wrote it.
- If the second agent takes a part of it back, that is a change like any other: keeping it takes the part out of your folder. But if it was never in your folder, there is nothing to take out, and the first agent still offers it.
- New files that git ignores stay in the copy. Border-line names them, and does not delete such a copy without a yes. Folders and files that tools make again, such as `node_modules`, `build` and `*.o`, are deleted with it without a question ([the whole list](settings.md#what-goes-with-a-copy)), unless the project has files of its own in them. A `.gitkeep` or `.gitignore` is no such file.
- Git filters are off in the copies, except git-lfs. So an agent sees such files as git stores them: with git-crypt they are encrypted. In your folder such a filter works when it is set in your own `~/.gitconfig`. Set in the project's own git settings, it stops copies, and the tile says which setting to move. git-lfs is off too when it is older than 3.8.1, because a file in the project can make that start a program. And it is off when the project's own git settings name a program for it, such as a transfer agent, an ssh command or a password helper. In your global settings these are fine.
- After `git clone --filter`, git fetches files as it needs them. Border-line doesn't let it do that by itself. If a copy needs a file that is missing, the tile says so and names the command that gets them all.
- When Border-line uses git, git has no terminal on which it could ask you for a password or a passphrase. If git-lfs has to fetch files over ssh, add your key to the ssh agent first.
- Some projects have a git filter that leaves a part of a file out, such as the results in a notebook. Border-line doesn't replace a file of yours that holds more than git sees.
- Submodules and other git repositories inside your project are empty in the copies, or not there at all. What an agent puts there is named, but stays in the copy too. When an agent takes a submodule out, adds or moves one, only `.gitmodules` goes into your folder. Border-line says so, and you do the rest with git.
- With a sparse checkout, an agent can delete a file that your folder leaves out. That stays in the copy too, and Border-line names it.
- After you kept one agent's work, the others don't have it. `Ctrl+]` `u` gives an agent a fresh copy.
- When you quit, a copy that holds nothing new is removed. One with work stays, and Border-line says where. If an agent ran a container, it can have left files of another user in its copy, which Border-line can't delete. Border-line says where they are, and you don't need them.
- Commits that an agent made in its copy are work too, also when it went to another branch or threw them away with `git reset`. Not noticed are commits that it replaced itself, by amending or with a rebase, and commits that it left more than a month ago, because git forgets those. Once you have put a file into your folder, older versions of it in those commits don't count. What an agent stashes is in your own `git stash list`.
- Without git there are no copies. Then one agent works in your folder, and the others wait. When git is missing or too old for a git project, all of them wait. Enter in such a tile asks you before that agent starts in the same folder.
- git needs a first commit for the copies. When your project has none, Border-line asks if it should make an empty one. Your files are not in that commit, but the copies get all that git doesn't ignore, also a `.env`. So put into `.gitignore` first what should stay out: before you say yes, Border-line shows what the copies would get. After a no it goes on as without git, and Enter in a tile that waits asks again. If the project is on GitHub already, say no and get it with `git pull` first. `git update-ref -d HEAD` takes the empty commit away again and leaves your files alone.
- If git takes your whole home folder for one project, there are no copies, whatever git holds or ignores there. A copy could hold your keys.
- Copies are stored as git worktrees with branches called `borderline/…`. To make them, Border-line stores your uncommitted and new files in the project's `.git`, but not files that git ignores. It does the same each time you put changes into your folder, so that you can take them out again. Once the copy is gone, git clears all of that away when it tidies up, two weeks later at the earliest ([more](privacy.md)).
- **Pushing such a branch publishes your files as they were when the copy was made**, also new ones that you never committed. A push of your own branch doesn't send them. `git push --all`, `git push --mirror` and a push that an agent makes from its copy do. `git push --mirror` also sends your files as they were each time you put changes into your folder, also when that was cut off, and the files of the copies at each hand-over.
- If the computer stops in the middle of putting changes into your folder or taking them out, your files as they were are still in git. Border-line says so the next time and names the command that brings them back: `git restore --overlay --source=<name> --worktree -- :/`, where `git for-each-ref --format="%(refname)" refs/borderline/before-keep` shows the name. New files that were already added stay. Where a file and a folder have changed places, this short form deletes what is there now. The command that Border-line names leaves it. Do this before you put the changes there again, because `Ctrl+]` `x` only knows what was moved after the stop. `borderline clean` deletes the old files when you don't need them any more.
- If the folder of a copy was deleted, git still has what the agent committed or staged. `borderline resume` makes the copy again with that.
- If your home folder has a new name, the copies have one too. Claude Code looks for a conversation by the name of the folder it was in, so it may not find the old one there.

**The tools' own CLIs**

- The first time, a tool's own CLI asks you again if you trust the folder. In Claude Code, No is marked first and closes it, so go to Yes with the arrow before you press Enter.
- "Send to all" can't reach a tool's own CLI. It copies the text for you to paste there.
- What is said there is remembered by the tool, but the built-in view does not show it.
- Emoji made of several parts, and joined letters as in Hindi and Thai, often don't fit there and show as `…`. The built-in view shows them.
- Copying with a tool's own shortcut inside a tile does not reach your clipboard. Drag over the text instead. If the tool uses the mouse itself, it gets the drag. Then Shift+drag should work: most terminals, Alacritty too, make their own selection with it. That one goes across all tiles, and nobody has tried it here yet.
- Codex looks around without a question, inside a sandbox that can only read. It has to ask before it changes a file or uses the network, and before it looks at anything outside of the project, the system and programming tools. It has no setting that asks before every command.
- The built-in view can't ask for a password. So a command that needs one, such as `sudo`, fails right away, and the agent is told why.
- When a tile closes, everything its tool started ends too, such as a development server in the background. Only a browser stays open, and what you opened from it. If Border-line itself is killed, the tools end with it. What they started ends when you open the session again, or with `borderline clean`.
- A few programs can't be found, so they go on until you end them yourself: those that overwrite their environment, such as Redis and nginx, and those that can't be looked into, such as `ssh-agent`.
- In a tile, the tools don't use the background services that all their windows can share. Codex runs with `--no-daemon`, Antigravity with `--no-server`, and Claude Code without its agent view.

**Keys and numbers**

- Ctrl+C empties the prompt. When it is empty, it stops the agent, or quits when you press it twice. In a tool's own CLI it goes to the tool.
- `context 62% · 5h 6% · 7d 5%` at the bottom of a tile means that the conversation is 62% full, and that you have used 6% of your plan's limit for 5 hours, and 5% of the one for 7 days.

## More about it

- [The handbook](handbook/README.md): the first hour step by step, and what each message means
- [CHANGELOG.md](../CHANGELOG.md): what is new
- [docs/privacy.md](privacy.md): what is stored, what is sent and how to delete it
- [SECURITY.md](../SECURITY.md): how to report a security fault in private

## For developers

- [CONTRIBUTING.md](../CONTRIBUTING.md): how to take part
- [docs/architecture.md](architecture.md): the parts and the rules between them
- [docs/adding-an-agent.md](adding-an-agent.md): how to add another one
- [docs/settings.md](settings.md): settings and keys
- [docs/sharing.md](sharing.md): shared skills and MCP servers
- [docs/releasing.md](releasing.md): versions, the format of saved sessions, and how to make a release
- [docs/after-tool-updates.md](after-tool-updates.md): what to look at when Claude Code, Codex or Antigravity is new

```
go test -race -count=1 ./...
BORDERLINE_REAL_TOOLS=PATH go test -count=1 ./internal/agents ./internal/provider/...
```

The first line uses stand-ins for the official tools. The second uses the real, installed ones, with a small model inside the test, to see whether they still do what Border-line expects. Run it after an update of those tools. Neither uses an account. The real Codex may still contact OpenAI by itself, as it does whenever it starts.

## Whose tools these are

This is a personal project. It is not made, checked or endorsed by Anthropic, OpenAI, Google or the makers of the other tools. Claude Code, Codex and Antigravity are their products, and OpenCode, Pi and Hermes those of others. Border-line starts the unchanged official tools you installed, and you sign in to each with your own account, under its own terms.

## Licence

Copyright 2026 blightedodyssey. [Apache License 2.0](../LICENSE): you may use, change and share it, also commercially, as long as you keep the licence and the copyright notice and say what you changed. It comes without any warranty. The licence is for Border-line itself. The names and tools of others stay theirs. So does what others wrote in it: [their licences](../THIRD-PARTY-NOTICES.txt).
