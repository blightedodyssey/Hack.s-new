# 2. Answering questions

Claude Code and Codex ask before they change a file, and before they run a command that does more than look at something. The question is in a box in the agent's tile, and the top of the tile says `needs you`. If you are in another window, a notification tells you. Antigravity asks before it writes a file and before commands and tools, and you can allow one once or deny it. Border-line can't make it ask, which is why it always works in its own copy. Pi never asks, and Hermes only before some commands. Their tiles say so.

![A question in Claude Code's tile](pictures/question.svg)

## Yes, no, or yes for this session

Go to the tile, type the answer into the prompt and press Enter. No single key can approve anything.

| Answer | What it does |
|---|---|
| `y` | Yes, this once |
| `n` | No. The agent hears that you said no |
| `s` | Yes, and the same again without a question, until this session ends |

Try it in your practice project:

1. Go to Claude Code with `Ctrl+]` `1`. Write `run mkdir notes` and answer `y`. The command runs.
2. Write `run rm notes.txt` and answer `n`. The file stays.
3. Write `edit notes.txt: add a line` and answer `s`. The next edit goes through without a question.

**Before you answer `s`, read what it covers.** The box says so after `Yes for this session allows:`. For an edit by Claude Code it is every edit and every new file in its copy. For a command it is only what is named there. Not every question offers `s`.

Good habits:

- Say no when you don't understand a command, and ask the agent what it does.
- Use `s` for edits and for small commands that only look at something. For a script, answer `y` each time.
- Say yes to a skill only if you know it.

## When a yes is refused

**You have not seen all of it.** When a command or a change is longer than the box, a yes counts only after all of it was on your screen. Scroll with PgDn or the mouse wheel, then press Enter again. A no always counts.

**You were too quick.** An answer that you began to type in the same moment as the question came does not count, because it was probably meant for something else. Empty the prompt with Ctrl+C, read the question, and type your answer again. Only for a no is it enough to press Enter again.

**The question is gone.** An agent can take its question back while you type. What you typed is not sent. Press Enter to send it as a message, or Ctrl+C to throw it away.

## Say something else instead

Anything that is not an answer is a message. Write `tell me why` while the box is open: the message waits until the agent is done, and nothing is approved. So answer the question first.

To stop instead of answering, press Esc. The question goes away, the command does not run, and the agent stops with all that it was doing.

If there are several questions, the box says `(1 of 2)`. They come one after the other.

## Questions with choices

Some questions are not about permission. The agent wants to know what you prefer.

![A question with numbered choices](pictures/choice.svg)

Type a number, or an answer in your own words. Where you can choose more than one, type the numbers with a space between them, such as `1 3`.

## Boxes over the tiles

Border-line has questions of its own, for example before it writes into your folder. They open in a box over the tiles.

- Up, Down or a number marks a line. Enter takes the marked line. Esc closes the box.
- Where a yes would write, delete or allow something, the first line is the no.
- If you were typing when the box opened, your sentence does not choose anything. What was in the prompt before is still there. What you type while the box is open is not kept.

## Let an agent work without asking

`Ctrl+]` `o` turns on auto for the agent in this tile, after a question that says what it means:

![Let Claude Code work without asking you?](pictures/auto.svg)

- **Claude Code:** Claude Code's own reviewer decides about commands and edits instead of you.
- **Codex:** it changes files in its copy and in `/tmp`, and runs commands there, without a question or a review. Its own reviewer only decides about steps that need more, such as the network.

The bottom of the tile then says `auto`. `Ctrl+]` `o` again goes back to asking. Codex takes on a new mode only with your next message, and the tile says so. Auto ends when you close the window. If your plan does not have it, Claude Code stays with asking and says why.

Codex can look around without a question even when it asks first: in the project, and in the folders of the system and of programming tools. It asks before it changes a file, uses the network, or reads anything else in your home folder, also your other projects. [Settings and keys](../settings.md#modes) has the details.

**Rules in the tools' own settings still count.** If you once told Claude Code or Codex to always allow a command, it runs here without a question too.

## What the built-in view can't answer

- **A password.** A command that needs one, such as `sudo`, fails at once. Run it yourself in another terminal.
- **A form from an MCP server.** Border-line says no to it and tells you. Switch the tile to the tool's own CLI with `Ctrl+]` `v` and ask again there.

In a tool's own CLI the tool asks in its own way, and you answer with its own keys.

**Every question and note is explained in** [the agents and their tools](messages-agents.md#questions-before-a-step) and [the window](messages-window.md#the-line-under-a-question).

**Next:** [your folder](3-your-folder.md)
