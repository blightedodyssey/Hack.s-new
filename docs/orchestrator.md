# The orchestrator

> **A prototype.** It is on a branch of its own and not part of a release. Only try it on a project you could lose.

`borderline orchestrator` opens a window with an orchestrator in the centre and your agents around it. You tell the orchestrator what you want. It takes a quick look, splits the work up, and starts **threads**: agents with one task each, on any model of Claude or Codex.

```
borderline orchestrator            # in the project's folder
borderline orchestrator ~/code/my-app
borderline resume                  # opens it again, with its threads
```

If you work with Border-line already, put this one beside it under another name, and type that name wherever this page or the window says `borderline`:

```
go build -o ~/.local/bin/borderline-prototype ./cmd/borderline
borderline-prototype orchestrator
```

It keeps its sessions, the copies and what you choose in `~/.local/share/borderline-prototype`, where the other pages say `~/.local/share/borderline`. So neither of the two sees or changes what the other one saved, and this one asks again if you trust a folder. Both read the same settings and the same list of MCP servers.

## How it goes

1. You write to the orchestrator, for example "Find out why the export is slow and fix it".
2. It asks to start threads. A card shows the title, the model and the whole task of each one. `y` starts them, `n` doesn't, and `s` starts them and lets this agent start more in this window without asking.
3. Each thread works in its own copy of the project. When it needs a permission, its tile and the list say "needs you", and the question comes to you. No agent can answer it for you.
4. When a thread is done, its last words and the list of files it changed go to whoever started it. The orchestrator then goes on, or tells you what it found.
5. The orchestrator is there to hand out work, and not to read the whole project while you wait. When it has looked at more than 8 things or for more than a minute and has given no work to a thread, Border-line ends its turn and tells it to hand out the work or to answer. You see that as "Border-line cut in". If it then still only looks, Border-line asks you if it may go on. When a thread's report waits by then, that goes in first instead. While a question to you is open, nothing of that counts.
6. When the orchestrator says that it starts something but starts no thread, Border-line sends that answer back once. You see it in its tile as "Border-line sent this back". If it still only talks, Border-line stops and asks you. Esc says no to that question, and so does writing something else.
7. What a thread changed is only in its copy. `Ctrl+]`, then `k`, in its tile shows it and puts it into your folder, as with every agent, and `Ctrl+]`, then `x`, takes that out again. Both are in the list of `Alt+K` too.

## Following and stepping in

The orchestrator's tile lists all threads: who works, who needs you, what each one is doing. The tile of Claude and the one of Codex each show one conversation at a time, with a row of tabs for the threads of that agent.

| Key | What it does |
|---|---|
| `Alt+0` | Go to the orchestrator |
| `Alt+C`, `Alt+G`, `Alt+A` | Go to Claude, Codex or Antigravity. The same key again shows the next thread there |
| `Alt+N` | Go to the next one that needs you |
| `Alt+L` | Show all threads, who started them, and go to one |
| `Alt+M` | On the orchestrator: choose who that is, and on which model |
| `Alt+K` | Everything else, to search through |
| Esc | Stop the agent in this tile. A thread also ends the commands it left running. Threads it started go on, and their reports wait until you write to it |
| `Ctrl+]`, then `!` | Stop the orchestrator and all threads. Claude and Codex finish what they are at, but can't start or wake a thread until you write to them |

The first row of the window says when you can close it: "2 not done, don't close yet", or "nothing is running, safe to close". If you close it earlier, nothing you see is lost, but the work stops. `Alt+Q` names what would be cut off and asks. Border-line only says "safe" when it knows:

- "nothing is running, but 1 message waits" means that a message or a report has not been read, such as because a plan is used up. It is kept when you close the window.
- "look at Claude before you close" means that you used Claude's own CLI in its tile. That one doesn't tell Border-line if it is done, so `Alt+Q` doesn't ask because of it. The others do tell.
- "this session can't be saved" means that you couldn't open it again. `Alt+Q` says why.

A click on a thread or a tab goes there too.

While you are in another window, you get a notification when a thread needs you, and when the orchestrator is done with everything. In between, when a report comes in and the work goes on, there is none.

What you write to the orchestrator goes in at once, also when it is in the middle of something. Border-line ends its turn for that. It only reads and plans, so nothing gets lost, and it still knows what it has read and what you asked before. What you write in several messages goes in together. A question of its own that was open then is taken back, and what it was about to start is not started. Esc still stops it, and puts a message that has not gone in yet back into the prompt. Every other agent finishes what it is at first.

You can write to any thread, like to any agent. It answers you, and the one that started it isn't woken by that. It is told that you stepped in when it looks at the thread the next time.

A thread that you stopped stays stopped, also after `borderline resume`. It goes on when you write to it. An agent that wants it to go on has to ask you, and the card shows what it would tell the thread.

## Putting the work into your folder

Threads often build on each other: one writes, the next one corrects. A thread that began with the files of another has that work in its copy too.

- Put only the last one of such a row into your folder, or all of them in the order in which they were made. What a later one took back of an earlier one is then taken back in your folder too.
- The other way round, the mistakes of the first one come back. The card says so when another thread went on from these files.

## Any agent can be the orchestrator

Press `Alt+M` in the orchestrator's tile. The list has every model of Claude and of Codex. When you choose one of the other company, that agent takes over:

- The tile, what is in it, and all threads stay. Threads that work go on and report to the new one.
- Border-line itself writes down for the new one what you asked, the last answers, and how each thread is doing. No model is asked for that, so it also works when the plan of the old one is used up. The other company gets to see that text, and the tile says so.
- When the old one was in the middle of something or had failed, the new one gets that message of yours at once. It sees which threads the old one has started for it, and only does what is still missing. When you had stopped the old one, the new one waits for you.
- While a question is open in the tile, answer that first.
- A yes "for more threads in this window" ends with it, so the new one asks you again.
- When you go back, the first one still has its own conversation and hears only what happened since. A new conversation, with `Ctrl+]` then `n` or with `/clear`, is new for all of them.

What you choose stays for the next windows, for the orchestrator and for every other tile. The model of a thread is only for that thread.

Antigravity can't do it yet, because only you can type there. For an agent to orchestrate, Border-line has to be able to give it a prompt and its four tools, keep it from changing files and running commands, and stop it.

## Any agent can start threads

Claude and Codex have the same tools as the orchestrator. So you can ask Codex to have something checked by Sonnet. Its report goes back to Codex. A thread can start threads too, but those can't.

| Tool | What an agent does with it |
|---|---|
| `start_threads` | Start one or more, each with a title, a task and a model. One can begin with the files of another that is done, to review or continue its work |
| `message_thread` | Write to a thread it started. The orchestrator can write to all |
| `read_thread` | See the state, last words and changes of a thread, or a list of all threads, models and how much of each plan is used |
| `stop_thread` | Stop one |

The orchestrator itself can only read files and use these tools. It can't change a file or run a command that does. The adapters refuse that, whatever it tries.

## Limits

So that agents can't start each other without end:

- 3 threads work at the same time. More wait in line.
- 12 threads in one window.
- Threads of threads, but no deeper.
- After 30 messages that agents sent each other without a word from you, Border-line asks if they may go on. After a no they finish what they are at, and what they sent each other waits until you write to them.
- With 90% of a plan's limit used, each start asks you again, also after an `s`.

They are at the top of `internal/ui/threads.go`.

## Good to know

- Threads always ask first. They can't be started in auto, and no agent can change that.
- **Threads use up your plan.** Each one is a conversation of its own that has to read into the project first. A few at once use up a 5-hour limit much faster than one agent does.
- Each running Claude or Codex needs about 100 to 170 MB of memory. A thread that is done keeps running, so that you can write to it.
- Border-line puts the text of a task, a message or a report in front of an agent as it was written, with a line about who it comes from. A thread that read something harmful can put it into its report. That is why permissions always come to you, and why the orchestrator can't do anything by itself.
- Claude plans until you choose another one with `Alt+M`.
- Antigravity is only its own CLI here. Border-line never types into it, so the orchestrator can't start it. It can write you a prompt to paste there.
- Threads need a git project with a commit, because they only ever work in a copy. Without one, the orchestrator can still read and plan.
- In a window that is too small for all tiles, one shows at a time.
- In this window no other Claude Code session on your computer can write to these ones, and threads can't write to other sessions. Claude Code has a way of its own for that, and it would go past every question and limit here.
- What agents write goes to Claude Code apart from your own words, so a file name with an `@` in it is not read. In what you write yourself, `@file` works as always.
- Settings of your own Claude Code count here too, with two exceptions: the orchestrator runs without your default agent (`agent`) and your output style, because those would take its job away. A rule that forbids MCP tools also forbids Border-line's. Then Border-line stops the orchestrator and says so.
- The model that answers stands under the greeting of a tile. When your settings send Claude Code or Codex to another address, such as a router on your computer, Border-line says so when the agent starts, and the tile shows it next to the model: "main, through localhost:20128". `borderline status` says it too, for Claude. Border-line reads the address from the settings, takes nothing else from there, and shows only the name of the computer it leads to. When the model is not one of Claude's, Border-line names it. Such a model may not follow what Border-line tells it, and your plan may not be what pays for it.
- MCP servers that you share with `borderline mcp` are there for threads, as for every agent. The orchestrator doesn't get them, because it only plans.
- As the orchestrator, Codex runs without your MCP servers, apps and plugins, and commands that your saved Codex rules allow stay in a sandbox that only reads. Claude only gets tools that read.

## What is not right yet

- **It has hardly run with a real account.** On the first two tries a router on that computer had sent the requests to another model, which only wrote about threads or read files for minutes. On the third, Claude itself was the orchestrator and gave the work to a thread of Codex at once. A whole job, with threads of both and their reports, is not seen yet, and Codex has never been the orchestrator with a real account. Everything else was tested with the real programs of Claude Code (2.1.341 and 2.1.358) and Codex (0.175.0 and 0.180.0) and a made-up model. How well a real model plans, and how much of a plan that uses, is unknown.
- Border-line can't tell a look that is needed from one that isn't. It only counts them. A question about the project that takes more than 8 looks is cut off once too, and the orchestrator then answers with what it has seen or gives the rest to a thread.
- Border-line finds out where Claude Code sends its requests by reading its settings, in the same order as Claude Code. A router that gets in between in another way, such as a proxy for the whole computer, stays unnoticed unless the name of the model gives it away. When Claude Code refuses a settings file because of some other mistake in it, Border-line still names the address in there, although it doesn't count then.
- Border-line notices an empty promise by its wording, and only in English. In another language, or in words it doesn't know, it takes it for an ordinary answer. The other way round, it can send back an answer that was only a plan. The orchestrator is then told to say so and to start nothing. While threads are at work, or after an `s` on a start card, only a plain "I'll start a thread" goes back, because an ordinary summary must not start work that nobody asked for.
- Reports and tasks are only text to an agent. One that was led astray by something it read can write a misleading report. Border-line puts it in a frame and names the sender, but can't tell if it is true.
- When a thread is stopped, what it has changed stays in its copy half done. A thread that begins with those files begins with that.
- When the folder of a thread's copy was deleted while Border-line was closed, Border-line makes it again from what was committed and says so only once the thread starts.
- The list of known faults in Border-line itself is in the description of the pull request.
