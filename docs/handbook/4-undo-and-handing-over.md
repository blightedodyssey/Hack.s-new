# 4. Taking work out again, and handing it over

## Take an agent's work back out

You put an agent's changes into your folder with `Ctrl+]` `k` and want them out again.

1. Go to that agent's tile.
2. Press `Ctrl+]` `x`. The box shows what would leave your folder: a line with `-` goes away, a line with `+` comes back.
3. Press `2`, then Enter.

![Take Claude Code's last changes back out?](pictures/undo.svg)

The agent's copy still has the work, so you can put it in again with `Ctrl+]` `k`.

- **It takes out the last time you pressed `k`.** Press `Ctrl+]` `x` again to go one step further back.
- **Your own later edits stay.** If you changed the same place since, nothing is written, and Border-line says which file it is.
- **It works while the copy is there.** After a fresh copy (`Ctrl+]` `u`), Border-line can't take the older changes out any more. The same is true after you quit, if the copy held nothing new. When quitting would remove a copy whose last keep can still be taken back out, Border-line asks first and says what stops working.
- If the agent has changed the file since, the box says that this version will be gone. Commit first if you may want it back.
- If another agent has some of these changes too, its tile offers them again afterwards.

If Border-line can't take something out, use git, as long as you have not committed the changes: `git diff` shows what is not committed, and `git restore` with the name of a file brings back the committed version. That also removes your own edits to that file. A file that is new (`??` in `git status`) has no committed version: delete it yourself.

## Hand work over to another agent

One agent has done something, and another should look at it or go on with it.

1. Go to the agent that did the work and press `Ctrl+]` `h`.
2. Choose who gets it.

   ![Hand Claude Code's work to Codex or Antigravity](pictures/who.svg)

3. The focus goes to that agent, and the prompt shows what goes along. Write what it should do, such as `check this change`, and press Enter.

   ![The prompt shows Claude Code's work, 1 file](pictures/gift.svg)

It gets what you last asked the first agent, what that agent said last, and which files it changed. If they fit with what is in its copy, the changed files go there too, and the tile says `Claude Code's files are in Codex's copy now.` If they don't fit there, it gets the changes as text.

- **Changed your mind?** With an empty message, Backspace takes the work out of the prompt again.
- **From a tool's own CLI**, and so always from Antigravity, only the changed files go along, not what was said.
- **To Antigravity:** it can't get a message from Border-line. The changed files go into its copy at once, and the rest is on your clipboard: paste it with Ctrl+Shift+V and press Enter there.
- **Look at the changes before you hand them over**, with `Ctrl+]` `k` and then `Not now`. The other agent gets them as they are.
- **When files in the work can make a tool run something**, such as `.claude/settings.json`, a box shows what they do. `Leave … out` is marked, and hands over the rest.
- An agent that has not done anything yet has nothing to hand over. One that still works has to finish first.
- Handing over changes nothing in your folder. When the second agent is done, go to **its** tile and press `Ctrl+]` `k`.

**Every message about this is explained in** [taking changes out and handing work over](messages-undo-and-handing-over.md).

**Next:** [sessions](5-sessions.md)
