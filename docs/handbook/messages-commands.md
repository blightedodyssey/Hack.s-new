# Messages: the commands and the settings

What `borderline` prints in a terminal, without the window. An error begins with `borderline:`. The commands for skills and MCP servers have [a list of their own](messages-sharing.md).

In each message, `…` stands for a name, a number or a reason that changes.

- [When Border-line does not start](#when-border-line-does-not-start)
- [The orchestrator's window and its service](#the-orchestrators-window-and-its-service)
- [Opening a session again](#opening-a-session-again)
- [Cleaning up](#cleaning-up)
- [What `borderline status` says](#what-borderline-status-says)
- [Setting up, and taking it out again](#setting-up-and-taking-it-out-again)
- [Signing in and out](#signing-in-and-out)
- [The settings file](#the-settings-file)
- [Reasons from the system or from git](#reasons-from-the-system-or-from-git)

## When Border-line does not start

**`this needs a terminal`**

- *Means:* Border-line draws a window in the terminal, and here is none, for example in a pipe or a scheduled job.
- *Do:* Start it in a terminal window.

**`there is no option …; see borderline help`**

- *Means:* An option was misspelled, or belongs to another command.
- *Do:* Run `borderline help`.

**`one folder at a time; see borderline help`**

- *Means:* You named more than one folder.
- *Do:* Name one. Put a name with a space in it in quotes.

**`… is not a folder or a command; see borderline help`**

- *Means:* There is no folder and no command with this name.
- *Do:* Check the spelling. `borderline help` lists the commands.

**`borderline … takes nothing after it, but got …; see borderline help`**

- *Means:* This command takes nothing after it.
- *Do:* Run it without the rest.

**`this session has no agents that are known here`**

- *Means:* The saved session only has tiles for agents that this version of Border-line does not know.
- *Do:* Open it with the version that saved it, or start a new session.

**`there is no home folder: HOME is …, and it has to be a full path`**

- *Means:* Your shell does not say where your home folder is, and Border-line keeps its files there.
- *Do:* Start Border-line from an ordinary terminal. If this is one, set `HOME` to the full path of your home folder.

**`another Border-line is writing its files, and does not get done with that`**

- *Means:* Two Border-line commands wrote at the same time, and the other one did not finish within ten seconds.
- *Do:* Look for another Border-line that hangs, end it, and try again.

**`Saving and tidying up… Ctrl+C three times leaves at once.`**

- *Means:* You quit, and Border-line saves the session and removes empty copies.
- *Do:* Wait. Only if it hangs: Ctrl+C three times leaves at once. No work is lost then, but empty copies can stay, and `borderline clean` removes them.

## The orchestrator's window and its service

[The page about it](../orchestrator.md) says what the service is.

**`All in the window goes on. Open it again with: borderline orchestrator`**

- *Means:* The terminal no longer shows the window, but the window runs on in the background.
- *Do:* Nothing, or run that in the same folder to see it again. `borderline service status` says what is at work.

**`The window is shown somewhere else now.`**

- *Means:* You opened the same window in another terminal. Only one shows it at a time.
- *Do:* Go on there, or open it here again.

**`… is not a folder; see borderline help`**

- *Means:* What you named after `borderline orchestrator` is no folder.
- *Do:* Name a folder, or none to take the current one.

**`… can't lead yet. Claude Code and Codex can`**

- *Means:* Border-line has no way yet to give this agent the tools with which it hands out work.
- *Do:* Run `borderline orchestrator` or `borderline orchestrator codex`. The other agent can still do the work, and you can open it by hand in the window.

**`there is no folder for the service: …`**

- *Means:* The service needs the folder that `XDG_RUNTIME_DIR` names, which a desktop session has.
- *Do:* Start it from a terminal on your desktop.

**`the service could not be started: …`**\
**`the service was started, but does not answer: …`**\
**`the service does not answer`**\
**`the connection ended: …`**\
**`the service could not lock its socket: …`**

- *Means:* The terminal could not reach the service.
- *Do:* Try again. If it stays, `~/.local/share/borderline/service.log` says more.

**`the service's socket belongs to another user`**

- *Means:* What listens where the service should is not yours. Border-line does not talk to it.
- *Do:* Find out who else uses your account's runtime folder before you go on.

**`An agent started this. Only you may use the service.`**\
**`the service could not be set up: …`**

- *Means:* What you press in the window counts as your yes. So nothing that an agent started may show the window or stop the service, and it can't start one.
- *Do:* Use it from a terminal of your own. If you see this there, the terminal was opened from inside an agent's tool; open a new one from your desktop.

**`the service is gone. Open the window again to see what was cut off`**

- *Means:* The service ended while the terminal showed the window, for example because it was stopped or it crashed. What the agents did is saved.
- *Do:* Run `borderline orchestrator` again.

**`The service that runs is of another version (…). End it with "borderline service stop", which stops its agents, and open the window again.`**

- *Means:* Border-line was updated while its service ran.
- *Do:* When the agents are done, run `borderline service stop` and open the window again.

**`The window has just ended. Open it again.`**

- *Means:* The window was ending as you asked for it.
- *Do:* Open it again.

**`The window stopped because of an error. The service's log says more. …`**

- *Means:* Something in Border-line went wrong. The session was saved.
- *Do:* Open the window again. `~/.local/share/borderline/service.log` says what happened.

**`nobody is looking at this window, so there is no terminal for it`**

- *Means:* Something needed your terminal, such as a sign-in, and none shows the window.
- *Do:* Open the window and try again.

**`… service takes status or stop, but got …; see borderline help`**

- *Means:* `borderline service` knows only these two words.
- *Do:* Use one of them.

**`Nothing runs in the background.`**\
**`The service runs, without a window.`**\
**`The service runs these windows:`**\
**`…: agents at work: …, waiting for you: …, …`**\
**`a folder not chosen yet`**\
**`nobody looks at it`**\
**`open in a terminal`**

- *Means:* What `borderline service status` says. For each window: its project, how many agents work, how many wait for your answer, and whether a terminal shows it.
- *Do:* Nothing.

**`Stop it all anyway? [y/N]`**\
**`Nothing was stopped.`**\
**`The service has ended.`**

- *Means:* `borderline service stop` ends every window. When an agent is at work or waits for you, it asks first.
- *Do:* `y` stops all. The sessions are saved, and `borderline orchestrator` opens them again.

## Opening a session again

**`The last session of this folder is open in another window, so this is a new one.`**\
**`the session … can't be opened: …`**\
**`the session … can't be opened, and … resume … says more: …`**

- *Means:* The orchestrator's window could not take up the last session of this folder.
- *Do:* Close the other window that has it, or run `borderline resume` with its id to see why.

**`borderline resume takes a session id and a folder; see borderline help`**

- *Means:* You gave the command more than an id and a folder.
- *Do:* Use `borderline resume`, `borderline resume ID` or `borderline resume ID FOLDER`.

**`there is no saved session for this folder; borderline sessions lists the others`**

- *Means:* No session was saved for the folder you are in.
- *Do:* Run `borderline sessions` and go to the folder it names, or use the id from there.

**`there is a session that can't be read, and it may be the one of this folder; borderline sessions names it`**

- *Means:* A saved file is damaged or from another version, so Border-line can't tell which folder it belongs to.
- *Do:* Run `borderline sessions`. It names the file and says what is wrong with it.

**`the session … can't be opened: …`**\
**`that is not a session id`**

- *Means:* There is no session with this id, or its file can't be read. The reason stands behind the colon.
- *Do:* Copy the id from `borderline sessions`. For a reason about the file, see below.

**`the session … is open in another window; borderline sessions lists the others`**\
**`this session is open in another window`**

- *Means:* Another window has this session. Two can't have it at once.
- *Do:* Go to that window or close it. For a new session in the same folder, start `borderline` without `resume`.

**`the session could not be locked: …`**

- *Means:* The system did not let Border-line mark the session as in use.
- *Do:* Look at the reason, mostly a full disk or missing rights in `~/.local/share/borderline`.

**`the folder of this session is gone: …`**\
**`the project of this session is gone, and another one has its name now: …`**\
**`If you moved the project: borderline resume … <new folder>`**\
**`The copy of … is still here: …`**

- *Means:* The project is no longer where it was. The session and the copies are still there.
- *Do:* Run the command from the message with the new folder. If the project is really gone, the copies still hold the agents' versions of it.

**`… is not a folder`**

- *Means:* You named a new place for the project, but there is no such folder.
- *Do:* Check the spelling.

**`the project of this session is still there, so open it without another folder: …`**

- *Means:* You named another folder, although the project is still where it was.
- *Do:* Run `borderline resume` with the id alone.

**`the copies of this session don't belong to …: …`**\
**`the copy … could not be joined to …: …`**

- *Means:* The folder you named is not the project that the agents' copies came from.
- *Do:* Name the folder to which the project itself was moved.

**`…  (open)`**

- *Means:* A window has this session open.
- *Do:* Nothing. `borderline clean` leaves it alone.

**`Can't be read: …`**

- *Means:* This session file is damaged, or from another version of Border-line. The reason stands under it. Its copies are left alone.
- *Do:* Update Border-line if the reason says so. If you don't need the session, delete the file, then run `borderline clean`.

**`No saved sessions.`**

- *Means:* There is nothing to open again.
- *Do:* Nothing.

**`the file is damaged: …`**\
**`the file is damaged: it names no folder`**

- *Means:* The saved session can't be read, for example after a disk was full. The agents' copies are still there.
- *Do:* The copies are in `~/.local/share/borderline/worktrees`. Take from there what you need, delete the session file, and run `borderline clean`.

**`it was saved by a newer version of Border-line. Update Border-line to open it`**

- *Means:* You have an older Border-line now than the one that saved this session.
- *Do:* Update Border-line.

**`another version of Border-line saved it, with something that this one would lose (…). Open it with that version`**

- *Means:* Another version of Border-line saved more in this file than this one knows, and would lose it.
- *Do:* Open the session with that version.

**`the name of the folder … can't be saved. Rename it to open this again later`**

- *Means:* The name of the folder has letters that are no valid text, so the session can't be saved.
- *Do:* Rename the folder.

**`The agent may not remember what was said here, because Border-line can't give its tool the conversation id ….`**

- *Means:* The saved id of the conversation looks wrong, so Border-line does not pass it to the tool. What was said is still in the tile.
- *Do:* Tell the agent in a few words what it was about.

**`The copy … is not used, because …. Nothing in it was changed.`**

- *Means:* The saved session names a copy that Border-line does not trust. It is left as it is.
- *Do:* Look into that folder yourself if you need something from it.

## Cleaning up

**`Nothing is left over.`**

- *Means:* No copies, files or programs are left over.
- *Do:* Nothing.

**`Left alone: the session … in …`**

- *Means:* A window has this session open, or it could not be checked. So nothing of it was touched.
- *Do:* Close that window and run `borderline clean` again, if you want it cleaned too.

**`Ended what an agent had left running: the session … in …`**

- *Means:* Something that an agent had started still ran, although its window is closed. It was ended.
- *Do:* Nothing.

**`…, from 28 Dec 15:04, in …`**\
**`A folder beside the copies that belongs to no saved session`**

- *Means:* This copy holds something that is nowhere else. The lines under it say what.
- *Do:* Read them before you answer the question that follows.

**`Left alone, because its session can't be read: …`**

- *Means:* Border-line can't read the session of this copy, so it does not know if the copy still matters.
- *Do:* Run `borderline sessions` to see what is wrong with the file.

**`Left alone: …`**

- *Means:* This was not deleted. The reason stands with it.
- *Do:* Mostly nothing. Run `borderline clean` again when the reason is gone.

**`Delete the files as they were for good, because everything is right again?`**

- *Means:* Files were being changed when Border-line was cut off. git has them as they were before, and asks if you still need that.
- *Do:* Say yes only after you have looked at your folder and all is right there. `n` keeps the old files.

**`Removed what was left of changing files in …`**

- *Means:* Leftovers of a change that was cut off are gone now.
- *Do:* Nothing.

**`Removed, it held nothing new: …`**

- *Means:* The copy had nothing that is not in your folder.
- *Do:* Nothing.

**`Left alone, because it can't be removed: …`**

- *Means:* git or the system refused. The reason stands under it.
- *Do:* Read the reason. For a copy that a container wrote into, it is mostly a matter of rights.

**`…  (git ignores it)`**\
**`…  (a staged version)`**

- *Means:* The agent has staged a version of this file that the file itself no longer has. It goes with the copy.
- *Do:* If you may want it, say no, and look at it with `git diff --cached` in the copy.

**`…  (a git repository of its own)`**\
**`…  (can't be read)`**\
**`changed files that are already in your folder: 2`**\
**`commits: 1`**

- *Means:* What is in the copy. All but the files that are already in your folder would be gone after a yes.
- *Do:* If you need something from it, answer `n` and copy it first, or open the session with `borderline resume`.

**`Delete this work for good?`**

- *Means:* A yes deletes what the list shows, and there is no way back.
- *Do:* Answer `y` only if you don't need it. Enter alone means no.

**`Border-line can't tell all that is in it: …`**\
**`Delete it anyway, for good?`**

- *Means:* There can be more in this copy than the list shows.
- *Do:* Look into the folder yourself first. Enter alone means no.

**`Deleting it…`**\
**`Deleted: …`**

- *Means:* The copy is deleted, as you said.
- *Do:* Nothing.

**`Left alone, because it changed after you were asked. To look again: borderline clean`**

- *Means:* Something new came into the copy while you were reading, so your yes did not count.
- *Do:* Run `borderline clean` again and read the new list.

## What `borderline status` says

Each line that starts with a number under "What to do:" is a step for you. The others only tell you what is there.

**`What to do:`**\
**`Nothing is missing.`**\
**`What is left to do:`**\
**`All is ready. Go to a project and type: borderline`**

- *Means:* The end of the check: what is left for you, or that nothing is.
- *Do:* Go through the steps from the top.

**`This took too long to find out.`**\
**`Try again later, because … could not be checked: borderline status`**

- *Means:* One part of the check did not answer in time.
- *Do:* Run `borderline status` again. If the same part hangs again, try that tool by itself.

**`Its folder is not in your PATH.`**\
**`Add … to your PATH, so that the menu and the shell find borderline.`**

- *Means:* The system does not find Border-line by its name, because its folder is not one it looks in.
- *Do:* Add the folder that is named to `PATH` in the settings of your shell, and open a new terminal.

**`The menu and the shell start another one: …`**

- *Means:* Another program called `borderline` comes first, or another copy of this one.
- *Do:* Run the path that is named to see what it is. Delete the one you don't want, or call this one by its full path.

**`There is a mistake in them, so Border-line does not start. What follows goes by the usual ones.`**\
**`Correct the settings: …`**

- *Means:* A mistake in the settings file stops Border-line, so that a wrong safety setting can't go unnoticed.
- *Do:* The step names the line or the setting. See [the settings file](#the-settings-file) below.

**`The usual ones. There is no ….`**

- *Means:* You have no settings file. Border-line works without one.
- *Do:* Nothing. `borderline setup` offers to make one.

**`…, 24-bit color`**

- *Means:* Your terminal can show all colors.
- *Do:* Nothing.

**`It has no name`**\
**`…. NO_COLOR is set, so Border-line shows no colors.`**\
**`Take NO_COLOR out of your environment to see the colors.`**

- *Means:* Something in your environment asks all programs to leave out colors.
- *Do:* Take `NO_COLOR` out of the settings of your shell, if you want the colors.

**`…, without 24-bit color`**\
**`Use a terminal with 24-bit color, such as Alacritty. In this one the tiles are hard to tell apart.`**

- *Means:* Your terminal does not say that it can show all colors.
- *Do:* Use another terminal, such as Alacritty. In tmux, colors may have to be turned on in its settings.

**`Not found. Border-line works without it, but has no menu entry and no shortcut then.`**\
**`…, with a menu entry and the shortcut …`**\
**`…, without a shortcut`**\
**`Get a menu entry and a shortcut: borderline setup`**\
**`Look at why borderline setup can't add a shortcut: …`**

- *Means:* Whether you use Omarchy, and whether Border-line is in its menu and has a shortcut.
- *Do:* If you want them, run `borderline setup`. You can always start Border-line by typing `borderline`.

**`Omarchy did not list its shortcuts: …`**

- *Means:* Omarchy did not say which shortcuts are taken, so Border-line adds none.
- *Do:* Run `omarchy menu keybindings --print` and look what it says.

**`Not found, so the agents get no copies of a project.`**\
**`…, so the agents may get no copies of a project`**\
**`It does not say its version.`**\
**`…, which is too old for the agents' copies of a project`**\
**`Install git … or newer.`**\
**`Update git to … or newer.`**\
**`Find out what is wrong with git. Try: git --version`**

- *Means:* git is missing, broken or older than 2.40. Without it, only one agent at a time can work, in your folder itself.
- *Do:* Install or update git.

**`…, from your settings, can't be started`**\
**`Correct tools.….command in the settings.`**

- *Means:* Your settings name a program for this agent that is not there.
- *Do:* Correct `command` under `[tools.…]`, or take the line out to use the usual name.

**`not installed`**

- *Means:* This tool is not on your computer.
- *Do:* Install it if you want to use this agent. The step says how.

**`installed. Border-line does not ask it if you are signed in. Its own CLI shows that.`**

- *Means:* Border-line only looks whether Antigravity is there. It never asks it anything.
- *Do:* Open its tile. The tool itself shows if you are signed in.

**`Its built-in view can't start: there is no ….`**\
**`Install Bubblewrap for Antigravity's built-in view. On Arch: sudo pacman -S bubblewrap`**

- *Means:* Antigravity's built-in view only starts inside Bubblewrap, and the program is not at that place. Its tile would say that it can't be locked into its copy.
- *Do:* Install Bubblewrap, or set `view = "cli"` under `[tools.antigravity]` to use its own CLI.

**`Find out what is wrong with …'s tool. Try: …`**\
**`it does not answer`**\
**`it does not run: …`**\
**`it ended with an error`**

- *Means:* The tool is there, but did not answer the question whether you are signed in.
- *Do:* Run the command that is named and read what the tool says.

**`signed out. Sign in with: borderline login …`**

- *Means:* The tool has no valid sign-in.
- *Do:* Run the command that is named, or press Enter in the tile.

**`…, which Border-line was never tested with`**\
**`…. It does not say its version`**\
**`…. That is older than anything Border-line was tested with`**\
**`Update …. Border-line was tested with … to ….`**\
**`…. Border-line was last tested with …`**

- *Means:* How your version of the tool compares with the ones Border-line was tried with. Newer ones mostly work.
- *Do:* Update a tool that is too old. With a newer one, watch for odd things in its tile, and look for an update of Border-line.

**`It can't be told whether someone changed the skills.`**\
**`Look at why the shared skills can't be checked: …`**\
**`Skills that are not what you added any more: …`**\
**`Look at the shared skills, because someone changed them: borderline skills`**\
**`Skills whose folder is gone: …`**\
**`Add them again or forget them: borderline skills`**

- *Means:* Something about your shared skills is not as you left it.
- *Do:* Run `borderline skills`. It says which one, and both ways to go on.

**`There is a mistake in the list of MCP servers, or it can't be read.`**\
**`Correct the list of MCP servers. This says what is wrong with it: borderline mcp`**

- *Means:* The list of shared MCP servers has a mistake, and the agents start without them.
- *Do:* Run `borderline mcp`. It says what is wrong.

**`It can't be told which MCP servers … has.`**\
**`Look at …'s settings: …`**\
**`…'s settings differ from the list of MCP servers.`**\
**`Look at the change to …'s settings: borderline mcp update`**

- *Means:* Antigravity's own settings file does not match your list of servers, or can't be read.
- *Do:* Run `borderline mcp update`. It shows the change and asks.

**`… kept from earlier sessions, because they may hold work. borderline clean goes through them.`**

- *Means:* These copies hold something that may not be in your folder.
- *Do:* Run `borderline clean` when you have time. It asks about each.

**`Saved sessions that can't be read: …. borderline sessions names them.`**

- *Means:* Some session files are damaged or from another version.
- *Do:* Run `borderline sessions`. It names them.

## Setting up, and taking it out again

**`Looking at what is there...`**

- *Means:* The beginning of `borderline setup`. It asks the tools for their versions and if you are signed in.
- *Do:* Wait. It takes a few seconds.

**`Sign in to … now? Its own tool does that.`**

- *Means:* Border-line offers to open the tool's own sign-in. It takes no part in it.
- *Do:* Answer `y`, or Enter to leave it for later.

**`not every step worked, see above`**

- *Means:* One of the steps failed. The reason stands above, at that step. The other steps were done.
- *Do:* Mend it and run `borderline setup` again. What is done already is not asked again.

**`This computer does not seem to run Omarchy, so there is no menu entry or shortcut to add.`**

- *Means:* The menu entry and the shortcut are only for Omarchy.
- *Do:* Nothing. Start Border-line by typing `borderline`.

**`No menu entry was added: …`**\
**`No shortcut was added: …`**

- *Means:* Border-line did not change this file. The reason stands behind the colon.
- *Do:* Read the reason below, or add the entry by hand.

**`The Omarchy menu already has an entry.`**\
**`There is already ….`**

- *Means:* It was added before, by you or by Border-line.
- *Do:* Nothing.

**`This adds to …:`**\
**`This takes out of …:`**\
**`Add the menu entry?`**\
**`Add the shortcut …?`**\
**`Take it out?`**

- *Means:* The lines are exactly what would change in this file of yours.
- *Do:* Read them, then answer `y`, or Enter for no. The old file is kept.

**`Not changed.`**

- *Means:* You said no, or nothing. The file is as it was.
- *Do:* Nothing.

**`Done.`**\
**`The file as it was: …`**

- *Means:* The change is made, and the old file is kept under this name.
- *Do:* Nothing. Delete the old file when you are content.

**`Make a settings file to look through? Every setting in it is switched off, so nothing changes.`**\
**`No settings file was made: …`**

- *Means:* The file is only an example to begin with. If it could not be made, the reason stands behind the colon.
- *Do:* Answer as you like. Border-line works without it.

**`There is nothing of Border-line in your Omarchy files.`**

- *Means:* Nothing was added by Border-line, or it is out already.
- *Do:* Nothing.

**`… can't be read as it is: …`**\
**`adding to … would break it`**\
**`it has no { } to put an entry in`**

- *Means:* Your Omarchy menu file is written in a way that Border-line can't add to safely. It was not changed.
- *Do:* Look at the file for a missing comma or bracket, or add the entry by hand.

**`… ends with a return, and Lua allows nothing after that`**\
**`every shortcut I tried is already used`**

- *Means:* Border-line found no safe place, or no free keys, for a shortcut. The file was not changed.
- *Do:* Add a shortcut of your own to that file, which runs `omarchy-launch-or-focus-tui borderline`.

**`taking the entry out of … would break it, so I left it alone`**

- *Means:* You have added something to Border-line's entry, and taking it out would leave a broken file.
- *Do:* Take the entry out by hand.

**`… is a link that leads in a circle`**

- *Means:* The file is a link that leads back to itself.
- *Do:* Repair the link. `ls -l` shows where it leads.

**`… changed in the meantime, so I left it alone`**

- *Means:* The file was changed while Border-line showed you the change, so the yes did not count.
- *Do:* Run the command again. It shows the change as it would be now.

**`… was changed, but then: …`**

- *Means:* The file has the change, but Border-line could not note that it was made here.
- *Do:* Look at the reason, mostly a full disk. Run the same command again.

## Signing in and out

**`there is no agent called …`**

- *Means:* There is no agent with this name.
- *Do:* Use `claude`, `codex` or `antigravity`.

**`say which agent, such as: borderline … claude`**

- *Means:* Signing out needs the name of one agent.
- *Do:* For example: `borderline logout claude`.

**`…: not installed. …`**

- *Means:* This tool is not on your computer.
- *Do:* Install it as the message says, then try again.

**`…: Border-line does not do this for …. Open borderline … and do it there.`**

- *Means:* Antigravity signs out only in its own window.
- *Do:* Run `borderline antigravity` and do it there.

**`Antigravity: Sign in in a terminal, with the sign-in kept in a file: AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy`**

- *Means:* After `borderline login antigravity`. Border-line doesn't sign you in to Antigravity, and its built-in view can only read a sign-in that is kept in a file.
- *Do:* Run that command in a terminal and sign in there.

**`…: already signed in.`**\
**`…: opening its own ….`**

- *Means:* There is nothing to do for this one, or the tool's own sign-in opens now.
- *Do:* Follow what the tool says.

**`…: … did not finish: …`**\
**`the … did not work for …`**

- *Means:* The tool's own sign-in ended without success, or you stopped it with Ctrl+C.
- *Do:* Try again. If it fails again, run the tool by itself and sign in there.

**`the question was cut short`**

- *Means:* The input ended before you had answered, for example with Ctrl+D.
- *Do:* Run the command again and answer the question.

## The settings file

It is `~/.config/borderline/config.toml`. Most of these messages name the file first. Border-line does not start until the mistake is mended, or the line is taken out.

**`…: use_api_keys has to be true or false`**\
**`…: tiles has to be a list of texts in quotes, such as ["a", "b"]`**\
**`…: … has to be a part of its own that starts with the line […]`**\
**`…: theme has to be text in quotes`**

- *Means:* The value has the wrong form.
- *Do:* Write it as the message says.

**`…: helpers is …, but it has to be 1 or more`**

- *Means:* The settings file asks for no helper at all.
- *Do:* Write `helpers = 1` or a larger number, or take the line out.

**`…: proof_runs is …, but it has to be 2 to 100`**

- *Means:* The settings file says how many times the mode Detective runs a test before it believes it. One run proves nothing, and more than 100 take too long.
- *Do:* Write `proof_runs = 7` or another number from 2 to 100, or take the line out.

**`…: measure_runs is …, but it has to be 3 to 50`**

- *Means:* The settings file says how many times the mode Bottleneck measures a time or a number, to take the middle one. With fewer than 3 there is no middle, and more than 50 take too long.
- *Do:* Write `measure_runs = 5` or another number from 3 to 50, or take the line out.

**`…: there is no setting called …`**

- *Means:* There is no such setting. Mostly it is misspelled, or stands under the wrong heading.
- *Do:* Compare it with the example in [settings.md](../settings.md).

**`…: there is no agent called …`**

- *Means:* There is no such agent after `tools.`.
- *Do:* Use `claude`, `codex` or `antigravity`.

**`…: … is "…", but it can only be … or …`**\
**`…: tiles is "…", but it can only be each of …, once`**

- *Means:* This setting knows only the words that the message names.
- *Do:* Use one of them.

**`…: tools.….command is "…", but it can only be a name to look up in PATH or a full path`**

- *Means:* The command is a path that doesn't begin at `/` or `~/`. It would be looked for in the folder where the agent starts, which is your project or an agent's copy.
- *Do:* Write the full path, such as `~/bin/claude`, or only the name, such as `claude`.

**`…: tiles is empty`**

- *Means:* The list of tiles has nothing in it.
- *Do:* Name at least one agent, or take the line out.

**`…: tools.….view can only be cli, because Border-line never drives this agent`**\
**`…: set the model and mode of … in its own CLI, not here`**

- *Means:* OpenCode, Pi and Hermes run only as their own CLI, and only you choose their model and mode there.
- *Do:* Take the line out.

**`the settings file has a key for …, but there are only: …`**

- *Means:* There is no action with this name under `[keys]`.
- *Do:* Use one of the names that the message lists.

**`the settings file has the key … for …, which is not the name of a key. Good names are x, ?, f5, tab and alt+x`**

- *Means:* The key is written in a way that no terminal knows.
- *Do:* Write it like `x`, `f5`, `tab` or `alt+x`.

**`the settings file uses … for …, but numbers choose a tile`**

- *Means:* The numbers go to the tiles, so they can't be used for anything else.
- *Do:* Choose another key.

**`the settings file uses … for …, but that is the leader key`**\
**`the settings file uses the key … for both … and …`**

- *Means:* One key can't do two things.
- *Do:* Choose another key for one of them.

**`the leader key … is not the name of a key. A good one is ctrl+]`**\
**`the leader key is …, but it needs ctrl or alt, such as ctrl+], or has to be a function key. Otherwise you could not type it any more`**\
**`the leader key can't be ctrl+c, which stops an agent and quits`**

- *Means:* The key before all others has to be one that you never type in a text, and not the one that stops an agent.
- *Do:* Use `ctrl+]`, another letter with `ctrl` or `alt`, or a function key such as `f5`.

**`What you chose in earlier windows can't be read, so the settings file counts, and a new choice replaces it. …: …`**

- *Means:* Border-line keeps what you choose inside the window, such as the colors, in a file of its own. That one is damaged.
- *Do:* Nothing. Choose again in the window.

## Reasons from the system or from git

Many messages end with a reason that is not Border-line's own. These are the frequent ones, in the system's words. For others, git's or the tool's own documentation helps.

**`no space left on device`**

- *Means:* The disk is full.
- *Do:* Free some space, then do the same again. `df -h` shows which disk it is.

**`permission denied`**

- *Means:* You may not read or write this file or folder.
- *Do:* Look at who owns it with `ls -l`. A container or `sudo` often leaves files of another user behind.

**`no such file or directory`**

- *Means:* The file or folder is not there, or no longer.
- *Do:* Check the spelling, or whether it was moved.

**`read-only file system`**

- *Means:* Nothing can be written there, for example on a stick with a lock, or after a fault of the disk.
- *Do:* Use a folder on another disk. If it is your main disk, restart the computer and look at its health.

**`executable file not found in $PATH`**

- *Means:* The program is not installed, or the system does not look in its folder.
- *Do:* Install it, or write its full path into the settings.

**`exit status 1`**

- *Means:* A program ended with an error and said nothing more.
- *Do:* Run the same program by itself in a terminal. It often says more there.

**`signal: killed`**

- *Means:* Something ended the program from outside, often the system because the memory was full.
- *Do:* Close what you don't need, then start it again.
