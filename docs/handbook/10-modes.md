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

## Night shift

A Night shift works through a list of jobs while you sleep. What needs you is parked, and the next job begins. In the morning you get one report. It is only in the orchestrator's window.

![The start box of a night](pictures/night-start.svg)

1. Write your list in the prompt, in your own words. Then `Ctrl+]` `j` and Night shift. Turning it on starts no job yet.
2. The agent that leads makes jobs of your list: a title, the task, and what done means. It asks you about unclear ones now, because nobody can ask you later.
3. The start box shows all jobs in their order, who does each one, who gets a second try, when the night ends, how much of your limits is used, and which jobs will probably be parked. Read it to its end. One yes starts the night, and the list is fixed.
4. Put the charger in, leave the lid open and lay the laptop on something hard. Border-line keeps it from falling asleep by itself. Closing the lid always works: it sleeps, and the night pauses.

![The night](pictures/night-on.svg)

**What a job can come to**

| In the list | Means |
|---|---|
| done | It is through, and its tests passed. That is what the tool reported about the command, not what the agent says. |
| finished, not tested | It says that it is through, and nothing proves it. |
| parked | It has a question, took too long, reached a limit, or the night was over. Its copy is kept. |
| failed | It went wrong, also with a second agent if there was one. |
| not started | The night was over before, or it builds on a job that is not finished. |

A question is never answered for you. For most work an agent has to run commands, so a tool that asks before each one gets parked at the first. `mode = "auto"` for that tool in the [settings file](../settings.md) lets the tool itself decide about commands. That is your choice, and the start box tells you about it.

**What stops new jobs, and what ends the night**

- The charger is out: the job at work goes on, and no other begins. Under 30% of the battery the night ends.
- The laptop is above 90 degrees for two minutes: no job begins until it is below 75. If no sensor tells the heat, it rests two minutes between jobs.
- An agent has used 90% of its 5-hour limit or 80% of its 7-day limit: it gets no new job. A job that reaches a limit goes on when that starts again, in the same conversation. A job that has not begun goes to the other agent that the start box named, if the limit lasts longer than the night.
- The connection is gone: it tries again after 1, 5 and 15 minutes, and then stops.
- Three jobs in a row failed, the disk is nearly full, or the end time came, which is 07:00 unless you change it: the night ends. What runs gets a normal stop.

The end time, the percentages, the degrees and the two hours that one job may take are under `[night]` in the [settings file](../settings.md). You get one notification, at the end.

![The morning report](pictures/night-report.svg)

**The morning.** The report comes from what Border-line saw. No agent has written it. "Go through the jobs one by one" takes you to each one: answer its question, let it go on, look at its work, or leave it. Work goes into your folder through the usual box of `Ctrl+]` `k`, with undo as always. Nothing went there overnight.

If the window closed or the computer restarted in the night, the night ended there. Nothing goes on before you say so.

**What it can't do.** It can't see extra paid usage that you have switched on at a provider. Antigravity doesn't report how a command ended, so its jobs are at most "finished, not tested". Tests that pass are no promise that the work is right, so look at it before you keep it. A whole night has only been played with stand-ins so far.
