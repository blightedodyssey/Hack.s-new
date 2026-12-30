# 8. When something goes wrong

## First steps

1. **Read the tile and the last line of the window.** Border-line says what happened, and mostly what to do.
2. **Look the message up** in [the lists](README.md#what-does-this-message-mean).
3. Run `borderline status` in a terminal. Under `What to do:` it lists what is missing, with the way to fix it.

An agent with a copy changes your folder only when you put its work there, or when you say yes to something that writes there. An agent that works directly in your folder changes it at once. If you are not sure what is in it, look with `git status` and `git diff` before you do anything else.

## A tile does not start

The tile says why, and what Enter does there:

| The tile says | What to do |
|---|---|
| `signed out` | Press Enter. The tool's own sign-in opens. Or run `borderline login` in a terminal |
| `not installed` | Install the tool as the tile says, then press Enter |
| `stopped` | Press Enter. The tool starts again with the same conversation |
| `waiting for you` | There is no copy for this agent. [Chapter 3](3-your-folder.md#without-copies) says what to choose |
| `One moment` for a long time | Press `Ctrl+]` `r`, and look at the tool's own screen with `Ctrl+]` `v` |

![Claude Code has stopped, and Enter starts it again](pictures/stopped.svg)

If it stops again at once:

1. Open the tool by itself in a terminal: `claude`, `codex` or `agy`. If it does not work there either, the problem is the tool, not Border-line.
2. Read the lines above `Enter starts it again`. They are what the tool said last.
3. If the tool was updated lately, look at `borderline status`: it says when your version is older or newer than those that Border-line was tested with.

![Codex is signed out and shows what to do](pictures/signedout.svg)

## An agent does not stop

Press Esc once. After a few seconds the tile offers `Ctrl+]` `r`, which starts the tool again with the same conversation. The files that it changed so far stay in the copy.

If you stop Codex while a command runs, Border-line may start it again to end the command. The tile says so, and the conversation goes on.

## Something still runs

`1 still running` at the top of a tile means that a command of the agent goes on in the background, such as a server. The tile names it. `Ctrl+]` `s` ends it.

While something runs, Border-line refuses a new conversation, a fresh copy and a switch of the view, and says what to stop first. `Ctrl+]` `r` does not ask: it ends everything that this agent runs.

## An agent says that a command failed

- It wanted a password: run the command yourself in another terminal.
- It misses a package or a file: files that git ignores are not in the copy. Let the agent install the package, or give it an example file.
- `Nothing was written`: see [when changes don't fit](3-your-folder.md#when-changes-dont-fit).

## Border-line does not start

| It says | What to do |
|---|---|
| Something about `config.toml` | There is a mistake in your settings. The message names the line or the word. Correct it, or rename the file to go on without it. [All of them](messages-commands.md#the-settings-file) |
| `this needs a terminal` | Run it in a terminal window, not from a script |
| `there is no saved session for this folder` | Start a new one with `borderline`, or look at `borderline sessions` |
| `the session … is open in another window` | Go to that window |

If the window is too small, it says `Make this window larger.` Until then only Ctrl+C twice works, which quits.

## Border-line was closed by force

If Border-line was killed, or the computer went off, open the project again with `borderline resume`. It opens what was saved last, with the copies as the agents left them.

`borderline clean` ends programs that were left running, and goes through the copies of all sessions that are not open, also of one that you want to resume. It asks before it deletes work. If you want to go on with that work, answer `n`.

## The computer stopped while files were written

It is rare: Border-line was just putting changes into your folder, taking them out, or handing work over, when everything stopped. Then some files may be changed and others not. The next time you open the project, a red message says so and shows a command that begins with `git restore`. It also names the folder, after `Changing files in`. That is your project, or the copy of an agent.

1. Look at that folder with `git status` and `git diff`.
2. If all is right there, go to step 4.
3. If not, run the command from the message, **in the folder that the message names** and nowhere else. The files there are then as they were before. **It also takes back what you changed since.** New files stay: delete those that you don't want. Where a file and a folder have changed places, the message names them, and the command leaves them alone.
4. When everything is right, run `borderline clean` and answer `y` to the question about the files as they were. The message goes away. After that it asks about copies with work. Those are other questions: `n` keeps the work.

Do this before you press `Ctrl+]` `k` again.

## Show it to someone

`borderline status` names none of your projects. It is good to send along when you ask for help, together with what you pressed, what you saw, and how large the window was. A picture of the window can show more than you want: look at it before you send it.

## Take Border-line out again

[Remove it again](../live-test.md#remove-it-again) lists the steps. Begin with `borderline clean`, so that no work is lost.

**Next:** [giving out work](9-giving-out-work.md)
