# How the parts fit

Border-line starts the official tools and draws them. It does no agent work itself: no prompts of its own, no model calls, no tokens.

```
cmd/borderline              commands, start and end of the window
internal/ui                 the window: tiles, prompt, actions
internal/service            keeps windows running in the background, and shows them in a terminal
internal/agents             the list of agents: names, commands, rules, adapters
internal/pick               suggests an agent, model and effort for a task from a list
internal/provider/claude    Claude Code: JSON lines on stdin and stdout
internal/provider/codex     Codex: `codex app-server`, JSON-RPC
internal/provider/acp       Antigravity, and OpenCode (not registered): Agent Client Protocol v1 over standard input and output
internal/provider/antigravity  one settings file of Antigravity, and nothing else
internal/omarchy            usage records, menu entry, shortcut, notifications
internal/feed               what the tiles do, for the panel in the desktop's bar
internal/provider           events and requests every adapter shares
internal/mcp                the list of shared MCP servers
internal/skills             the folder of shared skills
internal/edit               writes a change to one of the person's files, and keeps the old one
internal/term               a tool's own CLI: a pseudo-terminal and an emulator
internal/theme              colors and mascots, also from the Omarchy theme
internal/modes              the packs of the modes: colors, drawings, words
internal/canvas             drawing on a grid of cells
internal/session            saved sessions and trusted folders
internal/crew               tasks, turns and messages between agents
internal/grill              the list of holes in a plan, and what each side may do with it
internal/blueprint          the map of a project, and how each part of it really stands
internal/sheet              the answer sheet, and the seven things that a plan has to settle
internal/showdown           the referee of a Showdown: two agents, the same job, the person picks
internal/worktree           a git copy of the project for each agent
internal/casefile           the case of the mode Detective: proofs, clues and suspects
internal/check              runs a command that the person agreed to, and writes a receipt
internal/answer             what counts as an answer, and when a yes counts
internal/toolfiles          which files of a project set up the tools, and what they say
internal/config             settings, folders, safe writing of files
internal/procs              ends a tool and everything it started
internal/textsafe           makes text from agents safe to show
internal/brand              the program's name and version
```

A part only uses parts below it. `ui` never names an agent, and the adapters never draw.

For tests only: `internal/fake` plays the official tools and `internal/fake/faketest` builds it. `internal/fake/testkit` helps tests to give the same answer on every computer. `internal/provider/contracttest` checks what the window relies on in every adapter. `internal/e2e` plays a terminal and a person.

## Rules to keep

1. **Never type into a tool's own CLI.** Only `ui` hands keys, pastes and mouse events to `term`, and only ones that came from the person's terminal. `internal/term/guard_test.go` lists every place in the program that can do this, and fails when there is a new one, until a person has looked at it. The tests of `internal/term` and `cmd/borderline` compare the bytes that arrive, also after a tile was closed.
2. **Never touch tokens.** Sign-in is a command of the official tool, run in the person's terminal. Nothing opens the tools' own config or credential files. The one exception is Antigravity's file for MCP servers, because Antigravity takes them nowhere else. It holds no sign-in to Antigravity. Border-line changes it only after showing the change and a yes, and takes out only what it put there.
3. **Show what would run.** An approval shows the whole command or change, with hidden characters made visible (`textsafe.Reveal`). A yes needs Enter and only counts when all of it was on screen. An answer to a question only counts when the question was, and the number of a choice only when that choice was: `internal/answer` decides that, without knowing about the window. Anything an adapter does not understand is shown as it came, or refused, never approved. There is one yes that counts ahead: the one to a plan of the agent that leads also covers a helper changing files in its own copy (`ui/covered.go`). It never covers a command, a file outside that copy, anything under `.git`, a file that sets up a tool or that such a file names, or a request of which the adapter can't say that it only changes files (`provider.Approval.Files`).
4. **Text from an agent is hostile.** It goes through `textsafe.Clean` before it is drawn, and through `Reveal` when it is something to approve or a step the agent takes. What the person writes is kept as it is, without control characters, and goes through `Typed` to be drawn. What is printed without a window goes through `say` in `cmd/borderline`, which cleans it. That holds for names of files and folders too.
5. **Say the mode every time.** The defaults of the tools change. Both tools have started to approve things by themselves in some versions.
6. **Never lose work.** A copy that holds anything new is not deleted without a yes. "Keep" writes all files or none.
7. **A question can open while the person types.** So no single key, and no sentence, answers one: only Enter does, on what is marked, and the first choice does no harm. A box that needs git opens at once and gets its choices later. They count from a moment after they came. What ends in the background never moves the keyboard to another tile.
8. **Sharing gives no permission.** A shared skill loses everything that would let an agent skip a question, and one that makes Claude Code run commands or read files outside the project while it loads is refused, in every form that is known. Every use of a shared server's tool asks in Claude Code and Codex, or goes to their reviewer in auto. A server never runs in a folder where an agent works. Keys are only ever named: no value goes into a file or onto a command line.

## The window

- One goroutine owns all state in `ui` (Bubble Tea's). Starting and ending tools, git, and everything said to a tool run in commands and report back with a message. Sessions are saved in the background, less often the longer that takes.
- What uses git goes through `errands`. Quitting waits for those, because git leaves files behind when it is stopped.
- Small files are read right there: the trusted folders, the list of shared MCP servers, and the saved sessions and project folders for "Which project?".
- The files that set up a tool are found by `toolfiles.Look`, and `internal/ui/trust.go` compares them with what the person agreed to: when the folder opens, before a tool starts and before a prompt goes out. Files that come during a turn are only seen at the next prompt.
- An agent never starts in the person's folder by Enter alone. `hold` keeps it back, and asks in a box. The yes is in the session (`direct`). Without it, and without a conversation there, a tile that is opened again gets a copy.
- `giving` is a message on its way to an agent, while the settings of its tools are looked at and handed-over files are put into the agent's copy. A stop that comes first wins, and the message goes back to the prompt.
- `tiles.go` opens and closes tiles. `panes` are those in the window, and `aside` those that were put aside: they run nothing, but the session, a keep and an undo count them (`everyone`). A second tile with the same tool has a number. `tag` makes the name of its copy and its branch out of that, never out of text from a file. Two tiles never share a conversation: before a tile starts its tool, `learn` asks that tool which conversations the other tiles in the same folder have. A tool that only knows its newest one goes on with it only when no other tile of it talks there or ever did (`alone`, `left`).
- Every start of a tool raises `pane.gen`. Messages carry it, so whatever a stopped tool still says is ignored.
- Events are collected for 25 ms before a redraw. A clock only ticks while something moves, and the usage records are read once a minute, so an idle window uses next to no CPU.

## The desktop's bar

- The panel in the bar (the project Eggentic) can show what each tile does. Every window has a socket for that in `$XDG_RUNTIME_DIR/borderline/sources`, and the panel's service finds it by itself. There is nothing to set up, and without the service nobody reads it.
- It can only be read. `feed` has no way to reach a tile, so nothing that a reader sends can answer an agent, start one or type anything. That stays so: a click in the bar that does something needs another door, and a decision of the person first.
- A card has the project, the agent, its state and the app's own words for the reason, as in a notification. What an agent wrote or wants to do is never in it. `doing` in `internal/ui/feed.go` has the list.
- Only a question that an adapter passed on counts as an agent that asks for permission (`trusted_structured_approval`). A tool's own CLI can say that it waits for permission too, but so can any command that prints in it. Those are only blocked.
- A socket gets its name when it already answers, and loses it before the window hangs up. So a reader that is cut off looks for the name: when it is gone, or nobody answers, the window has closed.

## Starting and ending tools

- `procs.Mark` gives a tool an id in its environment. What the tool starts inherits it, also in the background, with `nohup` or in a session of its own.
- When a tile closes or its tool ends, everything with that id ends too. So a server that an agent started does not outlive its tile, if it can be found.
- A browser is the exception. When none was running, a sign-in makes the tool start one, and from then on it is the person's. So is what they open from it, such as a document. `procs` knows that by the variables that GLib, Chromium and most desktops give to a program they open. A browser that a program drives, such as a headless one, ends like the rest. A sign-in that Border-line starts itself gets no id at all.
- When Border-line is killed, Linux tells each tool to end (`Pdeathsig`). That goes by the thread that started the tool, so one thread starts all of them and never ends. A tool that may do less than Border-line has a thread of its own, which stays until the tool has ended. What the tools had started hears nothing. It carries the id of the session too, and `procs.EndSession` ends it when that session is opened again, or with `borderline clean`. A tool that only answers a question, as for `borderline status`, has no session, so what that one had started stays.
- What only Linux has is in `procs_linux.go`. Three small things are elsewhere: when a file was last changed (`internal/worktree/loss.go`), dropping keys that were typed too early (`cmd/borderline/house.go`), and a look at `/proc` in `internal/omarchy/notify.go`. There is no version for other systems, so Border-line does not build there. A port that skipped this part would leave behind what the agents started, and tell nobody.
- Nothing is ended by its number alone, because the number of an ended program can go to a new one.
- What was told to end has ended when Linux says so, not when its id is gone. The id goes first. For a moment after that, its files and locks are still open, and what it was writing can still arrive.
- A program that was started with an empty environment has no id. Codex starts its MCP servers like that. They end when Codex closes their input. One that ignores this is only left running if Codex itself was killed.
- Neither is an id found in a program that overwrites its environment or forbids others to read it. Redis, nginx, Perl programs that set `$0` and Python programs with setproctitle write their own title over it. `ssh-agent` and `gpg-agent` can only be read by root. All of them outlive a closed tile, a stop, `borderline resume` and `borderline clean`. PostgreSQL only hides its helpers, and those end with its main process.
- Codex, Claude Code and Antigravity can hand their work to a service that all their windows share. Its processes would carry the id of the tile that happened to start it, and end with that tile. So Codex's own CLI is started with `--no-daemon`, Antigravity with `--no-server`, and Claude Code with `CLAUDE_CODE_DISABLE_AGENT_VIEW=1`.
- An adapter's tool has no terminal, because it starts in a session of its own. So `sudo` or `ssh` fails right away when it needs a password, and the agent hears why. It can't ask in the middle of the window, where nobody could answer.
- An adapter's tool that closes its output or its input has ended for Border-line, and is stopped if it runs on. Without its output a question could be missed, and without its input it would not hear of a stop.
- A stop has to end the commands too, and the tools' own stop does not. Claude Code lists what is in its background and ends each one when asked. Codex has no such request outside its experimental ones, so Border-line starts it again with the same conversation. It does that only when a command of the stopped turn is left, or any command when the conversation had no turn to stop. Codex does not tell of one that it was just starting, so Border-line also looks for programs that began during the turn. Antigravity has no such request either, and tells of no command at all. So Border-line starts it again when a program that began during a stopped turn still runs, or, on a stop without a turn, one that began after it was ready. What it leaves running after a turn that ends by itself is not named, neither by the tile nor when you quit. `Ctrl+]` `s` ends it, and so does closing the tile.
- A helper that Codex began in auto keeps that, whatever the next prompt says. Changing to ask starts Codex again in that case.
- A turn that Codex begins by itself goes by the rules of the last prompt. A prompt that meets such a turn becomes part of it, and its rules only count for the turns after that. If the turn may work in auto although you chose `ask`, Border-line stops it and sends the prompt again. If the turn has left a command or a helper, Codex has to be started again first, and then you are asked to send it yourself. Codex tells of the prompt's own turn only after it has answered the prompt, and that is how Border-line knows one from the other.

## Antigravity as a helper

This is Antigravity's built-in view, the default for it. Antigravity asks before it writes, but nothing in `agy acp` lets Border-line make it ask. So it only starts in its own Border-line copy and inside a lock: `/usr/bin/bwrap` with Landlock and a system call filter, on Linux 6.12 or newer. If any part of the lock can't be made, Antigravity does not start, and the tile says why. With the real `agy`, only writing a file and running commands have been tried so far, each after a yes. The rest has only been tried with a stand-in.

The window treats it as an agent that is `Locked`. Its tile gets a copy even with copies switched off, and starts at the top of that copy. It has no auto mode, and Border-line opens no sign-in for it. Before a start, the project's `.agents/mcp_config.json` goes to the adapter only as far as you have said yes to it. A change to the file during a session is asked about before your next message, but the running program may have seen it already. On a resume it sends all old messages again and forgets the model: the adapter shows none of them and sets the model once more.

Inside the lock there is:

| What | How |
|---|---|
| `/usr`, the links or folders `/bin`, `/sbin`, `/lib`, `/lib64`, and the few files of `/etc` for names, users and certificates | read-only |
| The program that is started | read-only |
| If a shared MCP server runs on this computer: the program of each such server, and an empty folder where `servers` in Border-line's data folder is, to run in. What the real one holds is not there | read-only |
| Its sign-in file, `settings.json` and `installation_id` in `~/.gemini/antigravity-cli`, `~/.gemini/config` and `~/.gemini/GEMINI.md`. Without a `settings.json` of yours there is an empty one | read-only |
| Its copy of the project | writable, except the `.git` file |
| What it remembers of this copy, in place of `~/.gemini/antigravity-cli`, kept in `antigravity-helper` in Border-line's data folder | writable |
| Home and `/tmp` | empty, and gone when it ends |

It gets only `HOME`, `PATH`, `USER`, `LOGNAME`, `SHELL`, `TZ`, the variables for the terminal, the language (`LANG`, `LANGUAGE` and the `LC_` names of locales), a proxy and certificates, the two that keep its sign-in in a file and it from updating itself, and the marks `BORDERLINE_TILE` and `BORDERLINE_SESSION`, by which Border-line finds it and ends it. It sees no other programs, gets no capabilities and can't make a user namespace of its own. It can't reach the sockets of your session, with or without a file, such as D-Bus, `ssh-agent` or the compositor, and it can't use the kernel's keyrings. Each helper is confined on its own, so it can't reach the sockets of another one.

Before it starts, you have to have said yes to every file in the copy that sets up a tool, as they are now. Those are the files that `toolfiles.Look` finds for all tools: among them `mcp_config.json`, `hooks.json` and `plugins.json` in `.agents`, `.agent`, `_agents` and `_agent`, and the plugins and scripts that these name. A command only shows so much: what it reaches by a variable, by a name that it puts together, or by another script outside of the tools' folders is not found, and runs inside the lock without a yes. It does not start if one of them is a link, or if there is a link anywhere in `.agents`, `.agent`, `_agents`, `_agent` or `.gemini`, or one of these is a link itself. Nor does it start if a link anywhere else in the copy can lead to `~/.gemini/antigravity-cli`, to a folder above it or through `/proc`: a hook could name that link, and what an earlier turn left there would run without a yes. For the same reason it does not start if a folder in the copy can't be listed. The same goes for a `personal_customization_dir` in `.gemini/config.json`, because nobody has looked into that folder.

**What it can still do:**

- **Use the network, all of it.** The internet, your local network and VPN, and every service that listens on this computer, such as a local model server or a gateway that holds other keys. A service that runs commands or hands out keys without asking lets it out of the lock.
- **Send away what it can see.** That is its own sign-in, its settings with any keys in them, the whole copy and a proxy's password. The servers of the project and of its settings run inside the lock and can do the same.
- **Write anything in its copy.** Scripts, hooks, tool settings or a git repository of its own run without the lock if you or another tool runs them. Read the changes before you run anything there.
- **Leave something for its next start in the same copy.** That is what it remembers. It can hold skills, which nobody asks you about.
- **Use as much processor time, memory and disk as it likes.**
- **Read a little about this computer:** the open sockets and connections in `/proc/net`, the names of keys in the kernel's keyrings in `/proc/keys`, not what they hold, and from the copy's `.git` file where your project is.

**What does not work inside:**

- `git`, because the project's git folder is not there.
- Programs installed in your home, such as those from `mise` or `npm`.
- A shared MCP server that needs more than its program, such as a script with its libraries in your home, or a file from the folder of the servers, or one that writes into that folder.
- A sign-in that Antigravity keeps in the keyring of your desktop. It is told to use a file instead (`AGY_CLI_FORCE_FILE_TOKEN_STORAGE`), and only sees its sign-in files in `~/.gemini/antigravity-cli`, read-only: `antigravity-oauth-token`, or `antigravity-oauth-token-unified` and `antigravity-oauth-token-unified-session` as newer versions name them. Without one of them it is not started.
- Saving its settings, or a new sign-in over the old file.
- Settings files that are links, which keep it from starting. Links inside `~/.gemini/config` that lead elsewhere find nothing.

An approved edit can't write through a link to your project either.

## OpenCode as a helper

The window does not start this adapter yet. For a trusted project, call
`acp.OpenCode` with the tile's working folder, environment, model, saved
session ID in `Resume` and enabled servers. Use only `provider.Ask`. OpenCode 1.x gets permission rules
for every launch, with project settings, formatters, language servers
and delegation disabled. A saved session in another mode must switch
to build first. Trust the installed tool and its global settings.
There is no read-only mode. Plugins can run outside ACP and there is
no OS sandbox. A command can change files outside the project.

Read Events until it closes. Wait for Ready, save ID(), then Send one
prompt at a time. Append Text deltas and match tool steps by ID. Show
the whole Approval, respect OnlyNo and answer once with Approve. Remove
a question on Closed. Interrupt cancels a turn. Wait for TurnEnded before
another prompt or SetModel, and use ModelChanged to confirm the choice.
Close the session on startup failure and when the tile or window closes.
The shared provider pipe stops helpers on close and on unexpected exit.

Both new and loaded sessions get ACP stdio and HTTP server descriptions.
Start local servers in the shared server folder. Private variable references
are refused because these ACP fields take literal values. Keep launch
policy separate from the wire protocol when testing another ACP peer.

## The copies

- A copy starts from the project as it is, with uncommitted edits. `worktree.Start` writes those into a commit that no branch points to. A project without a commit gets an empty one first if the person wants that (`worktree.Begin`). It has no files because nobody has looked yet which of them should stay out of git.
- git has no lock for its list of copies. A command that goes through the list fails when another one is just adding or removing an entry. So such a command runs while `repo.list` holds the project's `.git` folder, also when two windows have the same project. The files of a copy are written after that, because it can take long.
- `Changes` is everything since the last keep, `Work` everything since the copy was made. Both store the files in git. `Waiting` only counts what `Changes` would bring, stores nothing, and is what the window asks after every turn.
- `Put` merges a change with the person's files as they are now, prepares every new file in a folder on the same disk, and moves them into place by renaming. That folder is in git's own one for the project. When that is on another disk, and for a copy, it is beside the files. It writes all or nothing.
- `CutOffs` finds a `Put` or `Undo` that was stopped in the middle, by what it left: the commit with the files as they were, and its folder. A running one holds a lock on that folder. The window says it at the start, before the next keep and after a refused one, and `clean` offers to remove it.
- After a keep, the copy's new starting point is stored under `refs/borderline/base/`, so the next keep only brings what is new. That commit also names one with the person's files from before the keep, and through it one with the files from after it. The agent's commits belong to it, unless there is a file in them that did not come back in any version. Those still count.
- Work can go from one copy to another (`had.go`). So each copy also notes, under `refs/borderline/had/`, which files it had when it was made, at each hand-over and at each keep. After a keep, the starting points of the other copies move on by what they had and the project has now. Only contents decide, line by line (`follow.go`), and not who did what in which order. git says which lines of two versions are the same ones, and each line that the copy had counts once, also when others look like it. Lines that changed in one place belong together: when the project goes back to a version that a copy had before the one it has now, the copy offers nothing. A line that git does not match counts as new. That is the safe side: the person sees it, and it is not deleted without a question.
- Four things follow from that. When an agent takes something out that the project has from another one, that is a change like any other. After the keep it is out for every copy that still has it, because the person has seen that. When it was never in the project, there is nothing to take out, and a later keep of the first agent brings it. And a new file that the first agent has changed after the hand-over may not fit next to the second one's. Then the first one's new version has to go to the second one, which can put both together.
- Tools read some files of a project by themselves and run what these name, such as `.claude/settings.json`. When such a file, or a script that one of them names, is among the work for another agent or for the person's folder, the window names it with what it says, and it needs a yes of its own (`tools.go` in `internal/ui`, `internal/toolfiles`). Without that, `Without` leaves it out, and it still counts as new.
- What decides is the change as it goes into that folder (`Gets`, `Into`), not as the agent made it: two harmless halves can meet there. So the question about a hand-over comes before the message, and just before the files are written they are looked at once more. A yes covers just the versions that the box has shown (`Shown`), all of them. Without room for all, there is no yes. And it covers nothing that the person had not seen in their own folder before, also when a keep puts the two together. A script that was there before and that nothing had named is asked about after it, because the box says that it runs, and not what is in it.
- `Give` merges like `Put`. What the two copies had in common counts as the version that both began with: the last one that both had, line by line (`shared.go`). The files come first and the note after them. If the computer stops in between, they count as this agent's own work.
- git's refs decide where a copy counts from, and not the session file. A keep moves several of them at once.
- `Undo` is a `Put` of the files after and before a keep the other way round, so the same rules hold: the person's later edits stay, and it is all or nothing. A keep that wrote nothing, because the project had all of it already, can't be taken back. An undo is about the one before it then. The starting points go back before any file moves. If the computer stops in between, the work counts as new and stays in the copy. A file that the keep had deleted comes back with the usual permissions, and so does its folder, because git only stores whether a file can be run. Every copy of the session is looked at. A keep notes where each of them counted from before it and after it (`move`). If nothing else happened to the starting points since, each one counts from there again, and offers what it did before the keep. Otherwise `follow` decides about each line that goes or comes back: what goes no longer counts, except for what counted before the keep, and what comes back counts if it did then, or if the copy had it since. When an older keep was taken back meanwhile, or a copy is gone, what goes only counts if the copy began with it. When a later keep brings something back, it counts again. Its commits with the rest count again (`outAgain`), because work must never count as kept while it is not in the project. For the same reason, only one keep, undo, hand-over or fresh copy runs at a time in a window (`moving`).
- `Put` compares files as git stores them. When a filter of the project leaves something out of a file, only the disk has that part, so `unseen` refuses to replace such a file.
- `Loss` says what deleting a copy would lose: files, commits, ignored files and repositories. When it can't tell, that counts as a loss, and `clean` says what it can't tell and asks. `Remove` is given the `Loss` that the person was shown, and deletes nothing when there is more by then, or when something has left the project that was not mentioned because it was in there.
- Half a copy is never read as work, because the files it lacks would look deleted. git marks a copy that it is still making. One that is being deleted gets another name before its first file goes, and the next start or `borderline clean` finishes that. Files of another user can't be deleted. What is left of such a copy is moved out of its place, so that it is never in the way of a new one, and `Rubbish` names it.
- When only the folder of a copy is gone, `Again` makes it again with what the agent had committed or staged. What was kept and never committed is not in that. It must not look as if the agent had taken it out, so the copy no longer counts it as in the project. Until `Again` is through, the copy counts as one without a folder.
- git runs with hooks and `core.fsmonitor` off, because a project can use those to run programs, and never looks into repositories inside the project.
- git has no terminal. Otherwise ssh, or another program that it starts, could ask there, and the question would stand in the prompt for the agent. Without one it gives up, and what it says is the reason that the window shows. Stopping git also ends what it has started.
- A git filter can run a script that is in the project, and in a copy that is the agent's version of it. So filters are off in everything Border-line does with a copy, and its files are as git stores them. Only git-lfs stays on, and only with the commands that it sets itself: a project can give the name `lfs` to any program, and git-lfs starts others that a project can name (`isLFS`). Before 3.8.1 a file in the project was enough for that, so those versions are off too. The agent's own git commands still use the filters.
- A project that lacks files, as after `git clone --filter`, says itself how git fetches them, also with which program. So git can't fetch anything for Border-line (`offline`).
- In the person's folder the filters are on, but only those of the person's own settings, such as `~/.gitconfig`. `Put` starts them in that folder, so they run the scripts that are there, and not the ones on their way in. A filter in the project's own git settings stops copies and keep there (`FilterError`), because Border-line's own git runs no program that a project names. git-lfs is not one of those.
- What a saved session says is checked when it is loaded. A conversation id that looks like an option is dropped, and so is a copy that is not in Border-line's own folder or not on one of its branches. `Tile.Dropped` says so to the person.
- A session with a field that this version of Border-line does not know is not opened, and `clean` leaves its file and its copies alone. Saving it would lose that field. So every field that is added needs a higher `version`, and an older version says what is wrong instead of losing it.
- When Border-line's data folder has another place than before, the copies are looked for there, by the last parts of their names, and git's note of where each one is gets the new place. `Moved` does the rest when the project has moved too.
- `session.Lock` keeps a second window from opening the same session, and `clean` from touching it.
- When an agent starts directly in the person's folder, the session is saved at once. So a second window can find it with `session.Others` and warn. Each window looks at the start and once more before the first message.

## The own-CLI tiles

- `term` uses `charm.land/cvt`, a young library. Nothing else in the program uses it. The type of a cell comes from `ultraviolet`, also young, and is used by `canvas`, `theme` and `term`.
- Tiles show no pictures, and tell the tools so.
- The emulator counts an emoji or a joined letter as one character, most terminals count its parts. So a character with parts that don't fit in its cell is cut off before it leaves `term`. Everything else in the window counts parts.
- A tool can't set the window's title or clipboard from a tile. Its links are not clickable.
- A tool can say how it is doing in a way that terminals show in a tab (OSC 7501, see `status.go`). Border-line only listens. It never answers a tool that asks first whether anyone listens, and it keeps nothing of what the report says about the work. What a tool asks counts as part of a turn only if the same part of the tool was working before. Codex also reports what it asks when it starts, such as whether to update, and then there is no turn that a new conversation or another view would cut off.
- Pastes lose Esc and Ctrl+C, as in Alacritty, so a paste can't pretend to be typing.

## Shared skills and MCP servers

[docs/sharing.md](sharing.md) says what they are for and what they cost.

- The skills are real folders in `~/.agents/skills`, because Antigravity did not follow links in some versions. Claude Code and Hermes don't read that folder, so each skill gets a link in theirs. For Hermes, the list of shared skills remembers that there was one. Otherwise a skill of Hermes' own with the same name would count as a change.
- A skill is read once, into memory. What is shown is what gets written, and when a window opens, no agent starts before the person was told of one that changed later. The hashes for that are in Border-line's own data folder. Whoever can write there, and not only in the folder of skills, can hide a change. Codex can't, because of its sandbox. Claude Code asks before it writes there, and in auto its reviewer decides.
- All agents get the same skill. When Claude Code had one of its own, that one is moved away for the link. Otherwise something that is left out of the shared one, such as `hooks`, would still work there.
- Claude Code ends the first part of a `SKILL.md` at the first `---`, also in the middle of a line. So the whole file is checked for what it does by itself, not only the text below.
- When Claude Code asks whether it may use a skill, it says only its name. `toolfiles.Skills` looks it up in the same places and adds what it runs and allows. Several files can go by one name, so it names them all. And Claude Code goes by what it has read before. So what there was is noted right before it starts, and the question says when a file with this name is new, changed or gone. It also says when anything on the way to a skill has changed since then, such as a link, because an agent could have put another file there for a moment. If it finds nothing, as with a skill of a plugin, it says so.
- What Claude Code does with a skill by itself is only known from trying. `TestRealSkillsThatRunCommands` and `TestRealSkillsThatReadFiles` try many forms with the real tool, used by the agent and typed by the person, and fail for one that would be shared.
- Claude Code and Codex get the shared servers as options, each time a tile starts: `--mcp-config` and `-c mcp_servers.…`. So nothing is left behind in their settings, and one project can have other servers than the next.
- Codex can read the documents of a server without a question, as soon as any server is on. No setting of Codex 0.180.0 changes that. Claude Code does the same unless it is told to ask, which Border-line does with `--settings`.
- `mcp.Change`, `skills.Apply` and `session.Remember` hold a lock while they read, change and write a list, because several windows and commands can do so at once (`config.Locked`). They give up after 10 seconds, so one that hangs does not stop the others.
- There is no service in between that all agents would use. It would save memory when several heavy servers are on, but no context, and one fault in it would stop all three. It would also show the agents, and the approvals, its own tools instead of the real ones.

## Border-line's own tools

A session that is a `provider.Caller` can offer its agent tools of Border-line's
own (`Options.Tools`): Claude Code and Codex. To Claude Code they are an MCP
server that lives in Border-line, to Codex they are dynamic tools. A use comes
as the event `Call` and waits for `Result`. The tool itself is not asked for a
permission then, because Border-line decides what needs the person.

## The crew

The window owns one `internal/crew` Crew. Feed it one event at a time.
Start with `New(Limits{...})`, then `Seat` the lead and each ordinary tile.
Use stable names. Tasks get their own names. The window owns the tools,
copies and files. Crew only says what should happen next.

The window uses it for what waits for each tile (`ui/crew.go`). A turn can end
in many ways, so the window reads that off the tile (`stands`) when it matters.
In the window of an agent that leads (`ui/lead.go`) it also gives out tasks:
`deal` runs after every message and does what is due, the crew's questions are
cards with the same rules as a tool's, and the crew is saved with the session.

- Use `Write` for the person's words. Keep the mail number. `TakeBackOne`
  returns the waiting message and true once. Put its text back in the editor.
  `TakeBack` does that for a whole recipient. Show `Tasks`, `State`, `Mail`
  and `Questions` from snapshots.
- Tie each agent request to its turn. Use `Propose`, `Tell` and `StopTask`.
  Return refusals to the caller. When asked is true, wait for the person's
  answer. Only the person can say `Yes` or `No`, by question number.
- Read `Due` again after each change. It repeats outstanding actions.
  Show Ask and Calm to the person. For Halt interrupt the named turn.
  For Give call `Begin(a.To, a.Mail.N, a.With...)`. On error discard the stale action.
  **Persist Save() before sending anything.** Send Mail and With together
  through the adapter. Never type into a tool's own CLI.
- Keep the turn number for replies. Call `Took` on acceptance, then `Ended`
  with the outcome. If counting changes, call `Counted` when done, once for
  each turn that ended with counting.
  Use `Woke` for a turn the tool starts itself. Use `Unsent` for a retry,
  `Refused` for failure or `Recalled` for a stop only when delivery
  definitely did not happen. On a lost connection use `Gone`.
- Save changes as part of the session. On reopen use `Load` with current
  limits. Return back mail to the person even on error. Ask them to
  `Decide` each Unclear message before sending it again.

## Checks

`internal/check` runs one command and says how it ended. `ui/check.go` has the box, the yes and the receipts. More than one kind of work needs this, so there is only this one.

- The three tools report a failed command in different ways, and otherwise only an agent says that a test passes. A receipt goes by the exit code. Only `onRan` writes one.
- The yes is for a version: git's id of all files in the copy (`Tree.Version`), and the hashes of the files that the command names, because git can ignore one of those. Both are looked at again right before each run. If they differ from what the box showed, nothing runs and the box comes again.
- New files after a run are fine, because builds make them. The next run has to begin with just the files that the last one left. When a run changes a file that was there, the runs don't count together.
- A check gets the environment of the tools without their keys, whatever `use_api_keys` says, no input and no terminal. It carries a mark like a tool (`procs`), so what it starts ends with it.
- No tool works in a helper's copy while a check runs there, and the threads' work is only put together when no check is open.
- Receipts are in the session. Checks that were not through are only there as their command, so that the lead can be told. No yes is saved.

## Modes

A mode is a way of working with a look of its own. Most are only in the window of an agent that leads (`needsLead`). One is on at a time. It has two halves:

- **A pack**, a folder in `internal/modes/packs`: `mode.json` (title, one line about it), `colors.json` (a color for each role), `skin.json` (the letter of each role in a drawing), `drawings/NAME-POSE.txt` (a letter for each pixel, `o` for the creature's own color, `.` for none; the pose `small` is 12 by 10 for the top of a tile), `lines/en.json` (what creatures say, by event) and `skill/lead.md` and `skill/helper.md` (what agents are told). All of it is plain, and nothing in it is about one desktop or system, because others read the same files. `modes.Read` is strict.
- **A play**, one file in `internal/ui` that fills in the interface `play` and adds itself to `plays` in its `init`. `plainMode` has an answer for everything that a mode doesn't need. A pack without a play is not offered.

`ui/modes.go` has what all modes share. `beginMode` calls the play's `begin`, which asks the person and calls `modeOn` after their yes. `modeOn` pauses the mode before: threads with its name in `crew.Task.Mode` stop, and go on when the person comes back. `step` runs after every message, and once `over` is true the mode is off. What a play returns from `state` is saved in `session.Modes`; no new mode needs another version of the session. The lead can open the start box with its tool `start_mode`, and never starts a mode itself.

- `crew.Give` starts threads that the person said yes to in a mode's box. With `Apart` nobody gets a report, the lead can't reach them, and nothing gathers their work: the mode sees to it.
- A question that Border-line itself asks for a mode is an `ask` with `ours` set. It has the same gate as one of a tool.
- The look goes through the same check as an Omarchy theme (`theme.Of`). The colors of warnings and errors stay those of the person's theme.
- The desktop is told with one command, `eggentic-theme skin mode NAME` or `skin mode off` (`ui/desktop.go`). Without that program nothing happens. Nothing is ever asked of it.

Showdown is the first. `internal/showdown` is its referee, and knows nothing of the window, like the crew. `ui/showdown.go` asks it what is due after every message (`referee`). The fighters are ordinary tiles, not threads of the crew, so the lead hears nothing of them. Each has a copy of its own, also with copies switched off, and both copies are planned together, so they begin from the same state of the folder. They get only the job, and after a rematch one more sentence, the same words for both. A message of the person's own does not go to a fighter while the fight is on, but answers to its questions do. One after the other (the default), the right one gets its words when the left one is done. A result is covered until both are done. The result box counts what each one changed in its copy, and names the last test command that its tool reported. Border-line runs no tests itself. The winner's work goes through the usual keep, and then the usual box offers to close the other tile with its copy. After a pause or a quit, one that was working goes on with what it had begun once the person says so.

### Grill

`internal/grill` keeps the list of holes and knows nothing of the window. The agent changes it only with the tools that Border-line gives it, and Border-line refuses what breaks a rule: a second question while one is open, a hole that is closed twice, an end with a hole left. `grillGoesOn` in `ui/grill.go` runs before anything else is dealt, and works out the box to show from the saved list alone, so the question is back after a quit or a pause.

- Each answer goes to the agent as an ordinary message of the person's. The whole list goes along with it from Border-line, with the plan, so a shortened or new conversation loses nothing. What an agent wrote is never put into the person's words, also not a plan that the lead wrote down.
- While it goes on the lead is in ask, and a request to change a file gets a no (`mustAsk`). Its tool is started again before it hears of the plan, also after a pause (`asksFirst`): only then does no auto and no yes "for this session" from before hold.
- The second reader is a thread of the kind `sheetRead`, which only reads and has one tool of its own, `report_holes`. If it fails, the tool that asked gets one try in a fresh conversation. If that fails too, the sheet says that nobody read it.
- An answer is taken back by the person (`Reopen`), or by the agent as long as it is the newest one and was typed, because that can be a question back.
- Once the lead has the sheet, the mode is paused and not over. So the sheet stays in the session until a new plan takes its place or the person ends it.
- `internal/sheet` is the page. Other modes can make and read the same one.

### Detective

`internal/casefile` is the case without a window: proofs, clues, suspects, and what the board may say. `ui/detective.go` is the play with the tools for the lead, `ui/detective_proofs.go` gets the proofs, `ui/detective_board.go` draws.

- Nothing that an agent says is a proof or a clue. `casefile.Pin` needs what was seen, and only the play fills that in, from a receipt or from a step in a tile. `PROVEN` is worked out from the proofs and never stored.
- A proof is a `trial` handed to the checks: the same box, the same gate and the same receipts. A trial has more than one phase, such as without the lines and with them. The person says yes to all of it once, and the box shows all of it.
- For older versions, `Tree.Export` writes the files of a commit with the test on top into an empty folder under the data folder. Neither the person's folder nor the detective's copy changes its version. The search goes back in steps that double, then halves.
- The test is only files that the detective has added. When a file of the project is changed too, no proof begins, because the test goes over older versions and into the fix.
- The case remembers which version of the fix was tested (`Case.Tested`). Right before the fix goes into the lead's copy, that is compared. While the files from before the fix are in its copy, `Case.Away` is the version to go back to.
- `rests` takes back questions and checks, so none is answered when the mode is off. What `quiet` was doing by then comes to nothing (`gen`).
- Only one thread works on the case, and `start_threads` is refused during it. The fix is a thread of its own that starts from the person's files and the test.
- The detective's copy never goes into the person's folder. The fix can only go there after Border-line has run the tests on just these files (`refuses`).

### Blueprint

`internal/blueprint` is the map without a window: parts, lines, what makes a map wrong, and how each part stands. It gets facts (`Facts`): the files in the folder with git's id of each, and what is known of the helpers' copies. `ui/blueprint.go` is the play, `ui/blueprint_map.go` draws, `ui/blueprint_part.go` is the box of a part.

- "Built" is worked out and never stored. A proof (`Proof`) holds for one state of the files of a part (`Print`). It comes from a receipt of the checks, or from the person. So a change makes it fall away, and changing the file back brings it back.
- The same for what doesn't fit. A light has a key made from its reason, so a note counts for just this case. An agent can only put words beside a light.
- Until the folder has been looked at, `Facts.Files` is nil, and nothing is said about any part.
- `look` reads the folder and the copies in the background. It is called when the map is opened, and when a thread ends or work goes in or out. Nothing watches the disk. After a look that failed, only the next such event tries again.
- The lead is held to asking and gets a no to every file, like in Grill (`mustAsk`). It can't start, stop or write to threads. While it draws the first time, its changes count at once. After that `Change` makes a new map, which waits in the session until the person's yes. If the map is another one by then (`Mark`), the change is dropped.
- A part's check runs in the helper's copy, and with `trial.here` on the person's own files, which are written into a throwaway folder first. Nothing ever runs in the person's folder.
- The work of a part goes into the folder by itself and is not gathered in the lead's copy (`keepsOwn`).
- The map is a file in `maps` in the data folder, with a lock and a copy of the last good one. Only the window with the lock changes it. The session only holds what has no yes yet.

## The background service

The orchestrator's window runs in a service, so that closing its terminal stops nothing. `internal/service` runs the window as it is, in Bubble Tea without a terminal. `borderline orchestrator` is the program in the terminal: it draws the pictures it gets, and sends keys, pastes, clicks and the size back. The service knows nothing of what a window does.

- Nothing is drawn while nobody looks, so nothing counts as seen then. `ui` is told when somebody looks anew (`Watched`), and forgets what was read before. So a yes counts only for who has had all of it in front of them.
- What needs a terminal of its own goes through `ui.Host`: the clipboard, the bell, a sign-in and leaving.
- The socket is in `$XDG_RUNTIME_DIR/borderline`, one for each data folder, and only takes programs of the same person that no agent started (`service/peer.go`).
- Only one program shows a window. Why it is built like this is in [adr/0001](adr/0001-the-orchestrator-runs-in-a-service.md).

## Tests

| What | Where |
|---|---|
| What the window relies on, in every adapter | `internal/provider/contracttest`, run by `internal/agents` |
| The messages of both connections that Border-line acts on, and broken ones | `internal/provider/...` |
| The finished program, used through a terminal | `cmd/borderline` |
| Window sizes up to 260 by 90, the width in steps of 3. Random text and keys | `internal/ui` |
| Projects, names and texts that try to trick the window, git or the person. All harmless | `tools/hostile`, which also makes them for a look by hand |
| Memory, processor time, how long a key takes, and what is left behind after long and busy runs. It only tells the numbers | `tools/soak` |
| That `THIRD-PARTY-NOTICES.txt` holds the licence of every module in the program, and none that nobody has looked at | `tools/notices`, which also writes it |
| That the handbook explains every message, and none that is gone | `tools/messages` |
| Options and settings against the real tools, and what they ask and change, with a model inside the test | `BORDERLINE_REAL_TOOLS`, see [For developers](README.md#for-developers) |

A few rare messages of Codex are handled but have no test: a changed model or account, a plain warning, a web search, a picture it looks at, and tools that another client provides.

The stand-ins only prove that Border-line does what was recorded from Claude Code 2.1.341 and Codex 0.175.0. When a tool changes, they don't notice. The last row does, in part. It needs `-count=1`, because Go does not notice either and repeats its old result.
