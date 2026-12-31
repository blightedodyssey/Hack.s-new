# Messages: the Showdown

What Border-line says in a Showdown: two agents get the same job, each in a copy of its own, and you pick the winner. `Ctrl+]` `j` starts one, or shows the one that goes on. How it works: [chapter 10](10-modes.md#showdown).

In each message, `…` stands for a name, a number or a reason that changes.

- [Starting a Showdown](#starting-a-showdown)
- [While they work](#while-they-work)
- [The result](#the-result)
- [The winner](#the-winner)
- [When it comes back](#when-it-comes-back)

## Starting a Showdown

**`Two agents get the same job and don't see each other's work. You pick the winner, and only that goes into your folder.`**

- *Means:* What a Showdown is, in the list of modes.
- *Do:* Choose it to start one.

**`Type the job for both fighters, then press Enter. Esc takes it back.`**\
**`The job for both fighters, then Enter. Esc takes it back`**

- *Means:* The prompt takes the job now, not a message for a tile.
- *Do:* Type the job once. Both fighters get it word for word.

**`No Showdown for now.`**

- *Means:* You pressed Esc, and nothing started.
- *Do:* `Ctrl+]` `j` begins again.

**`A Showdown needs room for two more tiles. Close one first.`**

- *Means:* There is room for six tiles, and each fighter gets one of its own.
- *Do:* Close or put aside a tile with `Ctrl+]` `w`.

**`No tool here has a built-in view, so none can fight.`**

- *Means:* Border-line never types into a tool's own CLI, so it can't give the job to one.
- *Do:* Use Claude Code, Codex or Antigravity in their built-in view.

**`…: who fights on the …?`**\
**`The job: …`**\
**`…, its own default model`**\
**`Suggested for this kind of work.`**\
**`Suggested by the agent that leads.`**\
**`The agent that leads says: …`**\
**`Suggested, because it is another tool than the other fighter.`**

- *Means:* Pick the fighter on the left, then the one on the right. Each tool is offered with the model of your settings, or its own default, and with the models that one of its tiles has named. Two different tools are marked first. The same tool twice is allowed.
- *Do:* Choose one with the arrows and Enter.

**`Looking at your folder…`**\
**`A Showdown needs a git project, because each fighter works in a copy of its own: …`**

- *Means:* Each fighter works in a copy, and copies need git.
- *Do:* Run `git init` and commit, or open a git project.

**`Start the …?`**\
**`The job, word for word for both:`**\
**`Both get the same job, in the same words, from the same start.`**\
**`Each works in its own copy of your folder. Neither sees the other's work.`**\
**`Nothing is hidden or made prettier in the result.`**\
**`Only you pick the winner. Only the winner's work can go into your folder.`**\
**`This uses about double the usage, because both do the whole job.`**\
**`They take turns: the right one starts when the left one is done. With together = true under [showdown] in the settings, both work at once.`**\
**`Both work at once. With together = false under [showdown] in the settings, they take turns.`**\
**`Start both`**\
**`Each gets a copy of your folder as it is now, and the job.`**

- *Means:* The last look before both start. The rules under it never bend.
- *Do:* Read all of it, then choose Start both. Not now changes nothing.

**`In a Showdown each fighter works only in a copy of its own, so that neither one sees the other's work.`**

- *Means:* A fighter's copy could not be made, so it does not start.
- *Do:* The reason is in its tile. Put it right, and start a new Showdown.

## While they work

**`VS`**\
**`Same job. Same start. You decide.`**\
**`Rematch, round …. One more sentence for both: …`**\
**`Let them work`**

- *Means:* The screen at the start of each round, with both fighters and the job.
- *Do:* Enter closes it. They work on.

**`Showdown · Left · …`**\
**`Showdown: … · …`**\
**`waits for its turn`**\
**`waits for you to go on`**\
**`done, hidden until the other one is done`**

- *Means:* Where each fighter is. The tile, the last line and the bar in the desktop say the same.
- *Do:* Nothing. Answer the questions of a fighter as always.

**`Done. Its result stays hidden until the other one is done too, so it's fair.`**\
**`Waits for its turn. It gets the same job, word for word.`**\
**`Showdown: done, hidden until the other one is done`**\
**`Showdown: waits for its turn`**

- *Means:* The first one to finish is covered, so that you judge both at the same time. A question of its own is never covered.
- *Do:* Wait for the other one.

**`… is in the Showdown, so it gets only the same words as the other one. Pick a winner first, or a rematch with one more sentence.`**\
**`… did not get this, because a fighter in the Showdown gets only the same words as the other one.`**\
**`Not to …, in the Showdown`**

- *Means:* Your message did not go to a fighter, because both must get the same words. Your answers to its questions still go to it.
- *Do:* Keep the message for after the Showdown, or use it as the sentence of a rematch.

**`You stopped it.`**\
**`Its tile was closed.`**\
**`The job did not get to it.`**\
**`Its tool ended. …`**

- *Means:* Why a fighter stopped before it was done. The result says so as it is.
- *Do:* Take the other one, pick neither, or have a rematch.

## The result

**`Both are done. Look at the two, then pick.`**\
**`Counting what both did…`**\
**`Pick the winner of the Showdown`**\
**`Showdown: pick the winner`**\
**`…: pick the winner · … …`**

- *Means:* Both are done, failed or were stopped. The box shows them side by side.
- *Do:* Read both, then pick.

**`What it says it did:`**\
**`It said nothing about what it did.`**\
**`Files changed: …`**\
**`Lines: +… −…`**\
**`Its changes can't be read: …`**\
**`its copy is gone`**\
**`Tests passed: …`**\
**`Tests failed: …`**\
**`Tests: it ran none`**\
**`Tests: it ran …, and that does not tell how they ended`**

- *Means:* What each one did, counted in its copy: its own last words, the files and lines it changed, how long it took, and the last test command that it ran and how that ended, as its tool reported it. After a pipe or a semicolon nobody can tell from the outside how the tests went, and then the box says so. Border-line runs no tests itself, because that would run the agent's code without a yes.
- *Do:* Look at both before you pick.

**`The difference: …`**\
**`… did not finish.`**\
**`Only … ran tests.`**\
**`Only …'s tests passed.`**\
**`Neither changed a file.`**\
**`Only … changed files.`**\
**`Both did about the same amount of work. The difference is in what they wrote.`**

- *Means:* The plain facts that set the two apart. It never says which one is better: you pick.
- *Do:* Nothing.

**`Show all of …'s changes`**\
**`Back to the result`**

- *Means:* All that one fighter changed, line by line.
- *Do:* Read it, then go back to the result.

**`Left wins: …`**\
**`Right wins: …`**\
**`Its work goes through the box that puts work into your folder.`**\
**`Neither`**\
**`Nothing goes into your folder. Both copies stay until you close their tiles.`**\
**`Rematch`**\
**`You type one more sentence, and both get it, each in its own conversation and copy.`**\
**`… … brings this back.`**

- *Means:* What you can pick. One that failed or was stopped can't win.
- *Do:* Pick one. Not now leaves the box, and `Ctrl+]` `j` brings it back.

**`Type one more sentence for both, then press Enter. Esc takes it back.`**\
**`One more sentence for both, then Enter. Esc takes it back`**

- *Means:* For a rematch, both get this one sentence, one after the other as before.
- *Do:* Type it and press Enter.

**`Neither won. Both copies stay as they are.`**

- *Means:* The Showdown is over, and nothing went into your folder.
- *Do:* Close the two tiles with `Ctrl+]` `w` when you no longer need their copies.

**`that can't be picked now`**\
**`a rematch needs one more sentence from you`**

- *Means:* The Showdown has moved on since the box opened, or the sentence was empty.
- *Do:* `Ctrl+]` `j` shows where it is now.

## The winner

**`… wins this Showdown.`**\
**`Next comes the usual box that puts its work into your folder, with keep and undo as always. The other copy stays until that is done.`**\
**`Look at what goes into your folder`**\
**`…: … won · … … puts its work in`**

- *Means:* The winner's work goes through the usual box of `Ctrl+]` `k`.
- *Do:* Look at it and say yes. Not now leaves it, and `Ctrl+]` `j` opens the box again.

**`The Showdown is over, and … won.`**

- *Means:* The winner's work is in your folder. Next comes the usual box that closes the other tile. It says what its copy would lose.
- *Do:* Close it for good to delete its copy, or leave it open. `Ctrl+]` `x` on the winner takes its work back out, as always.

**`… is in the Showdown, so that has to wait until the Showdown is over.`**

- *Means:* This key would show a hidden result, give one fighter the other's work, or put work into your folder that has not won.
- *Do:* Pick a winner first, or end the Showdown with `Ctrl+]` `j`.

**`Back to the pick`**\
**`End the Showdown`**

- *Means:* The winner is picked, but its work is not in your folder yet.
- *Do:* Go back to pick the other one, neither or a rematch, or end it. Both copies stay as they are.

**`The copy of the winner is gone. Pick again.`**

- *Means:* Its tile was closed, so there is nothing to put into your folder.
- *Do:* Pick again in the box that follows.

## When it comes back

**`The Showdown is not over, so the copy for … was kept: …`**

- *Means:* You closed the window during a Showdown. Both copies stay, so that both fighters still have the same start.
- *Do:* Nothing. Opening the session again goes on with it.

**`The … came back`**\
**`Go on to the result`**\
**`One that was cut off goes on where it was. One whose turn has come gets the same job.`**

- *Means:* You closed the window during a Showdown. Nothing goes on by itself.
- *Do:* Choose Go on, or Not now and `Ctrl+]` `j` later.

**`… is paused · … …`**\
**`Show the fight`**\
**`See both results and pick`**\
**`Put the winner's work into your folder`**

- *Means:* Where the Showdown is, in the last line and in the list of modes.
- *Do:* `Ctrl+]` `j` goes on with it.

**`a fighter is damaged`**\
**`the fight does not fit together`**

- *Means:* Somebody changed the file of the session, so the Showdown in it can't be taken up. The two tiles and their copies are still there.
- *Do:* Look at the two tiles, and keep what you want with `Ctrl+]` `k`.
