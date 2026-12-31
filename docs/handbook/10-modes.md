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

## Grill

Grill finds the holes in a plan before anything is built. The agent that leads asks you hard questions, one at a time, until nothing is left that two answers would build differently.

1. Type your plan into the prompt, as messy as you like. Don't press Enter. Press `Ctrl+]` and `j`, and choose Grill. If the plan is in a file of the project, just name that file.
2. The start box shows your plan, who asks, who reads the result at the end, and what never happens. Nothing starts before your yes.
3. The agent looks into your project first, and only asks what it can't find there. A list beside the conversation shows every hole and how many are left. In a narrow tile it is one line.
4. Each question has two to four choices, with the one that the agent would take. You can also type your own answer, leave it to the agent, put it off to a later version, have it explained, say that it should know this, or stop.
5. When no hole is left, a second agent reads the answer sheet once and looks for more. It is one of another company if there is one here.
6. The answer sheet has your decisions in your words, the agent's own picks apart from them, what is left out and what is still open. You can give it to the agent that leads to split into work, have Blueprint draw a map from it, save it as a file in your project, or keep grilling.

You can take an answer back: `Ctrl+]` `j` has "Answer a hole again", also for one that the agent closed itself. After you have given the answer sheet on, "Go on with Grill" shows it again. A new plan in the prompt takes its place.

As long as it goes on, the agent that leads always asks first. A change to a file gets a no, it can't give out work, and nothing goes into your folder. It can still run a command after your yes. What Claude Code's own settings allow without a question, it does without a question, and Border-line can't see to that.

Only an agent that can be kept from writing can ask: Claude Code or Codex. What each message means: [Grill](messages-grill.md).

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

## Blueprint: a living map

A map shows your project as boxes: what each part is for, which ones it needs, which files belong to it, and how you know that it is done. You say yes to it, and then pick a part to have built. The map shows what is there, what is missing and what doesn't fit.

1. Press `Ctrl+]` and `j`, and choose Blueprint. It begins from what is in your prompt, from the answer sheet of Grill, or from the project as it is.
2. The agent that leads reads the project and draws the map. It changes no file and starts no thread as long as the mode is on.
3. Walk over the map with the arrow keys. Enter opens a part. You can rename it, take it off, split it, join it with another one, or say in your own words what should be different. Each change of the agent is shown as before and after, and needs your yes.
4. Say yes to the map. That is only possible when each part says when it is done and no parts wait for each other in a circle. Decisions of your answer sheet that no part follows are listed.
5. Pick a part and choose Build this part. The usual start box shows the task, which comes from the map. A helper builds it in a copy.
6. When it is done, Border-line runs the command that checks the part, after your yes. Then you look at the work and put it into your folder, with undo as always.

![The start box of Blueprint](pictures/blueprint-start.svg)

![The map after your yes](pictures/blueprint-map.svg)

![The box of a part](pictures/blueprint-part.svg)

One map has at most 12 boxes. A box with `▸` has a smaller map in it. In a small window the map is a list that says the same.

**Built** means that the files are in your folder, and that since their last change the check has passed or you said yourself that the part is done. The box shows which of the two it was. What an agent says never counts.

**Doesn't fit** lights up when a new file belongs to no part, when the helper of one part changed files of another, when the files of a part are gone, or when they changed after the check. You have the map changed, have the code changed, or leave it with a note. Border-line looks when you open the map and when work goes into your folder or comes out again.

![A part that is built, and a file that belongs to no part](pictures/blueprint-light.svg)

The map belongs to the project and not to a session. It stays in Border-line's data folder, and "Open the map of this project" shows it in any later session. Only one window at a time can change it. What each message means: [Blueprint](messages-blueprint.md).
