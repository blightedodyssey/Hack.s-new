# Messages: opening and closing tiles

What Border-line says when you open another tool with `Ctrl+]` `p`, close a tile with `Ctrl+]` `w`, or use OpenCode, Pi or Hermes.

In each message, `…` stands for a name, a number or a reason that changes.

- [The list of tools](#the-list-of-tools)
- [When a tool asks you](#when-a-tool-asks-you)
- [Where the tool opens](#where-the-tool-opens)
- [Closing a tile](#closing-a-tile)
- [After closing a tile](#after-closing-a-tile)
- [Which conversation goes on](#which-conversation-goes-on)
- [When a tool starts here](#when-a-tool-starts-here)

## The list of tools

**`open a tool`**\
**`Pick a tool, for a new tile or in place of this one`**\
**`Close this tile, or put it aside for later`**

- *Means:* What `Ctrl+]` `p` and `Ctrl+]` `w` do, in the last line and in the list of all keys.
- *Do:* Nothing.

**`Open which tool?`**

- *Means:* The list of the tools that a tile can run.
- *Do:* Choose one. You can have the same tool twice, each with a conversation and a copy of its own.

**`…, as you left it`**\
**`As you left it`**\
**`You began it with: …`**\
**`Its conversation goes on`**

- *Means:* You put this tile aside earlier. Under it stands your first message there.
- *Do:* Choose it to go on where you were.

**`…, not installed`**\
**`Install OpenCode from the Omarchy menu (Install > AI > CLI), or see https://opencode.ai`**\
**`Install OpenCode as https://opencode.ai says`**\
**`Install Pi with: npm install -g @earendil-works/pi-coding-agent`**\
**`Install Hermes as https://hermes-agent.nousresearch.com/docs says`**

- *Means:* This tool is not on your computer. Border-line never installs one.
- *Do:* Install it as the line says, then open the list again.

## When a tool asks you

These stand in the list of tools, and at the bottom of a tile for as long as it runs.

**`Asks first. In the built-in view or in its own CLI`**

- *Means:* Claude Code and Codex. They ask you before they change files or run commands that do more than read, unless you turn on auto.
- *Do:* Nothing.

**`Its own CLI. Its own settings say when it asks`**\
**`Its own CLI. It …`**

- *Means:* The tool only runs in its own CLI. The words after that say when it asks.
- *Do:* Read them before you give the tool work.

**`is told to ask first`**

- *Means:* Antigravity's own CLI. Border-line starts it with the setting that makes it ask. Nobody has tried yet whether it then always does.
- *Do:* Look closely at its first change.

**`asks only if its own settings say so`**

- *Means:* You set `mode = "own"` for Antigravity, so Border-line leaves that setting out. By itself it can change files and run commands without asking.
- *Do:* Check its own settings, or take `mode = "own"` out again.

**`never asks before it acts`**

- *Means:* Pi. It changes files and runs commands at once.
- *Do:* Use it in a git project, where it gets a copy, and look at what it did with `Ctrl+]` `k`.

**`asks only before commands it finds dangerous`**

- *Means:* Hermes. It changes files without asking, and decides by itself which commands it asks about.
- *Do:* The same as for Pi.

## Where the tool opens

**`Open … where?`**\
**`In a new tile`**\
**`In this tile, instead of …`**

- *Means:* The tool can get a tile of its own, or take the place of the one you are in.
- *Do:* Choose one, or press Esc.

**`With its own copy of your folder as it is now`**\
**`With its own copy of your folder as it is now, if this is a git project`**

- *Means:* What it changes stays in that copy until you put it into your folder.
- *Do:* Nothing.

**`Directly in your folder. …`**\
**`… then works directly in your folder. …`**

- *Means:* It gets no copy and changes your real files, because copies are switched off or because the tile that it replaces works there too.
- *Do:* Choose a new tile if you want a copy.

**`Opened by its name, … gets no copy. It would work directly in your folder.`**\
**`Enter in its tile tries again to give it a copy of its own`**

- *Means:* You started Border-line with the name of a tool that can change files without asking, such as `borderline pi`. So you decide first if it may do that in your folder itself.
- *Do:* "Don't start it", then Enter, starts it in a copy, if this is a git project. "Start … in your folder" lets it change your real files.

**`… is put aside, with its conversation and files. Ctrl+] p brings it back.`**\
**`Nothing was said in …'s tile, so it is closed.`**

- *Means:* What becomes of the tile that you are in when another tool takes its place.
- *Do:* Nothing. Nothing is lost.

**`… That stops. …`**

- *Means:* The agent in this tile is in the middle of something. The words before this say what. It ends when you go on.
- *Do:* Press Esc if you want to wait until it is done.

**`There is no room for more than … tiles.`**\
**`Nowhere, leave it as it is`**

- *Means:* The window is full.
- *Do:* Put a tile aside with `Ctrl+]` `w`, or open the tool in place of the one you are in.

## Closing a tile

**`This is the only tile. Ctrl+] p puts another tool in its place.`**

- *Means:* The last tile can't be closed.
- *Do:* Open another tool in its place, or quit with `Ctrl+]` `q`.

**`Close …'s tile?`**\
**`Leave it open`**

- *Means:* The box about closing. Its first answer changes nothing.
- *Do:* Read what the other two do.

**`Put it aside`**\
**`It stops. Its conversation and files stay as they are. Ctrl+] p brings it back.`**\
**`… has … not in your folder yet.`**

- *Means:* The tile goes away and nothing is deleted. Files that are not in your folder yet do not go there.
- *Do:* Choose this if you are not sure.

**`Close it for good`**\
**`Nothing that it changed would be lost.`**\
**`Its conversation stays in …'s own history.`**

- *Means:* The tile and the agent's copy go away. Everything it changed is in your folder already, or it changed nothing.
- *Do:* Choose it if you are done with this agent.

**`Closing it for good deletes this: ….`**\
**`Delete that and close it for good`**

- *Means:* The agent's copy holds work that is not in your folder. Closing for good deletes it, and nobody can bring it back.
- *Do:* Press Esc and put the work into your folder with `Ctrl+]` `k` first, or put the tile aside.

**`What you wrote to it and did not send is not lost: Up in the prompt brings it back.`**

- *Means:* A message was still waiting for this agent.
- *Do:* Press Up in the prompt of another tile if you still need the text.

## After closing a tile

**`… is put aside. Ctrl+] p brings it back.`**

- *Means:* The tile is gone from the window. Its conversation, copy and changes are kept, also when you quit.
- *Do:* Nothing.

**`What you wrote to … was not sent. Press Up in the prompt to get it back.`**

- *Means:* The tile was closed while a message to it still waited.
- *Do:* Press Up if you want to send it to another agent.

**`… is only put aside. …`**\
**`Its copy could not be deleted: ….`**

- *Means:* You closed the tile for good, but the copy is still there. The reason stands behind the colon.
- *Do:* Bring the tile back with `Ctrl+]` `p` and close it again later. Nothing of it is lost.

**`Nothing was deleted, because its copy changed after you were asked. It now holds ….`**

- *Means:* The agent, or something it started, still wrote into the copy. So your yes was to something else.
- *Do:* Bring the tile back with `Ctrl+]` `p`, look at the changes, and close it again.

**`… put aside · Ctrl+] p`**

- *Means:* This stands at the top of the window for as long as a tile is put aside, with the number of them.
- *Do:* Press `Ctrl+]` `p` to bring one back, or leave it.

## Which conversation goes on

Some tools only know the newest conversation of a folder. When two tiles with the same tool work in your folder itself, Border-line makes sure that neither opens the conversation of the other.

**`Once you write in the new one, … can't go on with the earlier conversation, because the tool only knows the newest one of a folder.`**

- *Means:* Both would work in your folder itself. The tool of the first tile could then not find its conversation again.
- *Do:* Choose another tool, or go on if you don't need the earlier conversation.

**`Nobody can tell which conversation in this folder was the one of this tile, so this is a new one. The earlier ones stay in the tool's own history.`**

- *Means:* More than one tile with this tool worked in the folder. Border-line rather begins anew than show you the wrong conversation.
- *Do:* Tell the agent in a few words what it was about. The earlier conversation is in the tool's own list.

**`… could not say which conversation was the last one here (…), so this is a new one. The earlier one stays in its own history.`**\
**`it did not answer`**\
**`it named one that can't be opened again`**\
**`it has too many others with a folder of a similar name`**

- *Means:* Border-line asked the tool for its last conversation in this folder and got no use out of the answer. The reason stands in the brackets.
- *Do:* Open the earlier conversation from the tool's own list if you need it.

**`… has no conversation in this folder any more, so this is a new one.`**

- *Means:* The conversation was deleted in the tool itself.
- *Do:* Tell the agent in a few words what it was about.

**`Its conversation is the one of another tile, so this one begins a new one.`**\
**`another tile has it`**

- *Means:* The saved session names the same conversation, or the same copy, for two tiles. Only the first one goes on with it.
- *Do:* Nothing. This only happens when the file of the session was changed by hand or is damaged.

**`Its conversation is in your folder itself. Another agent already works there, and both would change the same files.`**

- *Means:* This tile once worked without a copy, and its tool would not find the conversation in one. But the folder is taken now.
- *Do:* Leave it waiting, or close the other tile and press Enter here.

**`… Other agents here have copies.…`**

- *Means:* This agent could not get a copy, while the others have theirs. It would be the only one that changes your real files.
- *Do:* Mend the reason that stands before this, then press Enter in the tile.

## When a tool starts here

**`… doesn't get …, because it would use any account that it finds a key for. The setting use_api_keys changes this.`**

- *Means:* OpenCode, Pi and Hermes look through all variables for the key of some account and use it, which can cost money. Border-line keeps these keys from them.
- *Do:* Sign in inside the tool. Set `use_api_keys = true` only if you want it to use the keys.

**`… ended at once. If it says that it doesn't know an option, its version doesn't fit what Border-line starts it with: …. Update it. If that doesn't help, mode = "own" under [tools.…] in Border-line's settings leaves these out. Then it may do more without asking you.`**

- *Means:* Antigravity is older than version 1.6, or newer than Border-line knows.
- *Do:* Update it first. With `mode = "own"` it starts, but goes by its own settings, and may change files without a question.
