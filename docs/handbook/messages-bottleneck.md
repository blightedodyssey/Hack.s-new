# Messages: Bottleneck

What you can see while the mode Bottleneck is on. How it goes: [chapter 10](10-modes.md#bottleneck-only-the-one-thing-that-holds-it-up). The box for a single check is on the page of [the window](messages-window.md#checks-that-border-line-runs-itself).

## Set a goal

**`Say your goal. Only the one thing that holds it up is worked on, and Border-line measures before and after. All else waits on a list.`**

- *Means:* What the mode does, in the list of modes.
- *Do:* Choose it to begin.

**`What is the goal?`**\
**`One sentence, such as: the app opens in under a second. Or: a friend can install this.`**\
**`The goal`**\
**`That is too long for a goal. One sentence is enough.`**

- *Means:* The mode asks for your goal. If you had one in this project before, it is there already.
- *Do:* Write it in one sentence. Esc begins nothing.

**`Work on one bottleneck at a time?`**\
**`Your goal:`**\
**`The agent that leads wrote this goal for you:`**\
**`1. The agent that leads says how to measure it. You say yes, and Border-line measures how it is now.`**\
**`2. One agent looks for what holds it up. You say which one it is.`**\
**`3. Only that is worked on. All else goes on the list of what is not now.`**\
**`4. Border-line measures again. If it didn't move, the work isn't kept.`**\
**`On the list from last time: ….`**\
**`Who looks: …`**\
**`It is told, with what was measured:`**\
**`Nothing goes into your folder before you have seen what it did to the goal.`**\
**`Find what holds it up`**

- *Means:* The start box: your goal, how it goes, who looks for the bottleneck and what that agent is told. The agent that leads may have written the goal for you.
- *Do:* Read it, then start. Nothing is changed by looking.

**`Bottleneck needs copies of your project. They are off in your settings file.`**\
**`Bottleneck needs a git project, because all work is done in copies: ….`**

- *Means:* All work is done in copies, so that nothing half done is in your folder.
- *Do:* Set `worktrees = true` in the settings file, or run `git init` and commit your files.

**`The goal and the list could not be saved for this project: …`**

- *Means:* Your goal and the list are kept for this project, outside of your folder. Writing that file failed.
- *Do:* Look whether the disk is full. Until then, the goal and the list are only in this window's session.

## Measure it

**`Measure the goal like this?`**\
**`This is how it is measured from now on, before and after each change: …`**

- *Means:* The agent that leads suggests how to measure your goal. Border-line runs these commands itself. The same commands measure it before and after each change.
- *Do:* Read them, then say yes or no. After a no, the agent suggests another way.

**`how long the first command takes, the middle one of …. The goal is …. It waits until no agent works, because that would slow it down.`**\
**`the number in the last line that the first command prints, the middle one of …. The goal is ….`**\
**`whether the first command passes.`**\
**`how many of these steps pass:`**\
**`The last command runs the project's tests. If they passed before and fail after, the work is not good, whatever the number says.`**

- *Means:* What exactly is measured. A time or a number is measured several times, and the middle one counts.
- *Do:* `measure_runs` in the settings file changes how often.

**`Measure again, in the same way?`**\
**`The work is in the copy of the agent that leads. These are the commands from before.`**

- *Means:* The work is done, and it is measured in the same way as before it.
- *Do:* Say yes to have it measured. After a no you can still say what happens to the work.

**`Is it better now?`**\
**`The goal: … Look at this: … The work is in this folder: …`**\
**`No command can measure this, so your answer is the result.`**

- *Means:* No command can measure this goal, so you say whether it is better.
- *Do:* Open what the box says, look, and answer.

**`not measured`**\
**`better, you said`**\
**`not better, you said`**\
**`you look, and say whether it is better.`**\
**`you say it`**\
**`… or less`**\
**`… or more`**\
**`the middle of … runs, which differ by …`**\
**`… of … steps`**

- *Means:* The result of a measurement, or the goal, in a few words. The runs always differ a little. A change that is smaller than that is no change.
- *Do:* Nothing.

**`Files in the copy of the agent that leads are not in your folder. Take them out?`**\
**`They would be measured too: … To keep them, pause the mode and put them into your folder first.`**\
**`the mode is paused, and they stay`**\
**`Take them out`**\
**`only out of that copy`**

- *Means:* Before each round, Border-line gives the copy where it measures the files of your folder. So it also counts what you did there yourself. This copy has files that your folder doesn't have.
- *Do:* Take them out, or pause the mode and put them into your folder first with `Ctrl+]` `k`.

**`The copy of the agent that leads can't be made like your folder. Try again?`**\
**`Try again`**\
**`nothing has changed`**

- *Means:* That did not work. The box says why.
- *Do:* Mend what it says, then try again.

## The one bottleneck

**`Who looks for the bottleneck now?`**\
**`The one who looks for the bottleneck did not get to its end.`**\
**`Nobody can look for the bottleneck now: …`**\
**`Have another one look`**\
**`it changes nothing`**

- *Means:* The agent that looks was stopped, failed, or its tile is gone.
- *Do:* Let another one look, or pause the mode.

**`This holds up the rest: …. Work on it, and only on it?`**\
**`Two look equally bad. Which one first?`**\
**`What is behind it: …`**\
**`First without building something new: …`**\
**`all else waits`**\
**`waits, unless you pick it. …`**\
**`None of these`**\
**`it looks again. Or write what is missing`**

- *Means:* The agent that leads names what holds up your goal. The reason is there, and what Border-line has seen behind it.
- *Do:* Choose the one to work on. The others go on the list. Or write what they missed.

**`The bottleneck is you: …. Is that right?`**\
**`What you have to do: …`**\
**`It's you: …`**\
**`Until then nothing starts.`**\
**`Done, measure again`**\
**`then it looks for the next one`**\
**`It is something else`**\
**`it looks again`**\
**`Not for now`**\
**`the mode is paused`**

- *Means:* Nothing goes on before you have done something yourself, such as a decision or a sign-in. No work starts meanwhile, because it would only look busy.
- *Do:* Do what the box says, then choose that it is done.

**`How it helps, says the agent that leads: …`**

- *Means:* Why a thread is there. The agent that leads has to say it for each one.
- *Do:* If the sentence doesn't convince you, say no to the thread.

## Before and after

**`It moved`**\
**`It moved, from … to ….`**\
**`It moved, you said.`**\
**`Look at it, to put it into your folder`**\
**`with keep and undo as always`**

- *Means:* The goal has moved by more than the runs differ.
- *Do:* Look at the changes, to put them into your folder. Or leave it.

**`It did not move. This was not the bottleneck, or not the right work.`**\
**`It got worse, from … to ….`**\
**`Don't keep it`**\
**`it leaves the copy of the agent that leads, and stays in the threads' own`**\
**`Let them go on`**\
**`or write what they should do`**\
**`Keep it all the same`**

- *Means:* The work didn't help the goal. So the first choice is not to keep it.
- *Do:* Don't keep it, or let the threads go on. You can also write what they should do.

**`The project's tests passed before, and fail now. This can't be kept.`**\
**`What the tests print: …`**

- *Means:* Tests that passed before the work fail with it.
- *Do:* Don't keep it, or let the threads mend it.

**`It could not be measured. Keep the work?`**\
**`Measure again`**\
**`in the same way`**\
**`The person said no, or it could not run.`**\
**`The runs don't count. …`**\
**`An agent worked meanwhile, and that takes time from it.`**\
**`Not all of the work could be put together.`**

- *Means:* There is no number for after the work. The box says why.
- *Do:* Measure again, or don't keep it.

**`What measures the goal has changed. Measure all the same?`**\
**`These files are not as they were the last time: … Say yes only if they are what should get better. Say no if they decide how it is measured, because then the numbers would not fit together.`**\
**`These files of the check are not as they were before, and you said yes to that: …`**

- *Means:* The work, or something else, has changed the command's own files since the last measurement. The box shows them as they are now.
- *Do:* Yes if they are what should get better, such as the program itself. No if they decide how it is measured.

**`The files have changed since they were measured, so they are measured again first.`**\
**`The copy of the agent that leads could not be read: …`**

- *Means:* The files are not the ones that were measured any more, for example because an agent went on.
- *Do:* Say yes to the new measurement.

**`the last line that the command prints has to have one number in it, and no other`**\
**`a run did not get to its end: …`**\
**`the command failed, so there is nothing to measure`**

- *Means:* The command that measures doesn't give a number, or failed.
- *Do:* The agent that leads suggests another way.

**`The goal`**\
**`It should be ….`**\
**`Each is …. A smaller change is no change.`**\
**`What was done:`**

- *Means:* Before and after next to each other, and what was done for it.
- *Do:* Compare them, then choose below.

**`No command for the project's tests is known, so nobody knows whether something else broke.`**\
**`The project's tests failed before the work too, so they don't say whether it broke something.`**

- *Means:* How far you can trust that nothing else broke.
- *Do:* If it matters, try your project in the copy before you keep the work.

**`The agent that leads is in the middle of something. Answer again when it is done.`**\
**`The work could not be taken out of the copy of the agent that leads: …`**

- *Means:* The work can't be taken out of the copy right now.
- *Do:* Answer again in a moment. If it goes on, end the mode. Your folder is as it was.

## The next one

**`The bottleneck is now somewhere else. Look for the next one?`**\
**`Gone: …, from … to ….`**\
**`On the list, which is looked at again: ….`**\
**`Look for the next one`**\
**`it measures again, and one agent looks`**\
**`The goal is reached`**\
**`Bottleneck stops here`**

- *Means:* The work is in your folder. Something else is the slowest part now. It asks each time, so that it doesn't use up your usage by itself.
- *Do:* Go on, or pause the mode.

**`Two were not the bottleneck. How shall it go on?`**\
**`What is known now:`**\
**`the project's tests failed with it`**\
**`it did not move, from … to …`**\
**`it got worse, from … to …`**\
**`the person did not want it`**\
**`…: it did not help, and was kept all the same`**\
**`Look once more`**\
**`or write what you know`**

- *Means:* Two times the work didn't move your goal, so it stops guessing.
- *Do:* Read what is known now. Write what you know, or let it look once more.

**`The goal is reached: …. Bottleneck stops here.`**\
**`… stay on the list for this project.`**

- *Means:* The goal is reached, so the mode is over. The list stays for the next time.
- *Do:* Nothing.

**`Look for the bottleneck again?`**\
**`The work is in your folder, although it did not move the goal.`**

- *Means:* You kept work that did not help. So the bottleneck is still there.
- *Do:* Look again, or pause the mode.

## The pipe and the list

**`Show the pipe`**\
**`The pipe`**\
**`Now …. The goal is ….`**\
**`Only this now: …`**\
**`It was held up by: …`**\
**`Nobody knows yet what holds it up.`**

- *Means:* The pipe of your goal. The narrow spot is the bottleneck, and all else waits in front of it. When the goal has moved, it opens once.
- *Do:* Close it with Enter. The agents go on while you look.

**`NOT NOW`**\
**`Nothing is on the list.`**\
**`Put something on the list`**\
**`It is not started, and not forgotten.`**\
**`What is not now?`**\
**`One line. It goes on the list, and nothing on the list is started.`**\
**`Put it there`**\
**`That is on the list already, or too long for one line.`**

- *Means:* What is not worked on now. The agent that leads puts things there, and you can too. Nothing on it is forgotten.
- *Do:* Put your ideas there while something else is the bottleneck.

**`Do something from the list anyway`**\
**`Leave them there`**\
**`None of these is the bottleneck.`**\
**`This is not the bottleneck. Do it all the same?`**\
**`Who does it: …`**\
**`It works in its own copy, and you put that into your folder yourself. It also delays measuring, because a time is only measured while nobody works.`**\
**`Leave it on the list`**

- *Means:* You can have something from the list done, although it isn't the bottleneck. It says so once. The thread works in a copy of its own, and you put that into your folder yourself with `Ctrl+]` `k`.
- *Do:* Choose it, read what the thread is told, then say yes or leave it there.

## In the tiles and notifications

**`how to measure the goal`**\
**`it's you`**\
**`looking for the bottleneck`**\
**`only the bottleneck is worked on`**\
**`measuring again`**\
**`before and after are there`**\
**`looking for the next one`**\
**`two were not it`**\
**`the goal is reached`**

- *Means:* How far it is. It stands at the top of the window and in the tiles.
- *Do:* Nothing.

**`It's you. Go to it and answer there.`**\
**`Before and after are there. Go to it and answer there.`**\
**`Which one is the bottleneck? Go to it and answer there.`**\
**`Bottleneck asks you something. Go to it and answer there.`**

- *Means:* The mode waits for you. This can also come as a notification.
- *Do:* Go to the window and answer.

**`This work is being measured. Wait for what comes of it.`**\
**`This copy was only for measuring, so nothing goes from here into your folder.`**\
**`This is measured first, so that only what helps goes into your folder. To do it all the same, end Bottleneck first.`**

- *Means:* The work can't go into your folder now, or gets no message now, because it is measured first.
- *Do:* Wait for the box with before and after, or end the mode with `Ctrl+]` `j`.

**`One pipe. One narrow spot.`**\
**`What holds it up?`**\
**`Is it my turn yet?`**\
**`I sit on my crate.`**\
**`The bucket is empty.`**\
**`Wake me when it flows.`**\
**`Only this. Nothing else.`**\
**`Hand me the wrench.`**\
**`Tight spot.`**\
**`One thing at a time.`**\
**`Psst. Over here.`**\
**`It flows.`**\
**`Still stuck.`**

- *Means:* What the creatures at the top of the tiles say. Which one depends on whether an agent works, waits or asks something. It is only for fun.
- *Do:* Nothing.
