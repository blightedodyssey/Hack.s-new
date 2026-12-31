# Modes

A mode is a way of working with a look of its own. Modes are in the orchestrator's window, which `borderline orchestrator` opens. As long as none is on, that window works as [chapter 9](9-giving-out-work.md) says.

## Start one

Press `Ctrl+]` and then `j`. A box lists the modes. What you have written in the prompt is what the mode begins with. You can also tell the agent that leads which mode you want. It then opens the start box for you. Nothing starts before your yes in that box.

One mode is on at a time. When you start another one, the first is paused: its threads stop. In the same box you go on with it later, where it was. It also comes back when you close the window and open it again. "End" is for good. What its threads did stays in their tiles, and your folder stays as it is.

## The look

A mode changes the colors of the window. Warnings keep the color that they have in your own theme. If the desktop Eggentic is installed, the rest of your desktop changes too, and changes back when the mode is paused, ends or you close the window. To keep the desktop as it is, choose "Let modes change only this window" in the box. `modes = "off"` in the [settings file](../settings.md) switches all modes off.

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
