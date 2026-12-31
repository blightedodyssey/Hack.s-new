# 9. Giving out work

> **Being built.** The pictures were made with stand-ins. With real accounts, the agent and model that Border-line picks fit, and notifications come through. A real Claude Code has given out work like this as the lead, to helpers from Claude Code and Antigravity. Codex has not been tried with a real account yet, neither as the lead nor as a helper. [The orchestrator's window](../orchestrator.md) has all the details.

In the orchestrator's window one agent leads. You tell it what you want, and it splits the work into threads. Each thread goes to a helper: another agent, in a tile and a copy of its own. At the end you look at all their work once, and put it into your folder.

## Open the window

In your practice project:

```
borderline orchestrator
```

The window opens with one tile: Claude Code, the agent that leads. For Codex as the lead, run `borderline orchestrator codex` instead. A folder has one such window. If it runs already, you see it as it is.

The first time in a folder, Border-line asks if you trust it, as in [chapter 1](1-the-first-hour.md#open-it).

## Say yes to the threads

Tell the agent that leads what you want. When it wants to give out work, a box shows each thread before anything starts:

![Start this thread? The box names t1, Add a line to notes.txt, the agent that would do it, and what it would be told](pictures/lead-plan.svg)

- **`t1`** is the thread's number, then its title.
- **In brackets** is the agent and model that would do it, and the next one of another company. The list has no real scores yet, so the pick is a plain order.
- **Below** is what the helper would be told. It knows nothing else of your conversation.

Answer in the prompt, as with any question:

| Answer | What it does |
|---|---|
| `y` | These threads start |
| `n` | None of them starts |
| `s` | These start, and the agent that leads may start more without asking, until you close the window |

**Your yes also lets the helpers change files in their own copies without asking.** Commands still ask. So a command that you allow while a helper works can run what that helper has just written, before you have seen it.

Work that the agent that leads calls important gets a second thread: a reader of another company, which only reads and reports what is wrong. It is on the same box.

In the pictures, the stand-in for the agent that leads was told which threads to give out, so its tile shows that line. A real agent writes it itself, from what you asked for.

## While a helper works

The helper appears in a tile of its own, with its task at the top. When it wants to run a command, it asks you there:

![Codex works on thread t1 in its own tile and asks: Run this command?](pictures/lead-helper.svg)

Go to its tile with `Ctrl+]` `2` and answer as in [chapter 2](2-answering-questions.md). Esc stops it, as in any tile. What you stop stays stopped until you say otherwise, and the agent that leads is told.

When the helper is done, a line says `Thread t1, …, is done.`, its report goes to the agent that leads, and the tile is put aside. `Ctrl+]` `p` brings it back.

One helper works at a time. `Ctrl+]` `g` lets more work at once:

![How many helpers may work at once? Keep 1, or One more: 2](pictures/lead-helpers.svg)

Each one uses memory and your plan while it works. New windows keep your choice.

## Let Border-line run the tests

The agent that leads can ask Border-line to run a command itself, such as your tests, instead of believing a helper that says they pass. A box shows the command and the files that it names. `y` runs it, just this once, and `n` doesn't. Read it like any command, because it runs with your rights.

What came of it stands in the tile, such as `Check 1 passed 7 of 7: go test ./...`. `Ctrl+]` `e` shows all of the receipt. Esc stops a check that takes too long.

## Put the work into your folder

When all threads are through, what they changed is put together in the copy of the agent that leads, and a box asks:

![All threads are through. Look at their work, to put it into your folder?](pictures/lead-through.svg)

`y` opens the box that you know from [chapter 3](3-your-folder.md#put-an-agents-work-into-your-folder), with all of it:

![Put Claude Code's changes into ~/code/first-try? The box shows the new line from Codex](pictures/lead-keep.svg)

Read it, then press `2` and Enter. The changes are in your folder as edits that are not committed. `Ctrl+]` `x` in the tile of the agent that leads takes them out again. `n` to the first box leaves the work for later: `Ctrl+]` `k` in that tile shows it then.

## Close the terminal, come back later

The window runs in a service in the background. Closing the terminal stops no job, and a question waits until you are back. `Ctrl+]` `q` while something is at work or waits for you asks first:

![Quit now? Stay, Leave it running, or Stop and quit](pictures/lead-quit.svg)

- **Leave it running** closes only this terminal's view. `borderline orchestrator` in the same folder shows the window again, as it is by then.
- **Stop and quit** ends the window. The conversations and changes so far stay where they are, and `borderline resume` opens them again.

In a terminal:

| Command | What it does |
|---|---|
| `borderline service status` | Lists the windows that run, with how many agents work and how many wait for you |
| `borderline service stop` | Ends them all. It asks first when something is at work |

Notifications still say when an agent is done or needs you, also while no terminal shows the window. This was tried with real accounts.

**Every message about this is explained in** [the window](messages-window.md#in-the-window-of-an-agent-that-leads) and [the commands](messages-commands.md#the-orchestrators-window-and-its-service).

**Back to** [the chapters](README.md#chapters)
