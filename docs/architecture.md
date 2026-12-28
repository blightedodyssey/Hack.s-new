# How the parts fit

harness starts the official tools and draws them. It does no agent work itself: no model calls and no tokens. It writes no prompts either, except in a window with an orchestrator: there it tells the agents who they are, and carries messages between them.

```
cmd/harness                 commands, start and end of the window
internal/ui                 the window: tiles, prompt, actions
internal/agents             the list of agents: names, commands, rules, adapters
internal/provider/claude    Claude Code: JSON lines on stdin and stdout
internal/provider/codex     Codex: `codex app-server`, JSON-RPC
internal/omarchy            usage records, menu entry, shortcut
internal/provider           events and requests every adapter shares
internal/term               a tool's own CLI: a pseudo-terminal and an emulator
internal/theme              colors and mascots
internal/canvas             drawing on a grid of cells
internal/session            saved sessions and trusted folders
internal/worktree           a git copy of the project for each agent
internal/answer             what counts as an answer, and when a yes counts
internal/promise            tells from an answer whether it announces work
internal/config             settings, folders, safe writing of files
internal/procs              ends a tool and everything it started
internal/textsafe           makes text from agents safe to show
internal/brand              the program's name and version
```

A part only uses parts below it. `ui` never names an agent, and the adapters never draw.

For tests only: `internal/fake` plays the official tools and `internal/fake/faketest` builds it. `internal/fake/testkit` helps tests to give the same answer on every computer. `internal/provider/contracttest` checks what the window relies on in every adapter. `internal/e2e` plays a terminal and a person.

## Rules to keep

1. **Never type into a tool's own CLI.** Only `ui` hands keys, pastes and mouse events to `term`, and only ones that came from the person's terminal. `internal/term/guard_test.go` lists every place in the program that can do this, and fails when there is a new one, until a person has looked at it. The tests of `internal/term` and `cmd/harness` compare the bytes that arrive, also after a tile was closed.
2. **Never touch tokens.** Sign-in is a command of the official tool, run in the person's terminal. Nothing opens the tools' own config or credential files.
3. **Show what would run.** An approval shows the whole command or change, with hidden characters made visible (`textsafe.Reveal`). A yes needs Enter and only counts when all of it was on screen: `internal/answer` decides that, without knowing about the window. Anything an adapter does not understand is shown as it came, or refused, never approved.
4. **Text from an agent is hostile.** It goes through `textsafe.Clean` before it is drawn, and through `Reveal` when it is something to approve. What is printed without a window goes through `say` in `cmd/harness`, which cleans it. That holds for names of files and folders too.
5. **Say the mode every time.** The defaults of the tools change. Both tools have started to approve things by themselves in some versions.
6. **Never lose work.** A copy that holds anything new is not deleted without a yes. "Keep" writes all files or none.
7. **Only the person says yes.** What one agent writes to another is information, and never an answer to a question. An agent can ask harness to start a thread, and harness asks the person.
8. **A question can open while the person types.** So no single key, and no sentence, answers one: only Enter does, on what is marked, and the first choice does no harm. A box that needs git opens at once and gets its choices later. They count from a moment after they came. What ends in the background never moves the keyboard to another tile.

## The window

- One goroutine owns all state in `ui` (Bubble Tea's). Starting and ending tools, git, and everything said to a tool run in commands and report back with a message. Sessions are saved in the background, less often the longer that takes.
- What uses git goes through `errands`. Quitting waits for those, because git leaves files behind when it is stopped.
- Small files are read right there: the trusted folders, and the saved sessions and project folders for "Which project?".
- Every start of a tool raises `pane.gen`. Messages carry it, so whatever a stopped tool still says is ignored.
- Events are collected for 25 ms before a redraw. A clock only ticks while something moves, and the usage records are read once a minute, so an idle window uses next to no CPU.

## Threads

This is a prototype. [orchestrator.md](orchestrator.md) says how it is used.

- A tile of the window (`pane`) has a role. A member is an agent as in every window. The planner is the orchestrator. A worker is a thread. It has everything an agent has, such as a log, questions and a copy, and shows in the place of the member that does its work. `board.go` decides which one is in front.
- Agents use harness's own tools (`provider.Tool`). Claude Code takes them as an MCP server on the connection that is there already, Codex as dynamic tools. A use arrives as a `Call`, and `Session.Result` answers it. Nothing listens on the network, and no other program can call them.
- `threads.go` does what a `Call` asks for, and holds all limits. `tend` runs after everything that happens in the window. It starts threads there is room for and hands on reports, so there is no timer and no loop that waits.
- A start is a question like any other: `internal/answer` has to see all of it on the screen before a yes counts.
- The planner gets a `Brief` in place of the tool's own instructions, and a session that can't change anything. Claude Code is only given tools that read. Codex gets a sandbox that only reads, as a profile that also forbids one file. That matters: Codex runs what a saved rule allows outside the sandbox, unless something is forbidden in it. The adapters refuse everything else without asking the person.
- When a turn of the planner ends and it gave no work to a thread, `promised` looks at its last words. If they announce work, they go back to it as a message of its own (`message.back`) with the limits of all messages between agents. That is never the person's word: it starts nothing, and a start still needs its yes. The second time it is a question to the person. A question whether to start counts as an announcement as long as a card would ask the same.
- A worker that is not in its copy never starts. `start` sends it to `prepare` instead, whatever led there. It begins with the person's files, or with those of the agent that started it or that it is to review.
- A message carries where it came from (`message.from`), and keeps what the person did not write apart (`message.others`). Those of the person go first.
- `pane.rest` says how far the person made an agent rest: `finishing` after a no to going on, `stopped` after a stop. Both can't wake others and aren't woken. A thread's `waits` are the agents that get its report. When the person stops it, they are told instead.
- `Options.Apart` and `Options.Alone` close the way that sessions of Claude Code have to write to each other.
- A session with an orchestrator is saved as version 2, which an older harness refuses instead of opening half of it. Threads come back at rest and start when someone writes to them.

## Starting and ending tools

- `procs.Mark` gives a tool an id in its environment. What the tool starts inherits it, also in the background, with `nohup` or in a session of its own.
- When a tile closes or its tool ends, everything with that id ends too. So a server that an agent started does not outlive its tile.
- A browser is the exception. When none was running, a sign-in makes the tool start one, and from then on it is the person's. One that a program drives, such as a headless one, ends like the rest.
- When harness is killed, Linux tells each tool that its terminal has closed (`Pdeathsig`). That goes by the thread that started the tool, so one thread starts all of them and never ends. What the tools had started hears nothing. It carries the id of the session too, and `procs.EndSession` ends it when that session is opened again, or with `harness clean`.
- Nothing is ended by its number alone, because the number of an ended program can go to a new one.
- A program that was started with an empty environment has no id. Codex starts its MCP servers like that. They end when Codex closes their input. One that ignores this is only left running if Codex itself was killed.
- Codex and Claude Code can both hand their work to a service that all their windows share. Its processes would carry the id of the tile that happened to start it, and end with that tile. So Codex's own CLI is started with `--no-daemon`, and Claude Code with `CLAUDE_CODE_DISABLE_AGENT_VIEW=1`.
- An adapter's tool that closes its output has ended for harness, and is stopped if it runs on. Without its messages a question could be missed.
- A stop has to end the commands too, and the tools' own stop does not. Claude Code lists what is in its background and ends each one when asked. Codex has no such request outside its experimental ones, so harness starts it again with the same conversation. It does that only when a command of the stopped turn is left. Codex does not tell of one that it was just starting, so harness also looks for programs that began during the turn.
- A helper that Codex began in auto keeps that, whatever the next prompt says. Changing to ask starts Codex again in that case.

## The copies

- A copy starts from the project as it is, with uncommitted edits. `worktree.Start` writes those into a commit that no branch points to.
- `Changes` is everything since the last keep, `Work` everything since the copy was made. Both store the files in git. `Waiting` only counts what `Changes` would bring, stores nothing, and is what the window asks after every turn.
- `Give` is `Put` into another agent's copy, with a note (`Tree.Given`) of what that work was. When the project has that work as well, `Changes` compares with it instead of `Base`. Otherwise a file that the second agent put back as it was would look untouched, and the first version would stay in the project.
- `Put` merges a change with the person's files as they are now, prepares every new file in a folder beside them, and moves them into place by renaming. It writes all or nothing.
- `CutOffs` finds a `Put` that was stopped in the middle, by what it left: the commit with the files as they were, and its folder. A running one holds a lock on that folder. The window says it at the start, before the next keep and after a refused one, and `clean` offers to remove it.
- After a keep, the copy's new starting point is stored under `refs/harness/base/` (and work that was put into it under `refs/harness/given/`), so the next keep only brings what is new. The agent's commits belong to it, unless there is a file in them that did not come back in any version. Those still count.
- `Loss` says what deleting a copy would lose: files, commits, ignored files and repositories. When it can't tell, that counts as a loss, and `clean` says what it can't tell and asks. `Remove` is given the `Loss` that the person was shown, and deletes nothing when there is more by then.
- Half a copy is never read as work, because the files it lacks would look deleted. git marks a copy that it is still making. One that is being deleted gets another name before its first file goes, and the next start or `harness clean` finishes that.
- When only the folder of a copy is gone, `Again` makes it again with what the agent had committed or staged.
- git runs with hooks and `core.fsmonitor` off, because a project can use those to run programs, and never looks into repositories inside the project.
- A git filter can run a script that is in the project, and in a copy that is the agent's version of it. So filters are off in everything harness does with a copy, and its files are as git stores them. Only git-lfs stays on. The agent's own git commands still use the filters.
- In the person's folder the filters are on. `Put` starts them in that folder, so they run the scripts that are there, and not the ones on their way in.
- What a saved session says is checked when it is loaded. A conversation id that looks like an option is dropped, and so is a copy that is not in harness's own folder or not on one of its branches.
- `session.Lock` keeps a second window from opening the same session, and `clean` from touching it.
- When an agent starts directly in the person's folder, the session is saved at once. So a second window can find it with `session.Others` and warn. Each window looks at the start and once more before the first message.

## The own-CLI tiles

- `term` uses `charm.land/cvt`, a young library. Nothing else in the program uses it. The type of a cell comes from `ultraviolet`, also young, and is used by `canvas`, `theme` and `term`.
- Tiles show no pictures, and tell the tools so.
- A tool can't set the window's title or clipboard from a tile. Its links are not clickable.
- Pastes lose Esc and Ctrl+C, as in Alacritty, so a paste can't pretend to be typing.

## Tests

| What | Where |
|---|---|
| What the window relies on, in every adapter | `internal/provider/contracttest`, run by `internal/agents` |
| The messages of both connections that harness acts on, and broken ones | `internal/provider/...` |
| The finished program, used through a terminal | `cmd/harness` |
| Window sizes up to 260 by 90, the width in steps of 3. Random text and keys | `internal/ui` |
| Options and settings against the real tools, what they ask and change, and an orchestrator with threads of both, with a model inside the test | `HARNESS_REAL_TOOLS`, see the README |

A few rare messages of Codex are handled but have no test: a changed model or account, a plain warning, a web search, a picture it looks at, and tools that another client provides.

The stand-ins only prove that harness does what was recorded from Claude Code 2.1.341 and Codex 0.175.0. When a tool changes, they don't notice. The last row does, in part. It needs `-count=1`, because Go does not notice either and repeats its old result.
