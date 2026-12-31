# Modes

A mode is a way of working with a look of its own. Most modes are only in the orchestrator's window, which `borderline orchestrator` opens ([chapter 9](9-giving-out-work.md)). Showdown is in every window. As long as no mode is on, Border-line works as it always does.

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

## HTML anything

An agent turns something into one page, and you look at it in your browser. Good for what is long to read: how a program is built, what happens when, a plan with thirty points, a change.

![The start box of a page](pictures/page-start.svg)

1. Write what it is about, such as `a map of docs/plan.md`, then `Ctrl+]` `j` and HTML anything. With an empty prompt, a box asks: a file or a folder, a text, the conversation in a tile, or what an agent has changed.
2. The start box shows the source, a form and the agent. There are five forms: a map, a walk step by step, a board, before and after, and something to play with. Two that fit are suggested, and a form that you name goes first.
3. The agent makes the page in a tile and a copy of its own. Your project isn't changed.
4. Border-line checks the page. What is wrong goes back to the agent once.
5. A box says that the page is ready. Choose Open it in your browser. Nothing opens by itself.
6. Say in one sentence what should be different, take another form, or go back to an earlier version. The last five stay.
7. Keep it in your pages, put it into the project, or throw it away. Into the project it goes through the usual box of `Ctrl+]` `k`, with undo.

![The page is ready](pictures/page-ready.svg)

**Where things come from.** Each part of a page names its source, such as `docs/plan.md:12-30`. Border-line looks whether these files and lines exist, and whether each quote is what stands there. What still doesn't fit after the second try is marked at the top of the page. What the agent concluded itself is marked as a guess. Border-line can't check whether a sentence is true. So read the source before you decide something that matters.

**Nothing gets out.** A page is one file that works offline. It loads nothing, and nothing on it can be sent anywhere. No script that an agent wrote runs. Steps, filters, ticks and sliders are Border-line's own. Ticks are gone when you close the page, but a board has a button that copies its points. Links are shown as text. If something on the page looks like a key or a password, the box says so before you open it.

**My pages.** `Ctrl+]` `j`, HTML anything, My pages shows all pages from all projects. A page is out of date when a file that it is made from has changed. Then you can make it again. The files are in `~/.local/share/borderline/pages`, and only you can read them.

![My pages](pictures/page-shelf.svg)

A page says what the agent read. Its words go to the company of that agent, as with every other message.
