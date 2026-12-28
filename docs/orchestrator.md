# The orchestrator

> **A prototype.** It is on a branch of its own and not part of a release. Only try it on a project you could lose.

`harness orchestrator` opens a window with an orchestrator in the centre and your agents around it. You tell the orchestrator what you want. It reads the project, splits the work up, and starts **threads**: agents with one task each, on any model of Claude or ChatGPT.

```
harness orchestrator            # in the project's folder
harness orchestrator ~/code/my-app
harness resume                  # opens it again, with its threads
```

## How it goes

1. You write to the orchestrator, for example "Find out why the export is slow and fix it".
2. It asks to start threads. A card shows the title, the model and the whole task of each one. `y` starts them, `n` doesn't, and `s` starts them and lets this agent start more in this window without asking.
3. Each thread works in its own copy of the project. When it needs a permission, its tile and the list say "needs you", and the question comes to you. No agent can answer it for you.
4. When a thread is done, its last words and the list of files it changed go to whoever started it. The orchestrator then goes on, or tells you what it found.
5. When the orchestrator says that it starts something but starts no thread, harness sends that answer back once. You see it in its tile as "harness sent this back". If it still only talks, harness stops and asks you. Esc says no to that question, and so does writing something else.
6. What a thread changed is only in its copy. `Ctrl+]` `k` in its tile shows it and puts it into your folder, as with every agent, and `Ctrl+]` `x` takes that out again.

## Following and stepping in

The orchestrator's tile lists all threads: who works, who needs you, what each one is doing. The tile of Claude and the one of ChatGPT each show one conversation at a time, with a row of tabs for the threads of that agent.

| Keys, after `Ctrl+]` | What it does |
|---|---|
| `0` | Go to the orchestrator |
| `1` to `9` | Go to a tile. The same number again shows the next thread there |
| `t` | Show all threads, who started them, and go to one |
| `w` | Go to the next one that needs you |
| `s` or Esc | Stop the agent in this tile. A thread also ends the commands it left running. Threads it started go on, and their reports wait until you write to it |
| `!` | Stop the orchestrator and all threads. Claude and ChatGPT finish what they are at, but can't start or wake a thread until you write to them |

A click on a thread or a tab goes there too.

While you are in another window, you get a notification when a thread needs you, and when the orchestrator is done with everything. In between, when a report comes in and the work goes on, there is none.

You can write to any thread, like to any agent. It answers you, and the one that started it isn't woken by that. It is told that you stepped in when it looks at the thread the next time.

A thread that you stopped stays stopped, also after `harness resume`. It goes on when you write to it. An agent that wants it to go on has to ask you, and the card shows what it would tell the thread.

## Putting the work into your folder

Threads often build on each other: one writes, the next one corrects. A thread that began with the files of another has that work in its copy too.

- Put only the last one of such a row into your folder, or all of them in the order in which they were made. What a later one took back of an earlier one is then taken back in your folder too.
- The other way round, the mistakes of the first one come back. The card says so when another thread went on from these files.

## Any agent can start threads

Claude and ChatGPT have the same tools as the orchestrator. So you can ask ChatGPT to have something checked by Sonnet. Its report goes back to ChatGPT. A thread can start threads too, but those can't.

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
- After 30 messages that agents sent each other without a word from you, harness asks if they may go on. After a no they finish what they are at, and what they sent each other waits until you write to them.
- With 90% of a plan's limit used, each start asks you again, also after an `s`.

They are at the top of `internal/ui/threads.go`.

## Good to know

- Threads always ask first. They can't be started in auto, and no agent can change that.
- **Threads use up your plan.** Each one is a conversation of its own that has to read into the project first. A few at once use up a 5-hour limit much faster than one agent does.
- Each running Claude or ChatGPT needs about 100 to 170 MB of memory. A thread that is done keeps running, so that you can write to it.
- harness puts the text of a task, a message or a report in front of an agent as it was written, with a line about who it comes from. A thread that read something harmful can put it into its report. That is why permissions always come to you, and why the orchestrator can't do anything by itself.
- Claude plans by default. `orchestrator = "chatgpt"` in the settings changes that.
- Antigravity is only its own CLI here. harness never types into it, so the orchestrator can't start it. It can write you a prompt to paste there.
- Threads need a git project with a commit, because they only ever work in a copy. Without one, the orchestrator can still read and plan.
- In a window that is too small for all tiles, one shows at a time.
- In this window no other Claude Code session on your computer can write to these ones, and threads can't write to other sessions. Claude Code has a way of its own for that, and it would go past every question and limit here.
- What agents write goes to Claude Code apart from your own words, so a file name with an `@` in it is not read. In what you write yourself, `@file` works as always.
- Settings of your own Claude Code count here too, with two exceptions: the orchestrator runs without your default agent (`agent`) and your output style, because those would take its job away. A rule that forbids MCP tools also forbids harness's. Then harness stops the orchestrator and says so.
- If your settings send Claude Code to a model that is not Claude's, harness names it once. Such a model may not follow what harness tells it.
- MCP servers that you share with `harness mcp` are there for threads, as for every agent. The orchestrator doesn't get them, because it only plans.
- As the orchestrator, ChatGPT runs without your MCP servers, apps and plugins, and commands that your saved Codex rules allow stay in a sandbox that only reads. Claude only gets tools that read.

## What is not right yet

- **It has hardly run with a real account.** On the first try the orchestrator didn't use ChatGPT and only wrote about threads. What we found and changed since, such as sending such answers back, is not tried with a real model yet. It was tested with the real programs of Claude Code (2.1.341 and 2.1.358) and Codex (0.175.0 and 0.180.0) and a made-up model. How well a real model plans, and how much of a plan that uses, is unknown.
- harness notices an empty promise by its wording, and only in English. In another language, or in words it doesn't know, it takes it for an ordinary answer. The other way round, it can send back an answer that was only a plan. The orchestrator is then told to say so and to start nothing. While threads are at work, or after an `s` on a start card, only a plain "I'll start a thread" goes back, because an ordinary summary must not start work that nobody asked for.
- Reports and tasks are only text to an agent. One that was led astray by something it read can write a misleading report. harness puts it in a frame and names the sender, but can't tell if it is true.
- When a thread is stopped, what it has changed stays in its copy half done. A thread that begins with those files begins with that.
- When the folder of a thread's copy was deleted while harness was closed, harness makes it again from what was committed and says so only once the thread starts.
- The list of known faults in harness itself is in the description of the pull request.
