# 1. The first hour

Border-line shows three coding agents side by side in one terminal window: Claude Code, Codex and Antigravity. In a git project each one works in a copy of its own. Nothing comes into your folder until you put it there.

By the end of this chapter you have asked an agent for a change, looked at it, and put it into your folder.

## Get ready

What you need, and how to install Border-line, is in the [documentation](../README.md#needs). Then look at what is there:

```
borderline status
```

It lists the three tools and says what is missing. Under `What to do:` is one line for each thing that is left, with the way to fix it. You can start with one tool only.

If a tool is signed out, sign in with its own sign-in:

```
borderline login
```

This goes through Claude Code and Codex and leaves out what is signed in already. For Antigravity, sign in in a terminal with `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy`, because its locked tile can only read a sign-in that is kept in a file. `borderline login antigravity` prints that line for you. Antigravity's tile also needs Bubblewrap, which the [documentation](../README.md#needs) names. You always sign in with the tool itself. Border-line does not read or keep your sign-in.

## Make a practice project

Use a small project for this, not one that you need. These lines make one:

```
mkdir -p ~/code/first-try
cd ~/code/first-try
git init
printf 'one\ntwo\n' > notes.txt
git add .
git commit -m 'First commit'
```

If git says `Please tell me who you are`, run the two lines that it shows, with your own name and address, and then the last line again.

The commit matters. Without one there are no copies. In a project that has none, Border-line [asks if it should make an empty one](messages-folder.md#the-first-commit).

## Open it

In that folder:

```
borderline
```

The first time in a folder, Border-line asks if you trust it.

![Border-line asks: Do you trust this folder?](pictures/trust.svg)

Press `2`, then Enter, to say yes. Enter alone closes Border-line.

**Say yes only to a project that you know.** A project can come with settings that make the tools run its programs, and git's own settings and hooks in it can name programs too. If there are some, the box says what they do. If you have just downloaded a project and not looked at it yet, choose No, or `Yes, but don't run its programs`. Then:

- Claude Code and Codex work there without the project's own settings, instructions (`CLAUDE.md`, `AGENTS.md`) and skills.
- Antigravity's built-in view does not start, because it needs a trusted project. `Ctrl+]` `v` shows its own CLI instead.
- OpenCode does not start if the project has settings for it.
- No tool starts while git's own settings in the project name a program, such as a folder of hooks. The tile says which setting it is.

You can decide again later with `Ctrl+]` `t`.

The tiles open with their tools asleep. You can read an old conversation without starting the tool. In the built-in view, the first letter you type starts it. Sending it a message from another tile or opening its model list does too.

In a tool's own CLI, press Enter or click in the tile to start the tool. That first Enter stays in Border-line.

![Three tiles side by side, with the prompt below them](pictures/window.svg)

- **At the top** Border-line says where the agents work. Here each has its own copy.
- **Each tile** is one agent. At its top right is what it does right now, such as `ready`, `working` or `needs you`. At the bottom is whether it asks first, and how much is used ([chapter 7](7-limits-and-costs.md)).
- **The prompt** is below the tiles. The name in it says who gets your message.
- **The last line** shows the keys you can press now. Messages from Border-line appear there for a few seconds.

Antigravity has the same prompt and keys. **It writes files without asking**, so it only works in its own copy, inside a lock, and its tile says so all the time. It asks before commands and tools. It has no auto mode. Its own CLI is a choice of its own in the list under `Ctrl+]` `p`. There you type straight to Google's program. People have reported suspended accounts after driving Antigravity from other programs, so read [the warning](../README.md#what-it-never-does) first.

## The key before all others

Most things in Border-line begin with `Ctrl+]`. Press it, **let go**, then press the next key. In this handbook that is written `Ctrl+]` `z`.

| Press | What happens |
|---|---|
| `Ctrl+]` `1`, `2` or `3` | Go to that tile |
| `Ctrl+]` `z` | Make this tile as large as the window. The same again shows all |
| `Ctrl+]` `?` | Show all keys |
| `Ctrl+]` `q` | Quit |

If you press the wrong key after it, Border-line says `Nothing is on that key.` and nothing happens. If `Ctrl+]` is hard to type on your keyboard, set another `leader` in the [settings](../settings.md).

A small window shows the tiles below each other, or one at a time. `Ctrl+]` `tab` goes to the next one.

## Write something

Type in the prompt and press Enter:

```
hello there
```

The answer appears in the tile. While an agent works, the top of its tile says `working`. Esc stops it.

- **A new line** without sending is Ctrl+J, and in most terminals also Shift+Enter or Alt+Enter.
- **Up** brings back an earlier message.
- **Ctrl+C** empties the prompt.
- You can write the next message while the agent still works. It waits, and goes out when the agent is done. If you stop the agent before that, the message comes back into the prompt.

## Ask for a change

Go to Claude Code with `Ctrl+]` `1` and write:

```
edit notes.txt: add a line
```

Claude Code asks before it changes anything:

![A box in Claude Code's tile shows the change and asks: Make this edit?](pictures/question.svg)

Type `y` and press Enter. When it is done, the tile says `1 file not in your folder yet`. The change is in Claude Code's copy. Your own `notes.txt` is still as it was.

## Put it into your folder

Press `Ctrl+]` `k`. A box shows which files changed, and how:

![The box shows the change to notes.txt, with Not now and Put 1 file there](pictures/keep.svg)

Read it, then press `2` and Enter. Now the new line is in your `notes.txt`. It is not committed: that is up to you, as with a change of your own.

If you want it out again, press `Ctrl+]` `x`. [Chapter 4](4-undo-and-handing-over.md) says more.

## Ask all at once

Press `Ctrl+]` `a`. The prompt now says `All`.

![The prompt says All, and who gets the message](pictures/all.svg)

What you send goes to all agents in the built-in view. Border-line never types into a tool's own CLI. For such a tile it copies your message, and the focus goes there: paste it with Ctrl+Shift+V and press Enter.

## Stop for today

Press `Ctrl+]` `q`. If something would be cut off or left behind, such as work that is not in your folder, a box asks `Quit now?`. Enter alone stays: press `2`, then Enter, to quit. Then Border-line names the place where the work is. To go on later, open the same folder and run:

```
borderline resume
```

[Chapter 5](5-sessions.md) is about that.

## On Omarchy

`borderline setup` can add Border-line to the Omarchy menu, set a shortcut, and make a settings file in which every setting is switched off. It asks before each step and shows each edit of your files first. `borderline setup --undo` takes the menu entry and the shortcut out again. The menu and the shortcut were not tried for this handbook.

The tiles take the colors of your Omarchy theme and change with it. `Ctrl+]` `c` changes to Border-line's own colors and back, and new windows keep your choice.

**Next:** [answering questions](2-answering-questions.md)
