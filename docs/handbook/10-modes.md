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

## Detective: prove the cause, then fix it

An agent that sees a bug often fixes the first thing that looks wrong. In this mode nobody fixes anything before the cause is proven, and the proof doesn't come from an agent.

Write what goes wrong in the prompt, press `Ctrl+]` `j` and choose Detective. After your yes, one agent becomes the detective. It works in a copy of its own and writes a small test that shows the bug. Then three things have to be proven:

1. **It fails every time.** Border-line runs the test 7 times. `proof_runs` in the [settings file](../settings.md) changes that. If the bug comes only sometimes, it runs more often and works out how many good runs in a row prove that it is gone.
2. **When it started.** Border-line runs the test in older versions of your project until it has the first one with the bug. Each is a throwaway folder outside of your project.
3. **Without the cause it passes.** The detective switches off the lines that it suspects. Border-line runs the test without them and with them.

You say yes before each of these, and the box shows the exact command. `Ctrl+]` `j` shows the clue board: the proofs, the clues and the suspects. Each clue has something behind it that Border-line saw, and you can open it. A suspect that is ruled out stays there with the reason.

When all three are there, the board says PROVEN and you are asked whether to fix it. Another agent then makes the fix in a new copy. Border-line tests it, also with the project's other tests, and only then can you put it into your folder. If those tests failed before the fix too, you see both and decide. The new test goes with it. As long as the case is open, nothing else goes into your folder. If two fixes don't hold, you are asked how to go on.

**When a proof can't be had**, the board says STRONG SUSPICION, and what is missing. You can still have the bug fixed. That happens in a project without older versions, when the tests need packages that are not in git, or when only your eyes can see the bug, such as a wrong color. Border-line then asks you to look instead of running a test.

To give up on a case, end the mode in the same box. Your folder stays as it is.

## Bottleneck: only the one thing that holds it up

When a goal is far away, it's easy to improve ten things that don't matter. Mostly one thing holds up all the rest. In this mode only that one is worked on, and Border-line measures whether it helped.

1. Press `Ctrl+]` `j`, choose Bottleneck and write your goal in one sentence, such as "the app opens in under a second".
2. The agent that leads says how to measure it: a time, a number, yes or no, or a short list of steps. You see the exact commands and say yes. Border-line runs them itself. A time or a number is measured 5 times, and the middle one counts. `measure_runs` in the [settings file](../settings.md) changes that.
3. One agent goes through the whole way to your goal and looks for what holds it up. It changes nothing. Then you see one bottleneck, with the reason and what was seen behind it. Say yes, pick another one, or write what they missed.
4. Everything else goes on the list "not now". Threads work on the bottleneck alone, and each says in a sentence how it helps. They first try to get more out of what is there, and build something new only if that isn't enough.
5. When they are done, Border-line measures again in the same way. You see before and after next to each other.
6. If it moved, you look at the changes and put them into your folder, with undo as always. If it didn't, or if tests fail that passed before, the first choice is not to keep the work. After two that didn't help it stops, and shows you what it knows.
7. Now something else is the bottleneck. You say whether to look for the next one. When the goal is reached, the mode stops by itself.

**Sometimes the bottleneck is you**, for example because a decision or a sign-in is missing. Then the box says the one thing that you have to do, and nothing starts meanwhile.

**Changes that are too small don't count.** When you measure the same thing 5 times, the numbers differ a little. A change that is smaller than that is no change. If the work changes a file that the command names, Border-line stops, shows it and asks you.

**If no command can measure your goal**, you are the measure: you look, and say whether it is better.

**The list "not now"** belongs to your project, like the goal. Both are there the next time you open the mode. In the box of `Ctrl+]` `j` you can put something on the list, look at the pipe, or have something from the list done all the same.
