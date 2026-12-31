# Changelog

What is new for people who use Border-line, the newest first. [docs/releasing.md](docs/releasing.md) says how the versions are counted.

Border-line is unfinished and not safe for real work yet. The note at the top of the [documentation](docs/README.md) says more.

## Unreleased

### Added

- The agent that leads can have Border-line itself run a command, such as your tests, one or many times. You see the command and the files that it names, and say yes to just that. What comes of it is a receipt that no agent can write. An older Border-line can't open sessions that this one has saved.
- Modes: ways of working with a look of their own, in the window of `borderline orchestrator`. `Ctrl+]` `j` lists them.
- The mode Detective: the cause of a bug is proven before anybody fixes it. Border-line runs the test itself, finds the version where the bug began, and shows that the bug goes away without the lines that cause it. A clue board shows how far the case is.
- The mode Broke gets the most out of little usage: one agent, a small model, short answers, and stages that follow the numbers that the tool reports. When nothing is left, the agents go on strike (NOBOT): nothing goes to them, and you see what is left and what you did by hand. [Chapter 10](docs/handbook/10-modes.md#broke) of the handbook has it.

## v0.1.0-alpha.1 (2026-12-30)

The first release, and a pre-release: only try it on a project you could lose.

If you have built Border-line from its source before:

- An older one can't open the sessions that this one has saved.
- Under "Changed" stands what became of its earlier names, and that the source has a new place.

### Added

**The orchestrator's window**

- `borderline orchestrator` opens a window with the agent that is to lead. It runs in a service in the background, so closing the terminal stops no job, and questions wait for you. `borderline service status` and `stop` see to it. An older Border-line can't open sessions that this one has saved.
- The agent that leads can give out work. You see each task and say yes once. That yes also lets a helper change files in its own copy; commands still ask. A helper does it in a tile and a copy of its own, one at a time unless you choose more with `Ctrl+]` `g`, and reports back. A thread can build on an earlier one. Important work gets a second reader of another company. A stuck helper gets one more try by another agent, then you are asked. When all are through, you look at their work once and put it into your folder. Claude Code and Codex can lead. Border-line picks the agent and model for each task and shows them before your yes; the list has no real scores yet, so it is a plain order. With real accounts, only Claude Code has led so far, with helpers from Claude Code and one from Antigravity. Codex has only been tried with stand-ins there.
- Each helper gets a reasoning level, `low`, `medium` or `high`, from its task's size and weight, and the box shows it before your yes. Claude Code and Codex are told it, Antigravity only where it offers that choice. The lead may ask for Claude Code's ultracode for a large task; the box says that it uses much more of your plan. Your own tiles keep their settings.

**The window**

- Claude Code, Codex and Antigravity in one terminal window: side by side, stacked, or one at a time, whatever fits.
- Tiles open with their tools asleep and start each tool only when you first use it.
- Each agent has its own color, and Aurora's hands and sparkles in the header take the active agent's color.
- Two views for Claude Code, Codex and Antigravity: one drawn by Border-line, and the tool's own CLI. `Ctrl+]` `v` changes between them.
- Antigravity has a tile like the other two, and it is now the default: the same prompt and keys, streamed answers, stop, its models, how full the conversation is, and allow once or deny for files, commands and tools. It asks before it writes a file or runs a command, but Border-line can't make it ask. So it only works in its own copy, inside a lock. If the lock can't be made, it does not start. Its own CLI is still in the list under `Ctrl+]` `p`. With the real one, only writing a file and running commands have been tried so far. People have reported suspended accounts after driving Antigravity from other programs.
- OpenCode, Pi and Hermes in their own CLI: `Ctrl+]` `p` opens any of the six tools in a new tile or in place of one, also the same one twice. `Ctrl+]` `w` puts a tile aside or closes it for good.
- One message to all agents with `Ctrl+]` `a`. A tool's own CLI doesn't get it. There it is copied for you to paste.
- Under a tile: how full the conversation is, how much of your plan's limits you have used, and when a limit starts again.
- A notification when an agent is done, needs you or has stopped while you are in another window. The setting `notify` takes fewer of them, or none.
- Colors that follow your Omarchy theme, light or dark, and change with it. `Ctrl+]` `c` changes between them and Border-line's own.

**Asking**

- Claude Code and Codex ask before they change files, and before commands that do more than read, unless you turn on auto or have allowed something for good in the tool's own settings. [docs/settings.md](docs/settings.md#modes) says what each mode means.
- OpenCode and Antigravity's own CLI are told to ask too. For Antigravity nobody has tried yet whether it does. Pi never asks and Hermes only before some commands, and their tiles say so. A tool that can change files without asking needs your yes before it works directly in your folder.
- You answer with a word and Enter, so no single key can approve anything. A yes only counts when all of the command or change has been on your screen.
- Quitting asks first when an agent still has files not in your folder or when quitting would lose `Ctrl+]` `x` undo.
- When you open a folder, Border-line shows which of its files make a tool run something, such as hooks and MCP servers. When they change where a tool sends what you write, or whose account it uses, that comes first. You can also say "Yes, but don't run its programs". It asks again when such a file changes.
- Codex reads by itself only what work on projects needs. For the rest of your home folder, with your keys, sign-ins and documents, it has to ask, unless you open that folder as the project. [docs/settings.md](docs/settings.md#modes) has the list.
- Settings in your terminal that would make a tool charge a company or API account are kept from the tools, unless you set `use_api_keys = true`. Antigravity's built-in view never gets them.

**Your project**

- When you open the tiles in a git project, each agent works in a copy of its own. You choose what goes into your folder, and it goes there as edits that are not committed.
- In a project without a commit, Border-line asks if it should make an empty one, and shows before what the copies would get.
- No copies are made of a whole home folder that is one git project.
- `Ctrl+]` `x` takes an agent's last changes out of your folder again. What you changed since then stays.
- `Ctrl+]` `h` hands the work of one agent to another.
- `borderline resume` opens the last session of a folder again, also with a message that you had not sent when you quit.
- `borderline clean` goes through the copies that are left over.

**Sharing**

- One set of skills for all agents, with five to begin with: `borderline skills starter`. Hermes gets them too, and Pi and OpenCode read them by themselves.
- When a shared skill was changed, or a new one is there that Border-line did not add, it says so and asks before any agent starts.
- One list of MCP servers, each on only in the projects that need it: `borderline mcp`.

**Getting ready**

- [A handbook](docs/handbook/README.md): the first hour step by step, and what each message means and what to do. Chapter 9 goes through the orchestrator's window.
- `borderline setup` goes through signing in, the entry in Omarchy's menu, a shortcut and a settings file, one question after the other. `borderline setup --undo` takes the menu entry and the shortcut out again.
- For Arch and Omarchy, files to build a package with a manual page and completions, in `packaging/arch`.
- A panel in the desktop's bar, which is not a part of Border-line, can read what each tile does. What an agent wrote is not in it.
- `borderline status` shows what is there, what is missing and what to do about it.

### Changed

- **The program is called Border-line now, and the command is `borderline`.** Until 28 December 2026 it had other names. Nothing is moved: settings, sessions and copies from before stay where they were, and `borderline` doesn't see them.
- It has a licence: Apache 2.0.
- Codex reads by itself only the open project and its copies. It asks before it reads your other projects, or the settings of a programming tool that hold a key.
- The README clones the source into `~/.local/src/borderline`, because `~/.agentop` is one of the folders that Border-line offers as projects. [Update](docs/README.md#update) says how to move a clone that is still in `~/.agentop/borderline`.
- `CLAUDE_CONFIG_DIR` and `CODEX_HOME` from your shell are used, and the window names the folder at every start. A project never sets them.
- Without Omarchy, `status`, `setup`, `login` and the tiles name each tool's own install page. `borderline login antigravity` says how to sign in.
- A key is on the screen sooner while an agent writes: half of them within 3 to 6 ms instead of 5 to 14 ms, and 95 of 100 within 13 ms instead of 22, measured with stand-ins. The window may draw 120 times a second instead of 60, and draws again only the rows that changed. While nothing changes, it draws nothing, as before.
- A tool's `command` in the settings is a name to look up in `PATH` or a full path, also one that begins with `~/`. Any other path is refused with a message.

### Fixed

- `borderline service stop` and `status` no longer report an error when the service ends by itself at that moment.
- A question to write over a file no longer shows what is in it when the file is outside the agent's folder, or is named like a sign-in or a key.
- `borderline status` says when Bubblewrap is missing for Antigravity's built-in view, and the docs say what a plain Arch needs and how to update.
- On a plain Arch the install works as written: the README names git and the PATH step before its lines, the package route names `base-devel`, and the way to remove it says how to delete what Go downloaded.
- A model chosen with `Ctrl+]` `m` is kept for each tool in the next windows, so a tool no longer goes back to the model in its own settings.
- Antigravity's tile finds the sign-in that agy 1.6.6 keeps under its newer file names.
- The question whether you trust a folder also shows git's own settings and hooks there that name a program. With "Yes, but don't run its programs", a tool does not start while there is one.
- That question looks through git's own settings more closely, and so does a shared skill's check of what it reads.
- Border-line makes no copies of a project whose own git settings name a filter program, git-lfs aside, and says which setting to move to `~/.gitconfig`.
- A shared skill whose arguments would choose a file to read or a command to run is refused. A project's Codex settings that change how a shared server asks are named in the trust question, and a yes to Codex's extra access says that it lasts for the turn.
- A file that Antigravity asks to write can be allowed, and the question shows what it replaces.
- Every question of agy 1.6.6 is read by the name of its tool: a command, writing, adding to or changing a file, reading a file outside the copy, and a tool of an MCP server can be allowed, and each is shown in plain words with what would change. The fields that agy adds to any tool, such as its own summary, are taken and shown as its words. What can't be read is still shown field by field, says which field stopped it, and can only be refused.
- Antigravity's questions read more plainly: its own words stay on one line, a file, folder, server or tool is named on one line, and when changes to a file build on each other, each is shown by itself. A command that would run without Antigravity's own sandbox, or a change that is given in both ways at once, can only be refused.
- A link in your project that leads into it by a full path now leads into the copy there, in copies made from now on.
- Around links, the box before a keep now names every file that goes away, and a link that would lead back to itself is not put into your folder.
- The box before a keep or an undo says when your own edit goes into a renamed file.
- The command after a cut-off leaves alone what now stands in the place of a file or folder.
- A copy that holds a version that is only staged is not deleted without a question.
- Emoji made of several parts no longer push the other tiles out of place.
- A few odd bytes from a tool no longer hold up the window for seconds.
- What you type or paste reaches the agent as it is, with tabs and joined letters. Only escape sequences and control characters are taken out.
- Agents' messages are shown whole, also where they hold stars, underscores or bars that look like markup.
- After the leader key, a click or another window no longer turns the next letter into a command.
- A project with 100,000 files opens in about 9 seconds instead of 95, measured with small programs in place of the tools.
- After a hand-over, only what is really the next agent's own work is offered to be put into your folder, also when two agents hand work to each other or lines are moved.
- In a window that is too small to show a tile, pressing Ctrl+C twice quits.
- When a tool ends, its tile shows the last thing it printed.
- Limits are read as Omarchy 4 writes them.
- Long approval commands are shown once with `PgDn` when needed, with path and sandbox warnings in the heading and each edit beside its own options.
- Colors and a tool's own CLI text stay readable in weak themes, and tiles put aside stay in sight.
- Switching a tile to another tool keeps hand-overs, removal errors, and `Ctrl+]` `x` undo.
- Quitting waits for a running undo, keeps its copy if it fails, and keeps the undo warning in small or low windows until all of the box has been on screen.
- Stopping a tool no longer leaves behind a helper program that Linux was still loading.
