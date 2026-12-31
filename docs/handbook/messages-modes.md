# Messages: modes

What the box after `Ctrl+]` `j` says, and what you can see while a mode is on. How modes work: [chapter 10](10-modes.md).

**`All modes are in the window that borderline orchestrator opens.`**\
**`There are more in the window that borderline orchestrator opens.`**

- *Means:* This window has no agent that leads, and most modes need one.
- *Do:* Run `borderline orchestrator` in your project.

**`Modes are off in your settings file.`**

- *Means:* The settings file says `modes = "off"`.
- *Do:* Change that line and open the window again.

**`A mode is a way of working, with its own look. One is on at a time.`**\
**`It begins with what is in the prompt.`**\
**`… is paused meanwhile.`**

- *Means:* The list of modes. The mode takes the text in your prompt as its job. If another mode is on, that one waits.
- *Do:* Choose one, or press Esc.

**`… is on.`**\
**`Its threads stop. It goes on later where it was.`**\
**`Its threads stop. What they did stays in their tiles. Your folder stays as it is.`**

- *Means:* This mode is on now. You can pause it, or end it for good.
- *Do:* Pause it when you want to come back to it.

**`Go on with …`**\
**`It is paused, and goes on where it was.`**

- *Means:* You paused this mode, or started another one.
- *Do:* Choose it to go on. Its threads then go on too.

**`Let modes change the whole desktop`**\
**`Now only this window changes its look.`**\
**`Let modes change only this window`**\
**`Now the desktop changes too, if Eggentic is installed.`**

- *Means:* Whether a mode also changes the rest of your desktop. New windows keep your choice.
- *Do:* Choose it to change that.

**`The desktop did not change its look with the mode. Border-line goes on without that.`**

- *Means:* `eggentic-theme` said that it could not do it, or took too long.
- *Do:* Nothing has to be done. Run `eggentic-theme skin mode off` yourself if the desktop kept the look of a mode.

**`What the mode … was at is gone: …`**

- *Means:* What the session remembered of it can't be read. Its threads and their files are still there.
- *Do:* Start the mode again if you need it.
