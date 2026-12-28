# How the parts fit

Potluck starts the official tools and draws them. It does no agent work itself: no prompts of its own, no model calls, no tokens.

```
cmd/potluck                 commands, start and end of the window
internal/ui                 the window: tiles, prompt, actions
internal/agents             the list of agents: names, commands, rules, adapters
internal/provider/claude    Claude Code: JSON lines on stdin and stdout
internal/provider/codex     Codex: `codex app-server`, JSON-RPC
internal/provider/antigravity  one settings file of Antigravity, and nothing else
internal/omarchy            usage records, menu entry, shortcut, notifications
internal/feed               what the tiles do, for the panel in the desktop's bar
internal/door               lets that panel go to a tile, and nothing else
internal/sock               the sockets of both, for programs of the same person only
internal/provider           events and requests every adapter shares
internal/mcp                the list of shared MCP servers
internal/skills             the folder of shared skills
internal/edit               writes a change to one of the person's files, and keeps the old one
internal/term               a tool's own CLI: a pseudo-terminal and an emulator
internal/theme              colors and mascots
internal/canvas             drawing on a grid of cells
internal/session            saved sessions and trusted folders
internal/worktree           a git copy of the project for each agent
internal/answer             what counts as an answer, and when a yes counts
internal/config             settings, folders, safe writing of files
internal/procs              ends a tool and everything it started
internal/textsafe           makes text from agents safe to show
internal/brand              the program's name and version
```

A part only uses parts below it. `ui` never names an agent, and the adapters never draw.

For tests only: `internal/fake` plays the official tools and `internal/fake/faketest` builds it. `internal/fake/testkit` helps tests to give the same answer on every computer. `internal/provider/contracttest` checks what the window relies on in every adapter. `internal/e2e` plays a terminal and a person.

## Rules to keep

1. **Never type into a tool's own CLI.** Only `ui` hands keys, pastes and mouse events to `term`, and only ones that came from the person's terminal. `internal/term/guard_test.go` lists every place in the program that can do this, and fails when there is a new one, until a person has looked at it. The tests of `internal/term` and `cmd/potluck` compare the bytes that arrive, also after a tile was closed.
2. **Never touch tokens.** Sign-in is a command of the official tool, run in the person's terminal. Nothing opens the tools' own config or credential files. The one exception is Antigravity's file for MCP servers, because Antigravity takes them nowhere else. It holds no sign-in to Antigravity. Potluck changes it only after showing the change and a yes, and takes out only what it put there.
3. **Show what would run.** An approval shows the whole command or change, with hidden characters made visible (`textsafe.Reveal`). A yes needs Enter and only counts when all of it was on screen. An answer to a question only counts when the question was, and the number of a choice only when that choice was: `internal/answer` decides that, without knowing about the window. Anything an adapter does not understand is shown as it came, or refused, never approved.
4. **Text from an agent is hostile.** It goes through `textsafe.Clean` before it is drawn, and through `Reveal` when it is something to approve or a step the agent takes. What the person writes is kept as it is, without control characters, and goes through `Typed` to be drawn. What is printed without a window goes through `say` in `cmd/potluck`, which cleans it. That holds for names of files and folders too.
5. **Say the mode every time.** The defaults of the tools change. Both tools have started to approve things by themselves in some versions.
6. **Never lose work.** A copy that holds anything new is not deleted without a yes. "Keep" writes all files or none.
7. **A question can open while the person types.** So no single key, and no sentence, answers one: only Enter does, on what is marked, and the first choice does no harm. A box that needs git opens at once and gets its choices later. They count from a moment after they came. What ends in the background never moves the keyboard to another tile. Only the person does, here or with a click in the bar.
8. **Sharing gives no permission.** A shared skill loses everything that would let an agent skip a question, and one that makes Claude Code run commands or read files outside the project while it loads is refused, in every form that is known. Every use of a shared server's tool asks in Claude Code and Codex, or goes to their reviewer in auto. A server never runs in a folder where an agent works. Keys are only ever named: no value goes into a file or onto a command line.

## The window

- One goroutine owns all state in `ui` (Bubble Tea's). Starting and ending tools, git, and everything said to a tool run in commands and report back with a message. Sessions are saved in the background, less often the longer that takes.
- What uses git goes through `errands`. Quitting waits for those, because git leaves files behind when it is stopped.
- Small files are read right there: the trusted folders, the list of shared MCP servers, and the saved sessions and project folders for "Which project?".
- An agent never starts in the person's folder by Enter alone. `hold` keeps it back, and asks in a box.
- `giving` is a message whose files are still being put into the agent's copy. A stop that comes first wins, and the message goes back to the prompt.
- Every start of a tool raises `pane.gen`. Messages carry it, so whatever a stopped tool still says is ignored.
- Events are collected for 25 ms before a redraw. A clock only ticks while something moves, and the usage records are read once a minute, so an idle window uses next to no CPU.

## The desktop's bar

- The panel in the bar (the project Eggentic) can show what each tile does. Every window has a socket for that in `$XDG_RUNTIME_DIR/borderline/sources`, and the panel's service finds it by itself. There is nothing to set up, and without the service nobody reads it.
- It can only be read. `feed` has no way to reach a tile, so nothing that a reader sends can answer an agent, start one or type anything. That stays so: whatever does something goes through the door below.
- A card has the project, the agent, its state and Potluck's own words for the reason, as in a notification. What an agent wrote or wants to do is never in it. `doing` in `internal/ui/feed.go` has the list.
- Only a question that an adapter passed on counts as an agent that asks for permission (`trusted_structured_approval`). A tool's own CLI can say that it waits for permission too, but so can any command that prints in it. Those are only blocked.
- A socket gets its name when it already answers, and loses it before the window hangs up. So a reader that is cut off looks for the name: when it is gone, or nobody answers, the window has closed.
- The door is a second socket with the same name, in `$XDG_RUNTIME_DIR/borderline/doors`. It has two words. `look` says which tile has the keyboard and what Hyprland calls the window. `show` goes to a tile, and does what a click on that tile does. It answers nothing, types nothing, and starts and stops nothing. A new word needs a decision of the person first.
- A tile that is gone, or whose tool was started again since, is refused: its name has `pane.gen` in it. So is any while a box is open, the window is too small, or the person typed in the window a moment ago. Then what they type next would end up with another agent. The same goes for a request that the window hears too late, for example after a sign-in: nobody waits for it any more.
- The door never brings the window to the front. Whoever asks does that, and `look` is there to check that the right window and tile have the keyboard after it.

## Starting and ending tools

- `procs.Mark` gives a tool an id in its environment. What the tool starts inherits it, also in the background, with `nohup` or in a session of its own.
- When a tile closes or its tool ends, everything with that id ends too. So a server that an agent started does not outlive its tile, if it can be found.
- A browser is the exception. When none was running, a sign-in makes the tool start one, and from then on it is the person's. So is what they open from it, such as a document. `procs` knows that by the variables that GLib, Chromium and most desktops give to a program they open. A browser that a program drives, such as a headless one, ends like the rest. A sign-in that Potluck starts itself gets no id at all.
- When Potluck is killed, Linux tells each tool to end (`Pdeathsig`). That goes by the thread that started the tool, so one thread starts all of them and never ends. What the tools had started hears nothing. It carries the id of the session too, and `procs.EndSession` ends it when that session is opened again, or with `potluck clean`.
- What only Linux has is in `procs_linux.go`. There is no version for other systems, so Potluck does not build there. A port that skipped this part would leave behind what the agents started, and tell nobody.
- Nothing is ended by its number alone, because the number of an ended program can go to a new one.
- A program that was started with an empty environment has no id. Codex starts its MCP servers like that. They end when Codex closes their input. One that ignores this is only left running if Codex itself was killed.
- Neither is an id found in a program that overwrites its environment or forbids others to read it. Redis, nginx, Perl programs that set `$0` and Python programs with setproctitle write their own title over it. `ssh-agent` and `gpg-agent` can only be read by root. All of them outlive a closed tile, a stop, `potluck resume` and `potluck clean`. PostgreSQL only hides its helpers, and those end with its main process.
- Codex and Claude Code can both hand their work to a service that all their windows share. Its processes would carry the id of the tile that happened to start it, and end with that tile. So Codex's own CLI is started with `--no-daemon`, and Claude Code with `CLAUDE_CODE_DISABLE_AGENT_VIEW=1`.
- An adapter's tool has no terminal, because it starts in a session of its own. So `sudo` or `ssh` fails right away when it needs a password, and the agent hears why. It can't ask in the middle of the window, where nobody could answer.
- An adapter's tool that closes its output or its input has ended for Potluck, and is stopped if it runs on. Without its output a question could be missed, and without its input it would not hear of a stop.
- A stop has to end the commands too, and the tools' own stop does not. Claude Code lists what is in its background and ends each one when asked. Codex has no such request outside its experimental ones, so Potluck starts it again with the same conversation. It does that only when a command of the stopped turn is left, or any command when the conversation had no turn to stop. Codex does not tell of one that it was just starting, so Potluck also looks for programs that began during the turn.
- A helper that Codex began in auto keeps that, whatever the next prompt says. Changing to ask starts Codex again in that case.
- A turn that Codex begins by itself goes by the rules of the last prompt. A prompt that meets such a turn becomes part of it, and its rules only count for the turns after that. If the turn may work in auto although you chose `ask`, Potluck stops it and sends the prompt again. If the turn has left a command or a helper, Codex has to be started again first, and then you are asked to send it yourself. Codex tells of the prompt's own turn only after it has answered the prompt, and that is how Potluck knows one from the other.

## The copies

- A copy starts from the project as it is, with uncommitted edits. `worktree.Start` writes those into a commit that no branch points to.
- git has no lock for its list of copies. A command that goes through the list fails when another one is just adding or removing an entry. So such a command runs while `repo.list` holds the project's `.git` folder, also when two windows have the same project. The files of a copy are written after that, because it can take long.
- `Changes` is everything since the last keep, `Work` everything since the copy was made. Both store the files in git. `Waiting` only counts what `Changes` would bring, stores nothing, and is what the window asks after every turn.
- `Put` merges a change with the person's files as they are now, prepares every new file in a folder on the same disk, and moves them into place by renaming. That folder is in git's own one for the project. When that is on another disk, and for a copy, it is beside the files. It writes all or nothing.
- `CutOffs` finds a `Put` or `Undo` that was stopped in the middle, by what it left: the commit with the files as they were, and its folder. A running one holds a lock on that folder. The window says it at the start, before the next keep and after a refused one, and `clean` offers to remove it.
- After a keep, the copy's new starting point is stored under `refs/potluck/base/`, so the next keep only brings what is new. That commit also names one with the person's files from before the keep, and through it one with the files from after it. The agent's commits belong to it, unless there is a file in them that did not come back in any version. Those still count.
- `Undo` is a `Put` of those two the other way round, so the same rules hold: the person's later edits stay, and it is all or nothing. The copy gets its old starting point back before any file moves. If the computer stops in between, the work counts as new and stays in the copy. A file that the keep had deleted comes back with the usual permissions, and so does its folder, because git only stores whether a file can be run. Another agent may have made and kept some of the same changes. Its starting point loses them in the same step (`after`), and its commits with them count again (`outAgain`), because work must never count as kept while it is not in the project. They stay out of it when its own last keep is taken back after that (`beforeKeep`). For the same reason, only one keep, undo or fresh copy runs at a time in a window.
- `Put` compares files as git stores them. When a filter of the project leaves something out of a file, only the disk has that part, so `unseen` refuses to replace such a file.
- `Loss` says what deleting a copy would lose: files, commits, ignored files and repositories. When it can't tell, that counts as a loss, and `clean` says what it can't tell and asks. `Remove` is given the `Loss` that the person was shown, and deletes nothing when there is more by then.
- Half a copy is never read as work, because the files it lacks would look deleted. git marks a copy that it is still making. One that is being deleted gets another name before its first file goes, and the next start or `potluck clean` finishes that. Files of another user can't be deleted. What is left of such a copy is moved out of its place, so that it is never in the way of a new one, and `Rubbish` names it.
- When only the folder of a copy is gone, `Again` makes it again with what the agent had committed or staged.
- git runs with hooks and `core.fsmonitor` off, because a project can use those to run programs, and never looks into repositories inside the project.
- git has no terminal. Otherwise ssh, or another program that it starts, could ask there, and the question would stand in the prompt for the agent. Without one it gives up, and what it says is the reason that the window shows. Stopping git also ends what it has started.
- A git filter can run a script that is in the project, and in a copy that is the agent's version of it. So filters are off in everything Potluck does with a copy, and its files are as git stores them. Only git-lfs stays on. The agent's own git commands still use the filters.
- In the person's folder the filters are on. `Put` starts them in that folder, so they run the scripts that are there, and not the ones on their way in.
- What a saved session says is checked when it is loaded. A conversation id that looks like an option is dropped, and so is a copy that is not in Potluck's own folder or not on one of its branches. `Tile.Dropped` says so to the person.
- A session with a field that this version of Potluck does not know is not opened, and `clean` leaves its file and its copies alone. Saving it would lose that field. So every field that is added needs a higher `version`, and an older version says what is wrong instead of losing it.
- When Potluck's data folder has another place than before, the copies are looked for there, by the last parts of their names, and git's note of where each one is gets the new place. `Moved` does the rest when the project has moved too.
- `session.Lock` keeps a second window from opening the same session, and `clean` from touching it.
- When an agent starts directly in the person's folder, the session is saved at once. So a second window can find it with `session.Others` and warn. Each window looks at the start and once more before the first message.

## The own-CLI tiles

- `term` uses `charm.land/cvt`, a young library. Nothing else in the program uses it. The type of a cell comes from `ultraviolet`, also young, and is used by `canvas`, `theme` and `term`.
- Tiles show no pictures, and tell the tools so.
- The emulator counts an emoji or a joined letter as one character, most terminals count its parts. So a character with parts that don't fit in its cell is cut off before it leaves `term`. Everything else in the window counts parts.
- A tool can't set the window's title or clipboard from a tile. Its links are not clickable.
- A tool can say how it is doing in a way that terminals show in a tab (OSC 7501, see `status.go`). Potluck only listens. It never answers a tool that asks first whether anyone listens, and it keeps nothing of what the report says about the work. What a tool asks counts as part of a turn only if the same part of the tool was working before. Codex also reports what it asks when it starts, such as whether to update, and then there is no turn that a new conversation or another view would cut off.
- Pastes lose Esc and Ctrl+C, as in Alacritty, so a paste can't pretend to be typing.

## Shared skills and MCP servers

[docs/sharing.md](sharing.md) says what they are for and what they cost.

- The skills are real folders in `~/.agents/skills`, because Antigravity did not follow links in some versions. Claude Code doesn't read that folder, so each skill gets a link in its own.
- A skill is read once, into memory. What is shown is what gets written, and when a window opens, no agent starts before the person was told of one that changed later. The hashes for that are in Potluck's own data folder. Whoever can write there, and not only in the folder of skills, can hide a change. Codex's sandbox keeps ChatGPT out of there. Claude Code asks before it writes there, and in auto its reviewer decides.
- All agents get the same skill. When Claude had one of its own, that one is moved away for the link. Otherwise something that is left out of the shared one, such as `hooks`, would still work in Claude.
- Claude Code ends the first part of a `SKILL.md` at the first `---`, also in the middle of a line. So the whole file is checked for what Claude does by itself, not only the text below.
- What Claude Code does with a skill by itself is only known from trying. `TestRealSkillsThatRunCommands` and `TestRealSkillsThatReadFiles` try many forms with the real tool, used by Claude and typed by the person, and fail for one that would be shared.
- Claude Code and Codex get the shared servers as options, each time a tile starts: `--mcp-config` and `-c mcp_servers.…`. So nothing is left behind in their settings, and one project can have other servers than the next.
- Codex can read the documents of a server without a question, as soon as any server is on. No setting of Codex 0.180.0 changes that. Claude Code does the same unless it is told to ask, which Potluck does with `--settings`.
- `mcp.Change`, `skills.Apply` and `session.Trust` hold a lock while they read, change and write a list, because several windows and commands can do so at once (`config.Locked`). They give up after 10 seconds, so one that hangs does not stop the others.
- There is no service in between that all agents would use. It would save memory when several heavy servers are on, but no context, and one fault in it would stop all three. It would also show the agents, and the approvals, its own tools instead of the real ones.

## Tests

| What | Where |
|---|---|
| What the window relies on, in every adapter | `internal/provider/contracttest`, run by `internal/agents` |
| The messages of both connections that Potluck acts on, and broken ones | `internal/provider/...` |
| The finished program, used through a terminal | `cmd/potluck` |
| Window sizes up to 260 by 90, the width in steps of 3. Random text and keys | `internal/ui` |
| Options and settings against the real tools, and what they ask and change, with a model inside the test | `POTLUCK_REAL_TOOLS`, see the README |

A few rare messages of Codex are handled but have no test: a changed model or account, a plain warning, a web search, a picture it looks at, and tools that another client provides.

The stand-ins only prove that Potluck does what was recorded from Claude Code 2.1.341 and Codex 0.175.0. When a tool changes, they don't notice. The last row does, in part. It needs `-count=1`, because Go does not notice either and repeats its old result.
