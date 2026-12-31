# Messages: Blueprint

What Border-line says while a map of your project is drawn, and while its parts are built. How it works: [chapter 10](10-modes.md#blueprint-a-living-map).

In each message, `…` stands for a name, a number or a reason that changes.

- [Starting](#starting)
- [While it is drawn](#while-it-is-drawn)
- [The map](#the-map)
- [How a part stands](#how-a-part-stands)
- [The box of a part](#the-box-of-a-part)
- [Building a part](#building-a-part)
- [What doesn't fit](#what-doesnt-fit)
- [Changing the map](#changing-the-map)
- [The file of the map](#the-file-of-the-map)

## Starting

**`Blueprint`**\
**`A living map of your project. You say yes to it, pick a part to have built, and see what is there, what is missing and what doesn't fit.`**

- *Means:* What the mode does, in the box after `Ctrl+]` `j`.
- *Do:* Choose it. What is in your prompt is what the map begins from.

**`What does the map begin from?`**\
**`A map shows the parts of your project, what each one needs, and how you know that it is done. Nothing is built before you say yes to it.`**\
**`Open the map of this project`**\
**`…. The agent does nothing for that.`**\
**`Draw one from the answer sheet of Grill`**\
**`Draw one of the project as it is`**\
**`Draw one from my own words`**

- *Means:* Your prompt was empty. A project that has a map keeps it, so you can open it again at any time.
- *Do:* Pick one.

**`Draw a map from it`**\
**`Blueprint then draws the parts of it, and you pick what is built first.`**

- *Means:* On the answer sheet of Grill. The map then follows your decisions.
- *Do:* Choose it instead of having the work split up at once.

**`Say it in your own words. Messy is fine.`**\
**`What it is, and what it has to do`**

- *Means:* What you want to build, for the agent that draws the map.
- *Do:* Write it, then choose Go on.

**`Draw a map of this project?`**\
**`The map begins from your answer sheet: …`**\
**`The sheet is not finished: ….`**\
**`it doesn't say in one sentence what it is.`**\
**`The map begins from what the agent that leads wrote down for you:`**\
**`It says why: …`**\
**`The map begins from your words:`**\
**`The map begins from the project as it is.`**\
**`… draws it. It reads the project and asks you nothing it can find there.`**\
**`The map that this project has stays until you say yes to the new one.`**\
**`Nothing is built before you say yes to the map, and then only the part that you pick.`**\
**`The map only changes with your yes. How each part stands comes from your folder and from checks, never from what an agent says.`**\
**`Draw the map`**

- *Means:* What it begins from, who draws it, and the rules.
- *Do:* Choose Draw the map. Not now changes nothing.

**`… can't draw a map, because it can't be kept from writing.`**\
**`A map needs copies of your project. They are off in your settings file.`**\
**`A map needs a git project, because each part is built in a copy of its own: ….`**

- *Means:* Why a map can't be drawn here. The reason follows.
- *Do:* Lead with Claude Code or Codex in the built-in view. Switch `worktrees` on. In a folder without git, run `git init` there first.

## While it is drawn

**`Draw the map of this project.`**\
**`Draw a map from my answer sheet.`**\
**`Draw the map of what you wrote down for me.`**\
**`Go on with the map.`**

- *Means:* The first message to the agent, or the one that has it go on. It stands in the conversation like anything else that you say.
- *Do:* Nothing.

**`drawing the map`**\
**`Look at what is drawn so far`**

- *Means:* The agent is at it. You can look before it is done.
- *Do:* Nothing.

**`The agent stopped, and the map is not done. Go on?`**\
**`Pause Blueprint`**

- *Means:* It ended its turn before the map was whole.
- *Do:* Choose Go on, or type what you want to say.

**`… asks first and stays in the built-in view as long as the map is open.`**\
**`The agent that leads only draws the map, so nothing goes from here into your folder. The work of a part goes there from its box on the map.`**

- *Means:* The agent that leads writes nothing as long as the mode is on, so its tile can't work in auto or in its own CLI.
- *Do:* Pick a part on the map to have it built. Or pause the mode.

**`Measure twice.`**\
**`Who drew a door here?`**\
**`Look at this wall.`**\
**`Is that where it goes?`**\
**`Needs that one first.`**\
**`Done. Next box.`**\
**`Pick a wall.`**\
**`Hammer time.`**\
**`That's not on the drawing.`**\
**`This wall holds nothing.`**\
**`It stands.`**

- *Means:* What the architect and the builders say. These are Border-line's own words, never the agent's. "It stands." comes only when all is built and everything fits.
- *Do:* Nothing.

## The map

**`The map is drawn: …. Nothing is built before you say yes to it.`**\
**`The map of …`**\
**`…, and no yes yet`**\
**`Look at it`**

- *Means:* The map waits for you. Nothing on it is agreed.
- *Do:* Walk from box to box with the arrow keys. Enter opens one. Below the boxes are the things you can do with the whole map.

**`Yes, this is the map of my project`**\
**`You can still change it later. No file changes, and nothing starts.`**\
**`You said yes to the map. Pick a part on it to have it built.`**

- *Means:* Your yes makes it the map of the project. The files that belong to no part by then count as known.
- *Do:* Read it first. This choice only shows when nothing on the map is wrong.

**`Not yet. …`**\
**`“…” does not say when it is done.`**\
**`“…” has no files or folders.`**\
**`There is no part on it yet.`**\
**`These wait for each other in a circle, so none could begin: ….`**

- *Means:* What is wrong with the map. It can't be agreed like this.
- *Do:* Tell the agent what should be different, with "Change something, in your own words".

**`No part follows decision …: …`**

- *Means:* You decided this in Grill, and nothing on the map does it.
- *Do:* Have a part added for it, or leave it if that is fine.

**`Change something, in your own words`**\
**`Save it as a file in your project`**\
**`Back to the whole map`**\
**`Back to the map`**

- *Means:* What you can do with the map. A box with `▸` has a smaller map in it, which Enter opens.
- *Do:* Pick one.

**`█ built ▒ in progress ┌┐ there or in a copy ╌ missing ╱╱ doesn't fit`**\
**`… of … built`**\
**`… of … built ▸`**\
**`… in it ▸`**\
**`, … not fitting`**\
**`Show the map`**

- *Means:* How the boxes are drawn, and how many parts are built. The tile and the bar of the desktop say the same numbers.
- *Do:* Nothing.

**`Looking at your folder…`**\
**`the folder is not looked at yet`**\
**`not looked at yet`**\
**`Your folder could not be looked at: …`**

- *Means:* Border-line compares the map with your files when you open the map and when something of a part was put into your folder or taken out. Until it has looked, it says nothing about the parts.
- *Do:* Nothing. If it could not look, the reason follows. Open the map again once that is solved.

**`Another window has the map open, so here you can only look.`**\
**`. Another window has it open, so here you can only look`**\
**`the map is not open`**\
**`It is not open here: …`**\
**`another window has this map open`**\
**`Open the map again`**

- *Means:* Only one window can change the map of a project at a time.
- *Do:* Go on in the other window, or pause Blueprint there and open the map here again.

## How a part stands

**`missing`**\
**`in progress`**\
**`waits for your look`**\
**`not checked`**\
**`built`**

- *Means:* Missing: none of its files is in your folder. In progress: a helper is at it. Waits for your look: its work is in a copy. Not checked: it is in your folder, and nothing has shown that it is done. Built: its files are in your folder, and since their last change its check has passed or you said that it is done.
- *Do:* Nothing.

**`its check passed`**\
**`you said so`**\
**`This check passed, …: …`**\
**`You said that it is done, ….`**

- *Means:* Why the part counts as built. An agent can never say so.
- *Do:* Nothing.

**`It is in your folder, and nothing has shown yet that it is done.`**\
**`… of … on its smaller map are built.`**

- *Means:* The first is a part that is not checked. The second is a box with a smaller map in it.
- *Do:* Run its check, or look at it yourself and say that it is done.

**`next, says the agent`**\
**`The agent would build this one next: …`**\
**`not sure`**\
**`Not sure: …`**

- *Means:* What the agent suggests, with its reason, and where it can't tell what old code is for.
- *Do:* Pick that part or another one. If you know what the code is for, say it with "Change it, in your own words".

## The box of a part

**`Part …: …`**\
**`What it's for: …`**\
**`Needs first: …`**\
**`Done when: …`**\
**`Command that checks it: …`**\
**`On: the whole map`**\
**`the map of …`**

- *Means:* All that the map says about the part. The numbers under Decisions are those of your answer sheet.
- *Do:* Read it before you have it built. The helper is told just this.

**`Needs that one first: …`**

- *Means:* This part uses others that are not in your folder yet, so it can't begin.
- *Do:* Have those built first.

**`Give it another name`**\
**`Another name for …`**\
**`A few plain words.`**\
**`Its name`**\
**`The name stays. …`**\
**`A part needs a name of at most … characters.`**\
**`Two parts have the name ….`**\
**`That part is not on the map any more.`**

- *Means:* You can rename a part yourself. If that can't be done, the reason follows.
- *Do:* Type the name, then choose Go on.

**`Change it, in your own words`**\
**`Change …`**\
**`Change the map`**\
**`Say in your own words what is to be different.`**\
**`What to change`**\
**`Split it`**\
**`Join it with another part`**\
**`Join …, with which one?`**\
**`The agent draws up the change, and you say yes or no.`**\
**`The agent draws it up, and you say yes or no.`**

- *Means:* The agent works out the change. The map stays as it is until your yes.
- *Do:* Say what you want. You then see it as before and after.

**`Change …, on the map: …`**\
**`Change the map: …`**\
**`Split …, into smaller parts on the map.`**\
**`Join …, and part … into one part on the map.`**

- *Means:* What the agent is told for you. It stands in the conversation.
- *Do:* Nothing.

**`Take it off the map`**\
**`No file changes.`**\
**`Take … off the map?`**\
**`Take it off`**\
**`Only the map changes. No file does.`**\
**`The line to it goes too, from: ….`**\
**`All that is on its smaller map goes with it.`**\
**`It stays. …`**\
**`A helper is at work on it. Stop that first.`**

- *Means:* The part goes off the map. Its files stay, and then belong to no part.
- *Do:* Choose Take it off, or Not now.

**`The agent wants to change the map. Answer that first.`**

- *Means:* A change waits for your yes or no, so nothing else can change the map now.
- *Do:* Close the map and answer it.

## Building a part

**`Build this part`**\
**`Have a helper work on it`**\
**`You see the task first.`**\
**`It works in a copy of its own. Nothing goes into your folder before you have looked at it.`**

- *Means:* The usual box for a new thread, with the task written from the map.
- *Do:* Read it, then choose Start it.

**`This is one part of a project: …. Build it.`**\
**`Files and folders that belong to it: …`**\
**`This command is run to check that: …`**\
**`It can use these parts, which are there already:`**\
**`more than one part`**\
**`It follows these decisions of the person:`**\
**`Work only in the files of this part. Other files belong to other parts. If it can't be done without changing one of them, say which and why in your report.`**

- *Means:* The task that the helper gets.
- *Do:* If something is wrong in it, choose Not now and change the part first.

**`Run the check of part …, …?`**\
**`Part … is done when: … This command is to show that. The part only counts as built when it passes, or when you say so.`**\
**`Part … is done when: … This command is to show that. Files that git ignores, such as installed packages, are not there.`**\
**`It runs on the files of your folder as they are now, in a throwaway folder.`**\
**`Run its check`**\
**`Border-line does that itself, and shows you the command first.`**

- *Means:* The helper is done, or you asked for the check. The box shows the exact command.
- *Do:* Say yes if you want it to run.

**`Its check did not pass: …`**\
**`Its check has passed.`**\
**`Nothing has checked it yet.`**\
**`What was checked can't be read: …`**\
**`Another check is not through yet. Wait for it first.`**\
**`This needs the copy of …, which is not there.`**

- *Means:* What came of the check, or why it could not run or count.
- *Do:* If it did not pass, tell the helper in its tile, or have a helper work on the part.

**`… is done in a copy. Look at it, to put it into your folder?`**\
**`The work on the files of no part`**\
**`for part …, …,`**

- *Means:* The work of a helper waits. Yes opens the usual box with all changes.
- *Do:* Say yes to look. If you say no, the part keeps waiting, and its box on the map has "Look at its work".

**`Look at its work`**\
**`It is in a copy. You can put it into your folder there.`**\
**`Take its last work out again`**\
**`You see what that changes first.`**

- *Means:* The usual boxes for putting work into your folder and for taking it back.
- *Do:* Pick one.

**`I looked, and it is done`**\
**`It counts as built then, until its files change.`**\
**`Is part …, …, done?`**\
**`It is done when: …`**\
**`Your yes is for its files as they are in your folder now. The map says that it was you.`**\
**`Not yet`**\
**`Yes, it is done`**

- *Means:* Your own word counts like a check that passed, for the files as they are now.
- *Do:* Look at the result first, then say yes.

**`Its helper failed: …`**\
**`Its helper was stopped.`**\
**`Its helper changed nothing.`**\
**`Its copy can't be read: …`**

- *Means:* Nothing came of the last try, so the part is as it was before.
- *Do:* Have it built again, or tell the helper more in its tile.

## What doesn't fit

**`doesn't fit`**\
**`Doesn't fit: …`**

- *Means:* The map and your folder say different things. Border-line finds this by comparing files. An agent can explain it, but can't switch it off.
- *Do:* Open the box and pick one of the three answers below.

**`A new file belongs to no part.`**\
**`… new files belong to no part.`**\
**`no part`**\
**`Files that belong to no part`**

- *Means:* These files came after your yes to the map.
- *Do:* Have the map changed so that a part has them, have the code changed, or leave them.

**`Its helper also changed files of ….`**

- *Means:* The helper of this part went into files of another one.
- *Do:* Look at these files. Files of parts can also be named wrongly on the map.

**`It has changed since it was checked.`**

- *Means:* The files of the part are other ones now than those that were checked.
- *Do:* Run its check again, or look at it and say that it is done.

**`Its files are gone from your folder.`**

- *Means:* The part was there, and none of its files is now.
- *Do:* Bring them back, have it built again, or take the part off the map.

**`It doesn't fit: change the map`**\
**`The agent draws up a change, and you say yes or no.`**\
**`Something doesn't fit the map, …: … Change the map so that it is right.`**

- *Means:* The code is right and the map is not.
- *Do:* Pick it, then answer the agent's change.

**`It doesn't fit: change the code`**\
**`A helper does it in a copy. You see the task first.`**\
**`It does not fit the map now: …`**\
**`Files of no part`**\
**`These files belong to no part of the project's map: - … The parts and their files:`**\
**`Find out what each of these files is for. Move what it holds to where it belongs, or delete it when nothing uses it. Change nothing else. Say in your report what you did with each.`**

- *Means:* The map is right and the code is not. A helper gets this as its task.
- *Do:* Read the task, then choose Start it.

**`It doesn't fit: leave it, with a note`**\
**`The light goes off, until something changes again.`**\
**`Leave it, with a note`**\
**`Why it is fine like this`**\
**`Left as it is: …`**\
**`Belongs to no part: …`**\
**`left, with a note`**\
**`Your note: …`**\
**`Every file is on the map, or you know of it.`**

- *Means:* You know of it, and it is fine. Your note stays in the box.
- *Do:* Write why, then choose Go on.

**`The agent that leads says: …`**

- *Means:* What the agent thinks the reason is. It is only its word.
- *Do:* Nothing.

## Changing the map

**`Change the map like this?`**\
**`New: part … …`**\
**`Changes part …, … …`**\
**`Takes out part …, …`**

- *Means:* The agent has drawn up a change. You see each thing as before and after.
- *Do:* Say yes or no. Without your yes the map stays as it is.

**`This project has got another map meanwhile`**\
**`It has …, and another window made it after this one was begun. Your yes would put this one in its place. Border-line keeps the file of the other one.`**\
**`Put this one in its place`**

- *Means:* Two windows drew a map of the same project, and the other one was first.
- *Do:* Choose Not now, and look at the other map with "Open the map of this project" after you have ended this one. Or put this one in its place.

**`The map that has no yes yet is gone then. Your folder stays as it is.`**\
**`The map of your project stays. What its threads did stays in their tiles.`**

- *Means:* What ending the mode does.
- *Do:* To come back to a drawing later, pause Blueprint instead.

## The file of the map

**`project map`**\
**`# Project map`**\
**`## Decisions that no part follows`**

- *Means:* The map as a page in your project, for other people. The map itself stays in Border-line's data folder.
- *Do:* Look at it, then choose Put 1 file there.

**`The map could not be saved: …`**\
**`The map can't be saved now: ….`**\
**`The map can't be opened: …`**\
**`The map of this project can't be opened: ….`**\
**`its file is gone`**\
**`this map is from a newer Border-line`**\
**`there is no map in it`**\
**`part … of it can't be read`**

- *Means:* Something is wrong with the file of the map. The reason follows. A file from a newer Border-line is never changed.
- *Do:* Solve what the reason says, then open the map again.

**`The map of this project is broken`**\
**`the file of the map is broken`**\
**`Its file can't be read. Border-line keeps it beside the others, whatever you choose.`**\
**`Take the last good one`**\
**`Draw a new one`**\
**`The broken file could not be put aside: …`**\
**`There is no good one. The broken file is … in Border-line's data folder.`**

- *Means:* The file was damaged. Nothing in your project is.
- *Do:* Take the last good one. How the parts stand is worked out anew from your folder.
