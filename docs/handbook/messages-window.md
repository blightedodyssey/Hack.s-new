# Messages: the window

What the window itself says: in the line at the bottom, in boxes, at the top of a tile, in place of a prompt, and in notifications.

In each message, `…` stands for a name, a number or a reason that changes.

- [In the line at the bottom](#in-the-line-at-the-bottom)
- [Boxes that open over the tiles](#boxes-that-open-over-the-tiles)
- [In a tile that is not ready](#in-a-tile-that-is-not-ready)
- [The words at the top of a tile](#the-words-at-the-top-of-a-tile)
- [At the bottom of a tile, and while an agent works](#at-the-bottom-of-a-tile-and-while-an-agent-works)
- [The line under a question](#the-line-under-a-question)
- [Writing to all agents](#writing-to-all-agents)
- [In the window of an agent that leads](#in-the-window-of-an-agent-that-leads)
- [Notifications](#notifications)
- [In a panel in the desktop's bar](#in-a-panel-in-the-desktops-bar)

## In the line at the bottom

These stay for a few seconds. Then the keys are shown again.

**`This was typed as an answer. Press Enter again to send it as a message.`**

- *Means:* You typed this as the answer to a question, but the question went away before you pressed Enter.
- *Do:* Press Enter again to send it as an ordinary message, or Ctrl+C to throw it away.

**`This is from before the window closed. Press Enter again to send it to ….`**

- *Means:* The text in the prompt is from before you closed the window. Border-line asks once before it sends old text.
- *Do:* Press Enter again to send it, change it first, or press Ctrl+C to throw it away.

**`…'s work is still being collected. Press Enter again in a moment.`**

- *Means:* You are handing over work, and Border-line is still reading the first agent's files.
- *Do:* Wait a moment, then press Enter again. Your text stays in the prompt.

**`Copied. Wait for … to show a prompt before pasting.`**\
**`Copied. Press Enter in …'s tile to start it, then paste.`**\
**`Copied. Press Enter in …'s tile to sign in, then paste.`**\
**`Copied. … is not installed.`**

- *Means:* The text is on the clipboard. The tool has no prompt ready yet, has not started or signed in, or is not there.
- *Do:* Start or sign in if needed, wait for the tool's prompt, then paste with Ctrl+Shift+V. The tile says how to install a tool that is not there.

**`Copied. Paste it into … with Ctrl+Shift+V and press Enter there.`**

- *Means:* You wrote to all agents. This one runs in its own CLI, where Border-line never types, so the text is on your clipboard.
- *Do:* You are in that tile already. Paste with Ctrl+Shift+V and press Enter there.

**`… did not get this, because it is not running.`**\
**`… and … did not get this, because they are not running.`**

- *Means:* You wrote to all agents, but this one is stopped, signed out, not installed or not started. The others got it.
- *Do:* Go to its tile and press Enter to do what the tile says. Then press Up in the prompt to find the text again and send it.

**`Stop it with its own key, usually Esc.`**

- *Means:* The tile shows the tool's own CLI. Border-line can't stop it from outside, because it never sends keys there by itself.
- *Do:* Press Esc in the tile, or whatever key that tool uses to stop.

**`… is not running.`**

- *Means:* You asked to stop an agent whose tool does not run at the moment.
- *Do:* Nothing. If you want the agent back, press Enter in its tile.

**`Told … to stop everything.`**

- *Means:* No answer was being written, but a command or a helper was still going. Those are told to end too.
- *Do:* Nothing. The tile no longer says "still running" when they have ended.

**`Told … to stop, though it does not seem to be working.`**

- *Means:* Border-line saw nothing going on, but passed the stop on anyway, in case the tool knows better.
- *Do:* Nothing.

**`Stop it first: Ctrl+] s.`**\
**`Stop it first with its own key, usually Esc.`**

- *Means:* What you asked for would restart the tool and cut off what it is doing. The words before this say what that is.
- *Do:* Wait until it is done, or stop it with the key named here. Then ask again.

**`… waits for your answer. Answer it first.`**

- *Means:* A question of this agent is open, so the next step has to wait. The same words stand in the box when you quit.
- *Do:* Go to the tile and answer: `y`, `n` or a number, then Enter.

**`… is still working.`**

- *Means:* This agent is in the middle of an answer. What you asked for would cut it off.
- *Do:* Wait until it is done, or stop it with Esc in its tile.

**`… still runs ….`**\
**`… still runs … and 2 more.`**

- *Means:* The agent's turn is over, but a command or a helper that it started goes on, such as a web server.
- *Do:* Leave it, or end it with `Ctrl+]` `s`. Quitting ends it too.

**`… only runs in its own CLI. Border-line never drives it.`**

- *Means:* OpenCode, Pi and Hermes have only their own CLI here. There is no built-in view to switch to.
- *Do:* Nothing. Type in the tile itself.

**`Start it first.`**

- *Means:* The agent has not started yet, so there is no view to switch.
- *Do:* Press Enter in its tile first.

**`Change this inside …'s own CLI.`**

- *Means:* The tile shows the tool's own CLI, and only the tool can change its mode there.
- *Do:* Change it in the tile, in the tool's own way. Or go back to the built-in view with `Ctrl+]` `v`, where `Ctrl+]` `o` does it.

**`Start … first.`**

- *Means:* The agent's tool does not run, so there is nothing to change.
- *Do:* Press Enter in its tile, wait for "ready", then try again.

**`Choose the model inside …'s own CLI, usually with /model.`**

- *Means:* The tile shows the tool's own CLI, and only the tool can change its model there.
- *Do:* Type `/model` in the tile.

**`… has not said which models it has.`**

- *Means:* Border-line shows the models that the tool names, and it has not named any yet. Mostly it is still starting.
- *Do:* Wait for "ready" and try again.

**`Press Ctrl+C again to close this window. All goes on.`**

- *Means:* In the orchestrator's window something is at work. A second Ctrl+C within two seconds closes only what shows the window. All in it goes on.
- *Do:* Press it again to leave, or nothing to stay.

**`Press Ctrl+C again to quit.`**\
**`What you kept stays in your folder, and Ctrl+] x can't take it back out after you quit.`**

- *Means:* One Ctrl+C in an empty prompt does nothing yet. A second one within two seconds quits. In a window too small for a box, it also adds what quitting would cut off or take away, such as `Ctrl+]` `x` undo for kept work.
- *Do:* Press it again to quit, or nothing to stay.

**`Your answer could not be remembered: …`**

- *Means:* You said yes to this folder, but Border-line could not write that down. The agents start all the same.
- *Do:* Look at the reason behind the colon, mostly a full disk or missing rights in `~/.local/share/borderline`. Until then you are asked each time.

**`This session could not be saved: …`**

- *Means:* Border-line could not write the session to the disk, so `borderline resume` would not have what happened since.
- *Do:* Look at the reason, mostly a full disk. Free some space and go on. Border-line tries again by itself.

**`This question only just appeared. Read it, then press Enter again.`**

- *Means:* The question came just as you pressed Enter. So that a key meant for something else can't answer it, that press did not count.
- *Do:* Read the question, then press Enter again.

**`Type a number or an answer first.`**

- *Means:* You pressed Enter with an empty prompt while an agent waits for an answer.
- *Do:* Type the number of a choice, or an answer in your own words, then Enter.

**`This question only just appeared. Change your text to answer it with that, then press Enter.`**\
**`This question only just appeared. Read it, delete what is in the prompt, and type your answer.`**\
**`This question only just appeared. Read it first, then choose.`**

- *Means:* The question came while you were typing, so your text may have been meant for something else.
- *Do:* Read the question. Then change your text into your answer, or press Ctrl+C to empty the prompt and type a new one.

**`Zoom this tile or enlarge the window to see what you are answering.`**

- *Means:* The question does not fit into this small tile, so you can't have read it.
- *Do:* Press `Ctrl+]` `z` to show only this tile, or make the window larger.

**`See all of the question first (PgDn), then press Enter.`**

- *Means:* A part of the question was not on your screen yet.
- *Do:* Scroll down with PgDn or the wheel, then press Enter.

**`Scroll to your choice first (PgDn), then press Enter.`**

- *Means:* The choice you typed was not on your screen yet.
- *Do:* Scroll down with PgDn until you see it, then press Enter.

**`Only no is possible here, because … did not say what this would do.`**

- *Means:* The tool asked for something without saying what it would do, so Border-line takes no yes.
- *Do:* Type `n` and press Enter. Then ask the agent what it wanted to do.

**`Scroll down to see all of it first (PgDn), then press Enter.`**

- *Means:* A yes only counts when all of the command or change has been on your screen.
- *Do:* Scroll to the end with PgDn or the wheel, then press Enter. A no counts at once.

**`Zoom this tile or enlarge the window to see what you are approving.`**

- *Means:* The question does not fit into this small tile, so you can't have read it.
- *Do:* Press `Ctrl+]` `z` to show only this tile, or make the window larger.

**`A question is open. Press an arrow to choose, or Esc to go back to your text.`**\
**`A question is open. Press an arrow to choose.`**

- *Means:* A box opened while you were typing a sentence. The sentence chose nothing.
- *Do:* Read the box. Mark a choice with an arrow and press Enter, or close it with Esc. What was in the prompt before is still there.

**`Nothing is on that key. Ctrl+] ? shows them all.`**

- *Means:* You pressed `Ctrl+]` and then a key without a meaning there.
- *Do:* Press `Ctrl+]` `?` to see all keys.

**`There is only one agent.`**

- *Means:* This works between agents, and this window has only one.
- *Do:* Nothing. Start `borderline` without the name of an agent to open all three.

**`This window only has room for one tile at a time.`**

- *Means:* The window is too small for two tiles, so this one is as large as it can be.
- *Do:* Make the window larger, or go from tile to tile with `Ctrl+]` and its number.

**`There is no reply to copy here. Drag over text to copy it.`**

- *Means:* The tile holds no answer of the agent yet, or it shows the tool's own CLI.
- *Do:* Drag over the text with the mouse to copy it.

**`Something changed meanwhile. Look at it again.`**

- *Means:* While the box was open, something happened to the agent's copy or to your folder. Your yes was for the state before, so it did not count.
- *Do:* Do the same again and look at the new state.

**`One moment, files are still on their way.`**

- *Means:* Files are just being put into your folder, taken out of it, or copied. Only one of these runs at a time. Quitting also waits while files are taken out, because only then is it clear whether `Ctrl+]` `x` can still try again.
- *Do:* Wait a moment and try again.

**`One moment, the copies are not ready yet.`**

- *Means:* Border-line is still making the agents' own copies of the project.
- *Do:* Wait until the tile says "ready". A large project takes longer.

**`… See …'s tile.`**

- *Means:* Something did not work. The short version is here, and the whole reason with the way on is in the tile.
- *Do:* Go to that tile and read its last lines.

**`Your waiting message is back in the prompt.`**

- *Means:* The agent stopped or had an error before your next message was sent, so you have it back.
- *Do:* Read what happened, change the message if you like, and press Enter to send it.

**`Copied …'s last reply.`**\
**`Copied.`**

- *Means:* The text is on your clipboard.
- *Do:* Paste it where you want it.

**`… was told to stop, so only no is possible here.`**

- *Means:* You stopped the agent while its question was open. A yes would let it go on.
- *Do:* Answer `n`, or wait: the question goes away when the agent has stopped.

**`The panel in the bar can't show this window: …`**

- *Means:* If you have a panel in the desktop's bar that shows your agents, this window is missing there. The reason is at the end, such as `there is no folder for sockets (XDG_RUNTIME_DIR)` or `… is not a folder that only you can use`.
- *Do:* Nothing, if you have no such panel. Otherwise log in again in the usual way, because your system makes that folder when you do.

**`there is no folder for sockets (XDG_RUNTIME_DIR)`**\
**`… is not a folder that only you can use`**

- *Means:* Programs on this computer meet in a folder that belongs to you alone. It is missing, or others can use it too.
- *Do:* Log in again in the usual way. In a `su` or `sudo` shell there is no such folder.

**`The colors follow your Omarchy theme. … brings Border-line's own back.`**\
**`These are Border-line's own colors. … follows your Omarchy theme again.`**

- *Means:* You changed where the colors come from. The key for it is in the message.
- *Do:* Nothing. The choice stays for your next windows.

**`No Omarchy theme can be read here, so these are still Border-line's own colors.`**\
**`Your Omarchy theme can't be read, so the colors stay as they are.`**

- *Means:* There is no Omarchy on this computer, or its theme has no file with colors that Border-line understands.
- *Do:* Nothing. On Omarchy, choose another theme once and then this one again.

**`This choice only counts for this window, because it could not be saved: …`**

- *Means:* Border-line could not write down what you chose. The reason is at the end, mostly a full disk.
- *Do:* Mend the reason and choose again.

## Boxes that open over the tiles

Up, Down or a number marks a choice, and Enter takes it. Esc closes the box. Where a yes would write, delete or allow something, the first choice is the no.

**`Do you trust this folder?`**\
**`Agents read the files here, and a project's own settings can make them run programs. Only say yes to projects you know.`**

- *Means:* You open this folder for the first time. The box is there for every new folder, whatever is in it.
- *Do:* Choose "Yes, I trust it and run its programs" only for a project you know. The first choice closes Border-line, and nothing was started.

**`Start the agents anyway?`**\
**`No, close`**\
**`Yes, start them`**

- *Means:* A skill that you share with all agents is not what it was when you added it, or there is a new one that Border-line did not add. The box says which one, and nothing has started yet.
- *Do:* If you changed it yourself, start the agents, and confirm the change later with the command in the box. Also start them if you know the new one. If not, choose "No, close" and look at it: [the messages about skills](messages-sharing.md#skills-that-changed).

**`Before you go on`**

- *Means:* There is something to know about an agent whose tile shows its own CLI, where Border-line can't write. So it comes in a box.
- *Do:* Read it, then close the box with Enter. Each text is explained in its own place in these lists.

**`Which project?`**\
**`Last open …`**\
**`Type to search, or type a path`**

- *Means:* You started `borderline` in your home folder, so it asks where the agents should work. The list has the projects you opened before and those in the folders from `projects`.
- *Do:* Type a part of the name, or a whole path, mark the project and press Enter.

**`Model for …`**

- *Means:* The models that this tool offers.
- *Do:* Mark one and press Enter. Esc keeps the one you have.

**`Let … work without asking you?`**\
**`Keep asking me`**\
**`Turn on auto for …`**

- *Means:* You are about to turn on auto. The company's own reviewer, or a sandbox, then takes the place of your questions.
- *Do:* Keep asking if you are not sure. You can switch back at any time with `Ctrl+]` `o`.

**`Leave it running`**\
**`Closes this window. All goes on, and you can come back`**

- *Means:* The extra choice of "Quit now?" in the orchestrator's window. The window runs on in the background, and `borderline orchestrator` shows it again.
- *Do:* Choose it to go away and let the agents work.

**`Quit now?`**\
**`Stay`**\
**`Quit`**\
**`Stop and quit`**\
**`Conversations and changes so far stay where they are`**\
**`… has … not in your folder yet.`**\
**`What you kept from … stays in your folder, and Ctrl+] x can't take it back out after you quit.`**

- *Means:* You want to quit, and something would be cut off, an agent has files that are not in your folder yet, or quitting would remove a copy that `Ctrl+]` `x` still needs. The box names it.
- *Do:* "Stay" goes back. "Stop and quit", or "Quit" when nothing runs, ends it. Conversations and changes so far stay where they are. Files that are not in your folder yet stay in the agent's copy: to put them there first, choose "Stay" and press `Ctrl+]` `k` in that agent's tile. If you kept work from a copy that holds nothing else, quitting removes that copy, so `Ctrl+]` `x` can't take the work back out afterwards. When the box warns of that, quitting only counts after all of the box was on your screen: in a low window press PgDn until `PgDn … more, then choose` goes away.

**`Looking at …'s copy…`**\
**`Looking at the copies…`**

- *Means:* Border-line reads what the agent changed. That takes longer in a large project.
- *Do:* Wait, or press Esc.

**`Let … work directly in your folder?`**\
**`Don't start it`**\
**`Start … in your folder`**

- *Means:* This agent has no copy of its own, so it would change your real files at once. The box says why there is no copy.
- *Do:* "Don't start it" leaves it as it is. Start it only if no other agent works in the folder, or if you don't mind that both change the same files.

**`Close`**

- *Means:* A text in a box that only needs to be read.
- *Do:* Press Enter or Esc.

**`Claude Code's own automatic reviewer looks at commands and edits and decides about them instead of you.`**\
**`Codex then changes files in its folder and in /tmp, and runs commands there, without a question or a review. Its own automatic reviewer only decides about steps that need more, such as the network.`**\
**`It is faster, and it can let something through that you would have refused. It lasts until you switch back or close this window.`**

- *Means:* This is what auto means for this agent.
- *Do:* Choose `Keep asking me` if you are not sure. [Let an agent work without asking](2-answering-questions.md#let-an-agent-work-without-asking) says more.

**`PgDn … more`**

- *Means:* The list of keys goes on below.
- *Do:* Press PgDn to see the rest.

**`PgDn … more, then choose`**

- *Means:* The box has more lines than it can show. A yes only counts after all of them were on your screen.
- *Do:* Press PgDn until this line goes away.

**`Your answer about new skills could not be saved, so the next window asks again. …`**

- *Means:* Your yes counts for this window. Border-line could not write it down, and the reason is at the end.
- *Do:* Mend the reason, mostly a full disk, or answer again the next time.

## In a tile that is not ready

**`Type a message to start …`**\
**`Type to start`**\
**`Press Enter or click to start …`**\
**`Enter or click to start`**\
**`Enter or click to start.`**\
**`Not started`**

- *Means:* The folder is ready. The tool is asleep.
- *Do:* Type in the prompt, or press Enter or click in a CLI tile. That Enter never goes to the tool.

**`Making a copy of the project`**\
**`Each agent gets its own, so they can't overwrite each other.`**

- *Means:* Each agent works in a copy, and this one is just being made.
- *Do:* Wait. You can already type a message. It is sent when the agent is ready.

**`Not started yet`**\
**`Enter tries again and asks first`**

- *Means:* Border-line holds this agent back, because it would have to work in your folder itself. The reason stands in between.
- *Do:* Press Enter in the tile. Border-line looks again if a copy is possible now, and asks if it is not.

**`… has not answered for …`**\
**`Ctrl+] r starts it again. Ctrl+] v shows its own CLI, which may say what is wrong.`**

- *Means:* The tool was started, but has said nothing for more than 15 seconds. It may have no network, for example.
- *Do:* Wait a little, then press `Ctrl+]` `r` to start it again. `Ctrl+]` `v` shows the tool's own screen, which often says why.

**`signed out`**\
**`Signed out`**\
**`Enter opens …'s own sign-in`**

- *Means:* The tool has no valid sign-in. A line in between can give the reason in the tool's own words.
- *Do:* Press Enter in the tile and sign in with the tool itself. Afterwards the same conversation goes on.

**`not installed`**\
**`Not installed: …`**\
**`Enter looks again`**

- *Means:* The program with this name was not found on your computer. The line in between says how to install it.
- *Do:* Install it, then press Enter in the tile. If it has another name or place, set `command` for this agent in the settings and start Border-line again.

**`Install Claude Code from the Omarchy menu (Install > AI > CLI), or with: omarchy install ai cli claude`**\
**`Install Codex from the Omarchy menu (Install > AI > CLI), or with: omarchy install ai cli codex`**\
**`Install the Antigravity CLI from the Omarchy menu (Install > AI > CLI), or with: omarchy install ai cli agy`**

- *Means:* How to install the missing tool on Omarchy.
- *Do:* Do what it says. Then press Enter in the tile.

**`Install Claude Code as https://code.claude.com/docs/en/setup says`**\
**`Install Codex as https://learn.chatgpt.com/docs/codex/cli says`**\
**`Install the Antigravity CLI as https://antigravity.google/docs/getting-started says`**

- *Means:* How to install the missing tool without Omarchy: the installation page of the tool itself.
- *Do:* Follow that page. Then press Enter in the tile.

**`stopped`**\
**`… stopped`**\
**`Enter starts it again`**

- *Means:* The tool has ended: it crashed, was ended from outside, or could not start. The line in between is what the tool said last.
- *Do:* Press Enter in the tile. The same conversation goes on. If it stops again at once, see [when a tool does not start](8-when-something-goes-wrong.md#a-tile-does-not-start).

**`The CLI has closed.`**\
**`Enter starts it again`**\
**`This CLI has closed. Enter starts it again.`**

- *Means:* The tool's own CLI in this tile has ended, because you left it or because it stopped.
- *Do:* Press Enter in the tile to start it again. It opens the same conversation where the tool can do that.

**`It ended with code ….`**

- *Means:* The tool's own CLI ended with an error. The number is the tool's own.
- *Do:* Press Enter to start it again, and read the last lines on its screen if it ends again.

**`It could not find the earlier conversation. The next start is a new one.`**

- *Means:* The tool no longer has the conversation that this tile had open. The tools can delete old ones by themselves.
- *Do:* Press Enter to begin a new one. In the built-in view, what was said is still in the tile, but the agent doesn't know it.

**`Not ready yet.`**\
**`One moment`**\
**`Enter signs in to …`**\
**`Enter looks for … again`**\
**`Enter starts … again`**\
**`Enter tries again and asks first`**

- *Means:* The tile can't take a message now. This is what Enter does instead, and the tile says why.
- *Do:* Read the tile, then press Enter.

## The words at the top of a tile

**`needs you`**\
**`● … · … needs you`**\
**`… needs you`**

- *Means:* The agent has asked something and does not go on without you. The title of the window says it too.
- *Do:* Go to the tile and answer.

**`starting`**

- *Means:* The tool is starting, or its copy of the project is being made.
- *Do:* Wait. A message you type now is sent when it is ready.

**`working`**

- *Means:* The agent is in the middle of an answer.
- *Do:* Wait, write the next message, or stop it with Esc.

**`waiting for you`**

- *Means:* The agent has not started, because it would have to work in your folder itself.
- *Do:* Press Enter in the tile and read the box.

**`had an error`**

- *Means:* The last turn ended with an error, or the tool's own CLI reports that it did.
- *Do:* Read the red line or the screen in the tile. A new message clears these words.

**`its own CLI`**

- *Means:* The tile shows the tool's own CLI, which does not say whether it works or waits.
- *Do:* Nothing. Look at the tile itself.

**`ready · 1 still running`**\
**`Still runs … · Ctrl+] s stops it`**

- *Means:* The agent's turn is over, but a command or helper that it started goes on.
- *Do:* Leave it, or end it with `Ctrl+]` `s`.

**`ready`**

- *Means:* The agent waits for your next message.
- *Do:* Type one and press Enter.

## At the bottom of a tile, and while an agent works

**`· Esc stops`**

- *Means:* The agent works. With this tile in front, Esc stops it.
- *Do:* Nothing, or press Esc if it goes the wrong way.

**`Signed in`**

- *Means:* Under the agent's name stands the model it uses. Border-line doesn't know it yet.
- *Do:* Nothing.

**`· stopping`**\
**`· not stopping? Ctrl+] r restarts it`**

- *Means:* You asked the agent to stop, and it has not answered yet. After four seconds Border-line names the stronger way.
- *Do:* Wait a few seconds, then press `Ctrl+]` `r`. The conversation stays.

**`… not in your folder yet · Ctrl+] k`**\
**`… in its copy`**

- *Means:* The agent changed files in its copy. Your own folder does not have these changes.
- *Do:* Press `Ctrl+]` `k` in the tile to look at them and to put them into your folder.

**`built-in view · asks first`**\
**`built-in view · auto`**\
**`asks first`**\
**`auto`**

- *Means:* Which view the tile shows, and if the agent asks you first or works by itself.
- *Do:* `Ctrl+]` `o` changes between asking and auto, `Ctrl+]` `v` between the views.

**`started in auto`**

- *Means:* You turned on auto before you opened this tool's own CLI. What was changed in there since, Border-line does not know.
- *Do:* Look at the tool's own screen for its mode.

**`its own CLI`**

- *Means:* This tile shows the tool's own screen. Your keys go straight to the tool.
- *Do:* Nothing. `Ctrl+]` works everywhere.

**`context …%`**

- *Means:* So much of the conversation's room is used. From 80% on it has a warning color. The tools make room by themselves when it is full, and details can get lost then.
- *Do:* For something new, begin a new conversation with `Ctrl+]` `n`.

**`5h 82%, resets 15:45`**

- *Means:* So much of your plan's limit is used, and at this time it starts again. From 75% on it has a warning color, from 90% on a stronger one.
- *Do:* Save the rest for what matters, or give the work to another agent. More: [limits and costs](7-limits-and-costs.md).

**`… rows back, any key returns`**\
**`↓ … newer rows`**\
**`PgUp PgDn  … of …`**

- *Means:* You have scrolled up, and there is more below.
- *Do:* Scroll down with PgDn or the wheel. In a tool's own CLI, any key goes back to the end.

**`… earlier lines`**\
**`… more lines`**

- *Means:* A long output or text is folded up.
- *Do:* In a tile, press `Ctrl+]` `e` to see more of it, and again to fold it up. In a box, close it and look at the file itself.

**`(The rest of this reply is too long to show here.)`**

- *Means:* Border-line cuts a very long answer off in the tile, so that the window stays fast. The agent itself knows all of it.
- *Do:* Ask the agent to write it into a file, or open the tool's own CLI with `Ctrl+]` `v`.

**`Make this window larger. Until then, keys, pastes and clicks do nothing, but Ctrl+C twice quits.`**

- *Means:* The window is too small to show even one tile.
- *Do:* Make it larger, or make the text of your terminal smaller. The agents go on meanwhile.

**`context 62%`**

- *Means:* The conversation is 62% full.
- *Do:* When it is nearly full, begin a new one with `Ctrl+]` `n`. [Chapter 7](7-limits-and-costs.md) explains the numbers.

**`… Ctrl+] … begins a new conversation`**

- *Means:* The conversation is nearly full, or the tool can't go on with it.
- *Do:* Press that key when you begin something new. The files in the copy stay as they are.

## The line under a question

**`Esc first, then answer`**\
**`Esc first`**

- *Means:* You are writing to all agents, so the prompt does not answer this question.
- *Do:* Press Esc, then answer.

**`Click here to answer`**\
**`Click to answer`**

- *Means:* Another tile has the keyboard.
- *Do:* Click on this tile, or press `Ctrl+]` and its number.

**`Zoom this tile or enlarge the window to answer`**\
**`Zoom this tile to answer`**\
**`Zoom to answer`**

- *Means:* The question does not fit into the tile.
- *Do:* Press `Ctrl+]` `z`, or make the window larger.

**`PgDn shows the rest of the question`**\
**`PgDn shows the rest`**\
**`PgDn shows your choice, then Enter`**\
**`PgDn, then Enter`**\
**`PgDn … more, then answer   n no`**\
**`PgDn … more, n no`**\
**`PgDn …`**

- *Means:* There is more to read below. Until you have seen it, only a no counts.
- *Do:* Press PgDn until the line changes.

**`Enter sends your text as a message. Empty the prompt to answer.`**\
**`Enter sends your text as a message`**\
**`Enter sends a message`**\
**`Empty the prompt to answer`**

- *Means:* What you typed is no answer to this question. Enter would send it to the agent as a message for later.
- *Do:* To answer, empty the prompt with Ctrl+C and type `y`, `n` or `s`.

**`y yes   n no   s yes for this session   then Enter`**\
**`Enter says yes`**\
**`Enter says yes for this session`**\
**`Enter says no`**\
**`Type a number or an answer, then Enter`**

- *Means:* These are the answers that count now, and what Enter would do with what you have typed.
- *Do:* Read the line before you press Enter. More: [answering questions](2-answering-questions.md).

**`Change your text, then Enter`**\
**`Enter answers once you have changed your text`**

- *Means:* The text in the prompt is older than the question. So that it doesn't answer by accident, it counts only after you have changed it.
- *Do:* Change it into your answer, or empty the prompt with Ctrl+C and type a new one.

**`Delete this first, then type your answer`**

- *Means:* You typed this before the question was there to read, so it does not count as an answer.
- *Do:* Press Ctrl+C to empty the prompt, then type your answer.

**`Enter answers`**\
**`Type your answer, then Enter`**\
**`Answer, then Enter`**\
**`Type the numbers or an answer, then Enter`**\
**`Numbers, then Enter`**\
**`Number, then Enter`**\
**`n no, then Enter`**\
**`Enter for this session`**\
**`y yes  n no  s session, Enter`**\
**`y n s, then Enter`**\
**`y yes   n no   then Enter`**\
**`y n, then Enter`**

- *Means:* Shorter forms of the same line, for smaller tiles.
- *Do:* Type one of the answers that it names, then press Enter.

**`A number from above, or your own words`**\
**`Type your answer here`**\
**`PgDn to read the rest, or n and Enter to say no`**\
**`n and Enter to say no`**

- *Means:* A yes is unavailable. You may need to read more, or the tool may have left out details.
- *Do:* Press PgDn if offered, or type n and press Enter.

**`y or n and Enter, or a message for later`**

- *Means:* This stands in the empty prompt while a question is open.
- *Do:* Type your answer there.

## Writing to all agents

**`Goes to …`**\
**`Not to …`**

- *Means:* Who gets the next message. A tool in its own CLI has to be given it by hand, and one that does not run gets nothing.
- *Do:* Write the message and press Enter, or go back with Esc.

**`You are typing in the tile.`**\
**`Ctrl+] a writes to all.`**

- *Means:* Your keys go to the tool in this tile, not to the prompt.
- *Do:* Type there. `Ctrl+]` `a` writes to all agents.

**`Copied to paste into …`**

- *Means:* This tool runs in its own CLI, where Border-line never types. Your message is on the clipboard.
- *Do:* Go to that tile, paste with Ctrl+Shift+V and press Enter.

## In the window of an agent that leads

[The page about it](../orchestrator.md) says how it works.

**`Start this thread?`**\
**`Start these … threads?`**\
**`further threads without a question, in this window`**

- *Means:* The agent that leads wants to give out work. The box shows each thread: its number, its title, the agent that would do it and what it would be told. [The page about it](../orchestrator.md#who-does-a-task) says how that agent is picked.
- *Do:* `y` starts them, `n` starts none. `s` starts them and lets this agent start more without asking, until you close the window.

**`Let thread … go on?`**

- *Means:* The agent that leads wants to write to a thread that you stopped, or that has not worked since the window was opened again.
- *Do:* Answer `y` or `n`.

**`The agents have kept each other busy for a long time. Let them go on?`**\
**`What they write to each other waits after a no, until you write to them.`**

- *Means:* Agents have given each other many turns since you last did something.
- *Do:* `y` to let them go on, `n` to have them finish what they are at.

**`A yes also lets them change files in their own copies without asking. Commands still ask.`**\
**`Your yes to the plan covers this: …`**

- *Means:* On the box before threads start, and later in a helper's tile when it changes a file that your yes covers. What a helper changed you see again, all together, before it goes into your folder.
- *Do:* Know that a command that you allow while a helper works can run what it has just written, before you have seen it.

**`It did not get the yes: …`**

- *Means:* Border-line tried to pass your yes on to a helper's tool, and could not. The reason follows.

**`Thread …, …, failed: …. It is tried once more, by ….`**

- *Means:* The helper got stuck: its turn failed, or its tool could not start. Another agent does the thread from the same start. What the first one had made stays in its own tile: `Ctrl+]` `p` brings it back.

**`Thread … is stuck. Try it once more?`**\
**`Thread … stays as it is.`**

- *Means:* The second try failed too, or there is no other agent to try.
- *Do:* `y` has it tried again. `n` leaves it failed; the agent that leads has been told why.

**`second read of …`**\
**`…. A second reader of another company, because this is important. It changes nothing.`**\
**`There is no agent of another company here to read it a second time.`**

- *Means:* On the box before threads start. For work that the agent that leads calls important, a second thread reads it when it is done, and reports what is wrong with it.

**`It only reads, so it got a no to changing ….`**\
**`It did not get the no: …`**

- *Means:* A reader tried to change a file. It was told no, without asking you. Its commands still ask you.

**`This was cut off when the window closed. Let it go on?`**\
**`What you asked the agent that leads for.`**\
**`Thread …, …: …`**

- *Means:* The window was closed for good, or the computer restarted, while this was at work. Nothing goes on by itself. There is one box for each.
- *Do:* `y` has it go on where it was. The agent that leads gets the report of a thread that goes on. If it has a box of its own here, it waits for the `y` to that one. After an `n` to letting the agents go on, it waits until you write to it. `n` leaves a thread stopped, and the agent that leads is told.

**`The window closed while this was on its way to …. Send it again?`**\
**`It may have arrived the first time.`**

- *Means:* Nobody knows if the agent got your message.
- *Do:* `y` sends it again. `n` drops it; it stays in the tile's log.

**`You said yes, also to further threads: …`**

- *Means:* You answered `s`. The agent that leads starts more threads without a question.

**`How many helpers may work at once?`**\
**`Choose how many helpers work at once`**\
**`Start a mode, pause it or end it`**\
**`Each one uses memory and your plan while it works. Those at work now go on.`**\
**`Keep …`**\
**`One more: …`**\
**`One less: …`**

- *Means:* The box of `Ctrl+]` `g`. There is no most.
- *Do:* Pick a number. More helpers start at once if tasks wait. New windows keep your choice.

**`Only the window of an agent that leads has helpers.`**

- *Do:* Open one with `borderline orchestrator`.

**`The agent that leads stays in the window.`**\
**`The agent that leads stays in this view, because its tools are only here.`**

- *Means:* The tile of the agent that leads can't be closed or put aside, and it can't change to the tool's own CLI.
- *Do:* To have another agent lead, close the window and name it: `borderline orchestrator codex`.

**`Thread …, …, is done.`**\
**`Thread …, …, failed: …`**\
**`Thread …, …, was stopped.`**

- *Means:* One line for each thread when it is through. Its tile is put aside; `Ctrl+]` `p` brings it back.

**`… with …`**\
**`. Else: …`**\
**`…, not the pick, …. The agent that leads says: …`**

- *Means:* On the box before threads start: which agent and model would do a thread, and which of another company is next. Or that the agent that leads wants another one than the pick, and why.

**`Reasoning: …`**\
**`…, if … offers that choice`**\
**`. The agent that leads asked for ultracode, which only Claude Code has`**\
**`Reasoning: … can't be told how much to think, so it goes by itself.`**\
**`Reasoning: ultracode, at xhigh. Claude Code plans a workflow of many agents for it, which uses much more of your plan.`**

- *Means:* On the box before threads start: how much the agent of a thread is to think, from the task's size and weight. Antigravity only takes it where it offers that choice. Ultracode is for a large, hard task, and only Claude Code has it.
- *Do:* Say no to the box if a level doesn't fit, and tell the agent that leads why.

**`Say why you want another agent than the pick: give a reason.`**\
**`There is no agent … here.`**\
**`… can't review, because it can't be kept from writing.`**\
**`There is no such kind or size of a task.`**

- *Means:* What the agent that leads asked for was refused. It is told why, and nothing started.

**`It begins with what … changed.`**\
**`It begins with what … changed, once that is done.`**

- *Means:* On the box before threads start: this thread builds on another. It waits for that one to be done, and its copy gets that one's changes before it begins.

**`Its copy has what …, … changed.`**\
**`Left out, because they set up a tool or can't go there: …`**

- *Means:* The changes are in the helper's copy. Files that set up a tool do not move from one copy to another without your yes, so they stayed behind. You are asked about them when you put that thread's work into your folder.

**`… could not get the changes of …, …: …`**\
**`the tile of … is gone`**

- *Means:* A thread that builds on another could not begin. The agent that leads is told.
- *Do:* Read the reason. Ask the agent that leads to give the work out again.

**`Thread … can only build on one before it in this list.`**

- *Means:* What the agent that leads asked for was refused. It is told why.

**`All threads are through. Look at their work, to put it into your folder?`**\
**`…  (not in it: …)`**

- *Means:* No thread is left to run. What the finished ones changed is together in the copy of the agent that leads. Threads that failed or that you stopped are not in it.
- *Do:* `y` opens the box that shows all of it, where you decide if it goes into your folder. `n` leaves it for later.

**`You can look at it later with … k in this tile.`**

- *Means:* You said no. Nothing is lost.

**`This work is not with the rest: …. … p brings up its tile, and … k puts it into your folder.`**

- *Means:* One thread's changes did not fit with the others', or could not be read. They are still in its own copy.

**`…: its tile is gone`**

- *Means:* The tile of that thread was closed, so its changes could not be put with the others'.

**`Left in the threads' own copies, because they set up a tool or can't go there: …`**

- *Means:* Files that set up a tool do not move from one copy to another without your yes. To have one, put that thread's work into your folder from its own tile.

**`… does not offer the model …, so it uses its own.`**

- *Means:* The list names a model that this tool does not have for you. The helper works with the model the tool starts with.

**`Your task, from the agent that leads. It is thread …`**\
**`The agent that leads writes to you: …`**\
**`Report from thread …`**\
**`(It said nothing.)`**\
**`… could not start. …`**

- *Means:* What one agent is told by another, or why a thread could not begin. It stands in the tile of the one that is told, so that you see it too.

**`Its tool got no answer: …`**\
**`Border-line could not save this: …`**

- *Means:* Something the agent that leads asked for did not come about, or it did not hear that it had.
- *Do:* Read the reason. For a disk that is full, make room and ask the agent to try again.

**`The threads of this session are gone: …`**

- *Means:* What the session file says about the threads does not fit together, for example because it was edited.
- *Do:* The conversations are still there. Ask the agent that leads to give out the work again.

### Checks that Border-line runs itself

**`Run this check?`**\
**`Run this check … times?`**\
**`It runs in the copy of …, in the folder …`**\
**`… runs, one after the other.`**\
**`A run that does not end is stopped after …`**\
**`Border-line runs this itself, with your rights and outside of every lock.`**\
**`A yes covers just this. If the command or a file of the copy changes, you are asked again.`**

- *Means:* The agent that leads wants proof, such as that the tests pass. Border-line runs the command itself, so no agent has to be believed. The command is at the top of the box, as it would run.
- *Do:* Read the command and the files below it. `y` runs it, `n` doesn't.

**`It names …, which holds:`**\
**`It names …, which is no text, so what it does can't be shown`**\
**`It names …, which is too long to be shown here (… KB)`**\
**`It names …, which is outside of the copy, so it is not shown`**\
**`Files in this copy that are not like this in your folder. The check can run them:`**

- *Means:* What the command would run, as far as its words tell. What these files start in turn is not shown. An agent may have written any of the files in the list.
- *Do:* Say no when you don't know what a file does, or look at it in the copy first.

**`A failure counts as the bug when this is in what it prints: …`**

- *Means:* The check is about one bug. When the command fails without that text, it failed for another reason, and that doesn't count.
- *Do:* Look whether the text belongs to your bug.

**`The files have changed since your yes, so nothing was run.`**

- *Means:* Your yes was for other files than there are now. The box shows them as they are.
- *Do:* Read it again.

**`Check …, run … of …: …`**\
**`Check … passed … of …: …`**\
**`Check … failed … of …: …`**\
**`Check … did not run: …`**\
**`…, … of these in another way`**\
**`…, … more did not run`**\
**`…, which doesn't count`**

- *Means:* How far a check is, or how it ended. "In another way" are runs that failed without the text of the bug, or that did not end by themselves. One that doesn't count was stopped, or its files changed meanwhile.
- *Do:* `Ctrl+]` `e` shows all of the receipt. Esc in this tile stops a check that runs.

**`In the copy of …, in …, on version … of its files.`**\
**`A failure counts as the bug when it prints: …`**\
**`It left new files in the copy: …`**\
**`Run …: failed with exit code …, without the text of the bug`**\
**`It could not be started: …`**\
**`It was stopped after ….`**\
**`It ended without an exit code: …`**

- *Means:* The receipt: where it ran, on which files, how each run ended, and the end of what it printed. Runs that went alike show that only once.
- *Do:* Nothing.

**`Something else changed the files between two runs, so the rest did not run.`**\
**`did not run, because the files of that copy are not as they were when the test showed the bug. Have them put back first`**\
**`The files of the project changed while it ran, so the runs don't count together: …`**\
**`The files of the copy could not be read: …`**\
**`The person stopped it.`**\
**`The window closed.`**

- *Means:* The receipt proves nothing, because the runs were not all on the same files, or some are missing.
- *Do:* Nothing. The agent that leads can ask again. A test that changes files of the project has to put them back.

**`The check … could not run: …`**\
**`The check … did not run, because the person said no. Don't ask for the same one again unless they want it`**\
**`The check … did not run, because the person stopped it.`**\
**`The check … could not run: the copy is gone`**\
**`… git can't tell what is in …, because each is a repository of its own or can't be read`**\
**`… the command names more than … files, which nobody would read`**\
**`… it is no plain file`**\
**`… it is too large`**

- *Means:* There is no receipt. The agent that leads hears the same.
- *Do:* Nothing, or tell the agent what to run instead.

**`Told the check to stop.`**\
**`A check runs in its copy. Esc in the tile of the agent that leads stops that.`**\
**`Border-line runs ….`**

- *Means:* A check still runs. The last one stands in the box that asks whether to quit, and quitting stops the check.
- *Do:* Wait, or stop it.

## Notifications

They come only while you are in another window. They never say what the agent works on.

**`… needs you: It asks for permission`**\
**`… needs you: It has a question`**\
**`… needs you: It needs you to sign in`**

- *Means:* The agent waits for an answer, or its sign-in is no longer valid.
- *Do:* Go to Border-line and to that tile.

**`It waits for you`**\
**`needs you`**

- *Means:* The tool's own CLI says that it waits, but not for what.
- *Do:* Look at its tile.

**`needs you`**\
**`It rang`**

- *Means:* The tool's own CLI rang the terminal's bell, which mostly means that it waits for you.
- *Do:* Look at its tile.

**`needs you`**\
**`It is signed out`**

- *Means:* The tool has no valid sign-in any more.
- *Do:* Press Enter in its tile and sign in.

**`needs you`**\
**`It did not get your message`**

- *Means:* Your message was not sent. The tool did not take it, or files that go with it could not be put in place.
- *Do:* Read the last lines in the tile before you send it again.

**`needs you`**\
**`It has not started yet`**

- *Means:* The agent would have to work in your folder itself, so it waits for your word.
- *Do:* Press Enter in its tile.

**`is done`**\
**`Its turn is over`**

- *Means:* The agent has finished its turn. What it started in the background can still go on.
- *Do:* Look at the answer when you like.

**`There was an error`**

- *Means:* The agent's turn ended with an error.
- *Do:* Read the red line in its tile.

**`has stopped`**\
**`The … limit is used up`**\
**`The … limit is used up until …`**

- *Means:* You have used all that your plan allows for this time.
- *Do:* Wait for the time that is named, or go on with another agent. More: [when a limit is used up](7-limits-and-costs.md#when-a-limit-is-used-up).

**`has stopped`**\
**`It could not start`**

- *Means:* The tool ended before it was ready.
- *Do:* Read the tile, then press Enter there to try again.

**`has stopped`**\
**`Its tool has ended`**

- *Means:* The tool ended by itself.
- *Do:* Press Enter in its tile to start it again.

## In a panel in the desktop's bar

A panel is not a part of Border-line, but it can ask what each tile does. These are the answers.

**`It is starting`**\
**`It has stopped`**\
**`Its own CLI does not say what it does`**\
**`A limit was used up, and has started again`**\
**`… still running in the background`**

- *Means:* What the agent in this tile does. A tool's own screen doesn't tell Border-line more than whether it runs.
- *Do:* Go to the window to see more.

**`Starting …. Paste again when it shows its prompt.`**\
**`Wait for … to show a prompt before pasting.`**\
**`Not pasted: … would take line breaks as Enter right now.`**\
**`Not pasted: … is not installed.`**\
**`The tool is not running. Paste again when ready.`**

- *Means:* Your paste was not sent to the selected tool, because it is not running yet, has not turned on bracketed paste or is not installed.
- *Do:* Wait for the tool's prompt, then paste with Ctrl+Shift+V. The tile says how to install a tool that is not there.
