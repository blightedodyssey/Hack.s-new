# Messages: Grill

What Border-line says while a plan is grilled: the agent that leads asks you hard questions about it, one at a time, until it has no holes left. Nothing is built before you say yes to the answer sheet. How it works: [chapter 10](10-modes.md#grill).

In each message, `…` stands for a name, a number or a reason that changes.

- [Starting](#starting)
- [A question](#a-question)
- [What you said](#what-you-said)
- [The list of holes](#the-list-of-holes)
- [The answer sheet](#the-answer-sheet)
- [Leaving, and coming back](#leaving-and-coming-back)

## Starting

**`Grill`**\
**`One agent asks you hard questions about your plan until it has no holes left. Nothing is built before that.`**

- *Means:* What the mode does, in the box after `Ctrl+]` `j`.
- *Do:* Choose it. It begins with the plan in your prompt.

**`Which plan?`**\
**`Say in your own words what you want to build. Messy is fine. If it is in a file of the project, name the file.`**\
**`What do you want to build?`**\
**`Go on`**

- *Means:* Your prompt was empty, so Grill has no plan yet.
- *Do:* Write it here, then choose Go on.

**`… can't grill a plan, because it can't be kept from writing.`**

- *Means:* Nothing may be built while the questions go on. Border-line can't hold this tool to that.
- *Do:* Use Claude Code or Codex in the built-in view to lead.

**`Threads are still at work. Let them finish first, or stop them.`**

- *Means:* Something is being built already.
- *Do:* Wait for it, or stop it.

**`Grill this plan?`**\
**`… asks you hard questions about it, one at a time, until it has no holes left. … What comes out is one answer sheet.`**\
**`At the end … reads the answer sheet once.`**\
**`At the end another conversation of … reads the answer sheet once, because no agent of another company is here.`**\
**`Nothing is built and no file changes before you say yes to the answer sheet.`**\
**`Your own answers stay as you said them, and no hole goes off the list without a trace.`**\
**`Light the grill`**

- *Means:* Who asks, who reads the result, and the rules, which never bend.
- *Do:* Choose Light the grill. Not now changes nothing, and your text stays in the prompt.

**`… wrote this down as your plan:`**\
**`Why it suggests Grill: …`**

- *Means:* You asked the agent that leads for Grill, so the words in the box are the agent's and not yours.
- *Do:* Read them. If they are not what you meant, choose Not now and write the plan yourself.

## A question

**`Hole …`**\
**`… The agent would take this one: …`**

- *Means:* A hole is a question where two answers would lead to different work. The agent's own choice is marked, with its reason.
- *Do:* Pick one, or type your own answer. Your words stay as you type them.

**`You pick`**\
**`its choice counts, and is marked as its own`**\
**`Not in this version`**\
**`Explain`**\
**`it says the same in simpler words, then asks again`**\
**`You should know this`**\
**`it looks it up, or drops it`**\
**`Stop here`**\
**`the answer sheet then says what is still open`**

- *Means:* These are under every question, apart from the agent's own choices.
- *Do:* Take one of them when no choice fits.

**`Two of your answers clash`**\
**`… Which one holds?`**\
**`your answer to hole …: …`**\
**`the agent's pick for hole …, which you left to it: …`**

- *Means:* Two things you said don't fit together. Both are shown.
- *Do:* Pick the one that holds. The other hole is open again. Or type what is right for both.

**`The agent stopped, and it is not done: …. Go on?`**\
**`… still open`**\
**`… of the seven things not settled`**\
**`two answers that clash`**\
**`what it is, in one sentence`**

- *Means:* The agent ended its turn without a question, and this is still missing.
- *Do:* Choose Go on, or type what you want to say. Stop here gives you the answer sheet as it is.

**`The fire is lit.`**\
**`Let me see what you have there.`**\
**`No code till it's cooked.`**\
**`Says who?`**\
**`Still raw in the middle.`**\
**`And if that fails too?`**\
**`Smells like a hole.`**\
**`Nice. Next one.`**\
**`Medium. Keep going.`**\
**`Let me taste that.`**\
**`That's cooked.`**

- *Means:* What the cook at the top of the tile says. These are Border-line's own words, never the agent's. "That's cooked." comes only when no hole is left.
- *Do:* Nothing.

**`… (Before, the answer was: …)`**

- *Means:* This hole had an answer, which was taken back. If you type a question instead of an answer, the agent explains and asks again.
- *Do:* Answer it.

**`It only reads, so it got a no to changing ….`**

- *Means:* The agent wanted to change a file while the plan is grilled. Border-line said no for you.
- *Do:* Nothing.

## What you said

**`Grill the plan that you wrote down for me.`**

- *Means:* The first message when the agent that leads wrote the plan down. It says so, because the plan is not in your words.
- *Do:* Nothing.

**`Hole …: I take choice ….`**\
**`Hole …: you pick. Your choice … counts, as yours.`**\
**`Hole …: not in this version.`**\
**`Hole …: explain it in simpler words, with an example. Then ask me again.`**\
**`Hole …: you should know this. Look it up, or drop it.`**\
**`My answer to hole … holds. Hole … is open again.`**\
**`Go on.`**\
**`Keep grilling. Look for holes that are still in it.`**\
**`I say yes to the answer sheet. Split it into work.`**\
**`A second agent is to read the answer sheet once more. If nothing is open, use done_asking.`**

- *Means:* Your answer, as a message to the agent. It stands in the conversation like anything else that you say.
- *Do:* Nothing.

## The list of holes

**`No holes left`**\
**`1 hole`**\
**`Looking for holes`**\
**`Not settled yet`**

- *Means:* How many holes are left, at the top of the list. The list stands beside the conversation, or in one line when the tile is narrow.
- *Do:* Nothing. `Not settled yet` means that no hole is open, but one of the seven things on the answer sheet is not said yet.

**`Hole …, …, was closed by …: …`**

- *Means:* The agent closed a hole without asking you, because your project answers it, it follows from an earlier answer, or it doesn't matter any more. The line says why.
- *Do:* If that is wrong, press `Ctrl+]` `j` and choose Answer a hole again.

**`The answer sheet was not read by a second agent.`**

- *Means:* The second reader could not start, failed or was stopped. The answer sheet says so too.
- *Do:* Go on without it, or choose to have it read once more on the answer sheet.

**`second read of the answer sheet`**\
**`… has read the answer sheet. It found ….`**

- *Means:* A second agent reads the answer sheet once and looks for holes that are still in it. You answer what it finds like every other hole.
- *Do:* Nothing.

## The answer sheet

**`The answer sheet is ready. …`**\
**`It is not finished: ….`**\
**`Look at it`**\
**`Keep grilling`**

- *Means:* The questions are over, because no hole is left or because you stopped them.
- *Do:* Look at it, or keep grilling. You can also type what is missing.

**`The answer sheet`**\
**`# Answer sheet`**\
**`Not finished: ….`**\
**`What it is`**\
**`The seven things`**\
**`Who it's for`**\
**`What it does`**\
**`What it does not do`**\
**`What could be lost or broken`**\
**`What happens when something goes wrong`**\
**`What it costs or needs`**\
**`How we know it's done`**\
**`Doesn't matter here: …`**\
**`Not settled.`**

- *Means:* The page that comes out of it. It always has the same parts in the same order.
- *Do:* Read all of it.

**`- Decision …. …`**\
**`My decisions`**\
**`The agent's own picks`**\
**`The project says so: …`**\
**`Still open`**

- *Means:* Every hole, with its number. What you said is in your words. What the agent picked or looked up stands apart, with its reason.
- *Do:* Look at the agent's own picks most of all.

**`Second reader`**\
**`Not read by a second agent.`**\
**`Read by …. It found ….`**\
**`Read by …, the same tool that asked, in a fresh conversation. It found ….`**

- *Means:* Who looked over it, and how many more holes that one found.
- *Do:* Nothing.

**`Yes, give it to … to split into work`**\
**`It still asks you before any of it begins.`**\
**`Save it as a file in your project`**\
**`Have a second agent read it once more`**\
**`It uses more of your plan.`**

- *Means:* What can become of the answer sheet. Your yes ends Grill, and the agent that leads plans the work with it.
- *Do:* Pick one. Not now leaves everything as it is.

**`Put … into …?`**\
**`Put 1 file there`**\
**`It is not committed.`**\
**`The answer sheet is in ….`**\
**`The answer sheet could not be saved: …`**

- *Means:* The answer sheet goes into your folder as a new file. A file that is there already is never replaced.
- *Do:* Look at it, then choose Put 1 file there. If it could not be saved, the reason follows.

## Leaving, and coming back

**`Stop the questions`**\
**`You get the answer sheet, and it says what is still open.`**

- *Means:* In the box after `Ctrl+]` `j`, the same as Stop here under a question.
- *Do:* Choose it when you have had enough.

**`Answer a hole again`**\
**`Also one that the agent closed itself.`**\
**`Which hole?`**\
**`It is open again then, and you are asked about it once more.`**\
**`I want to answer hole … again. Ask me about it now.`**

- *Means:* You can take back an answer, or open what the agent closed. The agent is told, and asks you again.
- *Do:* Pick the hole.

**`Go back to the answer sheet`**

- *Means:* You gave the answer sheet on, but the message has not gone out yet.
- *Do:* Choose it to change your mind, or send the message again.

**`The answer sheet, as you gave it on`**\
**`Go on with this plan`**\
**`You can keep grilling it, or give it on once more. A new plan in the prompt takes its place.`**

- *Means:* "Go on with Grill" shows the answer sheet of a plan that you have given on already.
- *Do:* Read it, or save it as a file. Go on with this plan has it grilled again.

**`The answer sheet of the plan before this one is gone then, unless you saved it.`**

- *Means:* The start box says this when an earlier plan is still kept.
- *Do:* Choose Not now if you still need that answer sheet. "Go on with Grill" with an empty prompt shows it.

**`Grill needs … in the built-in view.`**

- *Means:* The agent that leads is in its own CLI, where Border-line can't ask you anything.
- *Do:* Change back with `Ctrl+]` `v`.

**`End Grill`**\
**`The list of holes, your answers and the answer sheet are gone then. The conversation stays.`**\
**`The answer sheet is gone then, unless you saved it.`**\
**`The grill is out. Nothing was built.`**

- *Means:* The list of holes and your answers are gone. The conversation stays.
- *Do:* To keep what you have, stop the questions first and save the answer sheet. To come back later, pause Grill instead.

**`Nothing goes into your folder from here as long as the plan is grilled.`**

- *Means:* `Ctrl+]` `k` does nothing in this tile for now.
- *Do:* Say yes to the answer sheet first, or end Grill.

**`… only reads the answer sheet, so it asks first.`**\
**`… asks first and stays in the built-in view as long as the plan is grilled.`**

- *Means:* This tile can't work in auto or in its own CLI for now, because nothing could stop it from building there.
- *Do:* Nothing. If it was in auto, it goes back to that afterwards.

**`What the mode … was at is gone: …`**\
**`what was saved of it doesn't fit together`**

- *Means:* What the session remembered of the plan can't be used. The conversation is still there.
- *Do:* Start Grill again.
