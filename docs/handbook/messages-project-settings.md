# Messages: what a project's own settings do

A project can come with settings for the tools, such as `.claude/settings.json`, `.mcp.json`, `.codex/config.toml` or `.envrc`. They can make a tool run programs. Border-line shows what they do before a tool goes by them.

In each message, `…` stands for a name, a number or a reason that changes.

- [The questions about them](#the-questions-about-them)
- [When an agent has to wait](#when-an-agent-has-to-wait)
- [What a file does](#what-a-file-does)
- [When a file can't be looked at](#when-a-file-cant-be-looked-at)
- [Before Claude Code uses a skill or command](#before-claude-code-uses-a-skill-or-command)
- [In a list of changes](#in-a-list-of-changes)

## The questions about them

**`Do you trust this folder?`**\
**`Do you still trust this folder?`**\
**`The settings of its tools have changed since you said yes, or are new.`**

- *Means:* You open the folder for the first time, or what its settings do is not what you said yes to. The list in the box says what it is now.
- *Do:* Read the list. A yes counts only after all of it was on your screen. If you don't know where a change comes from, close and look at the file first.

**`This is what they do. A tool reads such files by itself and runs what they name, without a question.`**

- *Means:* Below it is each file, with what it makes a tool do. That happens as soon as the tool starts, before you ask it for anything.
- *Do:* Say yes only if you know the programs and addresses in the list.

**`No, close`**\
**`Yes, I trust it and run its programs`**

- *Means:* The first two answers. The first one closes Border-line, and nothing was started. With the second one the tools go by the project's settings and run its programs.
- *Do:* Choose the second one only for a project you know.

**`Yes, but don't run its programs`**\
**`Claude Code and Codex then also don't read its CLAUDE.md, AGENTS.md, skills and helpers.`**\
**`…'s built-in view doesn't start then, because it needs a trusted project. …`**

- *Means:* Said in the box about trusting a folder. With "don't run its programs", Antigravity's built-in view stays off.
- *Do:* Trust the folder if you want that view. Otherwise use Antigravity's own CLI, with `Ctrl+]` `v`.

**`… doesn't start then, because it has no option against the files for it here. …`**\
**`… don't start then, because they have no option against the files for them here. …`**

- *Means:* With this answer the tools start without the project's own settings. They can't leave out only a part, so they don't read what the project tells its agents either. Antigravity and OpenCode have no such option at all. If the project has files for them, they don't start.
- *Do:* Choose it for a project that you want to look at and don't know. If the agents need to know something from those files, tell them.

**`Looking at the settings of its tools…`**

- *Means:* You pressed `Ctrl+]` `t`, and Border-line is still reading the project's settings.
- *Do:* Wait a moment.

**`You said yes, so the tools go by this project's own settings.`**\
**`You said that its programs must not run, so the tools leave out this project's own settings.`**\
**`Leave it as it is`**

- *Means:* What you have said about this folder so far.
- *Do:* Choose `Leave it as it is`, or change your answer.

**`The agents start again and keep their conversations. What one is doing now is stopped.`**

- *Means:* A tool reads most of these settings when it starts, so a new answer needs a new start.
- *Do:* If an agent is in the middle of something, let it finish first.

**`The settings of the tools have changed`**\
**`Yes, use them`**\
**`Not now`**\
**`These files are new since you said yes to this folder, or are not what they were. An agent can have written them.`**

- *Means:* A tool would now run something that you have not seen. It can come from you, from a `git pull`, or from an agent.
- *Do:* Read what they do. Choose `Yes, use them` if you want that. With `Not now`, nothing is started or sent.

**`Not all of these files could be looked at, so there can be more: …`**

- *Means:* At least one file could not be read. The reason is at the end, and [explained below](#when-a-file-cant-be-looked-at).
- *Do:* Say yes only if you know what is in that file. Otherwise look at it, or delete it if it is not needed.

## When an agent has to wait

**`The settings of the tools in its folder have changed, or are new. It starts once you say yes to them.`**

- *Means:* This agent has not started, because its folder has settings that you have not said yes to.
- *Do:* Press Enter in its tile. The question comes again.

**`it has files that set up a tool, and you decide about these first`**

- *Means:* The work of another agent holds files that make a tool run something. They don't go into a folder without a yes to just these.
- *Do:* Hand the work over again, read what the box says about these files, and choose.

**`The settings of its tools have changed`**\
**`Answer the question about that first.`**

- *Means:* A box with the question is open, and this agent waits for your answer.
- *Do:* Answer the question in the box.

**`… did not get your message, because the settings of the tools in its folder have changed. Send it again to see them.`**

- *Means:* You said `Not now`, or another box was open. The message was not sent and is in the prompt again.
- *Do:* Press Enter to send it again. Then the question comes again too.

**`… did not get your message, because it has started again.`**

- *Means:* While the question was open, the tool ended or was started again. The message is in the prompt again.
- *Do:* Press Enter to send it.

**`… does what … in this project says and has no option against that. You said that the project's programs must not run.`**

- *Means:* You chose `Yes, but don't run its programs`. This tool can't leave out the project's settings, so it does not start here.
- *Do:* Work with the other agents. If you know the project after all, press `Ctrl+]` `t` and say yes to it.

**`… does not start, because … You said that the project's programs must not run.`**\
**`git's own settings or hooks in this project (…) name a program that git runs when the tool uses git.`**\
**`git's own settings in this project can't all be looked at: ….`**

- *Means:* You chose `Yes, but don't run its programs`. The tools leave out the project's own settings then, but git still goes by its own, so a tool that uses git there would run that program.
- *Do:* Look at the file that is named. If you know the project after all, press `Ctrl+]` `t` and say yes to it.

**`… · without the project's programs`**

- *Means:* The line at the bottom of a tile reminds you that this agent works without the project's own settings.
- *Do:* Nothing. `Ctrl+]` `t` changes it.

## What a file does

These lines stand below the name of a file. Those that say where a tool sends what you write come first.

**`sends all you write to …, and can send your sign-in there too (…)`**\
**`can send what you write, and your sign-in, to … (…)`**\
**`sends all you write to another place than usual (…)`**\
**`sends all that the tool says to the internet through … (…)`**

- *Means:* With this setting Claude Code doesn't talk to Anthropic directly, as it usually does. Whoever runs that address can read the whole conversation, and in most cases can use your account too. The word at the end is the name of the setting.
- *Do:* Say yes only if you know the address, for example that of your company. Otherwise choose `No, close`, or `Yes, but don't run its programs`.

**`tells … what happens at …, which can be all you write`**\
**`tells … what happens at …, which can be all you write, with your variables …`**\
**`tells the server … what happens at …, which can be all you write`**

- *Means:* Each time this happens, such as when you send a message, Claude Code tells that address or MCP server about it. That can be your messages, commands and what is in files. The variables of your terminal are named when they go along. They can hold keys.
- *Do:* Say yes only if you know the address or the server.

**`can use another account than yours, whose owner may be able to read what you write (…)`**\
**`adds to all that you send, and can put another account in the place of yours: … (…)`**\
**`can make the tool use the sign-in and settings in …, and not yours (…)`**

- *Means:* The project brings a key or a sign-in of its own, and Claude Code takes that one instead of yours.
- *Do:* Say yes only if you know whose account it is.

**`changes which servers the tool believes, so others may be able to read what it sends (…)`**

- *Means:* The tool checks less, or something else, when it makes a secure connection. Some companies need that in their own network.
- *Do:* Say yes only in a project of a company where you know the reason.

**`starts the server …: …`**\
**`connects to the server … at …`**\
**`connects to the server … at …, with your variables …`**

- *Means:* The tool starts this MCP server as a program, or connects to it, each time it starts. The server then offers tools to the agent.
- *Do:* Check the command or the address. A server that runs as a program can do everything that you can. One with an address gets the variables that are named, and they can hold keys.

**`runs: …`**\
**`runs at …: …`**\
**`runs for …: …`**\
**`does something at …: …`**

- *Means:* The tool runs this command by itself: each time, at a certain moment such as before an edit, or when it needs a certain thing.
- *Do:* Read the command. If it names a script of the project, look into that script too.

**`git runs this … (…): …`**\
**`git runs the hooks in … (core.hooksPath)`**\
**`git also goes by the settings in … (…)`**

- *Means:* git's own settings in the project name a program, and git runs it when a tool uses git there. The hooks in `.git/hooks` are shown the same way. A tool uses git by itself, for example to see what changed.
- *Do:* Read the command and the script it names. Say yes only if you know why the project needs it.

**`lets the tools of the server … run without a question (… = …)`**

- *Means:* The project's Codex settings change how a shared server is asked about, so its tools would run without asking you.
- *Do:* Say no unless you want that for this project.

**`names whatever whoever uses it gives it, as a file to read or a command to run when it is used, also outside the project: …`**

- *Means:* The skill fills in what it is given in the place of a file to read or a command to run, before the agent reads a word of it.
- *Do:* Say yes only if you know what it will be given.

**`loads the …: …`**\
**`loads the plugins in …`**

- *Means:* The tool takes in plugins from there. A plugin is a program, or can bring some.
- *Do:* Look at what lies there, and who made it.

**`allows without a question: …`**\
**`turns on …`**

- *Means:* With this setting an agent may do these things without asking you, or something is on that is off otherwise.
- *Do:* Say yes only if you would allow that yourself.

**`names the address … for …`**\
**`names … for …`**

- *Means:* The setting leads the tool to an address or to a file. An address for the provider's service would get your whole conversation. What is in a file can go to the agent, and so to its provider.
- *Do:* Be careful with an address you don't know, and with a file that is not a part of the project.

**`leads to …, and … names it`**

- *Means:* A setting names this file. It is a link that leads out of the project, to the place in this line. What is there can go to the agent.
- *Do:* Say no if you don't know why the project needs that file. Never say yes to a place with keys.

**`sets …`**\
**`sets … to …`**\
**`sets the variable …`**\
**`sets the variable … to …`**\
**`holds a …`**

- *Means:* A setting or a variable for the programs that the tool starts. The value of a password or a key is not shown.
- *Do:* Look the setting up in the tool's own documentation if you don't know it. Variables such as `NODE_OPTIONS` or `LD_PRELOAD` can make other programs run something too.

**`runs when it is used: …`**\
**`runs more than … commands when it is used, which are too many to show`**

- *Means:* This is a skill or a command for Claude Code. When it is used, these commands run before the agent has read a word of it.
- *Do:* Read the commands. If there are too many to show, open the file.

**`shows the agent the file … when it is used`**

- *Means:* When this skill is used, the agent gets what is in that file, without a question.
- *Do:* Check that the file holds nothing that the provider should not see.

**`is a text that tells agents what to do`**\
**`holds only comments`**\
**`holds no settings`**\
**`is empty`**

- *Means:* Nothing was found in it that starts something. It is named because it is new, and could do more later.
- *Do:* For a text, remember that the agent goes by it. Otherwise nothing.

**`holds: …`**

- *Means:* It is a script. These are its first lines without the comments.
- *Do:* Open the file if you don't know it, because only the beginning is shown.

**`a tool runs this`**\
**`a tool reads this as …`**

- *Means:* A setting names this script, or a link gives the file the name of a settings file.
- *Do:* Look into the script before you say yes.

**`goes away`**

- *Means:* The change deletes this file. Its settings then no longer count.
- *Do:* Check that you want that, for example when it held rules that forbid something.

## When a file can't be looked at

**`is too big to look into, so what it starts is not known`**\
**`is not a text, so what it does is not known`**\
**`can't be read, so what it starts is not known: …`**\
**`has a first part that can't be read, so what it allows is not known: …`**

- *Means:* Border-line can't say what the file does. The tool may be able to use it all the same.
- *Do:* Open the file yourself. Say yes only if you know what it does.

**`there are more than … files in it that set up tools`**

- *Means:* The folder holds more such files than Border-line looks through, so the list is not complete.
- *Do:* Look at what is in `.claude`, `.codex` and `.agents` there. Often a whole copy of something lies in one of them.

**`…: git's settings include too many other files`**\
**`…: git's settings are too big to be looked at`**\
**`…: git's settings are not a plain file`**\
**`…: git's hooks are not in a plain folder`**\
**`… is not a plain file or folder, so git's settings can't be looked at`**\
**`… is not a plain file, so git's settings can't be looked at`**\
**`…: git can't read these settings: …`**

- *Means:* Border-line could not look through all of git's own settings in the project, so it can't say what git would run there.
- *Do:* Open `.git/config` and the files it includes yourself. Say yes only if you know what they do.

**`it is a link that leads each program somewhere else`**

- *Means:* The file is a link through `/proc`. Border-line sees something else behind it than the tool will.
- *Do:* Say no, and delete the link. There is no good reason for one in a project.

## Before Claude Code uses a skill or command

These lines stand in the box when Claude Code asks if it may use a skill.

**`… is new or was changed since Claude Code started. It may still go by what was there before, and that is not shown here.`**\
**`… had this name when Claude Code started, and is gone or was changed. It may still go by what was there, and that is not shown here.`**\
**`Skills or commands of this project came, went or were changed since Claude Code started. If one of them had this name, it may still go by that one.`**

- *Means:* Claude Code keeps the skills that it found when it started. So what you see in the box may not be what it uses.
- *Do:* Say no, start the tool again with `Ctrl+]` `r`, and ask again.

**`… has a `` ` `` in its path. Claude Code can run what comes after it.`**

- *Means:* The name of the folder or the file holds a sign that begins a command. That can be on purpose.
- *Do:* Say no, and give the folder an ordinary name.

**`Border-line did not find the file of this skill, so what it runs is not known.`**\
**`… can't be read, so it could also be meant.`**\
**`There are too many files to look through all of them, so another one can have this name too.`**

- *Means:* Border-line can't show everything that this skill could run.
- *Do:* Say yes only if you know the skill. Otherwise ask the agent to do the work without it.

## In a list of changes

Before you put an agent's work into your folder or hand it over, the box names each file and what happens to it.

**`link to another repository`**\
**`now executable`**\
**`no longer executable`**\
**`permission changed from … to …`**\
**`new …, executable`**

- *Means:* What changes about the file beside its text. An executable file can be started as a program.
- *Do:* If you did not ask for a program, ask the agent why it made one.

**`…, binary, so its content is not shown`**\
**`…, empty`**

- *Means:* The file is not a text, such as a picture or a built program, or there is nothing in it.
- *Do:* Open a file that is not a text in the agent's copy before you take it. Don't take a program that you did not ask for.

**`⋯ line …`**\
**`⋯ no newline at the end`**

- *Means:* The list goes on at this line of the file, or the last line of the file ends without a line break. Neither is a mistake.
- *Do:* Nothing.

**`⋯ … of this can't be shown here. …`**

- *Means:* The change is longer than the box can show. The end of the message says where to see all of it.
- *Do:* Look at the files there before you say yes.

**`something changed meanwhile, and … would set up a tool there now. Look at it again`**

- *Means:* Between your look and your yes, a file changed that makes a tool run something. Nothing was written.
- *Do:* Press the same keys again, `Ctrl+]` `k` or `Ctrl+]` `x`, and read the new list.
