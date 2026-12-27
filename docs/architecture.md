# How the parts fit

harness starts the official tools and draws them. It does no agent work itself: no prompts of its own, no model calls, no tokens.

```
cmd/harness            commands, start and end of the window
  internal/ui          the window: tiles, prompt, approvals, actions
    internal/agents    the list of agents: names, commands, rules, adapters
      internal/provider          events and requests every adapter shares
      internal/provider/claude   Claude Code: JSON lines on stdin and stdout
      internal/provider/codex    Codex: `codex app-server`, JSON-RPC
    internal/term      a tool's own CLI: a pseudo-terminal and an emulator
    internal/canvas    drawing on a grid of cells
    internal/theme     colors and mascots
    internal/session   saved sessions and trusted folders
    internal/worktree  a git copy of the project for each agent
    internal/omarchy   usage records, menu entry, shortcut
  internal/config      settings, folders, safe writing of files
  internal/textsafe    makes text from agents safe to show
  internal/procs       ends a tool and everything it started
```

Each part only knows the ones below it. `ui` never names an agent, and the adapters never draw.

For tests only: `internal/fake` plays the official tools, `internal/e2e` plays a terminal and a person.

## Rules to keep

1. **Never type into a tool's own CLI.** Only `ui` hands keys, pastes and mouse events to `term`, and only ones that came from the person's terminal. `internal/term/guard_test.go` reads the source and fails if that changes. A test in `cmd/harness` compares the bytes that arrive.
2. **Never touch tokens.** Sign-in is a command of the official tool, run in the person's terminal. Nothing opens the tools' own config or credential files.
3. **Show what would run.** An approval shows the whole command or change, with hidden characters made visible (`textsafe.Reveal`). An answer only counts when all of it was on screen. Anything an adapter does not understand is shown as it came, or refused, never approved.
4. **Text from an agent is hostile.** It goes through `textsafe.Clean` before it is drawn, and through `Reveal` when it is something to approve.
5. **Say the mode every time.** The defaults of the tools change. Both tools have started to approve things by themselves in some versions.
6. **Never lose work.** A copy that holds anything new is not deleted without a yes. "Keep" writes all files or none.

## The window

- One goroutine owns all state in `ui` (Bubble Tea's). Everything slow runs in a command and reports back with a message.
- Every start of a tool raises `pane.gen`. Messages carry it, so whatever a stopped tool still says is ignored.
- Events are collected for 25 ms before a redraw. A clock only ticks while something moves, so an idle window uses no CPU.

## The copies

- A copy starts from the project as it is, with uncommitted edits. `worktree.Start` writes those into a commit that no branch points to.
- `Changes` is everything since then. `Apply` puts it into the person's folder with `git apply`, all or nothing.
- After a keep, the copy's new starting point is stored under `refs/harness/`, so the next keep only brings what is new.
- git runs with hooks and `core.fsmonitor` off, because a project can use those to run programs.

## The own-CLI tiles

- `term` uses `charm.land/cvt`, a young library. It is wrapped so that nothing else in the program depends on it.
- Tiles show no pictures, and tell the tools so.
- A tool can't set the window's title or clipboard from a tile. Its links are not clickable.
- Pastes lose Esc and Ctrl+C, as in Alacritty, so a paste can't pretend to be typing.

## Tests

| What | Where |
|---|---|
| Every message of both connections, including broken ones | `internal/provider/...` |
| The finished program, used through a terminal | `cmd/harness/e2e_test.go` |
| Every window size, and random text and keys | `internal/ui` |
| Options and settings against the real tools, without an account | `HARNESS_REAL_TOOLS`, see the README |

The stand-ins only prove that harness does what was recorded from Claude Code 2.1.341 and Codex 0.175.0. When a tool changes, they don't notice. The last row does, in part.
