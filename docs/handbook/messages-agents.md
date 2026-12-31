# Messages: the agents and their tools

What stands in a tile between your messages and the answers: notes from Border-line about the agent, reports from the tool, and the questions an agent asks before it does something. Red text is an error. Where a text begins with "Claude Code", "Codex" or "It said", the words after that come from the tool itself.

In each message, `…` stands for a name, a number or a reason that changes.

- [Your messages](#your-messages)
- [A stop](#a-stop)
- [When a tool starts](#when-a-tool-starts)
- [Switching the view or the conversation](#switching-the-view-or-the-conversation)
- [Mode and model](#mode-and-model)
- [While an agent works](#while-an-agent-works)
- [MCP servers, seen from a tile](#mcp-servers-seen-from-a-tile)
- [Questions before a step](#questions-before-a-step)

## Your messages

**`The waiting message was not sent. Press Up in the prompt to get it back.`**

- *Means:* The agent stopped or had an error before your next message was sent. It was not sent, so that you can decide.
- *Do:* Read what happened, then press Up in the prompt to get the text back, and Enter to send it.

**`This was not sent: …`**\
**`Codex is not ready yet`**

- *Means:* The tool did not take your message. The reason stands behind the colon.
- *Do:* Press Up in the prompt to get the text back. If the tool has ended, start it again with Enter in the tile.

**`Stopped.`**

- *Means:* The agent stopped, because you asked it to. Files that it had already changed stay changed in its copy.
- *Do:* Go on with your next message.

**`The open question was not answered.`**

- *Means:* The tool ended or was started again while a question was open. Nothing was allowed.
- *Do:* If it still matters, ask the agent again.

**`… no longer needs an answer.`**

- *Means:* The agent took its question back, for example because it found another way.
- *Do:* Nothing. If you had begun to type an answer, it is not sent.

**`You said yes: …`**\
**`You said no: …`**\
**`You said yes for this session: …`**\
**`You answered: …`**

- *Means:* A note of what you decided, so that you can look it up later. A secret answer is written as "(hidden)".
- *Do:* Nothing.

**`Your answer did not arrive: …`**\
**`this question was already answered or withdrawn`**\
**`the tool is not running`**

- *Means:* The tool no longer waited for this answer, or it has ended. So your answer did nothing, also when it was a yes.
- *Do:* Look at the last lines in the tile. If the step still matters, ask the agent again.

**`… asked a question but did not say what, so it got an empty answer.`**

- *Means:* The tool asked something without a text. It got an empty answer, so that it does not wait for ever.
- *Do:* Ask the agent what it wanted to know.

**`not sent`**

- *Means:* This message is still yours: the agent did not get it.
- *Do:* Press Up in the prompt to find it again, and Enter to send it.

**`Your message waits, because …'s work has files that set up a tool. You decide about these first.`**

- *Means:* You handed over work, and some of its files can make a tool run something. Border-line asks about these before the message goes out.
- *Do:* Answer the question in the box. [What a project's own settings do](messages-project-settings.md#what-a-file-does) explains its lines.

## A stop

**`It could not be stopped:`**

- *Means:* The tool could not even be told to stop, mostly because it is no longer there.
- *Do:* Press `Ctrl+]` `r` to start it again. The conversation stays.

**`Claude Code did not stop: …`**\
**`Codex did not stop: …`**

- *Means:* The tool was told to stop, and said no. Its reason stands behind the colon.
- *Do:* Press Esc once more. If that does not help, press `Ctrl+]` `r`.

**`Claude Code did not end what runs in the background: …`**

- *Means:* A command that Claude Code left running did not end when it was told to.
- *Do:* Press `Ctrl+]` `r`. That ends the tool with what it had started, and starts it again.

**`Codex was started again to end the commands it was running.`**

- *Means:* You stopped Codex, but a command went on. Codex can't end one by itself, so Border-line started it again.
- *Do:* Nothing. The conversation goes on where it was.

**`Antigravity was started again to end what it had left running.`**

- *Means:* You stopped Antigravity, but a program that it had started went on. It can't end one by itself, so Border-line started it again.
- *Do:* Nothing. The conversation goes on where it was.

**`Claude Code stopped`**\
**`Codex stopped`**

- *Means:* The tool ended in the middle of an answer.
- *Do:* Press Enter in the tile to start it again, then ask it to go on. What was in its copy is still there.

**`Claude Code did not say that it stopped, and a part of what it said got lost. It may still work on something.`**

- *Means:* You stopped Claude Code, and it did not confirm that in time.
- *Do:* Look at what its copy holds now. If it still works, press `Ctrl+]` `r`.

## When a tool starts

**`… could not find the earlier conversation, so this is a new one.`**\
**`No conversation found …`**\
**`Session not found`**\
**`No saved session found …`**

- *Means:* The tool no longer has this conversation. The tools can delete old ones by themselves. What was said is still in the tile, but the agent does not know it any more.
- *Do:* Tell the agent in a few words what it was about, and go on.

**`Codex could not open the earlier conversation, so this is a new one. It said: …`**\
**`it did not name one`**

- *Means:* The same for Codex, with its own reason at the end.
- *Do:* Tell Codex in a few words what it was about, and go on.

**`Claude Code could not start: …`**\
**`Codex could not start: …`**\
**`Codex could not start a conversation: …`**\
**`unknown error`**

- *Means:* The tool started, but refused to work. Its reason stands behind the colon.
- *Do:* Open the tool once by itself in a terminal: it often says more there. Then press Enter in the tile.

**`Codex could not read the account: …`**

- *Means:* Codex could not say who is signed in.
- *Do:* Press `Ctrl+]` `r`. If it stays, sign out and in again with `borderline logout codex` and `borderline login codex`.

**`Codex is signed in with an API key, so this is billed by use and not to a ChatGPT plan.`**

- *Means:* Your Codex uses an API key. Then each request costs money, whatever plan you have.
- *Do:* If you want to use your ChatGPT plan, run `borderline logout codex`, then `borderline login codex`.

**`… uses its sign-in and settings in …, because … in your shell names it.`**

- *Means:* `CLAUDE_CONFIG_DIR` or `CODEX_HOME` is set where you started Border-line. The tool then uses that folder, and the sign-in in it, not its usual one. The window says so at every start, because the sign-in decides which account pays and who can read what you write.
- *Do:* Nothing, if you set it. If you don't know the folder, close the window and look where the variable comes from.

**`… in your shell names …, which is no full path outside the project, so … doesn't get it and uses ….`**

- *Means:* The variable names a folder in the project, or a path that the tool would take from the project's folder. A project never chooses the sign-in, so the tool uses its usual folder.
- *Do:* Set it to a full path outside your projects, if you meant to use another folder.

**`use_api_keys is off, so the tools don't get …. They could bill an API or cloud account.`**

- *Means:* Your shell has variables with keys or cloud accounts for these tools. Border-line starts the tools without the ones named here.
- *Do:* Nothing, if you use a plan. If you want to pay by use, set `use_api_keys = true` in the settings and start Border-line again.

**`it closed its input but went on running, so it was stopped`**\
**`it closed its connection but went on running, so it was stopped`**

- *Means:* The tool cut its connection to Border-line but went on running. Then a question of the agent could be missed, so Border-line ended it.
- *Do:* Press Enter in the tile to start it again.

**`the tool sent a message that is too large`**

- *Means:* The tool sent more in one piece than Border-line takes.
- *Do:* Press Enter to start it again, and ask for the same in smaller parts.

**`Border-line could not read a message of this tool. If it seems to wait for something, press Esc and ask again.`**

- *Means:* The tool sent something that Border-line does not understand. The rest goes on.
- *Do:* If the agent seems to wait for something, press Esc and ask again. If it comes often, the tool may be newer than Border-line knows: look at `borderline status`.

**`This session also has a tile for …, which this version does not know. It is kept, but not shown.`**

- *Means:* The session was saved by a Border-line that knows another agent. Its part is kept in the file.
- *Do:* Nothing. To use that tile, open the session with the Border-line that knows it.

**`Something that an agent had started was still running from the last time, so it was ended.`**

- *Means:* The last time, Border-line ended without closing everything. Something that an agent had started still ran, and was ended now.
- *Do:* Nothing. If you wanted it to run, start it yourself outside of Border-line.

**`A newer session can't be read, and it may be the one you want. borderline sessions names it.`**

- *Means:* You opened the last session that can be read. There is a newer file that can't be read, and it may be the one you meant.
- *Do:* Run `borderline sessions`. It names the file and says what is wrong with it.

**`This window could not mark its session as open, so don't run borderline clean while it is. …`**

- *Means:* Another command could take this session for one that is not in use.
- *Do:* Don't run `borderline clean` while this window is open. Look at the reason behind it, mostly a full disk or missing rights.

**`Another window also has an agent working directly in this folder. They can change the same files.`**

- *Means:* A second Border-line window has an agent that works in this same folder, not in a copy. Both can overwrite each other's changes.
- *Do:* Let only one of them change files, or close one window.

**`This version of Codex did not take the rules that Border-line gave it, so nothing is sent to it. Its own CLI in this tile can still be used.`**

- *Means:* Border-line tells Codex at each start what it may read. This Codex did not confirm that, so Border-line does not use it in the built-in view.
- *Do:* Look at `borderline status`: it names the versions that Border-line was tested with. Install one of those, or press `Ctrl+]` `v` and use Codex's own screen.

**`Codex no longer has the earlier conversation …, so this is a new one.`**

- *Means:* Codex deletes old conversations, or its folder was cleaned. What was said is still in the tile, but Codex does not remember it.
- *Do:* Tell Codex again what it has to know. The files in its copy are still there.

**`Codex could not open the earlier conversation …: …`**

- *Means:* Codex could not go on with the conversation. Its reason is at the end. No new one was begun, so nothing is lost.
- *Do:* Press Enter in the tile to try again. If it stays, begin a new conversation with `Ctrl+]` `n`.

## Switching the view or the conversation

**`New conversation. The earlier one stays in …'s own history.`**

- *Means:* The agent begins anew and knows nothing of what stands above this line.
- *Do:* To go back to the earlier one, open the tool's own CLI with `Ctrl+]` `v` and use its own way to resume.

**`Back in the built-in view. Anything you said in …'s own CLI is remembered, but not shown here.`**

- *Means:* You are back from the tool's own CLI. The agent remembers what was said there, but Border-line can't show it.
- *Do:* Nothing.

**`…'s work is no longer waiting here. Hand it over again to copy it for this CLI.`**

- *Means:* You had chosen to hand work to this agent, but then opened its own CLI. There the work has to be pasted.
- *Do:* Hand it over again. This time it is copied, and you paste it.

## Mode and model

**`The mode did not change: …`**\
**`… stayed in … mode: …`**

- *Means:* The tool refused to change between asking and auto. The tile goes on showing the mode that holds.
- *Do:* Read the reason. Auto is not there for every plan and every model.

**`The model did not change:`**

- *Means:* The tool refused the model you chose. It goes on with the one from before.
- *Do:* Choose another one with `Ctrl+]` `m`.

**`Codex uses this model from your next message on.`**

- *Means:* Codex finishes this answer with the model it began with.
- *Do:* Nothing.

**`Codex keeps working in auto until this turn ends. Press Esc to stop it now.`**

- *Means:* You switched to asking, but Codex takes a new mode only with the next message. This answer still goes on in auto.
- *Do:* Press Esc if it should stop now.

**`Codex keeps asking until this turn ends. Auto begins with your next message.`**

- *Means:* You switched to auto, but Codex takes a new mode only with the next message. This answer still asks.
- *Do:* Answer the questions as usual until the answer is over.

**`Codex went on by itself, and still in auto. It was stopped. From your next message on it asks first.`**

- *Means:* Codex began something by itself after you had switched back to asking. Border-line stopped it.
- *Do:* Nothing. From your next message on it asks first.

**`Codex may still have been in auto when your message came, so it was stopped. Send your message again.`**

- *Means:* Your message came while Codex may still have worked in auto. Border-line stopped it and can't send the message by itself this time.
- *Do:* Press Up in the prompt and send it again.

**`Codex may still have been in auto when your message came. It was stopped, and your message was sent again.`**

- *Means:* The same, but Border-line could send your message again. This time it asks first.
- *Do:* Nothing.

**`Codex was started again, so that its helpers ask first too.`**

- *Means:* You switched to asking while helpers of Codex still worked in auto. Only a new start changes that for them.
- *Do:* Nothing. The conversation goes on where it was.

**`Claude Code left auto mode by itself. It asks first again.`**

- *Means:* Claude Code itself stopped working in auto. Border-line shows what really holds.
- *Do:* Answer the questions. To try auto again, press `Ctrl+]` `o`.

**`Claude Code had switched to its … mode by itself. It is back in the mode you chose.`**

- *Means:* Claude Code changed how much it does without asking. Border-line put back what you had chosen.
- *Do:* Nothing.

**`Codex switched to … for this turn.`**

- *Means:* OpenAI answered this one with another model than the one you chose.
- *Do:* Nothing, or choose a model again with `Ctrl+]` `m`.

**`One moment, … has not answered about the last choice yet.`**

- *Means:* You chose another model while the tool was still busy with the last choice.
- *Do:* Wait a moment and choose again.

## While an agent works

**`Your usage limit is reached, waiting for it to reset on Mon at 15:04`**

- *Means:* Your plan's limit is used up, and Claude Code waits for it to start again by itself.
- *Do:* Leave the window open, or stop it with Esc and go on with another agent.

**`Claude's server reports a problem, trying again (1 of 10)`**\
**`Claude is overloaded, trying again (1 of 10)`**\
**`Claude gets too many requests at once, trying again (1 of 10)`**\
**`Claude does not answer, trying again (1 of 10)`**

- *Means:* The request did not get through. Claude Code tries again by itself, and nothing is lost meanwhile.
- *Do:* Wait. If it says "does not answer", look at your network. Esc gives up.

**`Claude does not accept the sign-in, trying again (1 of 10)`**

- *Means:* Your sign-in may no longer be valid. Claude Code still tries.
- *Do:* If the tile then says "signed out", press Enter there and sign in.

**`Reconnecting, … of …`**

- *Means:* Codex lost the connection and tries again by itself.
- *Do:* Wait, and look at your network. Esc gives up.

**`Codex did not say what went wrong.`**

- *Means:* The answer ended with an error, and Codex gave no reason.
- *Do:* Send the message again. If it happens again, press `Ctrl+]` `r`.

**`OpenAI did not accept the sign-in.`**

- *Means:* OpenAI refused the sign-in. The tile says "signed out" then.
- *Do:* Press Enter in the tile and sign in.

**`Claude Code is shortening the conversation to make room`**\
**`Claude Code shortened the earlier conversation to make room.`**\
**`Codex shortened the earlier conversation to make room.`**

- *Means:* The conversation was nearly full, so the tool replaced its earlier part with a summary. Details can be missing from then on.
- *Do:* Remind the agent of what matters. For something new, `Ctrl+]` `n` is better.

**`Claude Code could not shorten the conversation: …`**

- *Means:* Claude Code tried to make room in the conversation, and it did not work.
- *Do:* Begin a new conversation with `Ctrl+]` `n` and tell Claude Code in a few words what it was about.

**`Codex's own reviewer refused a step. …`**

- *Means:* In auto, Codex's reviewer decided against something that Codex wanted to do. Its reason stands behind it.
- *Do:* Nothing. If you want the step, switch to asking with `Ctrl+]` `o` and decide yourself.

**`Codex changed an edit while it asked about it, so it was told no.`**

- *Means:* Codex changed an edit while you were reading it. What you saw was no longer what a yes would do.
- *Do:* Ask Codex for the edit again and read the new version.

**`Not run.`**\
**`Not changed.`**

- *Means:* You said no, or in auto Codex's own reviewer did. So the command did not run or the file was not changed.
- *Do:* Nothing.

**`Exit code …`**

- *Means:* The command ended with this number. Anything but 0 mostly means that something went wrong.
- *Do:* Mostly nothing: the agent sees it too. `Ctrl+]` `e` shows more of the output.

**`It goes on in the background.`**

- *Means:* This step goes on although the agent already does something else.
- *Do:* Nothing. The tile says so as long as it runs.

## MCP servers, seen from a tile

**`Claude Code goes on without MCP servers that did not start: ….`**\
**`Claude Code goes on without MCP servers that need a sign-in: …. To sign in, type /mcp in its own CLI.`**

- *Means:* Claude Code can't use these servers at the moment. Everything else works. You see this once for each server.
- *Do:* For a sign-in: press `Ctrl+]` `v`, type `/mcp` and choose the server. Otherwise try the server's command by itself in a terminal. Then press `Ctrl+]` `r`.

**`The MCP server … needs a sign-in, so Codex goes on without it. To sign in: borderline mcp login …`**\
**`The MCP server … wants a sign-in or another key, so Codex goes on without it.`**\
**`The MCP server … did not start, so Codex goes on without it. …`**

- *Means:* Codex can't use this server at the moment. Everything else works.
- *Do:* Do what the text says. For a key, check that the variable is set where you start Border-line. Then press `Ctrl+]` `r`.

**`The shared MCP server … is left out: … is not set where Border-line was started.`**

- *Means:* This server needs a key from a variable, and your shell did not have it when you started Border-line.
- *Do:* Set the variable in your shell, then start Border-line again from there.

**`The shared MCP servers are left out, because they have no folder to run in: …`**

- *Means:* The servers run in a folder of their own, and that could not be made. The agents work without them.
- *Do:* Look at the reason, mostly a full disk or missing rights in `~/.local/share/borderline`. Then press `Ctrl+]` `r`.

**`… starts without the shared MCP servers. …`**

- *Means:* The list of shared servers can't be read, so this agent has none of them.
- *Do:* Run `borderline mcp`. It says what is wrong with the list. Then press `Ctrl+]` `r`.

**`The MCP server … asked for details in a form. It said: …`**\
**`The MCP server … asked you to open …. It said: …`**\
**`Border-line can't do that, so it said no. Switch this tile to its own CLI for it.`**

- *Means:* A server wanted something from you that the built-in view has no place for. It got a no.
- *Do:* If you need it, press `Ctrl+]` `v` and ask the agent again there. Open an address only if you know the server and expected this.

**`Claude Code asked for something that Border-line can't show (…), so it was told no. Switch this tile to its own CLI for that.`**\
**`Codex asked for something that Border-line can't show (…), so it was told no. Switch this tile to its own CLI for that.`**\
**`… (two requests with one id) …`**

- *Means:* The tool asked for something that Border-line does not know. Border-line never says yes to what it can't show you.
- *Do:* Mostly nothing: the agent finds another way. If you need it, press `Ctrl+]` `v` and ask again there.

## Questions before a step

Each of these waits for `y`, `n` or, where it is offered, `s`, and Enter. Read what stands under the question: that is what would happen. If you can't tell what it does, say no and ask the agent.

**`Run this command?`**\
**`this same command`**\
**`this command, as a pattern`**

- *Means:* The agent wants to run this command on your computer. With `this command, as a pattern`, the command holds `*`, so allowing it for the session can also match other commands that fit the same pattern.
- *Do:* Say yes only if you know what the command does. A no costs nothing: the agent then asks what you would like instead.

**`Outside this agent's folder`**\
**`Check the file path`**\
**`Also allows changes anywhere in …`**\
**`Allows access outside the sandbox`**\
**`Can change any file`**\
**`May leave the sandbox`**

- *Means:* The warning above the details comes from Border-line. A path can lead elsewhere, or a yes can allow more than the named file or the usual sandbox.
- *Do:* Read the path and the full explanation. Press n and Enter if the tool should stay within its usual limits.

**`If you say yes, Codex may run this without its sandbox. It can then use the network, change any file and read your keys and sign-ins.`**

- *Means:* This is about Codex's sandbox, which otherwise keeps a command from changing files elsewhere, from using the network, and from reading what is not a part of the project.
- *Do:* Look at the command with that in mind before you say yes.

**`Send this to a running command?`**\
**`It goes to: …`**\
**`(Codex did not say which command)`**\
**`(Codex did not say which files)`**\
**`(Codex did not say which access)`**

- *Means:* Codex wants to type into a command that already runs. If Codex did not say what it is about, a yes is not possible.
- *Do:* Say no if you don't know the command it goes to.

**`Allow network access?`**\
**`this address`**

- *Means:* Codex wants to reach this address on the network.
- *Do:* Say yes if you know the address and it fits the task.

**`Give extra access?`**\
**`Use the network`**

- *Means:* Codex wants to use the network, or files that its sandbox keeps closed.
- *Do:* Say yes only for what the task needs.

**`A yes gives this access for the rest of this turn, to every command in it.`**

- *Means:* Codex keeps what you allow here until its turn ends, not only for the one command.
- *Do:* Say yes only if every command of this turn may have it. Otherwise say no, and ask for less.

**`This also allows changes anywhere in …`**

- *Means:* The yes would cover more than this file: every change in that folder.
- *Do:* Say no if that is too much, and ask for the single file.

**`In the folder …`**

- *Means:* The command would run in another folder than the agent's own.
- *Do:* Check that you know this folder.

**`Border-line does not know this kind of request: …`**

- *Means:* Codex asked in a way that this version of Border-line does not know, so only no is possible.
- *Do:* Say no. An update of Border-line may know it.

**`Make this edit?`**\
**`Make these edits?`**\
**`Edit … of …`**\
**`edits to these files`**

- *Means:* The agent wants to change a file. Green lines come in, red lines go out. Each numbered edit has its own options. A change marked `replace_all: true` affects every match.
- *Do:* Read the change. In a copy it does not touch your folder yet.

**`Write this file?`**

- *Means:* The agent wants to write a whole file.
- *Do:* Read it. If there is a file with this name already, the box says so.

**`There is already a file with this name. It would be replaced.`**\
**`… What is in it now can't be shown.`**\
**`… It is outside this agent's folder, so what is in it is not shown.`**\
**`… It can hold a sign-in or a key, so what is in it is not shown.`**

- *Means:* A yes would replace a file that is there. If the box doesn't show what is in it now, it says that too. It never shows a file outside the agent's folder, or one whose name is that of a sign-in or a key, because the box is on your screen before you answer.
- *Do:* Look at the red lines, or at the file itself, before you say yes. An agent seldom has a reason to write over a file outside its folder: if you don't know why it wants to, say no.

**`Change this notebook?`**\
**`Delete a cell of this notebook?`**\
**`What is in this cell now is not shown here.`**

- *Means:* Claude Code wants to change or delete a cell of a notebook. What the cell holds now is not in the box.
- *Do:* Open the notebook and look at the cell, if it may matter.

**`Open this address?`**\
**`Search the web for this?`**

- *Means:* Claude Code wants to open an address, or to search the web for these words.
- *Do:* Check that nothing private stands in the address or in the words.

**`Read this?`**\
**`Search files for this?`**

- *Means:* Claude Code wants to read or search something for which it needs your word, such as a file outside its folder.
- *Do:* Say yes if the agent needs it for the task.

**`Go ahead with this plan?`**\
**`Claude Code did not write the plan down.`**

- *Means:* Claude Code has made a plan and wants to begin. If it did not write the plan down, the box says so.
- *Do:* Read the plan. With a no you can say what should be different.

**`Use …?`**\
**`Use this tool?`**

- *Means:* The agent wants to use a tool, often one of an MCP server. The name and the values stand below.
- *Do:* Say yes only if you know this tool and what it does. If not, say no and ask the agent.

**`This is a link to …, outside this agent's folder.`**\
**`This is outside this agent's folder.`**

- *Means:* The file is not in the agent's own folder, so a change to it reaches your computer at once.
- *Do:* Look at the whole path. Say no if you did not expect it there.

**`It leads through too many links to tell which file it means. They may go round in a circle.`**\
**`… It has ".." after a link, so it can also mean ….`**

- *Means:* The path goes through links in a way that leaves open which file is meant.
- *Do:* Say no, and ask the agent for the plain path.

**`A helper agent asks for this.`**

- *Means:* The question does not come from the agent itself, but from a helper that it started.
- *Do:* Judge it like any other question.

**`… did not say what this would do, so you can only say no.`**

- *Means:* The tool did not say enough to know what a yes would do.
- *Do:* Type `n` and press Enter. Then ask the agent what it wanted.

**`Yes for this session allows: …`**\
**`every use of …`**\
**`edits and new files in this agent's folder, also when a command such as echo writes them`**\
**`this same command`**\
**`this address`**\
**`edits to these files`**\
**`this access`**\
**`this tool, with any values`**

- *Means:* What `s` would allow for the rest of this session, without another question.
- *Do:* Take `s` only when you would say yes to all of that. Otherwise take `y`.

**`(1 of 2)`**\
**`1-20 of 48`**

- *Means:* There is more than one question, or more of this one than fits on the screen.
- *Do:* Answer one after the other, and scroll with PgDn.

**`If you say yes, this can change any file. It still has no network, can't reach other programs such as your desktop, and can't read the keys and sign-ins that Border-line knows of, because some of them are in this folder.`**

- *Means:* The folder of the project holds keys or sign-ins, as your home folder does. So Codex keeps these closed after a yes too, and the command stays without a network.
- *Do:* Say yes if the command may change files. If it needs the network, such as `git push`, run it yourself in another terminal.

## Messages between agents

**`This turn is over, so nothing was done.`**\
**`The person stopped this. You can't start or wake other agents until the person writes to you. End your turn.`**

- *Means:* The turn ended or you stopped the work.
- *Do:* Write to the agent again if you want it to continue.

**`You have no such thread.`**\
**`Your thread can't start others.`**\
**`Name at least one thread.`**\
**`One window can have … threads, and there are ….`**\
**`Thread … has no title, no task or no agent.`**

- *Means:* An agent asked for a thread it cannot use or left out part of the assignment.
- *Do:* Check the thread name and limit. Give each job a title, instructions and an agent.

**`… is not done yet. Wait for its report first.`**\
**`Say what you want to tell it.`**

- *Means:* The files are still in use or the message is empty.
- *Do:* Wait for the report, then send the instructions.

**`The person stopped …. Ask them before you go on with that.`**\
**`Another agent stopped ….`**\
**`You were stopped before the person answered whether you may ….`**

- *Means:* Work stopped before the next step.
- *Do:* Check what finished before you ask again.

**`It did not start.`**\
**`It failed.`**\
**`It ended.`**

- *Means:* The tool did not start or stopped during a turn.
- *Do:* Check the last output and any changed files before retrying.

**`The person said yes: you may ….`**\
**`The person said no: don't …. Ask them what they would like instead.`**\
**`Go on where you were stopped.`**

- *Means:* The agent received your answer or a request to resume.
- *Do:* Check the next report before starting the same job again.

**`the saved tasks don't fit together: …`**\
**`a negative number`**\
**`… is there twice, or is nobody`**\
**`the turn of …`**\
**`who stopped …`**\
**`the number of …`**\
**`the order of …`**\
**`where … comes from`**\
**`… is no task of a mode`**\
**`the end of …`**\
**`how much … thinks`**\
**`… has begun without a yes`**\
**`who waits for …`**\
**`the number of a message`**\
**`message … is for or from nobody`**\
**`how far message … is`**\
**`what message … is`**\
**`the turn of message …`**\
**`who question … is about`**\
**`nobody asks about …`**

- *Means:* The saved tasks, messages or questions disagree. The last words name the part that failed the check.
- *Do:* Keep the saved session for inspection. Open an earlier copy or start a new session.

## Choosing an agent

**`small change`**\
**`large change`**\
**`code questions`**\
**`web research`**\
**`text sorting`**

- *Means:* These labels describe the work used to compare models.
- *Do:* Choose the kind of work closest to your task.

**`This model has the highest score for ….`**\
**`The scores are still placeholders, so this is the first one in a plain order.`**

- *Means:* The list has no real scores yet. So it does not say that this model is the best for the work: it is the first in the list's order that is installed.
- *Do:* Say yes, or tell the agent that leads to use another one and why.

**`Only the writer’s company is available to review this work.`**\
**`This reviewer comes from a different company than the writer.`**\
**`The writer’s company is not in this list, so this model leads for review.`**

- *Means:* The choice of reviewer takes the writer’s company into account when it is recognized.
- *Do:* Check the company if you need an independent review.

**`The scores are close and this agent has a larger share of its plan left.`**

- *Means:* Usage left broke a near tie.
- *Do:* Choose another agent if you prefer its model.

## OpenCode helpers

These messages belong to the helper connection. The window does not offer it yet.

**`OpenCode tool`**\
**`Allow this OpenCode action?`**

OpenCode wants to use a tool. Read the command and its folder or the file
and its new contents. Allow only that action. Refuse if anything is missing.

**`… conflicts with OpenCode permissions`**\
**`unsupported OpenCode permission mode`**\
**`Restart OpenCode to change its permission mode`**

The helper sets its own rules on every start. Leave the named override out
of the helper's environment. Use ask mode. Plugins can write files without a question, so there is no read-only mode.

**`OpenCode needs a trusted project`**\
**`ACP cannot forward private variables by name for …`**

Leave the helper off in a project you don't trust. Leave out servers that need
private variables. Don't put their values in the settings.

**`invalid ACP session id`**\
**`OpenCode returned an invalid session id`**\
**`OpenCode could not find the saved conversation. Starting a new one.`**\
**`OpenCode cannot load saved conversations. Starting a new one.`**

The old conversation cannot be used. Check which conversation is open.
Start a fresh one if needed and give the helper any context it needs again.

**`ACP session is not ready for a prompt`**\
**`OpenCode is busy`**\
**`OpenCode is changing models`**

Wait for the current step to finish before sending a prompt or choosing a model.

**`OpenCode did not offer a model selector`**\
**`OpenCode did not confirm the requested model`**

Check the current model before sending work. Choose an offered one if available.

**`… offers no choice of how much it thinks, so it doesn't get the level … and thinks as much as it does by itself.`**\
**`… offers no level of thinking at or below …, so it keeps its own.`**\
**`… did not take the level of thinking …: …`**

- *Means:* A helper was to think at its task's level, but the tool didn't take it. It works on, as much as it thinks by itself.
- *Do:* Nothing is needed. If the work needs more thought, say so in what you tell it.

**`OpenCode stopped before answering`**\
**`OpenCode stopped: …`**\
**`missing stop reason`**

The turn ended without a complete answer. Check what changed before trying again.

**`ACP error …`**\
**`Invalid reply from OpenCode to …`**\
**`OpenCode did not agree to ACP version 1`**\
**`Method not supported`**

The programs could not complete a request. Check that the tool supports
version 1 of the Agent Client Protocol and the requested operation.

**`ACP request timed out`**\
**`Too many ACP tools`**\
**`Too many ACP questions`**

The helper stopped after a missing reply, half an hour without a word in a turn, or too many requests.
Check what changed in the folder before starting again.

**`ACP window is busy`**

Let the window catch up and try again.

**`OpenCode changed permission modes`**

The helper left build mode and stopped. Check the tool's settings.

**`Commands can change files outside this folder.`**

Read the whole command before deciding. Say no if unsure.

## Antigravity

**`Border-line can't make … ask before it writes, so it only starts in a copy of its own.`**\
**`built-in view · asks first, in its own copy`**\
**`asks first, in its own copy`**

- *Means:* Antigravity asks before it writes a file and before commands and tools. But Border-line can't make it ask. So it works in a copy, also with copies switched off, and inside a lock.
- *Do:* Look at what it changed with `Ctrl+]` `k` before you keep it. In a folder without git it can't start.

**`Asks first. Always in its own copy, because Border-line can't make it ask`**\
**`…, its own CLI`**

- *Means:* The two choices for Antigravity in the list of tools.
- *Do:* Choose the second to type to Google's program yourself.

**`… has no auto mode here. It asks first, and works in its own copy.`**

- *Means:* There is nothing to switch.
- *Do:* Nothing.

**`Back in the built-in view. It can't see what you said in …'s own CLI.`**

- *Means:* The two views of Antigravity keep their conversations apart.
- *Do:* Tell it again what it needs.

**`Sign in in a terminal, with the sign-in kept in a file: AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 agy`**

- *Means:* The locked tile is signed out, and can't reach the keyring of your desktop. Border-line opens no sign-in for Antigravity.
- *Do:* Run that command, sign in there, then press Enter in the tile.

**`Antigravity cannot enforce read-only work, even in plan mode.`**\
**`Antigravity needs a trusted project`**\
**`Border-line can't make Antigravity ask before it writes. It needs its own copy of the project.`**

Use a separate copy of a project you trust. Choose another reviewer if
you need a guarantee that it cannot edit files.

**`Antigravity's built-in view needs a trusted project. You said that the project's programs must not run. Ctrl+] v shows its own CLI.`**

Press `Ctrl+]` `v` for its own CLI, or `Ctrl+]` `t` to decide again
about the folder.

**`Antigravity can run what is in … by itself. Review and approve that file first.`**

Read that file in the copy before launch: it can start programs, or is
one that gets started. Leave the helper off if you do not want that.

**`… in the copy is not a plain folder, so Antigravity is not started`**\
**`… in the copy is not a plain file, so Antigravity is not started`**

`.agents`, `.agent`, `_agents`, `_agent` and `.gemini` must be real
folders there, not links or files, and hold only files and folders.

**`… in the copy is a link, so Antigravity is not started`**

There may be no link anywhere in those folders: it can lead somewhere
else inside the lock. No other file that sets up a tool may be a link
either, or lie behind one. Put the file or folder itself there.

**`Antigravity is not started because of .gemini/config.json in the copy: …`**\
**`it names a folder of its own for each person`**\
**`it is too big`**

With `personal_customization_dir` this file names one more folder with
hooks and servers, which Border-line does not look into. Take that line out
in the copy. If the file can't be read as JSON, correct it.

**`Antigravity is not started, because the files that set up a tool can't all be looked at: …`**

Fix what the last part says, so that Border-line can see what would run.

**`Antigravity is signed out inside its lock, so it is not started: there is no sign-in file … or …, and the keyring of your desktop is out of its reach on purpose.`**\
**`Antigravity did not answer. It may be waiting for a sign-in.`**\
**`Inside its lock it can't reach the keyring of your desktop, and only has the sign-in files ~/.gemini/… or ~/.gemini/….`**

The helper can't use a sign-in that your desktop's keyring holds.
[What does not work inside](../architecture.md#antigravity-as-a-helper)
says which file it looks for.

**`Allow this Antigravity action?`**

Check the command or the server, tool and arguments. A yes covers this
one request. Deny it if the details are incomplete.

**`Write the file …`**\
**`Add to the end of the file …`**\
**`Change the file …, in … places`**\
**`Read the file …, lines … to …`**\
**`…, from line …`**\
**`…, up to line …`**\
**`…, from byte …`**\
**`Use the tool … of the MCP server …, with:`**\
**`…, with nothing to go on`**

- *Means:* What Antigravity asks to do, in plain words: write, add to, change or read a file, or use a tool of an MCP server with the arguments under it. For a file, the green and red lines show what would change in it as it is now. A command is shown by itself.
- *Do:* Read it as you would any other question. Reading a file outside the copy can show Antigravity what is private there.

**`This is added at its end.`**\
**`Antigravity was told not to replace it, so the write should fail.`**\
**`There is no file with this name yet.`**\
**`Not all of the text to change is in the file now, so each change is shown by itself.`**\
**`Some changes meet, so what the file becomes depends on the order in which Antigravity makes them. So each change is shown by itself.`**\
**`Some changes are made everywhere the text is found.`**\
**`Antigravity keeps this file as its own note: …`**

- *Means:* More about a file that Antigravity asks to write or change. When the text it wants to change is not in the file, or one change works on the text of another, each change is shown alone, and the file may not end up as you expect.
- *Do:* Look at the file itself if the lines alone don't say enough.

**`Antigravity's own words: …`**

- *Means:* What Antigravity says the action is for. Border-line shows it as Antigravity wrote it, on one line, and goes by the action itself, not by these words.
- *Do:* Check that the words fit the action above them.

**`It runs in …`**\
**`Antigravity waits … milliseconds for it to finish, then lets it go on in the background.`**\
**`Keeps running in the background`**\
**`It keeps running in the background after your yes, until Antigravity ends.`**\
**`If it still runs … seconds after that, Antigravity is told so.`**

- *Means:* More about a command that Antigravity asks to run: the folder in the copy where it runs, how long Antigravity waits for it, and whether it keeps running, such as a server. A command that keeps running ends when Antigravity does.
- *Do:* Say no if the command should not keep running.

**`Some text to change is in the file more than once. Depending on how agy reads it, every place changes, as shown, or the change fails.`**

- *Means:* agy 1.6.6 has more than one version of its tool to change a file. The box shows the change in every place, which is the most it can do.
- *Do:* Look at each red and green line.

**`What it sent: …`**\
**`Only no, because …`**\
**`the field … is not one that agy 1.6.6 has for this tool`**\
**`the field … is not text`**\
**`… true or false`**\
**`… a whole number`**\
**`… a list of fields`**\
**`… a list of changes`**\
**`… a note with only a summary`**\
**`the field … is missing`**\
**`the field … is empty`**\
**`the field Cwd names a folder outside this agent's copy: …`**\
**`the field … has a line break in it`**\
**`the field ServerName is not a single name`**\
**`the field ToolName is not a single name`**\
**`a name in the field Arguments has a line break in it`**\
**`the field BypassSandbox asks to run it without Antigravity's own sandbox`**\
**`has a change that can't be read: …`**\
**`Target or Replacement is missing`**\
**`a field is in it twice`**\
**`it is not a list of fields`**\
**`it asks both to replace the file and to add to its end`**\
**`it has only half of a change, Target or Replacement`**\
**`it says AllowMultiple without a change`**\
**`it names no change`**\
**`it has a change in Target and more in Edits`**\
**`Border-line can't tell what the tool … does`**\
**`agy 1.6.6 asks for … as …, not as …`**\
**`no kind`**

- *Means:* Antigravity asked something that Border-line can't take as one of the actions above, so each field is shown as it came, and the last line says which field or part stopped it. It can only be refused. A field that agy 1.6.6 does not have, or one that would change where a command runs, is never guessed at. A command is never allowed to run without Antigravity's own sandbox.
- *Do:* Say no. If Antigravity needs it, tell it in a message to do it another way, or do it yourself. If the real agy sent it, the field named is what Border-line has to learn: report it.

**`Antigravity is not started, because it can't be locked into its copy: …`**\
**`this needs Linux 6.12 or newer with Landlock`**\
**`there is no lock for this kind of processor`**\
**`HOME does not name a home folder`**\
**`the .git file of the copy is not a plain file`**\
**`… is not a plain folder`**\
**`… is not a plain file`**\
**`… is a link that can lead to what an earlier turn has left`**

The helper only runs inside its lock, so nothing was started. The last
part says what is missing or wrong. Bubblewrap has to be at
`/usr/bin/bwrap`. A sign-in or settings file of Antigravity must be a real
file, and the folders around it real folders, not links. A link in the copy
may not lead to `~/.gemini/antigravity-cli`, to a folder above it, or through
`/proc` or `/dev/fd`: remove it. If a folder can't be opened, make it readable
or remove it. [What the lock does](../architecture.md#antigravity-as-a-helper)
says what it needs.
