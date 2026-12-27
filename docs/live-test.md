# Your own audit and live test

This is for trying harness on your laptop, with your own accounts, and for looking at the code.

It starts with what is known to be missing or weak. Then come installing, a test for each feature, and how to remove everything again.

## Known problems

(filled in after the audit)

## Install

In the folder where you keep the project, such as `~/.agentop/harness`:

```
git clone https://github.com/blightedodyssey/hack.s ~/.agentop/harness
cd ~/.agentop/harness
go test ./...
go build -o ~/.local/bin/harness ./cmd/harness
harness status
```

- `go test` needs no account. It uses stand-ins and takes about a minute.
- `harness status` shows which tools it finds and whether you are signed in.
- `HARNESS_REAL_TOOLS=PATH go test ./internal/agents ./internal/provider/codex` asks your installed Claude Code and Codex whether they accept what harness gives them. It sends no prompt.

Leave `harness setup` for the end. Nothing else changes your Omarchy files.

## Try it

Use a small project you could lose, with git and something not committed in it. Start with `harness` in that folder.

`Ctrl+]` is the key before all others. Press it, let go, then press the next key.

| Try | What should happen |
|---|---|
| Open it full screen | Three tiles side by side. No text cut off, colors as in the mockup |
| Make the window half as wide, then small | Tiles stack, then show one at a time. Nothing overlaps |
| A tile says "signed out": press Enter in it | The official tool's own sign-in opens. Afterwards the tile says "ready" |
| Antigravity's tile | Google's own screen. Sign in there yourself |
| Ask Claude and ChatGPT to change a file | A box asks first and shows the change. `y`, `n` or `s` answers |
| Type a message while a box is open | The letters go into the prompt. Nothing is approved |
| Esc while one works | It stops, and says so |
| `Ctrl+]` `a`, a question, Enter | Claude and ChatGPT get it. It is copied for Antigravity, and nothing appears there until you paste |
| `Ctrl+]` `v` on Claude, then again | Its own CLI with the same conversation, then back |
| `Ctrl+]` `v` on ChatGPT, then again | The same. This has never been tried with a signed-in account |
| `Ctrl+]` `h` | One agent's work goes to another with your next message |
| `Ctrl+]` `k` | Shows an agent's changes, then puts them into your folder, not committed |
| `Ctrl+]` `q`, then `harness resume` | The same conversations are back |
| `Ctrl+]` `m` and `o` | Choose a model. Switch between asking first and auto |
| Limits at the bottom of each tile | The same numbers as in Omarchy's panel |
| Drag over text in a tile, wheel, click | Copies, scrolls, moves the focus |
| Leave three agents working and look at `btop` | harness itself should need little: here it was 24 MB and 0% when idle |

Please note for each problem: what you pressed, what you saw, and the size of the window. A screenshot helps most.

## Look at the code

Start with [architecture.md](architecture.md). The parts where a mistake would hurt most:

| Question | Where |
|---|---|
| Can something be approved by accident or unseen? | `internal/ui/ask.go` |
| Can harness type into a tool's own CLI? | `internal/term/term.go`, `internal/ui/keys.go`, `internal/term/guard_test.go` |
| Can work be lost? | `internal/worktree/worktree.go`, `internal/ui/save.go`, `cmd/harness/house.go` |
| What do the tools get told about asking first? | `internal/provider/claude`, `internal/provider/codex` |

## Remove it again

1. `harness clean` removes the agents' copies. It asks before it deletes work you have not put into your folder.
2. If you ran `harness setup`: remove the lines marked `added by harness setup` from `~/.config/omarchy/extensions/omarchy-menu.jsonc` and `~/.config/hypr/bindings.lua`. The files as they were are next to them, with `harness-backup` in the name.
3. Delete `~/.local/bin/harness`, `~/.config/harness` and `~/.local/share/harness`.

Your sign-ins belong to the official tools and stay as they are.
