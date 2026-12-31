# Messages: Detective

What you can see while the mode Detective is on. How a case goes: [chapter 10](10-modes.md#detective-prove-the-cause-then-fix-it). The box for a single check is on the page of [the window](messages-window.md#checks-that-border-line-runs-itself).

## Open a case

**`Say what goes wrong. The cause is proven first, with tests that Border-line runs itself, and you say yes before anybody fixes it.`**

- *Means:* What the mode does, in the list of modes.
- *Do:* Choose it to open a case.

**`Open a case?`**\
**`What goes wrong?`**\
**`Say it in your own words: what you do, what happens, and what should happen.`**\
**`The bug`**\
**`You said:`**\
**`The agent that leads wrote this for you:`**\
**`It says why: …`**\
**`Looking at your folder…`**

- *Means:* The start box of the mode. The agent that leads may have written the text of the bug for you.
- *Do:* Say what you do, what happens and what should happen, then open the case. Esc opens nothing.

**`Find the cause`**\
**`The detective: …`**\
**`it fits this case`**\
**`First comes proof, then the fix:`**\
**`1. A test shows the bug every time.`**\
**`2. Since when it is there.`**\
**`3. Without the cause the test passes, and with it, it fails again.`**\
**`Only when all three are there does the board say PROVEN, and only then you are asked about a fix. Border-line runs the tests for that itself, and asks you first.`**\
**`The detective is told:`**\
**`Open the case`**\
**`The detective works in its own copy. Nothing from there goes into your folder.`**

- *Means:* Who looks for the cause, what that agent is told, and what has to be proven before anybody fixes anything.
- *Do:* Read it and open the case. The detective only works in its own copy.

**`A case needs copies of your project. They are off in your settings file.`**\
**`A case needs a git project, because the detective works in a copy of its own: ….`**

- *Means:* The detective tries things out, so it can't work in your own folder.
- *Do:* Set `worktrees = true` in the settings file, or run `git init` and commit your files.

**`There is no agent that leads here.`**

- *Means:* This window has no agent that leads, or its tile was closed.
- *Do:* Open the orchestrator's window again with `borderline orchestrator`.

## The clue board

**`Show the clue board`**\
**`The clue board`**\
**`PROOF BEFORE FIX`**\
**`It fails every time.`**\
**`When it started.`**\
**`Without the cause it passes, and with it, it fails again.`**\
**`Open proof …`**\
**`Open clue …`**\
**`Back to the board`**\
**`Close the board`**\
**`No clue and no suspect yet.`**\
**`… and … more places`**

- *Means:* The board of the case. `Ctrl+]` `j` opens it. On top are the three proofs, then the clues, then the suspects. A clue is only there when Border-line has seen what is behind it: a check that it ran, or a step that an agent took.
- *Do:* Choose a proof or a clue to see its receipt. The agents go on while you read.

**`, against`**\
**`, points to`**\
**`Ruled out`**\
**`Crossed out: …`**\
**`Did not show the bug:`**\
**`Fix … did not hold`**

- *Means:* What a clue says about a suspect, and what turned out wrong. Those stay on the board, so nobody looks there twice.
- *Do:* Nothing.

**`STRONG SUSPICION`**\
**`NOT SEEN YET`**\
**`… of 3 proofs`**\
**`being fixed`**\
**`the fix holds`**

- *Means:* How far the case is. PROVEN stands there only when all three proofs are there. With a strong suspicion one of them is missing. "Not seen yet" means that nothing has shown the bug so far.
- *Do:* Nothing.

**`Border-line saw … do this, and it …`**\
**`went well`**

- *Means:* Border-line saw an agent take this step, or a check end like this. It is behind a clue.
- *Do:* Nothing.

**`the case doesn't fit together`**

- *Means:* What the session file says about the case can't be right, for example because it was edited. The case is left out.
- *Do:* Start a new one. The threads and their tiles are still there.

**`Rain again. Good.`**\
**`Another night, another bug.`**\
**`Cold coffee. Warm trail.`**\
**`I only listen.`**\
**`The rain has time.`**\
**`Who touched it last?`**\
**`Somebody always talks.`**\
**`Hats on.`**\
**`Typing it up.`**\
**`Quack. Over here.`**\
**`Quack closed.`**\
**`The trail went cold.`**

- *Means:* What the creatures at the top of the tiles say. Which one depends on whether an agent works, waits or asks something. It is only for fun, and says nothing about your case.
- *Do:* Nothing.

## What you are asked

**`Run the test … times, to see whether it shows the bug every time?`**\
**`It fails only sometimes. Run it … times, to see how often?`**\
**`Proof 1: the test shows the bug, and each time in the same way.`**

- *Means:* Border-line wants to run the test, to see whether it shows the bug and always in the same way. The box has the exact command and the files.
- *Do:* Read the command, then say yes or no.

**`Run the test on older versions?`**\
**`Proof 2: since when the bug is there. There are … versions of the project. Border-line runs the test in up to about … of them, and halves the distance each time.`**\
**`The bug comes only sometimes, so that is up to … runs in each.`**\
**`Each one is a throwaway folder with the files of that time and these files of the test on top, and is deleted after that:`**

- *Means:* The test is to run on older versions of your project, each in a throwaway folder outside of your project. Your folder and your history stay as they are. An older version can do other things than the one of today, because the test runs the code of that time.
- *Do:* Say no when an old version of your project could do harm, such as writing to a real database.

**`Run the test without the suspect lines?`**\
**`Proof 3. The detective has switched off the lines below, in its copy. Border-line runs the test … times without them, and every run has to pass. Then it puts them back itself and runs the test … times again. Then it has to fail.`**

- *Means:* The detective has switched off the lines in the box, in its own copy. Border-line runs the test without them, puts them back, and runs it again.
- *Do:* Look at the lines, then say yes or no.

**`Is it wrong?`**\
**`No command can test this, so you are the test. Look at this: … It has to be the version in this folder: …`**\
**`Yes means that it is wrong. No means that it looks right.`**\
**`Without these lines, is it still wrong?`**\
**`… These lines are switched off there: …`**\
**`The lines are back. Is it wrong again?`**\
**`With the fix, is it still wrong?`**

- *Means:* No command can see this bug, such as a wrong color. So you look, and Border-line goes by your answer.
- *Do:* Open what the box says, look, and answer. `y` means that it is wrong.

**`Have another agent look at the case?`**\
**`The first one is stuck, says the agent that leads: … The second detective: … It is told: …`**\
**`The clues stay on the board. The proofs begin anew, in a new copy.`**\
**`Look again with fresh eyes`**

- *Means:* The detective is stuck, so the agent that leads suggests another one. It gets a copy of its own and what is on the board.
- *Do:* Yes starts it. With no, the first one goes on.

**`Cause proven: …. Fix it now?`**\
**`Strong suspicion: …. Fix it all the same?`**\
**`What is missing: …`**\
**`…Why, says the agent that leads: … Who fixes it: … It is told: …`**\
**`Yes, fix it`**\
**`in a new copy with your files and the test, without the experiments`**\
**`Keep looking`**\
**`this closes the case, and nothing changes`**\
**`back to the clue board`**

- *Means:* The cause is found. With a strong suspicion, the box says which proof is missing. The fix is made by a thread of its own, in a new copy. The detective's experiments are not in it.
- *Do:* Choose the fix, let them keep looking, or close the case. Esc brings you back to the board, and the question waits.

**`Run the tests on the fix?`**\
**`Does the fix hold? The first command is the test that showed the bug. It has to pass … times.`**\
**`Then the second one runs the project's other tests. …`**\
**`Run the project's other tests on the fix?`**\
**`Nothing that worked before may fail now. If they fail, Border-line also runs them once on your files as they were before the fix, in the same copy, and puts the fix back.`**\
**`No command for the project's other tests is known, so only this says whether the fix holds.`**

- *Means:* The fix is made, and Border-line wants to test it: first with the test that showed the bug, then with the project's other tests. If those fail, they run once more without the fix, to see whether they failed before too.
- *Do:* Read the commands, then say yes or no.

**`The project's other tests failed before the fix too. Does it count all the same?`**\
**`With the fix: … Before the fix: …`**\
**`Yes when the same tests fail in both. No when something fails only with the fix.`**

- *Means:* Those tests fail with the fix, and they failed before it too. Border-line can't tell from that whether the fix has broken something more.
- *Do:* Compare the two outputs. Yes when the same tests fail in both, no when something fails only with the fix.

**`… fixes did not hold. How shall it go on?`**\
**`Let it try again`**\
**`the same thread fixes it once more`**\
**`perhaps the cause is another one`**

- *Means:* Two fixes failed, so perhaps the cause is another one.
- *Do:* Go back to the board, let the same agent try again, or stop.

**`The fix holds. Look at it, to put it into your folder?`**\
**`The fix holds in the test for this bug. No other tests ran. Look at it, to put it into your folder?`**

- *Means:* The fix passed all tests that there are. If no other tests ran, nobody knows whether it broke something else.
- *Do:* Look at the changes, then put them into your folder or don't.

**`The case needs your eyes. Go to it and answer there.`**\
**`Two fixes did not hold. Go to it and answer there.`**\
**`Cause proven. Go to it and answer there.`**\
**`Strong suspicion. Go to it and answer there.`**

- *Means:* In a notification or at the bottom of the window: the case waits for you.
- *Do:* Go to the window and answer.

## What the proofs say

**`The test showed the bug in … of … runs, each time in the same way.`**\
**`The test showed the bug in … of … runs, so it comes only sometimes. It counts as gone after … runs in a row that pass. By luck that happens less than once in 100 times.`**

- *Means:* Proof 1 is there. When the bug comes only sometimes, Border-line worked out how many good runs in a row are needed until luck is no longer a good explanation.
- *Do:* Nothing.

**`The person has looked, and it is wrong.`**\
**`Seen by you`**\
**`You looked: without … it is right, and with it, it is wrong again.`**

- *Means:* You were the test: you looked, and said what you saw.
- *Do:* Nothing.

**`It began with … of …. The version before it does not have the bug.`**\
**`It began with changes of yours that are not committed yet.`**\
**`It began after … of …, and is there in … of …. The test does not run in the versions between the two.`**\
**`It was always there. The oldest version that the test runs in has it too: … of ….`**

- *Means:* Proof 2 is there: the first version that has the bug.
- *Do:* Nothing.

**`Border-line ran the test in …`**\
**`the bug is there`**\
**`the bug is not there`**\
**`the test does not run there`**

- *Means:* How the test ended in each of the older versions.
- *Do:* Nothing.

**`It can't be checked here: …`**\
**`nobody but you can see the bug, and older versions have no picture to compare.`**\
**`the test does not run in too many of the older versions.`**\
**`the project has no older version.`**\
**`the test does not show the bug in a folder that has only the files that git knows.`**\
**`that version has no such folder`**\
**`a version could not be written: …`**

- *Means:* Proof 2 can't be had for this bug, so the board won't say PROVEN. You can still have it fixed on a strong suspicion.
- *Do:* Nothing. A project whose tests need installed packages often ends here, because those are not in git.

**`Without … the test passed … times. With it back, it failed … of … times.`**

- *Means:* Proof 3 is there. These lines cause the bug.
- *Do:* Nothing.

**`Without … the bug is still there`**

- *Means:* These lines alone are not the cause. The detective looks on.
- *Do:* Nothing.

**`The project's other tests passed before the fix, and fail with it`**\
**`The project's other tests fail with the fix. They did before too, and you said that it counts all the same`**\
**`The project's other tests fail with the fix, and you said that this comes from the fix`**\
**`It has changed the test itself: …`**

- *Means:* What the project's other tests say about the fix. Only what worked before counts against it.
- *Do:* If they failed before, those failures are another matter than this bug.

## Copies and the end

**`This copy is for the detective's experiments, so nothing goes from here into your folder. The fix comes from another one.`**\
**`Nobody knows yet whether this fix holds. Border-line checks it first.`**

- *Means:* The detective's copy holds experiments, and a fix that Border-line has not tested yet could be wrong. So neither can go into your folder.
- *Do:* Wait for the fix. Border-line then asks you.

**`A case is open, so nothing goes from here into your folder before a fix holds. To do it all the same, end the case first.`**

- *Means:* While a case is open, only a fix that Border-line has tested goes into your folder.
- *Do:* Wait for the fix, or end the case with `Ctrl+]` `j` first.

**`This fix was tested as it is now, so nothing changes it any more. Look at it, or end the case first.`**\
**`Border-line looks at this fix. Wait for what comes of it.`**

- *Means:* The fix that you are asked about has to be the one that was tested. So nobody changes it now.
- *Do:* Answer the question about the fix first.

**`The copy of the agent that leads had changes of its own before the fix came. They were not tested with it: …`**

- *Means:* The agent that leads had changed files itself. They are in the box together with the fix.
- *Do:* Look at these files, or leave them out when you put the fix into your folder.

**`the files of the copy have changed meanwhile`**\
**`the files of the copy are not as they were before`**\
**`the folder … is not empty`**

- *Means:* A copy is not as Border-line left it, so it does nothing with it.
- *Do:* The agent that leads is told. If it happens again, close the case and open a new one.

**`The case is closed. …`**\
**`The case is closed. … …`**\
**`The fix is in your folder.`**\
**`You said no to the fix.`**\
**`You stopped after … fixes that did not hold.`**

- *Means:* The end of the case. The lines above say what was the cause and what became of it.
- *Do:* Nothing. The tiles stay until you close them.
