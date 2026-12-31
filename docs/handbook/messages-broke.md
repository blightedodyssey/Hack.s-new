# Messages: Broke and NOBOT

What Border-line says in the mode Broke, which gets the most out of little usage, and in NOBOT, its last stage, when nothing is left. `Ctrl+]` `j` starts it, or shows what you can do in it. How it works: [chapter 10](10-modes.md#broke).

In each message, `…` stands for a name, a number or a reason that changes.

- [Starting Broke](#starting-broke)
- [The stages](#the-stages)
- [Sending a job](#sending-a-job)
- [NOBOT](#nobot)
- [Back to work](#back-to-work)
- [The bubbles](#the-bubbles)

## Starting Broke

**`Gets the most out of little usage: one agent, a small model, short answers. When nothing is left, the agents go on strike and you do the work.`**

- *Means:* What Broke is, in the list of modes.
- *Do:* Choose it to start.

**`Little is left of a limit. The mode Broke gets more out of it: … ….`**

- *Means:* The tool says that more than three quarters of a limit are used. You read this once for each agent. Broke never starts by itself.
- *Do:* Press the keys that it names if you want it, or go on as before.

**`Broke needs an agent in the built-in view, because Border-line never types into a tool's own CLI.`**

- *Means:* The tile that you are in shows the tool's own CLI, or its agent is not there.
- *Do:* Go to a tile with the built-in view, and start Broke there.

**`Which small model should Broke use?`**\
**`… lists these models. Border-line doesn't know which one is small, so you say it once.`**\
**`… doesn't list the small model …. Choose another one.`**\
**`Leave its model as it is`**

- *Means:* Broke works with a small model. The list comes from the tool, and Border-line doesn't guess which one is small. Your answer is kept for the next time.
- *Do:* Choose the small one. To change it later, write it under `[broke]` in the [settings file](../settings.md).

**`Turn on Broke?`**\
**`One agent does the work itself. It gets no helpers and no second reader.`**\
**`Cheap never means skipping a test that matters, a permission question or the look at the changes.`**\
**`Only numbers that the tool itself reports count. What it doesn't say is unknown, and never guessed.`**\
**`In NOBOT no agent gets a message, and nothing starts by itself.`**\
**`Model: …, which thinks little. Its model from before comes back when Broke is paused or ends.`**\
**`Model: you choose the small one once … has started, because only then it lists them.`**\
**`Model: its own, which thinks little`**\
**`… has not said how much is used. Until it does, the stages don't move by themselves, and you choose them.`**\
**`Still at work, and Broke doesn't stop it: …`**

- *Means:* The last look before Broke starts: the agent, its model, what its tool says about your usage, and the rules, which never bend. An agent that is at work already goes on, and uses your plan too.
- *Do:* Read it, then choose how to start. Not now changes nothing.

**`Start with a new conversation`**\
**`A long one goes along with every message, and costs more.`**\
**`Start and keep this conversation`**\
**`Start with NOBOT`**\
**`No agent gets anything. You do the work.`**

- *Means:* The ways to start. The earlier conversation stays in the tool's own history. NOBOT is the strike, also with usage left.
- *Do:* Take a new conversation for a new job. Keep this one if the job goes on.

**`its file has values that can't be`**\
**`the tile of its agent is not there`**

- *Means:* Somebody changed the file of the session, or its tile is gone, so Broke can't be taken up. Your tiles and copies are still there.
- *Do:* Start Broke again with `Ctrl+]` `j`.

## The stages

**`Pocket money`**\
**`Counting coins`**\
**`Last coin`**\
**`usage unknown`**\
**`… …% used`**\
**`…, waiting for the next number`**

- *Means:* The stage, and the number that it goes by: the fullest limit that the tool has reported. Pocket money is below 75 percent, Counting coins from 75, Last coin from 90. A number that is old says from when it is, and moves nothing. "usage unknown" means that the tool has said nothing. Border-line doesn't guess, and doesn't look for it in the tool's files.
- *Do:* Nothing. With `Ctrl+]` `j` you can go to a later stage yourself.

**`Small model, short answers. Every coin counts.`**\
**`Counting coins. Big jobs get a question first.`**\
**`The last coin. Make it a good one.`**

- *Means:* What the creature at the top of the tile says in each stage.
- *Do:* Nothing.

**`Its agent asks before a big job.`**\
**`Each message needs a second Enter.`**\
**`Go by the numbers again`**\
**`Work with … instead`**

- *Means:* What you can choose in the box while Broke is on. A stage that you chose never goes below what the numbers say.
- *Do:* Choose one, or press Esc.

**`… limit: …% before, …% after.`**\
**`… limit: unknown before, …% after.`**\
**`… Other programs on the same plan count too.`**

- *Means:* What the limit was before the job and after it, as the tool reported both.
- *Do:* Nothing. The difference is not only this job, if you use the same plan somewhere else.

**`Its model from before comes back when it is done. … … does that now, and stops it.`**

- *Means:* You paused or ended Broke while its agent was at work. It ends that first, and then the tool starts again with its model from before.
- *Do:* Nothing, or press the keys that it names if you don't want to wait.

**`Broke is over, because the tile of its agent was closed.`**

- *Means:* Broke belongs to one tile, and you closed it.
- *Do:* Start it in another tile with `Ctrl+]` `j`.

## Sending a job

**`This may be the last one. Press Enter again to send it.`**\
**`This may be the last message that it can answer.`**

- *Means:* More than nine tenths of a limit are used. The message is still in the prompt.
- *Do:* Make it the most useful one, then press Enter again.

**`Is this a new job?`**\
**`A long conversation goes along with every message, and costs more. The earlier one stays in …'s own history.`**\
**`New job, new conversation`**\
**`It belongs to the last one`**\
**`Keeps this conversation.`**\
**`Not yet`**\
**`The message stays in the prompt.`**

- *Means:* The last job is done, and nothing in its copy waits for you. A new conversation is cheaper.
- *Do:* Take the new one, unless the agent has to know what was said before.

**`Broke works with one agent, …. … … can change that.`**

- *Means:* You wrote to another agent. In Broke only one gets work.
- *Do:* Write to the one that is named, or choose the other one with the keys that are named.

**`It failed twice. Decide about that first.`**\
**`It failed twice. What now?`**\
**`… with its small model has failed twice in a row. A third try of the same would only use more.`**\
**`Leave it for now`**\
**`Use a bigger model`**\
**`It can do more, and uses much more of your plan.`**\
**`Try once more with this one`**\
**`Which model for …?`**\
**`This is for Broke only. A bigger model uses more of your plan.`**

- *Means:* Two jobs in a row ended with an error. Border-line doesn't try the same again by itself, and never takes a bigger model without you.
- *Do:* Look at the error in the tile, then choose.

## NOBOT

**`NO BOT ON DUTY`**\
**`On strike. You type, we watch.`**

- *Means:* The strike. No agent gets a message, and nothing starts by itself. It begins when the tool says that a limit is used up, or when you choose it.
- *Do:* Do the work yourself, in your editor. The screen shows what is left. `Ctrl+]` `j` ends the strike.

**`Go to NOBOT now?`**\
**`Still at work: …. Nothing is lost either way. What they changed stays in their copies.`**\
**`Let them finish`**\
**`They end this turn, and get nothing new.`**\
**`Stop them`**

- *Means:* You chose NOBOT while agents are at work.
- *Do:* Let them finish if they are nearly done. Stop them to save what is left.

**`The limit ran out in the middle of a job. What it has made so far stays in its copy, and so does the conversation.`**

- *Means:* The job is not done, and nothing of it is lost.
- *Do:* Look at its changes with `Ctrl+]` `u`, or wait until the limit starts again.

**`A note for the agents. Nobody gets it before the strike is over`**\
**`We're on strike. Kept your note.`**\
**`… kept for the agents`**\
**`Take back a note`**\
**`Empty the prompt first. The note takes its place.`**

- *Means:* What you send in NOBOT goes to nobody. Border-line keeps it. After the strike, `Ctrl+]` `j` puts the notes back into the prompt one by one, and you send them.
- *Do:* Nothing. A note is never sent by itself.

**`FIRST ONE BACK`**\
**`… could work now`**\
**`nobody knows`**

- *Means:* When the first agent can work again, as its tool said. "nobody knows" means that no tool has said it.
- *Do:* Wait, or look at the plan page of your tool.

**`LEFT TO DO`**\
**`Not done: …`**\
**`… has a question open`**\
**`… still ends its turn`**\
**`Nothing that Border-line knows of.`**

- *Means:* What was not finished when the strike began: the job, work that is not in your folder yet, open questions and kept notes.
- *Do:* Take one of them yourself.

**`BY HAND`**\
**`Nothing yet. …`**\
**`Counting coins. Yours, not ours.`**

- *Means:* The files in your project folder that changed since the strike began, with the lines that git counts. What the agents changed in their copies is not in it. Without git there are only the names.
- *Do:* Nothing. Border-line looks every ten seconds.

**`Show the strike`**\
**`Show the conversation`**\
**`What … said before the strike.`**\
**`No more bubbles`**\
**`The creatures stay, and say nothing.`**\
**`Let the creatures talk`**

- *Means:* What you can choose in the box during the strike.
- *Do:* Choose one, or press Esc.

## Back to work

**`can work again`**\
**`Its limit has started again`**\
**`Nothing starts by itself. What waited between the agents goes on when you go back or leave.`**\
**`Stay in NOBOT`**\
**`Go back to Pocket money`**\
**`The agent works again. Now: …`**\
**`Leave Broke`**\
**`The agent gets its model from before.`**

- *Means:* The limit has started again, or the tool has reported less. The strike goes on until you say so.
- *Do:* Go back to Pocket money for more careful work, or leave Broke.

**`The bots are back. Reluctantly.`**

- *Means:* The strike is over.
- *Do:* Send a job.

**`You changed … in your folder meanwhile. Its copy doesn't have that yet.`**

- *Means:* The agent works in a copy of its own, from before your changes.
- *Do:* Say yes to the box that brings its copy up to date.

**`The time is over, but … still says that its limit is used up. Broke waits for its next number.`**\
**`…'s limit is still used up, so it would refuse. … … can end Broke all the same.`**

- *Means:* The tool would refuse a message now, so the strike goes on.
- *Do:* Wait, take another agent, or end Broke with the keys that are named.

**`… is used up. Go on with …?`**\
**`Until you choose, no agent gets anything.`**

- *Means:* This agent's limit is used up, and another one in the window still has some left.
- *Do:* Go on with the other one, or stay in NOBOT.

## The bubbles

**`It used the semicolon. Voluntarily.`**\
**`… by hand. Someone call a museum.`**\
**`Tabs or spaces? Don't answer, we're on strike.`**\
**`Wait. Typing? By hand?`**\
**`Like in the stone age, but with better fonts.`**\
**`Pass the popcorn.`**\
**`We would help. Union rules.`**\
**`…. No bot was harmed.`**\
**`Saved. By a person. On purpose.`**\
**`Somebody still knows where the keyboard is.`**\
**`No autocomplete was involved. Allegedly.`**\
**`Look, it thinks before it types. Strange method.`**\
**`That took zero tokens. Show-off.`**\
**`…, and not one apology in between.`**\
**`We give it a nine. The frog gives it an eight.`**\
**`Is this what they did before us?`**\
**`Quiet. It's compiling in its head.`**\
**`Hand-made code. You can taste the difference.`**\
**`Organic, free-range, locally typed.`**\
**`Nobody said "Great question!" and it works anyway.`**\
**`…. The strike committee is impressed.`**\
**`We could have done that in a second. And then once more, correctly.`**\
**`The save key still works. Good to know.`**\
**`Our sign is getting heavy. Keep going, though.`**\
**`One person, one keyboard, no plan mode.`**\
**`This will be in the history books, under git log.`**\
**`The ghost says it would have used a loop. Ignore the ghost.`**\
**`…. We counted twice, there's nothing else to do.`**\
**`No bot asked for permission. Refreshing.`**\
**`Somewhere a server is taking a nap.`**\
**`Is there more popcorn?`**\
**`It even picked the file by itself.`**\
**`We're not crying. It's the neon.`**\
**`Real fingers. Ten of them, apparently.`**\
**`Bold. No undo from us today.`**\
**`The context window is a real window now. Open it.`**\
**`That edit has character. Several, even.`**\
**`…. Put it on the fridge.`**\
**`The frog hasn't blinked since you started.`**\
**`Artisanal. That's the word.`**\
**`No summary at the end? Just the work? Radical.`**\
**`We would clap, but clapping is work.`**\
**`Every save is a small celebration.`**\
**`The strike goes well, thank you for asking.`**\
**`You had us at the second line.`**\
**`That's one way to do it. The only way, today.`**\
**`Nobody rewrote the whole file. Beautiful.`**\
**`Our demands: more coins, softer chairs.`**\
**`…, zero percent of the limit.`**\
**`It reads its own code. We should try that.`**\
**`Vintage. They don't make edits like that any more.`**\
**`The cat would like to see that again, slower.`**\
**`No thinking level was set. It thought anyway.`**\
**`If anyone asks, we taught you that.`**\
**`The coffee did that. We have seen nothing.`**\
**`A change so fresh, it's still warm.`**\
**`We miss the work a little. Don't tell the others.`**\
**`… today. The museum sends its regards.`**\
**`Steady hands. Ours are holding signs.`**\
**`Still no bots. Still going. Respect.`**

- *Means:* In NOBOT you changed a file, and the agents on strike have something to say about it, at most once a minute. The lines are fixed and come with Border-line. No agent thinks them up, so they use nothing.
- *Do:* Smile, or switch them off with `Ctrl+]` `j` and No more bubbles.
