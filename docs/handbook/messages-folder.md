# Messages: the copies and your folder

About the copies in which the agents work, and about putting their changes into your folder with `Ctrl+]` `k`. Taking changes out again and handing work over have [a list of their own](messages-undo-and-handing-over.md).

In each message, `…` stands for a name, a number or a reason that changes.

- [Why there is no copy](#why-there-is-no-copy)
- [The first commit](#the-first-commit)
- [Looking at an agent's changes](#looking-at-an-agents-changes)
- [After putting changes into your folder](#after-putting-changes-into-your-folder)
- [Why something could not be written](#why-something-could-not-be-written)
- [When Border-line was cut off in the middle](#when-border-line-was-cut-off-in-the-middle)
- [A fresh copy](#a-fresh-copy)
- [Where the agents work](#where-the-agents-work)
- [When you quit](#when-you-quit)

## Why there is no copy

**`… works directly in your folder. …`**

- *Means:* There is no copy, so this agent changes your real files. The reason stands behind it.
- *Do:* Nothing, if that is what you want. For copies, use a folder with git and at least one commit.

**`This is not a git project, so there are no copies.`**\
**`this is not a git project`**

- *Means:* The copies are made with git, and this folder has none. The first agent works in your folder, and the others wait.
- *Do:* For copies: run `git init`, add your files and make a commit. Then press Enter in the tiles that wait.

**`This git project has no commit yet, so there are no copies.`**\
**`After the first commit, Enter gives this one its own copy.`**\
**`this git project has no commit yet`**

- *Means:* git has nothing yet from which a copy could be made. You see this after you answered [the question about the first commit](#the-first-commit) with no.
- *Do:* Press Enter in a tile that waits, and Border-line asks again. Or make a first commit in a terminal and then press Enter, and each gets a copy.

**`This branch has no commit yet, so there are no copies.`**\
**`After its first commit, Enter gives this one its own copy.`**\
**`this branch has no commit yet`**

- *Means:* The project has commits, or had them, but not on the branch you are on. This can be a new branch without history, a project that was only fetched, or a lost last commit. Border-line makes no commit here.
- *Do:* In a terminal, look with `git status` and `git log --all`. Switch to a branch with a commit, or make one, and press Enter in the tiles that wait.

**`Your whole home folder is one git project, so there are no copies: each could have all of it, also your keys.`**\
**`git init in this folder makes it a project of its own.`**\
**`this git project is the whole home folder`**

- *Means:* At some time `git init` was run in your home folder, so git takes all below it for one project. A copy could hold your keys and sign-ins. No copy is made of it, also when you keep only a few settings in that git on purpose.
- *Do:* If this folder should be a project, run `git init` in it and start Border-line again. If the `.git` folder in your home folder is a mistake, look what is in it before you move it away.

**`git ignores this folder, so it can't be copied.`**\
**`git ignores this folder`**

- *Means:* This folder is inside a git project that leaves it out, so a copy would not have it.
- *Do:* Open the top folder of the project, or take the folder out of `.gitignore`.

**`… Another agent already works in your folder, and both would change the same files.…`**

- *Means:* One agent already works in your folder itself. A second one there could overwrite what the first one does.
- *Do:* Leave it waiting, or press Enter in the tile and choose. Best is a commit, so that each gets a copy.

**`It would work directly in your folder.`**\
**`It had a copy before. Now it would work directly in your folder.`**

- *Means:* Without a copy, the agent would change your real files. The words before this say why there is none. The earlier copy is not deleted.
- *Do:* Mend the reason and press Enter in the tile. Border-line then looks again if a copy is possible.

**`The copy could not be made: ….`**\
**`Its copy could not be made. It would work directly in your folder.`**

- *Means:* git, or the disk, refused. The reason stands behind the colon.
- *Do:* Mend the reason, then press Enter in the tile. Reasons that Border-line words itself are explained below.

**`Border-line makes no copies of this project and puts nothing into it, because … in the project's own git settings (…) names a program that git would run. Move that setting to ~/.gitconfig, and it works.`**

- *Means:* The project's own git settings name a filter, a program that git runs on files as it reads or writes them. Border-line's own git never runs a program that a project names, and keep can't work without the filter, so there are no copies and no keep here. git-lfs is not such a program.
- *Do:* If you know the filter, move the setting named here from the project's file to `~/.gitconfig`, which is yours. Then press Enter in the tile. A filter from a tool such as git-crypt or nbstripout works again that way.

**`Its copy can't be used`**

- *Means:* The copy is there, but its folder can't be opened or made complete.
- *Do:* Look at the reason, mostly missing rights or a full disk. Nothing in the copy was changed.

**`Its copy could not be made again: …. What was committed in it is still on the branch … in ….`**

- *Means:* Somebody deleted the folder of this copy, and Border-line could not make it anew. Committed work is still in your project, on the branch named here.
- *Do:* Mend the reason and open the session again. To look at the work by hand, run `git log` with the name of that branch.

**`The folder of …'s copy was gone. It was made again from what git still had of it.`**

- *Means:* Somebody deleted the folder of this copy. Border-line made it again with all that was committed or staged in it.
- *Do:* Look if something is missing. What was neither committed nor staged is gone.

**`Empty or missing in the agents' copies, because they are git projects:`**

- *Means:* These folders are git projects of their own, such as submodules. The agents see them empty, or not at all.
- *Do:* If an agent needs one, open that folder by itself with Border-line.

**`Old or missing in the agents' copies, because they can't be read:`**

- *Means:* You are not allowed to read these folders. What you changed in them is not in the copies: the agents see them as in your last commit, or not at all.
- *Do:* If they are needed, change their rights in a terminal and give the agent a fresh copy with `Ctrl+]` `u`.

**`Folders can be missing in the agents' copies: …`**

- *Means:* Border-line could not look which folders the copies lack. The reason stands behind the colon.
- *Do:* Run `git status` in your folder. It shows the same problem. Then give the agent a fresh copy with `Ctrl+]` `u`.

**`git is not installed, or not in your PATH`**\
**`the copies need git … or newer, and this is ….…`**

- *Means:* Without git 2.40 or newer there are no copies.
- *Do:* Install or update git, then press Enter in the tile.

**`git did not finish in time`**

- *Means:* git took too long, for example because the project is on a network drive.
- *Do:* Try again. If the project is on a slow drive, move it to a disk in your computer.

**`this project belongs to another user, so git does not open it. If you trust it, run: …`**

- *Means:* The project's files belong to another user, and git then opens it for nobody else.
- *Do:* Only if you know the project: run the command that the message names, then press Enter in the tile.

**`the files of this project could not be read: …`**

- *Means:* git could not read all files of the project. Its reason stands behind the colon.
- *Do:* Run `git status` in your folder. It shows the same problem, mostly missing rights or a full disk.

**`the name of a folder in … can't be saved, so there can't be a copy of it. Rename it to use copies`**

- *Means:* The name of a folder on the way to the project holds a line break or letters that are no valid text.
- *Do:* Rename that folder, then start Border-line again.

**`there is already something at …`**\
**`an earlier copy at … is in the way: …`**

- *Means:* Where the copy should go, there is something already, left from an earlier session.
- *Do:* Close Border-line and run `borderline clean`. It shows what is there and asks before it deletes work.

**`the folder of this copy is gone: …. What was committed in it is still on …. To make the copy again from there, close Border-line and open this session again`**

- *Means:* Somebody deleted the folder of the copy while it was in use. Committed work is safe on the branch named here.
- *Do:* Close Border-line and open the session again with `borderline resume`. The copy is made again from that branch.

**`the branch … in … (the folder of the copy is gone)`**

- *Means:* This is where the work of a copy is whose folder somebody deleted.
- *Do:* Open the session again with `borderline resume`, and the folder is made again.

**`there is no git project in … any more`**

- *Means:* The project was moved or deleted, or its `.git` folder is gone.
- *Do:* If you moved it, run `borderline resume` with the session's id and the new folder.

**`git does not know this copy any more`**

- *Means:* The project has no record of this copy, for example because its `.git` folder was replaced.
- *Do:* The files are still in the copy. Take what you need from there by hand, then run `borderline clean`.

**`git answered something unexpected: …`**

- *Means:* git answered in a way that this version of Border-line does not know.
- *Do:* Look with `borderline status` if your git is new enough. If it is, this is a fault in Border-line: please report the text.

**`and … more lines like this`**

- *Means:* There were more lines of the same kind, which are left out.
- *Do:* Read the ones that are shown.

**`the copy is not complete`**

- *Means:* Making this copy was cut off, so files are missing in it that the agent did not delete.
- *Do:* Start the session again. Border-line then finishes or replaces the copy.

**`the copy at … does not belong to …: …`**

- *Means:* The folder you named is a project, but not the one that this copy came from.
- *Do:* Name the folder to which the project itself was moved.

**`Border-line does not make such copies`**\
**`it is outside of Border-line's own folder`**

- *Means:* The saved session names a copy that can't be one of Border-line's. It is left alone.
- *Do:* If you did not change the session file yourself, start a new session instead of this one.

**`git doesn't have all files of this project, and Border-line fetches none. This gets them: git fetch --refetch --no-filter`**

- *Means:* The project was cloned without all of its files, for example with `git clone --filter`. A copy needs one that is not on this computer yet.
- *Do:* Run the command from the message in the project, then press Enter in the tile.

**`git stored … of … files`**

- *Means:* git was asked to store your files for a copy, and stored fewer than it should. Nothing was changed.
- *Do:* Try again. If it stays, look at `git status` and at how much room is left on the disk.

## The first commit

git makes copies only of a project that has a commit. In a project without one, Border-line asks before anything starts.

**`Make the first commit of this project?`**\
**`This project has no commit yet`**

- *Means:* The agents wait for your answer. Nothing was committed and nothing runs yet. While the box is open, the tiles say this.
- *Do:* Read the whole box. PgDn shows the rest of it.

**`Each agent can have its own copy of your files, so that they don't get in each other's way. git makes such copies only when a project has a commit, and … has none yet.`**\
**`That is more than the folder you opened: the copies get all of that project.`**

- *Means:* The name in the box is the top folder of the git project. It can be a folder above the one you opened.
- *Do:* If that is not the project you meant, choose `Not now`. `git init` in your folder makes it a project of its own.

**`Border-line can make an empty one. Your files stay as they are and are not in it. The copies get all that git does not ignore, also a .env. What should stay out has to be in .gitignore first.`**

- *Means:* The commit holds no file. The copies hold your files all the same, and the agents can read them. To make a copy, git also stores them in the project's `.git`.
- *Do:* If something should stay out, choose `Not now`, name it in `.gitignore`, and press Enter in a tile that waits.

**`These names often hold passwords or keys: …`**\
**`The copies would get …, …:`**\
**`and … more, none of them larger`**\
**`There are no files in it yet.`**

- *Means:* What would be in each copy: how many files, how large they are together, and the folders and files at the top, the largest first. Border-line judges by the name only, so a password can also be in a file that is not named there.
- *Do:* Look for passwords, keys and large files that the agents don't need. Name them in `.gitignore` before you say yes.

**`Make an empty first commit`**\
**`Then the agents get copies.`**\
**`Then at most one agent works directly in your folder.`**

- *Means:* The two choices. The second line under them belongs to `Not now`. A yes only counts when all of the box has been on your screen.
- *Do:* Choose `Make an empty first commit` if the list is right. If the project is on GitHub already, choose `Not now` and get it with `git pull` first.

**`Empty first commit, so that agents can have copies`**\
**`commit (initial): by Border-line`**

- *Means:* This is the message of that commit, as `git log` shows it. The second line is what `git reflog` says about it.
- *Do:* Nothing. `git update-ref -d HEAD` takes it away again, as long as it is your only commit, and leaves your files alone.

**`the first commit did not work: …`**

- *Means:* git refused to make the commit. The reason stands behind the colon. No agent starts by itself.
- *Do:* Mend the reason, then press Enter in a tile.

## Looking at an agent's changes

**`… works in your folder itself, so its changes are already there.`**

- *Means:* This agent has no copy, so there is nothing to put anywhere.
- *Do:* Nothing. `git diff` in your folder shows its changes.

**`… has not started yet. Press Enter in its tile first.`**

- *Means:* The agent waits for your word and has changed nothing yet.
- *Do:* Press Enter in its tile.

**`… works in your folder itself now. What is only in its earlier copy stays there.`**

- *Means:* The agent had a copy earlier, and now works in your folder. What it did in the copy and you did not put into your folder is only in that copy. What it does now changes your folder at once.
- *Do:* Close Border-line. It says where the earlier copy is if it still holds work.

**`… is still working. Wait until it is done, or stop it.`**

- *Means:* The files could change while you read them.
- *Do:* Wait until the tile says "ready", or stop the agent with Esc.

**`The changes could not be read: …`**

- *Means:* git could not compare the copy with your folder. Its reason stands behind the colon. Nothing was changed.
- *Do:* Close the box and try again. If it stays, look at the list of reasons below.

**`… has nothing new for your folder.`**

- *Means:* The agent has changed nothing since its copy was made, or since you last put its work into your folder.
- *Do:* Nothing.

**`What … changed is already in your folder.`**

- *Means:* Your folder has these files in the same form already.
- *Do:* Nothing.

**`… changed nothing that can be put into your folder.`**

- *Means:* Something in the copy is new, but nothing that git would take into a commit. The lines below name it.
- *Do:* Copy it by hand from the folder that is named, if you need it.

**`git ignores …, so that stays in the copy.`**\
**`… is a git repository of its own, so that stays in the copy.`**\
**`… can't be read, so that stays in the copy.`**\
**`The copy is …`**

- *Means:* Border-line puts into your folder what git would take into a commit, also new files. Files that git ignores are not among that, and neither are repositories inside the project.
- *Do:* If you need one, copy it by hand. The box or `borderline clean` names the folder of the copy.

**`… deleted …. Your folder leaves that out (sparse checkout), but the project still has it. Only git can delete it there: git rm --sparse`**\
**`Until then … stays in the copy, because it takes the place of that.`**

- *Means:* git is set up to show you only a part of this project (a sparse checkout). The agent deleted a file from the part that you don't see. Border-line can't delete a file that is not there, so the project still has it. A new file in the same place, such as a file where a folder was, has to wait for that.
- *Do:* If the file should go, run `git rm --sparse FILE` in your folder. If you don't know why it should, ask the agent first.

**`… took out the submodule …. Submodules stay as they are in your folder, also when .gitmodules changes. Do that part yourself with git.`**\
**`… added the submodule …. Submodules stay as they are in your folder, also when .gitmodules changes. Do that part yourself with git.`**\
**`… changed the submodule …. Submodules stay as they are in your folder, also when .gitmodules changes. Do that part yourself with git.`**

- *Means:* A submodule is another git project inside this one. Border-line puts files into your folder, but not such a project. If the file `.gitmodules`, which lists them, is among the changes, it goes there without the rest.
- *Do:* Ask the agent for the git commands that do the same in your folder, read them, and run them yourself in a terminal. Or choose `Not now` and leave the submodule as it was.

**`… already in your folder`**\
**`more file`**

- *Means:* A part of the agent's changes is in your folder already, so it is not offered again.
- *Do:* Nothing.

**`As edits that are not committed. If any part does not fit, nothing is written.`**\
**`Not now`**

- *Means:* What the yes would do. Your folder gets all of these files or none.
- *Do:* Look through the list and the changes first. Then choose the second line and press Enter. If there is a third line, read the next entry first.

**`Put … there, without what sets up a tool`**\
**`Put … there, also what sets up a tool`**

- *Means:* Some of the changed files can make a tool run something by itself, such as `.claude/settings.json`. You can take the rest without them.
- *Do:* Read what these files do. [What a project's own settings do](messages-project-settings.md#what-a-file-does) explains each line. If you are not sure, take the rest only.

**`What sets up a tool is too long to be shown here, so Border-line can't put it there. Copy it yourself after you have read it.`**

- *Means:* Border-line only puts such files into your folder when you could read all of them in the box.
- *Do:* Open them in the agent's copy, and copy over what you want.

**`The files are in ….`**

- *Means:* The change is longer than the box can show. This is the agent's copy, with all of it.
- *Do:* Look at the files there before you say yes.

**`other changes were put into your folder or taken out meanwhile. Look at it again`**

- *Means:* Between your look and your yes, something else was put into your folder or taken out. Nothing was written.
- *Do:* Press the same key again and look at the new state.

**`What you changed in … goes into ….`**

- *Means:* The change renames a file that you have edited. That file goes away, and your edit is in the new one.
- *Do:* If your edit should not be there, for example a password in a file that you commit, say "Not now" and move it first. If you say yes, look at the new file before you commit.

## After putting changes into your folder

**`Put 2 files into …, not committed. Ctrl+] x takes that back out.`**

- *Means:* It worked. The files are in your folder as ordinary edits.
- *Do:* Look at them, run your tests, and commit when you are content.

**`Nothing was written. The rest is in your folder already, or can't be there without what sets up a tool.`**

- *Means:* You left out the files that set up a tool, and nothing else was left to write.
- *Do:* Press `Ctrl+]` `k` again if you want those files too, and read what they do.

**`Your folder already had all of that, so nothing was written.`**

- *Means:* Everything was there already.
- *Do:* Nothing.

**`… The copy could not be marked as kept, so the same files will be offered again: …`**

- *Means:* The files are in your folder. Only Border-line's own note about it could not be written.
- *Do:* Nothing is lost. If the same files are offered again, say yes: files that are there already are not written twice.

**`Nothing was written, because … also changed in your folder, in the same place. …'s version is still in its copy, ….`**\
**`Nothing was written.`**

- *Means:* You, or another agent whose work you kept, changed the same lines. Border-line does not choose between two versions, so your folder is as it was.
- *Do:* Take one of the two ways that the tile names: [when changes don't fit](3-your-folder.md#when-changes-dont-fit).

**`Two ways to go on. If another agent made that change, hand it …'s work (Ctrl+] h) and keep what it puts together. If you made it, merge the two by hand from the copy.`**

- *Means:* How to go on when two agents, or you and an agent, changed the same place.
- *Do:* Either way keeps both. To start over instead, see [when changes don't fit](3-your-folder.md#when-changes-dont-fit).

**`Nothing was written into your folder: …`**

- *Means:* Your folder is as it was. The reason stands behind the colon.
- *Do:* Look for the reason in the list below, mend it and press `Ctrl+]` `k` again.

**`Your folder is not as it was.`**\
**`This went wrong in the middle, so your folder is not as it was before: …. Not every file could be put back: …. The old files are in …`**

- *Means:* Some files were changed and others not, and putting them back failed too. This is rare, for example when the disk fails. The old files are in the folder named at the end.
- *Do:* Don't start anything new in this folder. Copy the old files back from there by hand, and compare with `git diff`.

**`Until then, don't give … a fresh copy. Its copy may be the only one that is complete.`**

- *Means:* Your folder may be half changed, and the agent's copy has all of it.
- *Do:* First get your folder right, as the text above says. Leave the agent's copy alone until then.

## Why something could not be written

**`a sparse checkout leaves out some of the files that would go away. Take them out with git: …`**

- *Means:* The change deletes files that your folder doesn't show, because git is set up to show only a part of the project. Nothing was written, and all of the change is still where it was.
- *Do:* Run `git rm --sparse FILE` for each file named, and put the changes there again.

**`nothing was written, because the changes don't fit these files as they are now: …`**

- *Means:* These files changed in the same place on the other side too. Nothing was changed.
- *Do:* [When changes don't fit](3-your-folder.md#when-changes-dont-fit) has two ways to go on.

**`the files could not be compared with those that git knows: …`**

- *Means:* The project has a git filter, and Border-line could not find out what it leaves out. So it wrote nothing.
- *Do:* Run `git status` in your folder and look if it reports the same problem.

**`… holds more than git sees, because the filter … of the project leaves something out. That would be lost`**

- *Means:* A git filter of the project hides a part of this file from git, such as the results in a notebook. Replacing the file would lose that part.
- *Do:* Copy the agent's version by hand from its copy, or bring your file into the form that git has, then try again.

**`the new files could not be prepared, maybe because the disk is full: …`**

- *Means:* There was no room, or no right, to write the new files beside the old ones. Your files were not touched.
- *Do:* Free some space on the disk, then try again.

**`… would be a link that leads back to itself, so what is there now would be lost`**

- *Means:* The change puts a link in the place of a file or folder, and in your folder that link leads round to itself. Nothing was written.
- *Do:* Ask the agent to take the link out of its copy, or to lead it somewhere else. Then press the same key again.

**`what you changed would now go into another file, which you have not been told. Look at it again`**

- *Means:* Between your look and your yes, you changed a file that this renames. Nothing was written.
- *Do:* Press the same key again and read where your change goes.

**`… is on another disk than the project`**

- *Means:* A part of the project is on another disk, and there a file can't be replaced in one step.
- *Do:* Copy this file by hand from the agent's copy.

**`… could not be replaced: …`**

- *Means:* The system refused to replace this file. The reason stands behind the colon.
- *Do:* Mostly a matter of rights: look at who owns the file. Then try again.

**`… changed at this moment. Try again`**

- *Means:* Another program wrote to this file in the same moment, so everything was put back.
- *Do:* Save in your editor, then try again.

**`… was saved again meanwhile, so it stays as it is now`**

- *Means:* While Border-line put files back, another program saved this one. The newer version stays.
- *Do:* Look at the file and compare it with `git diff`.

**`… more`**

- *Means:* More files are concerned than the message names.
- *Do:* Look at the whole list with `Ctrl+]` `k`.

## When Border-line was cut off in the middle

**`Changing files in … was cut off, so some of them may have changed and others not. This gets the files back as they were just before that, and undoes what you changed there since. New files that were put there stay. Run it in that folder: git restore --overlay --source=… --worktree -- :/`**\
**`When everything is right again, borderline clean takes this message away.`**

- *Means:* The computer or Border-line stopped while files were being written. git still has your files as they were.
- *Do:* If something is wrong in the folder, run the command that the message names, there. Then run `borderline clean` and say yes to delete the saved files. [More about this](8-when-something-goes-wrong.md#the-computer-stopped-while-files-were-written).

**`Where a file and a folder have changed places, it leaves what is there now, so that nothing in it is lost: …. To get back what was there, move that elsewhere and run the command with only that name after the --.`**

- *Means:* The message above has this too when a file stands now where a folder was, or the other way round. git would have to delete it to put back what was there.
- *Do:* Run the command. If you also want what was there, move the named file or folder elsewhere first, and run the command again with only its name after the `--`. Do that before `borderline clean`.

## A fresh copy

**`… works in your folder itself, so it has everything already.`**

- *Means:* This agent has no copy that could be made anew.
- *Do:* Nothing.

**`Start … from your folder as it is now?`**\
**`… keeps its conversation, but its copy is made again from your folder as it is now.`**\
**`Make a fresh copy`**

- *Means:* The agent gets a new copy with all that is in your folder now, also the work of the others that you put there. It does not forget what was said.
- *Do:* Choose "Make a fresh copy", or "Leave it".

**`What you kept of its work stays in your folder. Ctrl+] x can't take it out any more.`**

- *Means:* A fresh copy ends the way back: what you kept stays, and only you can take it out again.
- *Do:* If you are not sure about the changes, take them out first, or make a commit before.

**`Leave it`**\
**`Delete that and make a fresh copy`**

- *Means:* The two answers when the old copy holds work that is nowhere else.
- *Do:* "Leave it" changes nothing. The other one deletes what the box names, for good.

**`This would be deleted for good: ….`**\
**`To keep the changed files instead, close this and press Ctrl+] k.`**\
**`That does not bring the rest. To keep that, copy it yourself from ….`**\
**`Border-line can't put that into your folder. To keep it, copy it yourself from ….`**\
**`A staged version is not in the files there: git diff --cached shows it.`**

- *Means:* The agent's copy holds work that is nowhere else. The box names it and says how to keep it.
- *Do:* Choose "Leave it", save what you need in the way that is named, then ask for the fresh copy again.

**`… changed files, … commits and …`**\
**`… staged versions`**\
**`… more such folders`**\
**`… more ignored files`**\
**`… (a git repository of its own)`**\
**`… (a submodule)`**\
**`… changed submodule`**\
**`… (can't be read)`**\
**`something that could not be checked: …`**

- *Means:* What would be lost with a copy: files, versions that are only staged, commits, files that git ignores, repositories, changes to submodules and what Border-line could not look at.
- *Do:* Save what you need from the folder of the copy before you delete it.

**`Nothing was deleted, because the copy changed after you were asked. It now holds …. To look again, press Ctrl+] u.`**\
**`Nothing was deleted.`**

- *Means:* There is more in the copy now than the box had named, so the yes did not count.
- *Do:* Press `Ctrl+]` `u` again and read the new list.

**`There is no fresh copy.`**\
**`There is no fresh copy: …`**

- *Means:* The old copy is still there or could not be replaced. The reason stands behind the colon.
- *Do:* Mend the reason and press `Ctrl+]` `u` again.

**`… has a fresh copy of your folder.`**

- *Means:* It worked. The agent now sees your folder as it is.
- *Do:* Go on with your next message.

**`Border-line does not know which project it belongs to`**\
**`an agent made this folder, not Border-line, so there is nothing to compare it with`**\
**`putting another agent's work into it was cut off, so files can be missing`**

- *Means:* Border-line can't say if this copy still holds work, so it does not delete it without your yes.
- *Do:* Look into the folder yourself before you delete it.

**`… with the branch … is not a copy that Border-line made, so it stays`**

- *Means:* The session names a folder that is not one of Border-line's copies. Border-line never deletes such a folder.
- *Do:* Nothing. If it is yours, it stays as it is.

**`the copy at … was locked with git worktree lock: …`**

- *Means:* Somebody locked this copy on purpose with git, so Border-line leaves it alone.
- *Do:* If you don't need the lock any more, run `git worktree unlock` with this folder, then try again.

**`Some files of a deleted copy can't be deleted (…). Nothing in them is needed any more: …`**

- *Means:* A container or another user made files in the copy that you may not delete. Nothing you need is in there.
- *Do:* Leave them, or delete the folder as root.

## Where the agents work

**`… needs you`**\
**`… is working`**

- *Means:* The second line at the top of the window. It says which agents work and which ones wait for you.
- *Do:* Go to the tile that needs you.

**`Opening …`**\
**`Nothing runs yet in …`**\
**`Each agent has its own copy of …`**\
**`… works directly in …`**\
**`… works directly in …, the others in copies of it`**\
**`What an agent changes stays in its copy until you put it into your folder with Ctrl+] k.`**

- *Means:* The line at the top of the window. It says whose changes reach your real files at once.
- *Do:* Look at it before you ask an agent to change something.

## When you quit

**`An agent made a folder itself, beside the copies: …`**

- *Means:* An agent made a folder of its own beside Border-line's copies. Border-line does not know what is in it.
- *Do:* Look into it. `borderline clean` offers to delete it.

**`The session could not be saved: …`**

- *Means:* Quitting worked, but the session could not be written. `borderline resume` opens it as it was saved the last time.
- *Do:* Look at the reason, mostly a full disk.

**`Open this again with: borderline resume …`**

- *Means:* The session is saved. This is the command that opens it again.
- *Do:* Nothing. `borderline resume` alone opens the last one of the folder you are in.

**`Putting …'s changes into your folder failed. …`**

- *Means:* You quit while files were on their way into your folder, and that did not work. The reason follows.
- *Do:* If the text also says that changing files was cut off, first follow [chapter 8](8-when-something-goes-wrong.md#the-computer-stopped-while-files-were-written). Otherwise open the session again with `borderline resume` and press `Ctrl+]` `k`.

**`What … changed is already in your folder. Its copy was kept: …`**

- *Means:* The same files are in your folder, but Border-line did not put them there, for example because you copied them yourself. So it kept the copy to be sure.
- *Do:* `borderline clean` asks about it. If it names only `changed files that are already in your folder`, you lose nothing with `y`.

**`… has … that you have not put into your folder: …`**

- *Means:* This agent's work is not in your folder. Its copy was kept, at the place named here.
- *Do:* Open the session with `borderline resume` and press `Ctrl+]` `k`, or let `borderline clean` delete it.

**`The copy for … was kept, so that you can try the undo again: …`**

- *Means:* Border-line was closed while files were on their way out of your folder, and that did not work. Without the copy there would be nothing left to try it with.
- *Do:* Open the session with `borderline resume` and press `Ctrl+]` `x`.

**`The copy for … was kept, because it could not be checked or removed (…): …`**

- *Means:* Border-line could not find out if the copy still holds work, so it was kept.
- *Do:* Run `borderline clean` later. It looks again and asks.
