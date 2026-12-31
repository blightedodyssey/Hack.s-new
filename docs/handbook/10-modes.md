# Modes

A mode is a way of working with a look of its own. Most modes are only in the orchestrator's window, which `borderline orchestrator` opens ([chapter 9](9-giving-out-work.md)). Showdown and Broke are in every window. As long as no mode is on, Border-line works as it always does.

## Start one

Press `Ctrl+]` and then `j`. A box lists the modes. What you have written in the prompt is what the mode begins with. You can also tell the agent that leads which mode you want. It then opens the start box for you. Nothing starts before your yes in that box.

One mode is on at a time. When you start another one, the first is paused: its threads stop. In the same box you go on with it later, where it was. It also comes back when you close the window and open it again. "End" is for good. What its threads did stays in their tiles, and your folder stays as it is.

## The look

A mode changes the colors of the window. Warnings keep the color that they have in your own theme. If the desktop Eggentic is installed, the rest of your desktop changes too, and changes back when the mode is paused, ends or you close the window. To keep the desktop as it is, choose "Let modes change only this window" in the box. `modes = "off"` in the [settings file](../settings.md) switches all modes off.

![The list of modes](pictures/modes.svg)

## Showdown

A Showdown gives two agents the same job. Each works in its own copy of your folder, and neither sees the other's work. You see both results side by side and pick the winner. Only the winner's work can go into your folder.

![The start box of a Showdown](pictures/showdown-start.svg)

1. `Ctrl+]` `j`, then Showdown. Type the job once and press Enter. If the job is in the prompt already, that one counts.
2. Pick the two fighters: any tool with a built-in view, with the model of your settings, its own default, or a model that one of its tiles has named. Two different tools are offered first. The same tool twice is allowed.
3. The start box shows the job, both fighters and that this uses about double the usage. One yes starts both.
4. They take turns by default, which is easier on a small computer: the right one starts when the left one is done. `together = true` under `[showdown]` in the [settings file](../settings.md) has both work at once. The first result stays hidden until both are done.
5. The result box shows what each says it did, the files and lines it changed, how long it worked, and the last test command that its tool reported, with whether it passed. The time that a fighter waited for your answer doesn't count. Border-line runs no tests itself. You can read the full changes of either one.
6. You pick left, right, neither, or a rematch with one more sentence, which both get in the same conversation and copy.
7. The winner's work goes through the usual box of `Ctrl+]` `k`, with undo as always. Then the usual box offers to close the other tile and delete its copy.

![The two fighters, before the fight](pictures/showdown-vs.svg)

![Both results side by side](pictures/showdown-result.svg)

![The winner](pictures/showdown-winner.svg)

While the fight is on, a fighter gets nothing else from you, so that both get the same words. Your answers to its questions still go to it. A fighter that fails or is stopped can't win, and the other one still can. After you quit in the middle, the Showdown comes back with the session, and nothing goes on before you say so. `Ctrl+]` `j` always shows where the Showdown is.

## Broke

Broke gets the most out of little usage. One agent does the work, with a small model and short answers, and gets no helpers. It goes by the numbers that the tool itself reports: the fullest limit counts. A tool that says nothing shows "usage unknown", and then you choose the stages. Border-line never guesses, and never looks for the number in a tool's files.

![The start box of Broke](pictures/broke-start.svg)

1. Go to the tile of the agent, then `Ctrl+]` `j` and Broke. The first time you pick the small model from the list of the tool. It is kept, and you can write it under `[broke]` in the [settings file](../settings.md).
2. The start box shows the agent, the model and what is used. A new conversation is the first choice, because a long one goes along with every message.
3. The stage stands at the top of the window. It moves with the numbers:

| Stage | From | What changes |
|---|---|---|
| Pocket money | the start | Small model, short answers, one job at a time. |
| Counting coins | 75% | The agent asks before a big job, and offers a smaller version of it. |
| Last coin | 90% | Each message needs a second Enter. |
| NOBOT | 100%, or when you choose it | No agent gets anything. You do the work. |

Cheap never means careless. Tests that matter still run, permission questions still come, and you still look at the changes before they go into your folder. After two errors in a row you are asked before a bigger model is used.

![Pocket money](pictures/broke-pocket.svg)

![Counting coins](pictures/broke-counting.svg)

![Last coin](pictures/broke-last.svg)

### NOBOT

When a limit is used up, the agents go on strike and watch you type. The screen shows when the first one is back, what is left to do, and what you have changed by hand since the strike began. The bubbles are fixed lines, so they use nothing.

![NOBOT](pictures/broke-nobot.svg)

Nothing that you send goes to an agent now. Border-line keeps it as a note, and gives it back to you after the strike. When the limit starts again, a box asks whether to go back to work. Nothing starts by itself, also not after you close the window and open it again. If another agent still has usage left, a box offers it first.

What you type into a tool's own CLI goes to that tool, also in NOBOT. Border-line has no hand in it.

When you pause or end Broke, the agent gets its model from before.
