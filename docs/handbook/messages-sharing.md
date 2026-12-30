# Messages: skills and MCP servers

What `borderline skills` and `borderline mcp` say, and what the window says about a shared skill that changed. What an agent says about a server that does not work is in [the list about the agents](messages-agents.md#mcp-servers-seen-from-a-tile).

In each message, `…` stands for a name, a number or a reason that changes.

- [Skills that changed](#skills-that-changed)
- [Adding and removing a skill](#adding-and-removing-a-skill)
- [Why a skill can't be shared](#why-a-skill-cant-be-shared)
- [The list of MCP servers](#the-list-of-mcp-servers)
- [Adding a server](#adding-a-server)
- [Antigravity's settings file](#antigravitys-settings-file)
- [Signing in to a server](#signing-in-to-a-server)

## Skills that changed

**`The shared skill … was changed after you added it. If that was you, confirm it with: borderline skills add …`**\
**`If not, take it out with: borderline skills remove …`**\
**`If not, take it out with: borderline skills remove …, and delete what is there`**\
**`Claude Code sees something else again, which is in …. Look at both before you do either.`**

- *Means:* Somebody or something has changed this skill since you said yes to it. All agents would use the changed one.
- *Do:* Look at its files in `~/.agents/skills`. Then take one of the two ways that the message names.

**`Claude Code sees something else than the shared skill …, because its link to it was replaced. If that was you, share what is there now with: …`**\
**`If not, put the shared one back with: …`**

- *Means:* Claude Code has another skill with this name than the other agents.
- *Do:* Look at the one in `~/.claude/skills`. Then take one of the two ways that the message names.

**`It can't be told whether someone changed the shared skills. …`**

- *Means:* Border-line could not compare your skills with what they were. The reason follows.
- *Do:* Run `borderline skills`. Start the agents only if you are sure that nobody changed a skill.

**`Its folder is gone. Add it again, or forget it with: borderline skills remove …`**

- *Means:* The skill is in Border-line's list, but its folder is not there any more.
- *Do:* Add it again, or run the command from the message to forget it.

**`Not added by Border-line, so it was not checked.`**

- *Means:* This skill came to `~/.agents/skills` in another way. Border-line shows it, but does not watch it.
- *Do:* Nothing. The agents can use it.

**`there is no list in it`**\
**`the list of shared skills can't be read: …: …`**

- *Means:* Border-line's own note of the skills you added is damaged.
- *Do:* Look at the file that is named. If you delete it, the skills stay, but Border-line no longer knows that it added them.

**`Hermes sees something else than the shared skill …, because its link to it was replaced by what is in …. Hermes can write such skills itself. If you want to keep that one, share it with: …`**\
**`Hermes has something else in place of its link, in …. Look at that one too.`**\
**`Claude Code's link to it was replaced too, and Claude Code gets the same one again.`**

- *Means:* Hermes, or something else, has put another skill where the link to the shared one was.
- *Do:* Look at the skill in that folder. Then take one of the two ways that the message names: share it with all agents, or put the shared one back.

**`There is a new skill … in …, which Border-line did not add. The agents follow what it says. If you don't know it, look at it before you go on. You are not asked again once you say yes.`**

- *Means:* Something other than Border-line put a skill where all agents look for them. That can be another program, or an agent.
- *Do:* Look at its `SKILL.md`. Say yes if you know it. Otherwise close, and delete its folder.

## Adding and removing a skill

**`use borderline skills, borderline skills add <folder>, borderline skills remove <name> or borderline skills starter`**

- *Means:* The command was not complete, or misspelled.
- *Do:* Use one of the forms that the message names.

**`No skills are shared yet. Add those that come with Border-line with: borderline skills starter`**\
**`In …. Listing them costs each new session up to about … tokens.`**

- *Means:* What is shared, or that nothing is yet. The number is what the names and descriptions cost in each session.
- *Do:* `borderline skills starter` offers the five that come with Border-line, and asks about each.

**`not all of them were added`**

- *Means:* At least one of the starter skills was not added. Its reason stands above.
- *Do:* Mend the reason and run it again. Those that are there are not asked about again.

**`… is shared already, just like this.`**

- *Means:* You have this skill already, without a difference.
- *Do:* Nothing.

**`Left out: …: hidden files are left out`**\
**`Left out: …: Python makes it anew`**\
**`Left out: …: it can ask for tools in Codex only`**\
**`Left out: allowed-tools: it would let Claude Code use tools without asking you`**\
**`Left out: hooks: it would let Claude Code run commands without asking you`**\
**`Left out: …: only one of the agents knows it`**

- *Means:* This part of the skill is not shared, because it would skip a question or only work for one agent.
- *Do:* Mostly nothing. If the skill needs it, it can't be shared.

**`Note: Only Claude Code fills in …. The other agents see it as it is written.`**\
**`Note: SKILL.md is long. Antigravity reads only its first part at once, and every use costs all agents that much context.`**\
**`Note: … holds characters that don't show. They are written out as \u… here.`**

- *Means:* The skill can be shared, but something in it may not work as its author meant, or may be there to mislead.
- *Do:* Read the place that is named before you say yes. For characters that don't show, ask yourself why they are there.

**`… (… bytes)`**\
**`… (… bytes, a program)`**

- *Means:* The files of the skill, with their size. "A program" means that it can be started.
- *Do:* Read the text below. A script can do what any command can.

**`The text is too long to show here. Until you answer, read it in …`**\
**`Not text, so it can't be shown: …`**\
**`… was changed while you read it, so nothing was shared`**

- *Means:* All of a skill has to be there for you to read before you say yes. A long one is in a file for that time.
- *Do:* Open the file and read it. Say no to a skill with a part that can't be shown, unless you know where it comes from.

**`It takes the place of the one that is there, which is kept.`**\
**`Claude Code gets this one too, in place of what is in …, which is kept.`**\
**`The one that is there was changed after it was added.`**\
**`What was there is now in …`**

- *Means:* There is a skill with this name already. The old one is moved to `~/.local/share/borderline/removed-skills`, not deleted.
- *Do:* Say no if you want to keep the old one in use.

**`Share this with all agents?`**\
**`Not changed.`**\
**`Done. New sessions of every agent see it.`**\
**`Done. New sessions of every agent but Hermes see it.`**

- *Means:* The question before a skill is shared, and what came of it.
- *Do:* Read all of the skill first. Enter alone means no.

**`… is not shared any more.`**\
**`Claude Code still has one with this name, which Border-line did not put there: …`**

- *Means:* The skill is taken out. If Claude Code has one of its own with this name, that one stays.
- *Do:* Delete Claude Code's own by hand if you don't want it.

**`… is not one of the skills that were added here`**

- *Means:* Border-line did not add a skill with this name, so it does not remove one.
- *Do:* Look at the names with `borderline skills`.

**`Hermes gets a link to it in ….`**\
**`Hermes changes skills by itself when it learns something. That would change this one for all agents, and Border-line then asks you about it.`**

- *Means:* You have Hermes on this computer, so it gets the skill too. Unlike the others, it also writes to its skills.
- *Do:* Say yes if that is fine with you. If Border-line later says that a skill was changed, it may have been Hermes.

**`Hermes gets this one too, in place of what is in …, which is kept.`**

- *Means:* Hermes had a skill with this name. It is moved to `~/.local/share/borderline/removed-skills`, and Hermes uses the shared one.
- *Do:* Nothing. If you want the old one back, it is in that folder.

**`Hermes does not get it, because it has another one of its own in ….`**

- *Means:* Hermes has a skill with this name that Border-line did not put there. It stays as it is.
- *Do:* Nothing. If you want Hermes to use the shared one, delete or rename its own and share the skill once more.

**`Hermes still has one with this name: …`**\
**`What Claude Code had under this name before is in …`**

- *Means:* Something else was in this place before you shared the skill. It was moved there, not deleted.
- *Do:* Nothing, or delete that folder yourself.

**`Hermes does not have …: …`**

- *Means:* The skill is shared, but the link for Hermes could not be made. The reason is at the end.
- *Do:* Mend the reason and share the skill once more.

**`the skill is not shared any more, but its link is still there: …`**

- *Means:* The skill was taken out, but a link to it could not be deleted.
- *Do:* Delete the link that the message names.

**`its folder is gone`**

- *Means:* The folder of the skill was deleted or moved while Border-line worked with it.
- *Do:* Add the skill again.

## Why a skill can't be shared

**`… can't be shared: …`**

- *Means:* The reason follows. Nothing was changed.
- *Do:* Look the reason up below.

**`there is no SKILL.md in this folder`**

- *Means:* This folder is no skill. A skill needs a file with exactly this name.
- *Do:* Name the folder in which `SKILL.md` lies.

**`a file has a name that does not show as it is: …`**\
**`… is a link or a special file. A shared skill holds only plain files`**

- *Means:* Something in the folder is not a plain file, or its name is made to mislead.
- *Do:* Look at the file that is named. Take it out if you don't know what it is for.

**`… would be a second skill inside this one. Add it by itself`**

- *Means:* There is a second `SKILL.md` in a folder further down.
- *Do:* Add that folder as a skill of its own, and take it out of this one.

**`this folder is too big for a skill: the limit is … files and … MB`**

- *Means:* You may have named a whole project instead of one skill.
- *Do:* Name the folder of the skill, or take out what it does not need.

**`SKILL.md is not plain text`**\
**`SKILL.md must begin with its name and description between two lines of ---`**\
**`the first lines of SKILL.md can't be read: …`**\
**`… in SKILL.md is not text`**

- *Means:* The head of `SKILL.md` is not as the agents need it.
- *Do:* The file has to begin with a line `---`, then `name:` and `description:` with text behind them, then another line `---`.

**`SKILL.md sets …, which only Claude Code keeps to. The other agents would ignore it, so this skill can't be shared`**

- *Means:* The author wants something that only Claude Code does. The other agents would use the skill in another way than it was meant.
- *Do:* Keep this skill for Claude Code alone, in `~/.claude/skills`.

**`the name of a skill is up to 64 small letters, digits and single dashes, such as run-tests-and-show-failures, but this is …`**\
**`SKILL.md has no description. The agents need it to know when to use the skill`**\
**`the description has … bytes. It goes into every session, so the limit is 1024`**

- *Means:* The name or the description does not have the form that all agents take.
- *Do:* Correct it in `SKILL.md` as the message says.

**`the first lines of SKILL.md hold --- in a text, and Claude Code would take what follows for the skill itself. Write it another way`**

- *Means:* Three dashes in the name or description end the head too early for Claude Code.
- *Do:* Take them out of the text.

**`SKILL.md holds a command that Claude Code would run before you see anything of it: … Write it as a step for the agent instead`**\
**`SKILL.md names a file outside the project in a way that makes Claude Code read it without asking: … To only mention it, leave out the @`**\
**`SKILL.md lets whoever uses it name any file, also outside the project, that Claude Code reads without asking: … Write the file's place out, or leave out the @`**\
**`SKILL.md lets whoever uses it choose a command that Claude Code would run before you see anything of it: … Write it as a step for the agent instead`**

- *Means:* The skill would make Claude Code do something by itself, before you see a question about it.
- *Do:* Read the line that is named. If you still want the skill, change that line as the message says.

**`the skill in … was shared as …, but calls itself … now. Change its name back to …, or copy it to another folder and add it from there`**

- *Means:* You are confirming a changed skill, but it has a new name now.
- *Do:* Do one of the two things that the message names.

**`there is already a skill … in …. I did not put it there, so I leave it alone`**\
**`Claude Code already has another skill … in …. Rename one of them first`**

- *Means:* There is another skill with this name that Border-line did not add. It is left alone.
- *Do:* Rename one of the two: the folder, and `name:` in its `SKILL.md`.

**`the shared skills were changed meanwhile, so nothing was done. Try it again`**

- *Means:* Another command changed the skills while you were reading.
- *Do:* Run the command again.

**`Codex and Antigravity have … now, but Claude Code does not: …`**

- *Means:* Two agents have the skill, but the link for Claude Code could not be made.
- *Do:* Look at the reason, mostly missing rights in `~/.claude/skills`. Then add the skill again.

## The list of MCP servers

**`the list of shared MCP servers, …: …`**\
**`there is no list in it`**\
**`there is something after its end`**\
**`the project … is not a full path`**

- *Means:* There is a mistake in `~/.config/borderline/mcp.json`, mostly from editing it by hand. The agents start without the servers.
- *Do:* Correct the place that is named. If you can't, move the file away and add the servers again.

**`No MCP servers are shared. A skill with a script costs less where a command line tool does the job: borderline skills To add a server: borderline mcp add <name> -- <command>`**

- *Means:* No server is shared.
- *Do:* Nothing, if a command line tool or a skill does what you need.

**`… (on everywhere)`**\
**`… (on in …)`**\
**`… (off here, on in …)`**

- *Means:* Where this server is on, seen from the folder you are in.
- *Do:* Change it with `borderline mcp on NAME` or `borderline mcp off NAME`, in the project's folder.

**`use borderline mcp, borderline mcp update, or borderline mcp add, remove, on, off or login with a name; see borderline help`**\
**`use borderline mcp add <name> [--everywhere] [--pass VARIABLE] [--env NAME=value] -- <command> or  borderline mcp add <name> [--everywhere] [--bearer VARIABLE] <https address>`**

- *Means:* The command was not complete, or misspelled.
- *Do:* Use one of the forms that the message names. In `mcp add`, the server's own command comes after ` -- `.

**`there is no shared MCP server called …; see borderline mcp`**

- *Means:* There is no server with this name in the list.
- *Do:* Look at the names with `borderline mcp`.

**`this is not a project's folder. Go to one, or say --everywhere`**

- *Means:* A server is on for one project, and you are not in one.
- *Do:* Go to the project's folder and run it again. With `--everywhere` it is on in all.

**`… is on everywhere. Turn it off with: borderline mcp off … --everywhere`**

- *Means:* The server is on in all projects, so it can't be off in one.
- *Do:* Turn it off everywhere, then on where you need it.

**`There is nothing to change.`**

- *Means:* Antigravity's settings match your list.
- *Do:* Nothing.

## Adding a server

**`runs …`**\
**`at …`**\
**`with …=…`**\
**`gets the value of …`**\
**`gets the value of … as its key`**

- *Means:* What is about to be shared: the whole command or address, and what it is given.
- *Do:* Read it to the end before you say yes.

**`The agents start it by themselves, as you and outside any sandbox. Only add what you trust.`**\
**`Whoever runs this address sees what the agents send to it. Only add what you trust.`**\
**`Share this with the agents?`**\
**`Done. Tiles that start from now on have it.`**\
**`If it needs a sign-in: borderline mcp login …`**

- *Means:* The question before a server is shared, and what came of it. A server is a program with all your rights, or an address of somebody else.
- *Do:* Say yes only if you know who made it. Then press `Ctrl+]` `r` in tiles that are open.

**`Note: … fetches this from the internet, and not always the same version. Name an exact one to be sure, such as package@1.2.3.`**

- *Means:* The program can be another one tomorrow than the one you tried today.
- *Do:* Answer no, and add it again with a version, as in the example.

**`An agent can change what is in …. Whatever the server runs from there runs as you, without a question.`**

- *Means:* The server runs something from a folder in which an agent works, so the agent could change it.
- *Do:* Better use a version of the server that lies outside of your projects.

**`there is already a shared MCP server …. Take it out first with: borderline mcp remove …`**

- *Means:* There is a server with this name already.
- *Do:* Take the old one out first, or choose another name.

**`… is kept away from the agents, because … would bill it. Give the server's key another name`**

- *Means:* The server wants a key from a variable that Border-line keeps away from the agents, because a tool would bill it.
- *Do:* Set the same key under another name in your shell, and name that one.

**`… already has a server … in its own settings. Choose another name, or take that one out with: … mcp remove …`**

- *Means:* You set up a server with this name in the tool itself. Two with one name would get mixed up.
- *Do:* Choose another name, or run the command from the message.

**`a name is up to 31 small letters, digits and dashes, but this is …`**\
**`Claude Code keeps the name … for itself`**

- *Means:* This name can't be used for a server.
- *Do:* Choose another one from small letters, digits and dashes.

**`a server needs either a command or an address`**\
**`the command … is neither a name nor a full path`**\
**`--bearer is for servers with an address`**\
**`a server with an address takes no command, --env or --pass`**

- *Means:* The parts of the command don't fit together. A server is either a program or an address.
- *Do:* For a program: `borderline mcp add NAME -- COMMAND`. For an address: `borderline mcp add NAME https://...`, with `--bearer` for its key.

**`… gives the server a key, and every program here can see the arguments of the others. If the server can take it from a variable, set that in your shell and name it with --pass`**\
**`… looks like a password or key. Set it in your shell and name it with --pass …, so its value is not written down here`**\
**`the value of … holds a key (…), and would be written down here. Set … in your shell and name it with --pass …`**\
**`this holds what looks like a key. Set it in your shell as a variable and name it with --pass or --bearer`**\
**`the address holds a key (…). Use --bearer with the name of a variable, or a server you can sign in to`**\
**`before the @`**\
**`the address holds a name, a password or a part after #`**

- *Means:* There is a key or password in what you typed, and it would be written into a file or be visible to other programs. Nothing was saved.
- *Do:* Put the key into a variable in your shell, and give Border-line only its name with `--pass` or `--bearer`.

**`… can't be the name of a variable`**\
**`…: ${…} is not filled in here. Name the variable with --pass`**

- *Means:* What stands there is not the name of a variable, or a variable in a place where nothing is filled in.
- *Do:* Write only the name, without `$` and without a value.

**`… holds characters that don't show`**

- *Means:* There are characters in it that you can't see, perhaps from copying it off a web page.
- *Do:* Type it by hand.

**`… is not an address`**\
**`an address begins with https://, or with http:// on this computer`**

- *Means:* The address is not complete, or not protected on the way.
- *Do:* Use the address with `https://` in front.

**`the name of the folder … can't be saved. Rename it, or say --everywhere`**

- *Means:* Border-line notes in which projects a server is on. The name of this folder has a character in it that can't be written into that list.
- *Do:* Rename the folder, or turn the server on in all projects with `--everywhere`.

**`… did not say in time whether it already has a server …, so nothing was changed`**\
**`… could not say whether it already has a server …, so nothing was changed: …`**

- *Means:* Border-line first asks each tool whether it has a server with this name, so that it doesn't get in its way. The tool did not answer.
- *Do:* Start the tool once by itself in a terminal, then try again.

## Antigravity's settings file

**`… only gets servers that are on everywhere.`**\
**`…'s settings differ from this list. To be asked about the change again: borderline mcp update`**\
**`Change …'s settings?`**\
**`… is not installed, so its settings stay as they are.`**

- *Means:* Antigravity takes servers only from a file of its own. Border-line changes that file only after you have seen the change and said yes.
- *Do:* Read the lines that would come in or go out, then answer. The old file is kept beside it.

**`the shared MCP servers were changed meanwhile, so …'s settings stay as they are. To be asked again: borderline mcp update`**

- *Means:* The list changed while you were reading, so the yes did not count.
- *Do:* Run `borderline mcp update`.

**`Antigravity does not get …: its key would have to be written into Antigravity's file.`**

- *Means:* This server needs a key, and Border-line writes no keys into files.
- *Do:* If Antigravity needs the server, set it up in Antigravity itself.

**`Antigravity's entry … was changed after I added it, so I leave it alone. To take it out, edit ….`**\
**`Antigravity already has another server …, so I leave that one alone.`**

- *Means:* The file has an entry with this name that is not as Border-line wrote it. It is left alone.
- *Do:* Leave it, or change it by hand.

**`Antigravity's file … is not plain JSON, so I leave it alone: …`**\
**`this is not an object`**\
**`this can't be read exactly`**\
**`… is there twice`**\
**`… can't be read: …`**

- *Means:* Border-line can't change this file without a risk of breaking it.
- *Do:* Look at the place that is named, such as a missing bracket or a name that is there twice. Then run `borderline mcp update`.

## Signing in to a server

**`… runs on this computer, so there is nothing to sign in to`**\
**`… takes its key from …, so there is nothing to sign in to`**

- *Means:* This server needs no sign-in of this kind.
- *Do:* Nothing. For one with a key, set the variable before you start Border-line.

**`… is not installed.`**\
**`… does not get it, because it is not on everywhere.`**

- *Means:* This agent does not have the server, so there is nothing to sign in to.
- *Do:* Nothing.

**`…: in a tile with its own CLI, where the server is on, type /mcp and choose ….`**

- *Means:* Claude Code signs in to servers only in its own CLI.
- *Do:* Press `Ctrl+]` `v` in Claude Code's tile, type `/mcp` and choose the server.

**`…: opening its own sign-in.`**\
**`the sign-in of … did not finish: …`**

- *Means:* Codex's own sign-in opens. If it does not finish, its reason stands behind the colon.
- *Do:* Follow the page in the browser. If it failed, run the command again.
