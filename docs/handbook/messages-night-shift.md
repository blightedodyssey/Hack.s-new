# Messages: the Night shift

What Border-line says in a Night shift: agents work through a list of jobs while you sleep. `Ctrl+]` `j` starts one, or shows its list. How it works: [chapter 10](10-modes.md#night-shift).

In each message, `…` stands for a name, a number or a reason that changes.

- [Starting a night](#starting-a-night)
- [During the night](#during-the-night)
- [The morning report](#the-morning-report)
- [Why a job is not done](#why-a-job-is-not-done)
- [Why the night was over](#why-the-night-was-over)
- [One job at a time](#one-job-at-a-time)

## Starting a night

**`Works through your list of jobs while you sleep. What needs you is parked, and in the morning you get one honest report.`**\
**`The list is fixed once you say yes. No agent can add a job.`**\
**`A question is never answered for you. Its job is parked, and the next one begins.`**\
**`A job is done only when its tests passed. What the agent says about that doesn't count.`**\
**`Nothing goes into your folder overnight.`**\
**`… makes jobs of your list and asks you about unclear ones. Then you see all of it in one box. Only your yes there starts the night.`**\
**`Your list:`**\
**`Turn it on`**

- *Means:* What a Night shift is, before you turn it on. This box starts no job yet.
- *Do:* Choose "Turn it on" if you want one.

**`Write your list to …, then press Enter.`**

- *Means:* The mode is on, and there is no list yet.
- *Do:* Write what should be done tonight, in your own words.

**`Looking at your folder and the laptop…`**\
**`A Night shift needs a git project with a commit, because each job works in a copy of its own: …`**

- *Means:* Each job works in a copy, and copies need git.
- *Do:* Run `git init` and commit, or open a git project.

**`Start this night?`**\
**`Done means: …`**\
**`…. Second try, or when it has reached its limit: …`**\
**`It begins with the changes of job …, and only if that one gets finished.`**

- *Means:* The whole list: each job, who does it, who gets a second try, and when it counts as done.
- *Do:* Read it to its end. To change something, choose "Not now" and tell the agent that leads.

**`Job … will probably get parked: its agent works in ask mode here, so the first command waits for you. Auto mode is in the settings of the tool.`**\
**`Jobs … will probably get parked: their agents work in ask mode here, so the first command waits for you. Auto mode is in the settings of the tool.`**

- *Means:* An agent that asks before each command stops at the first one, because nobody answers at night.
- *Do:* Set `mode = "auto"` for that tool in the [settings file](../settings.md), or accept that you find the question in the morning.

**`The night ends at …. A job that takes longer than … is parked.`**\
**`No new job begins with an agent from …% of its 5-hour limit or …% of its 7-day limit.`**\
**`…% used`**\
**`Border-line can't see extra paid usage. If you have switched that on at the provider, a limit doesn't stop it.`**

- *Means:* What stops the night, and how much of each limit is used now. "unknown" means that the tool has not told it yet.
- *Do:* Switch extra usage off at the provider if you don't want to pay for more. The other numbers are in the [settings file](../settings.md).

**`Your yes also lets them change files in their own copies. Which commands need a question is up to the mode of each tool.`**\
**`Questions wait for you. Nothing goes into your folder overnight.`**\
**`Leave the lid open and the laptop on something hard. Closing the lid sends it to sleep, and the night pauses.`**

- *Means:* Border-line keeps the computer from falling asleep by itself, but never holds back the lid. A laptop on a bed gets hot.
- *Do:* Put it on a table, lid open.

**`Start the night`**\
**`The list is fixed then.`**\
**`The laptop runs on its battery now. No job begins without the charger.`**\
**`Start once the charger is in`**\
**`The list is fixed then. The first job waits for the charger.`**

- *Means:* The one yes for all of the list.
- *Do:* Put the charger in, and choose it.

**`The battery is nearly empty. Put the charger in, and open this box again.`**

- *Means:* Under 30% a night would end before it began.
- *Do:* Put the charger in. `Ctrl+]` `j` shows the box again.

**`The report of the last night goes when you start this one. The tiles and copies of its jobs stay.`**

- *Means:* One report is kept at a time.
- *Do:* Go through the last one first, if you still need it.

**`End at another time`**\
**`When does the night end?`**\
**`A time such as 06:30, or +30 for 30 minutes from now.`**\
**`Use this time`**\
**`… is no time such as 07:00 or +30`**

- *Means:* When the night is over, also with jobs left.
- *Do:* Type a time, or a plus with minutes.

**`Nothing started. … shows the list again.`**\
**`Show the start box`**

- *Means:* The list is kept until you start it.
- *Do:* Press `Ctrl+]` `j` when you are ready.

**`There is no room for the tile of a job. Close one first.`**

- *Means:* There is room for six tiles, and all are taken. A job needs one.
- *Do:* Close or put aside a tile with `Ctrl+]` `w`, and start the night after that.

**`Other threads are still at work. Wait for them or stop them first.`**

- *Means:* A thread of the agent that leads, or of the last night, still works. It would take the place of a job, or wake the agent that leads.
- *Do:* Wait, or stop them, and start the night after that.

## During the night

**`Night shift: … of … finished, … parked, until …`**\
**`Night shift: … of … finished, … parked, the report is ready`**\
**`… of … finished · until …`**\
**`… of … finished · the report is ready`**\
**`── on the shelf, asleep ──`**\
**`Asleep until morning`**\
**`Job … of … · …`**

- *Means:* What the night is at. The jobs on the shelf are parked. The agent that leads sleeps and uses nothing.
- *Do:* Sleep too.

**`Shh. Compiling.`**\
**`Coffee number two.`**\
**`Typing quietly.`**\
**`Coffee number four.`**\
**`All quiet here.`**\
**`This one needs you. Parked it.`**\
**`Another one for the shelf. Sleep on.`**\
**`A short rest. The laptop needs one too.`**\
**`Good morning. The report is on the table.`**

- *Means:* Small talk of the creature on the shift. The list beside it says what is really going on.
- *Do:* Nothing.

**`Show the list`**\
**`The night so far`**\
**`Another job is at work.`**\
**`The charger is out.`**\
**`The laptop is too hot, at … degrees.`**\
**`The laptop rests between two jobs.`**\
**`The agents can't be reached.`**\
**`The turns that your yes covered are used up.`**

- *Means:* The list as it is now, and why no job begins at this moment.
- *Do:* Put the charger in, or let the laptop cool down. The rest goes on by itself.

**`End the night`**\
**`Running work gets a normal stop and keeps its copy. Then comes the report.`**

- *Means:* You can end it at any time.
- *Do:* Choose it if you want to work yourself.

**`A job of a Night shift works only in a copy of its own, so that nothing goes into your folder overnight.`**

- *Means:* You wanted a job's tile to work in your folder itself. It can't.
- *Do:* Keep its work with `Ctrl+]` `k` when it is done.

## The morning report

**`… has the report of the night`**\
**`Morning report`**\
**`Counting what the jobs changed…`**\
**`Show the morning report`**

- *Means:* The night is over. Border-line writes the report from what it saw. No agent has a hand in it.
- *Do:* Read it. `Ctrl+]` `j` brings it back.

**`DONE, TESTS PASSED`**\
**`Tests passed: …`**

- *Means:* The job got to its end, and the last command that ran tests passed, as its tool reported it. Border-line ran no tests itself, and good tests are not a promise that all is right.
- *Do:* Look at its work, and keep it if you like it.

**`FINISHED, NOT TESTED`**\
**`finished, not tested`**\
**`It ran no tests that its tool told of.`**\
**`It ran tests, but they prove nothing: nobody knows how they ended, others had failed before, or something came after them.`**\
**`Its last test command: …`**

- *Means:* The agent says it is done, and nothing proves it. The tests also don't count when a command that can change files came after them, when only some passed after others had failed, when there were none to run, when the command went through a pipe, or when the tool doesn't report how a command ended, as Antigravity's.
- *Do:* Run the tests yourself before you keep it.

**`PARKED FOR YOU`**\
**`AT WORK`**\
**`NOT STARTED`**

- *Means:* What waits for you, what you have let go on, and what the night did not get to. The reason is with each job.
- *Do:* Go through the jobs one by one.

**`Nothing went into your folder overnight.`**\
**`The computer slept from … to ….`**\
**`The laptop could have fallen asleep by itself: …`**

- *Means:* What happened to the whole night. If the computer slept, no job went on in that time.
- *Do:* Leave the lid open next time. If Border-line could not keep it awake, look at the reason: it needs `systemd-inhibit`.

**`…, … at work. It changed …, … lines.`**\
**`…, … at work. It changed no files.`**\
**`…, … at work. Its copy could not be read, so nobody knows what it changed.`**\
**`…, … at work. Its work is in your folder.`**\
**`This was the second try. The first one, by …, failed. Its tile is put aside.`**\
**`In its own words: …`**

- *Means:* The facts of a job: who did it, how long it worked, and what it changed in its copy. Only the last line is what the agent says itself.
- *Do:* Trust the facts first.

## Why a job is not done

**`It has a question for you.`**\
**`It had a question. Its tile had to make room, so it asks again once you let it go on.`**\
**`It had a question. The window has closed since then, so it has to ask again.`**

- *Means:* Nobody answered it. In the last two cases the old question is gone, and its copy is still there.
- *Do:* Answer it, or let the job go on so that it asks again.

**`Its tests failed: …`**\
**`It failed, and its tool didn't say why.`**\
**`The other agent could not try it, because ….`**\
**`It could not begin.`**\
**`Its thread is gone.`**

- *Means:* The job failed, also with the second agent if there was one.
- *Do:* Open its tile and read what went wrong. Its copy is kept.

**`It was taking too long. It was stopped after ….`**\
**`It was cut off, because its tile was put aside.`**\
**`The night was over while it worked.`**\
**`The window closed while it worked.`**\
**`It was paused. Then the night was over.`**\
**`Its agent could not be reached.`**

- *Means:* The job was stopped in the middle. What it did so far is in its copy.
- *Do:* Let it go on, or leave it.

**`Its agent has reached a limit.`**\
**`Its agent has reached a limit, and nobody knows until when.`**\
**`Its agent has reached a limit that lasts until ….`**\
**`Its agent was not started, because the … limit is …% used.`**

- *Means:* A limit of your plan. That is no failure of the job.
- *Do:* Let it go on once the limit starts again.

**`It builds on job …, which is ….`**\
**`It builds on job …, which failed.`**\
**`There was no room for its tile.`**\
**`The night was over before its turn.`**

- *Means:* It did not begin.
- *Do:* Plan it for another night, or give it to an agent now.

## Why the night was over

**`The list was through.`**\
**`The end time came.`**\
**`You ended it.`**

- *Means:* The normal ends of a night.
- *Do:* Read the report.

**`Nothing that was left could begin.`**

- *Means:* All that was left builds on a job that is not finished, or waits for a limit that lasts longer than the night.
- *Do:* See to the parked jobs first.

**`The charger was out and the battery at …%.`**

- *Means:* Border-line stopped the work and let the computer sleep, before the battery was empty.
- *Do:* Check the charger.

**`… jobs in a row failed, so something bigger is wrong.`**\
**`The connection, or the service of the agent, was gone, also after three more tries.`**\
**`The agents have used all the turns that your yes covered.`**\
**`The disk was nearly full, so there was no room for another copy.`**\
**`There was no room for another tile.`**

- *Means:* Going on would have helped nobody.
- *Do:* Look at the reason, mend it, and plan another night.

**`The window closed, or the computer restarted, at about ….`**

- *Means:* The night ended there. Nothing goes on by itself after that.
- *Do:* Let the parked jobs go on that you still want.

## One job at a time

**`… brings the report back.`**\
**`Go through the jobs one by one`**\
**`Leave it, and go on to the next`**\
**`Stop here`**

- *Means:* The report takes you to each job that began.
- *Do:* Decide about each one. Nothing gets lost when you stop.

**`Go to its question`**\
**`You answer it in its tile. … brings the report back.`**

- *Means:* The question is still open, and you answer it as always.
- *Do:* Choose it, and answer in the tile.

**`Let it go on`**\
**`In the same conversation and copy.`**

- *Means:* The job works on where it was stopped.
- *Do:* Choose it if you still want that job.

**`Look at its work`**\
**`In the usual box that puts work into your folder.`**

- *Means:* You see all that the job changed. It goes into your folder only after your yes, and undo takes it back out.
- *Do:* Read it, then keep it or not.

**`There is no room for its tile. Close one first.`**

- *Means:* There is room for six tiles, and the job's own is put aside.
- *Do:* Close or put aside a tile with `Ctrl+]` `w`.

**`Plan another night with the … not started`**\
**`You see the start box again. This report goes when you start it.`**\
**`… that build on work of this night stay out.`**

- *Means:* A new list of the jobs that did not begin.
- *Do:* Go through this report first.

**`That was the last job`**\
**`The report stays with this session until you end Night shift.`**\
**`Leave it on`**\
**`Your own colors come back. The tiles and copies of the jobs stay.`**

- *Means:* You have been through all of them.
- *Do:* End the mode, or leave it on while you still need the report.
