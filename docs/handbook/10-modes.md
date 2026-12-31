# Modes

A mode is a way of working with a look of its own. Modes are in the orchestrator's window, which `borderline orchestrator` opens. As long as none is on, that window works as [chapter 9](9-giving-out-work.md) says.

## Start one

Press `Ctrl+]` and then `j`. A box lists the modes. What you have written in the prompt is what the mode begins with. You can also tell the agent that leads which mode you want. It then opens the start box for you. Nothing starts before your yes in that box.

One mode is on at a time. When you start another one, the first is paused: its threads stop. In the same box you go on with it later, where it was. It also comes back when you close the window and open it again. "End" is for good. What its threads did stays in their tiles, and your folder stays as it is.

## The look

A mode changes the colors of the window. Warnings keep the color that they have in your own theme. If the desktop Eggentic is installed, the rest of your desktop changes too, and changes back when the mode is paused, ends or you close the window. To keep the desktop as it is, choose "Let modes change only this window" in the box. `modes = "off"` in the [settings file](../settings.md) switches all modes off.

## Grill

Grill finds the holes in a plan before anything is built. The agent that leads asks you hard questions, one at a time, until nothing is left that two answers would build differently.

1. Type your plan into the prompt, as messy as you like. Don't press Enter. Press `Ctrl+]` and `j`, and choose Grill. If the plan is in a file of the project, just name that file.
2. The start box shows your plan, who asks, who reads the result at the end, and what never happens. Nothing starts before your yes.
3. The agent looks into your project first, and only asks what it can't find there. A list beside the conversation shows every hole and how many are left. In a narrow tile it is one line.
4. Each question has two to four choices, with the one that the agent would take. You can also type your own answer, leave it to the agent, put it off to a later version, have it explained, say that it should know this, or stop.
5. When no hole is left, a second agent reads the answer sheet once and looks for more. It is one of another company if there is one here.
6. The answer sheet has your decisions in your words, the agent's own picks apart from them, what is left out and what is still open. You can give it to the agent that leads to split into work, save it as a file in your project, or keep grilling.

As long as it goes on, the agent that leads always asks first. A change to a file gets a no, it can't give out work, and nothing goes into your folder. It can still run a command after your yes. What Claude Code's own settings allow without a question, it does without a question, and Border-line can't see to that.

Only an agent that can be kept from writing can ask: Claude Code or Codex. What each message means: [Grill](messages-grill.md).
