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
6. The answer sheet has your decisions in your words, the agent's own picks apart from them, what is left out and what is still open. You can give it to the agent that leads to split into work, save it as a file in your project, or keep grilling.

You can take an answer back: `Ctrl+]` `j` has "Answer a hole again", also for one that the agent closed itself. After you have given the answer sheet on, "Go on with Grill" shows it again. A new plan in the prompt takes its place.

As long as it goes on, the agent that leads always asks first. A change to a file gets a no, it can't give out work, and nothing goes into your folder. It can still run a command after your yes. What Claude Code's own settings allow without a question, it does without a question, and Border-line can't see to that.

Only an agent that can be kept from writing can ask: Claude Code or Codex. What each message means: [Grill](messages-grill.md).

## Snowball

Snowball is for an idea that is still small. Each round it grows by a layer, you choose what sticks, and it ends as one page that you can read in a minute. Nothing is built.

1. Type the idea into the prompt. Half a sentence is enough. Press `Ctrl+]` and `j`, and choose Snowball.
2. In the start box, say if it's about the project that is open or about something new. Nothing starts before that.
3. Each round has three offers: one makes the idea more useful, one makes it stranger, one makes it simpler. Take one, or two together, or type your own. You can also ask for more like one of them, for three new ones, or leave the pick to the agent. Its pick is marked as its own.
4. The ball stands beside the conversation, with the idea in one sentence, its layers and who each is from. In a narrow tile it is one line.
5. "Fresh snow" has an agent of another company bring one round. It gets only the ball, so it brings something new.
6. After every five rounds you are asked if this is still the idea that you want.
7. "Stop rolling" makes the page: who would love it, what's in it, the strange part, the smallest thing to try first, the biggest doubt, and what fell off. Keep it, send it to [Grill](#grill), save it as a file in your project, or roll on.

`Ctrl+]` `j` has the rest: knock a layer off or bring something back from the pile at any time, and, unless fresh snow is on its way, go back to an earlier ball or split it into two. A ball can be split once. Every offer and every layer stays on the pile until you throw the ball away. After a quit all of it is back, and nothing goes on without you.

As with Grill, the agent asks first as long as the snowball rolls. A change to a file gets a no, it can't give out work, and nothing goes into your folder. Only Claude Code and Codex can roll. What each message means: [Snowball](messages-snowball.md).
