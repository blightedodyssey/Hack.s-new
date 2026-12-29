# Messages: taking changes out and handing work over

About `Ctrl+]` `x` and `Ctrl+]` `h`. Both are described in [one chapter](4-undo-and-handing-over.md).

In each message, `…` stands for a name, a number or a reason that changes.

- [Taking changes back out](#taking-changes-back-out)
- [Handing work over](#handing-work-over)

## Taking changes back out

**`… works in your folder itself, so Border-line can't take its changes out.`**

- *Means:* This agent never had a copy, so Border-line does not know what your files were before.
- *Do:* Use git, as long as you have not committed the changes: `git diff` shows them, and `git restore` with the name of a file brings back its committed version. A file that is new has none: delete it yourself.

**`The last changes could not be read: …`**

- *Means:* git could not say what was put into your folder the last time. Nothing was changed.
- *Do:* Close the box and try again. The reason behind the colon is git's own.

**`There is no change of …'s that Border-line can take back out. That only works until it gets a new copy.`**

- *Means:* You put nothing from this agent into your folder, or all of it is out already, or its copy was made anew since. Closing Border-line also deletes a copy that holds nothing new.
- *Do:* If you still want something out, do it with git in a terminal.

**`You put them there 5 minutes ago. …'s copy still has them.`**\
**`What you changed since then stays. If any part does not fit, nothing is written.`**

- *Means:* What a yes would take out. The agent's copy keeps this work, so it can be put in again.
- *Do:* Choose the second line and press Enter, or "Not now".

**`no longer has … like this, so that version will be gone. If you may want it back, commit it first.`**

- *Means:* The agent has changed these files since. When they leave your folder, this version is nowhere any more.
- *Do:* If you may want it back, close the box and commit first. Then do it again.

**`…'s work has some of these changes too. They count as new there after this.`**

- *Means:* Another agent made the same change, or worked on with it. It leaves your folder, and that agent's tile offers it again.
- *Do:* Nothing. If you want it from the other one, press `Ctrl+]` `k` in that tile.

**`the session could not be saved: …`**

- *Means:* Border-line notes first what it is about to do, and that could not be written. Your folder was not changed.
- *Do:* Look at the reason, mostly a full disk, and try again.

**`Nothing was written, because … changed in your folder since then, in the same place.`**\
**`If you kept another agent's work after this, take that out first (Ctrl+] x in its tile). Otherwise edit the file yourself.`**

- *Means:* The same lines were changed after you put this work in, so Border-line can't take it out without touching that.
- *Do:* Take out what came later first, or edit the file by hand.

**`Your folder did not have these changes any more, so nothing was written.`**

- *Means:* You, or something else, had taken these changes out already.
- *Do:* Nothing.

**`Took …'s last changes back out of …, …. Its copy stays as it is.`**

- *Means:* It worked. The agent's copy still has the changes, and `Ctrl+]` `k` offers them again.
- *Do:* Nothing. Pressed once more, `Ctrl+]` `x` goes one step further back.

**`Taking …'s last changes out of your folder failed. …`**

- *Means:* You quit while files were on their way out of your folder, and that did not work. The reason follows.
- *Do:* If the text also says that changing files was cut off, first follow [chapter 8](8-when-something-goes-wrong.md#the-computer-stopped-while-files-were-written). Otherwise open the session again with `borderline resume` and press `Ctrl+]` `x`.

**`the agent has just changed … in its copy. Look at it again`**

- *Means:* The agent changed these files between your question and your yes.
- *Do:* Press `Ctrl+]` `x` again and look at the new state.

**`What sets up a tool is too long to be shown here, so Border-line can't change it back. Do it yourself after you have read it.`**

- *Means:* Among the changes are files that make a tool run something, and the box can't show all of them. So a yes is not possible.
- *Do:* Use git, as long as you have not committed the changes: `git diff` shows them, and `git restore` with the name of a file brings back its committed version.

**`git does not show all of what sets up a tool`**

- *Means:* git's own settings make it leave something out when it shows changes. Border-line does not write what it can't show you.
- *Do:* Look at the files yourself, in your folder or in the agent's copy.

## Handing work over

**`There is no other agent to hand this to.`**

- *Means:* This window has one agent only.
- *Do:* Start `borderline` without the name of an agent to open all three.

**`… is still working. Wait until it is done, or stop it.`**

- *Means:* Work is handed over when it is finished, not in the middle of it.
- *Do:* Wait until the tile says "ready", or stop the agent with Esc.

**`Hand …'s work to`**\
**`It goes with your next message`**\
**`It is copied, for you to paste into its CLI`**

- *Means:* Who should get the work. A tool in its own CLI gets it from your clipboard.
- *Do:* Choose an agent and press Enter.

**`Collecting …'s work…`**

- *Means:* Border-line reads what the agent changed.
- *Do:* You can type your message to the other agent meanwhile.

**`⤷ …'s work, …  (Backspace removes it)`**

- *Means:* The work goes along with your next message to this agent.
- *Do:* Type what it should do with it and press Enter. To take it back, press Backspace in the empty prompt.

**`Nothing was handed over: … has nothing to hand over yet.`**\
**`Nothing was handed over: ….`**

- *Means:* The first agent has neither answered nor changed a file, or its files could not be read. From a tool's own CLI, Border-line can only hand over changed files.
- *Do:* Ask it something first. For another reason, look it up in [the list about copies](messages-folder.md).

**`…'s files are in …'s copy now.`**

- *Means:* It worked. The other agent has the files in its own copy.
- *Do:* Go on. What it makes of them, you put into your folder from its tile.

**`… got …'s changes as text, because they don't fit the files there.`**\
**`… got …'s changes as text, because it has no copy to put them into now.`**\
**`… got …'s changes as text, because they could not be put into its copy: …`**\
**`The files go along as text, because ….`**

- *Means:* The files could not be put into the other agent's copy, so it got a description of the changes instead.
- *Do:* Tell it to make these changes itself. A fresh copy before the next hand-over (`Ctrl+]` `u`) can avoid this, unless your folder has the other version itself. It deletes work in that copy that is not in your folder.

**`… did not get your message: putting …'s files into its copy went wrong in the middle, so the copy is not as it was before: …`**

- *Means:* Some files are in the other agent's copy and some are not. Your message was not sent, so that it does not build on that. Your own folder was not touched.
- *Do:* Give that agent a fresh copy with `Ctrl+]` `u`, then hand the work over again. This deletes its own work that is not in your folder, so copy that first. The box names it.

**`Stopped before … got this.`**

- *Means:* You stopped before the message went out.
- *Do:* Your message is in the prompt again, or comes back with Up.

**`…'s files are in …'s copy already.`**

- *Means:* You stopped, but the files had already been put into the other agent's copy.
- *Do:* Go on with them, or give that agent a fresh copy with `Ctrl+]` `u`. That also deletes its own work that is not in your folder.

**`Copied …. Paste it into … with Ctrl+Shift+V.`**\
**`Copied …, and the files are in …'s copy. Paste with Ctrl+Shift+V.`**

- *Means:* The other agent runs in its own CLI, where Border-line never types. So its work is on your clipboard.
- *Do:* You are in that tile already. Paste with Ctrl+Shift+V, add what it should do, and press Enter.

**`[cut here, … more characters]`**

- *Means:* A very long answer or change was cut before it was handed over.
- *Do:* If the end matters, tell the other agent where to find it.

**`…'s work changes what a tool runs`**

- *Means:* Some of the files in this work can make the other agent's tool run something by itself. The box shows what.
- *Do:* Read each line. [What a project's own settings do](messages-project-settings.md#what-a-file-does) explains them. If you are not sure, leave these files out.

**`Leave … out`**\
**`The rest goes to ….`**\
**`No other file goes to ….`**

- *Means:* The other agent gets the work without the files named in the box.
- *Do:* This is the safe choice. The files stay in the first agent's copy.

**`Hand over … too`**\
**`… can run what is named above.`**

- *Means:* The other agent gets all of it, and its tool can run what these files name from then on.
- *Do:* Choose it only after you have read what they do.

**`That is too long to be shown here, so it can't be handed over. …`**

- *Means:* The box can't show all of what these files change, so Border-line leaves them out. The message says where they are.
- *Do:* Leave them out. If the other agent needs them, copy them over yourself after you have read them.

**`Some files of …'s work were left out. Hand it over again to see them.`**

- *Means:* Another box was open when Border-line wanted to ask about these files. So it left them out, and the rest went over.
- *Do:* Press `Ctrl+]` `h` again if the other agent needs them.

**`Nothing was handed over.`**

- *Means:* You closed the box without an answer.
- *Do:* Nothing, or press `Ctrl+]` `h` again.

**`… work is no longer attached. Hand it over again if it should go along with your next message.`**

- *Means:* Your message is in the prompt again without the work that belonged to it. The window was closed in between, you closed the question about its files, or the prompt already held other work.
- *Do:* Press `Ctrl+]` `h` in the first agent's tile again before you send the message.

**`the files where … works could not be read: …`**

- *Means:* Border-line looks at the other agent's copy first, to see what the work would change there. git could not read it, and its reason is at the end.
- *Do:* If the reason does not help, give that agent a fresh copy with `Ctrl+]` `u` and hand the work over again.
