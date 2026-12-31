# The orchestrator's window

> **Being built.** An agent that leads can give out work, one helper at a time. `borderline orchestrator` opens a window with one agent in it, the one that is to lead: Claude Code, or Codex with `borderline orchestrator codex`. You can open any other agent in it by hand, with `Ctrl+]` `p`, as in every window. A folder has one such window. When it runs already, it is shown as it is, also if you name another agent.

[Chapter 9 of the handbook](handbook/9-giving-out-work.md) goes through it step by step, with pictures.

## Giving out work

1. You tell the agent that leads what you want.
2. It splits the work and asks to start the threads. A box shows each with what it would be told. Nothing starts before your yes.
3. A helper appears in a tile of its own, in its own copy of the project, and does its task. Your yes to the plan lets it change files in that copy without asking again. It still asks before it runs a command, changes a file that decides what runs (such as anything in `.claude`, `.codex` or `.mcp.json`, or a script that one of those names) or touches anything outside its copy. What it changed you see at the end, before it reaches your folder. So a command that you allow in between can run what the helper has just written. Without copies (`worktrees = false`) every change asks. One helper works at a time, unless you choose more with `Ctrl+]` `g`. New windows keep your choice. The settings file has it as `helpers`.
4. A thread can build on an earlier one. It waits until that one is done and then starts with its changes, but not with files that set up a tool.
5. Its report goes to the agent that leads, the tile is put aside, and one line says how it ended.
6. A helper that gets stuck gets one more try by another agent, from the same start. If that fails too, you are asked.
7. When all threads are through, what they changed is put together in the copy of the agent that leads. A box asks if you want to look. There you see all of it, and with your yes it goes into your folder once, as with [any other work](handbook/3-your-folder.md). `Ctrl+]` `x` takes it out again.

`Esc` stops a tile, as always. What you stop stays stopped until you say otherwise, and the agent that leads is told. Its files stay in its own copy: bring it back with `Ctrl+]` `p` and put them into your folder with `Ctrl+]` `k`.

## Checks

An agent can say that the tests pass and be wrong. So the agent that leads can have Border-line itself run a command, in its own copy or in that of a thread that is done with its turn, one or many times.

- A box shows the whole command, how many times it runs, where, and what is in the files that it names. A yes covers just that. When the command or any file of the copy is another one by then, nothing runs and you are asked again. There is no yes that counts for later checks.
- It runs with your rights and outside of every lock, as a command that you type yourself. It gets no input, and no API key that Border-line knows of. When it ends, or its time is over, everything that it started ends too.
- What comes of it is a receipt: the command, how each run ended, how long it took, the end of what it printed, and which version of the files it was. It stands in the tile of the agent that leads, and that agent gets it. No agent can write one.
- A run passes when its exit code is 0. A check about one bug also names a text that only this bug prints. A failure without it doesn't count as the bug.
- `Esc` in the tile of the agent that leads stops a check. One that was not through when the window closed does not go on.

What git ignores is not part of the version, and what a script starts in turn is not in the box.

## Who does a task

The agent that leads says what kind of task it is, how large and whether it is important. Border-line picks the agent and the model from a list, and the box shows the pick and the next one of another company.

The list has no real scores yet, so it is a plain order: Codex, then Claude Code, then Antigravity, of those that are installed. One whose plan is known to be used up goes last. A task that is a review never goes to Antigravity, because it can't be kept from writing. The agent that leads may ask for another one, only with a reason, which stands on the box.

Each helper also gets a reasoning level from the same list: `low`, `medium` or `high`, by the larger of the task's size and weight. So a small task that is important is thought through at `high`. The box shows it for each task before your yes, and it holds also for an agent that the lead asked for instead of the pick. Only the helper's tile is told. Your own tiles go by your settings, and nothing of the helper's level is saved in a tool's settings.

- Claude Code gets it with `--effort`. A model that lacks the level takes the next lower one.
- Codex gets it with each turn. A model that lacks it takes the next lower one it lists, or its own default when it lists none lower.
- Antigravity's built-in view runs `agy acp`, and Google's documentation doesn't say that it takes a level there. So it is only set where Antigravity offers that choice itself, which ACP counts for the one conversation. The box says "if Antigravity offers that choice", and the tile says when it didn't. Nobody has tried this with the real Antigravity yet.

For a large and hard task the lead may ask for Claude Code's ultracode: Claude then thinks at `xhigh` and plans a workflow of many agents for the task, which uses much more of your plan. The box says so. Only Claude Code has it. When the task goes to another agent, that one gets the usual level, and the box says that the lead asked for ultracode.

Work that is important gets a second reader of another company. It is one more thread on the same box, it starts when the work is done, and it reports what is wrong. It only reads: a change to a file gets a no, and nothing from its copy goes into your folder.

## Grill the plan first

Before anything is built, the agent that leads can ask you about the plan, one hard question at a time, until it has no holes left. What comes out is one answer sheet, and with your yes the agent splits it into work. That is the mode [Grill](handbook/10-modes.md#grill).

## It runs in the background

The window itself runs in a service in the background. The terminal only shows it, and takes your keys, pastes and clicks to it. So:

- **Closing the terminal stops no job.** Agents go on working. `borderline orchestrator` in the same folder shows the window again, as it is by then.
- **A question waits.** Nothing is answered for you. When you are back, a yes counts only after you have had all of it on your screen again.
- **`Ctrl+]` `q`** ends the window when nothing is running and nothing would be lost. Otherwise it asks: "Leave it running" closes only the terminal's view, "Stop and quit" ends the window.
- **One terminal at a time.** Opening the window somewhere else takes it there.
- **Notifications** still tell you when an agent is done or needs you, also while no terminal shows the window.

The service starts by itself when you open the window, and ends when its last window has. Nothing is installed for it.

| Command | What it does |
|---|---|
| `borderline service status` | Lists the windows that run, with how many agents work and how many wait for you |
| `borderline service stop` | Ends them all. It asks first when something is at work |

After a restart of the computer or of the service, `borderline orchestrator` opens the last session of the folder again, as `borderline resume` does. What was running then has stopped. A box for each asks if it is to go on, and nothing does without your yes.

## Only you can use it

What you press counts as your answer, also as your yes. An agent runs under your name, so the service turns away every program that an agent started: the window can't be shown to it, and it can't stop the service. What it can't tell apart is a program that an agent had another one start for it, as with `systemd-run`. An agent that can do that can also type into your terminal.

## Good to know

- The service has the environment of the terminal that started it, such as `PATH`. A terminal that opens the window later does not change that. `borderline service stop` and opening it again does.
- After an update, a window of the older version keeps running. The new one says so, and you end the old one with `borderline service stop`.
- It keeps running when you sign out of the desktop, if your system lets programs do that. `borderline service stop` ends it.
- What goes wrong with the service itself is written to `~/.local/share/borderline/service.log`.
- It needs the folder that `XDG_RUNTIME_DIR` names, which a desktop session has.
