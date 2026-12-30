# 5. Sessions

A session is one Border-line window with its tiles, its conversations and its copies. Border-line saves it while you work.

## Quit

Press `Ctrl+]` `q`. Ctrl+C twice does it too, when the prompt is empty and the agent does not work. While it works, the first Ctrl+C stops it.

If an agent still works, something it started still runs, or it has files that are not in your folder yet, Border-line names it and asks first:

![Quit now? Claude Code still runs Serve the page](pictures/quit.svg)

When the window closes, what the agents started ends too, such as a development server. A browser that an agent opened stays, and a few programs, such as Redis and nginx, go on until you end them. Then Border-line prints how to come back:

```
Open this again with: borderline resume 20261228-175349-h2v5
```

If an agent has work that is not in your folder, it also says which files, and where they are.

## Go on later

In the project's folder:

```
borderline resume
```

This opens the last session of this folder: the same tiles, conversations and copies. A message that you had written but not sent when you quit is in the prompt again. Border-line asks for Enter twice before it sends such an old text.

All sessions:

```
borderline sessions
```

Each line shows the name of the session, when it was used last, the project, and how the first message began. `(open)` means that a window has it open right now. To open a certain one, put its name behind `borderline resume`.

`borderline` without `resume` always begins a new session. In your home folder it first asks `Which project?`: type a part of the name, or a path, and press Enter.

## The project has moved

Name the new folder once:

```
borderline resume NAME NEW-FOLDER
```

Border-line asks again if you trust the folder, because it is a new place. MCP servers that were on in the project have to be turned on again there. If the project is still where it was, it says so and you don't need this. When your home folder got another name, Claude Code may not find its old conversation and starts a new one.

## Start something new in a tile

| Press | What happens |
|---|---|
| `Ctrl+]` `n` | A new conversation. The files in the copy stay as they are. The old conversation stays in the tool's own history |
| `Ctrl+]` `r` | The tool starts again with the same conversation. For when it hangs, or after a change to skills or MCP servers. It does not ask first, and ends what the agent is doing and what it left running |
| `Ctrl+]` `u` | A fresh copy of your folder. The conversation stays ([chapter 3](3-your-folder.md#give-an-agent-your-newest-files)) |

For a new subject, a new conversation is better than a long one that is nearly full ([chapter 7](7-limits-and-costs.md)).

## The tool's own CLI

`Ctrl+]` `v` switches a Claude Code, Codex or Antigravity tile between Border-line's built-in view and the tool's own program, with the same conversation. Antigravity is the exception: its two views keep their conversations apart. Keep, undo and the copy are the same for both.

![Claude Code's own CLI in its tile](pictures/owncli.svg)

You need it for things that the built-in view does not have, such as the tool's own commands, or a form from an MCP server.

- Your keys go to the tool there, also Ctrl+C. Only `Ctrl+]` still belongs to Border-line.
- Stop it with its own key, usually Esc. Choose the model and the mode there too.
- The first time, the tool can ask again if you trust the folder. In Claude Code, No is marked first, so go to Yes with the arrow before you press Enter.
- Back in the built-in view, the agent remembers what was said there, but the tile does not show it.
- Antigravity's built-in view can't see what was said in its own CLI, and the other way round.

Opening Claude Code's own CLI was tried with a real account. The way back, and the other tools, were only tried with the stand-ins.

## Another tool in a tile

`Ctrl+]` `p` lists six tools: the three, and OpenCode, Pi and Hermes. The one you choose opens in a new tile, or in place of the one you are in. You can have the same tool twice.

`Ctrl+]` `w` closes a tile. **Put it aside** keeps everything, and `Ctrl+]` `p` brings it back. **Close it for good** deletes the agent's copy, and says before what would be lost.

OpenCode, Pi and Hermes run in their own CLI. **Pi never asks before it changes something, and Hermes only before some commands.** Their tiles say so the whole time.

## Choose a model

`Ctrl+]` `m` lists the models that your account offers for this agent. Choose with a number and Enter. The top of the tile then names it. New windows start that tool with the model you chose, also when its own settings name another one. A model that the agent that leads picks for a helper ([chapter 9](9-giving-out-work.md)) is not kept.

## Notifications

While you are in another window, a notification says when an agent is done, needs you or has stopped. It names the agent and the project, never what was written. `notify = "needs-you"` in the [settings](../settings.md#notifications) leaves out "is done", and `notify = "off"` turns them all off. They were not tried for this handbook.

## Delete a session

1. Close its window.
2. `borderline clean` removes copies that hold nothing new, and asks about each one with work, of **all** closed sessions. Answer `y` only at the one with the project and the date of this session.
3. `borderline sessions` shows its name. In `~/.local/share/borderline/sessions`, delete the file `NAME.json`.

The conversation is also in the tools' own records. Border-line does not touch those.

**Messages:** [opening and closing tiles](messages-tiles.md), [opening a session again](messages-commands.md#opening-a-session-again), [when you quit](messages-folder.md#when-you-quit), [switching the view or the conversation](messages-agents.md#switching-the-view-or-the-conversation)

**Next:** [skills and MCP servers](6-skills-and-mcp-servers.md)
