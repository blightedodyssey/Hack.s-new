# What Border-line stores and sends

In short:

- **Border-line itself sends nothing.** It opens no network connection, counts nothing and doesn't look for updates.
- **The tools in the tiles do.** What you write to an agent, and what it reads for you, goes to its maker.
- **Your conversations are saved on your computer**, in files that other users of it can't read. They stay until you delete them.

## What leaves your computer

| What | Who gets it |
|---|---|
| What you write to an agent, and what it reads, runs and answers | The maker of its tool: Anthropic for Claude Code, OpenAI for Codex, Google for Antigravity. If your shell or the settings of the tool name another address, such as `ANTHROPIC_BASE_URL`, it goes there instead. You use each with your own account, under its terms |
| A message to all | The makers of the agents that get it: Claude Code, Codex, and Google for Antigravity's built-in view. For its own CLI, Google if you paste it there |
| Work that you hand to another agent, with what you had asked for and the last answer | The maker of that agent too |
| What an agent sends to an MCP server | That server, and whoever runs it |

- What an agent may do without a question depends on its mode. [settings.md](settings.md#modes) says what each mode means. Codex reads by itself the project, your other projects and the agents' copies of them, `/tmp`, the system, programming tools and your `Pictures`. For the rest of your home folder it has to ask, unless you open that folder as the project. After a yes, a command can read everything that you can. This limit is only for Codex: Claude Code and Antigravity go by their own rules.
- The tools, and the servers and commands that they start, see the variables that are set in your shell. Only those that would make a company or API account pay are left out, unless you set `use_api_keys = true`. Antigravity's built-in view gets none of them either way: it only gets [a short list of variables](architecture.md#antigravity-as-a-helper).
- The tools start as soon as you open a folder that you trust. They can contact their makers then, before you have written anything. Border-line asks Claude Code and Codex for your limits and their models at that moment. The shared MCP servers that are on start with them.
- The official tools can send more by themselves, such as numbers about how they are used. Their own settings and documents say what.
- When Border-line connects to Codex, it says its name and its version. By [OpenAI's documentation](https://learn.chatgpt.com/docs/app-server.md), the name tells programs apart in its "Compliance Logs Platform".
- Border-line uses git. If your project uses git-lfs, git may get files for it from the network.
- Border-line pushes nothing. But an agent's branch holds your files as they were when its copy was made, also new ones that you never committed. **Pushing such a branch publishes them.** The [documentation](README.md#good-to-know) says which commands do that.

## What stays on your computer

Border-line's files are in `~/.config/borderline` and `~/.local/share/borderline`. If `XDG_CONFIG_HOME` or `XDG_DATA_HOME` is set, they are in a folder `borderline` in there. The table in [settings.md](settings.md#files) lists Border-line's own files. These hold something about you or your work:

| Where | What is in it |
|---|---|
| `~/.local/share/borderline/sessions` | One file for each session: the project's folder, what you wrote, what the agents answered, the commands with their output, the edits, and what you had not sent yet. At most the last 400 entries of each tile. Of what is said in a tool's own CLI, Border-line saves none of the words |
| `~/.local/share/borderline/worktrees` | The agents' copies of your projects, with your changes that were not committed. Files that git ignores are not put there |
| `~/.local/share/borderline/service.log` | What goes wrong with the background service of the orchestrator's window. It is begun anew when it has grown past a megabyte |
| `~/.local/share/borderline/trusted.json` | The folders you said you trust and when, and which of their files that make a tool run something you agreed to |
| `~/.config/borderline/mcp.json` | The shared MCP servers, and the folders of the projects where each is on. A key that you share with `--pass` or `--bearer` is only named. Everything else is stored as you typed it. Border-line refuses what looks like a key there, but can't recognize every one |
| `~/.config/borderline/config.toml` | Your settings, if you made the file, such as the folders with your projects |
| `~/.local/share/borderline/antigravity-servers.json` | The servers that Border-line put into Antigravity's list |
| `~/.local/share/borderline/antigravity-helper` | What Antigravity remembers of each copy in its built-in view, conversations included |
| `~/.local/share/borderline/servers` | What the MCP servers put there |
| `~/.agents/skills` | The skills that all agents share. The folder is not only for Border-line |
| `~/.local/share/borderline/removed-skills` | Skills you removed or replaced |
| `~/.local/share/borderline/to-read` | A long skill, only while Border-line asks you about it |
| The project's `.git` | Your changes and new files that were not committed, and the work of the agents. Not the files that git ignores. It is stored when a copy is made or checked, also when you quit, and when work is handed over, put into your folder or taken out. Whoever can open the project's folder can read it there, also a file that only you could read. When the copy is gone, nothing points to it any more. Then git deletes it the next time it cleans up, if it is older than two weeks. In a small project that can take very long |

- **A password or a key that you or an agent write into the conversation is saved with it.** Only when Codex asks for something and marks it as secret, your answer is left out.
- The sessions are not encrypted. Any program that runs as you can read them.
- When Border-line changes one of your own settings files after a yes, it keeps the old one beside it, with `borderline-backup` in its name. That can be your Omarchy menu, your shortcuts, or Antigravity's list of MCP servers.
- While it works, Border-line makes folders whose names begin with `borderline-` in the folder for temporary files, and deletes them again. They can hold files of your project. If Border-line is killed, one can stay behind.
- When you copy something, Border-line writes it to the clipboard. It does the same with a message or handed-over work for a tool's own CLI. A program that remembers the clipboard keeps that too.
- The official tools keep records of the same conversations, in places of their own.
- The orchestrator's window and the terminal that shows it talk through a socket in `$XDG_RUNTIME_DIR/borderline`. Only programs that run as you can reach it, and the service turns away those that an agent started. For that it looks at the environment and the parents of the program that connects. All that the window shows goes over it, and your keys. The service keeps the environment of the terminal that started it in memory, to start the tools with.
- While a window is open, a panel in the desktop's bar can ask it what each tile does. The panel is not a part of Border-line. It asks through a file in `$XDG_RUNTIME_DIR/borderline`. Only programs that run as you can reach it. It gets the name of the project, the agent, its state and the reason, and nothing that an agent wrote.

**What other users of the computer can see:** In the list of running programs, which folders the tiles work in and which shared servers they have, with their commands, addresses and `--env` values. Of a key that you share with `--pass` or `--bearer` they only see the name.

**What others can see on your screen:** The title of the window names the project, and the agent that needs you. A notification names the agent, the reason and the project. What an agent wrote or wants to do is never in a notification.

**What Border-line looks at on your computer:** On Omarchy, it reads the record of your limits. It reads the theme too, if you want its colors. `borderline setup` and `borderline status` read your menu and your shortcuts. For a click on a notification, Border-line asks for the list of open windows. To end what an agent left running, it looks through your running programs. It stores and sends nothing of these lists.

## What Border-line never does

- It has no account of its own and no server.
- It has no telemetry, and sends no reports when it crashes.
- It has no background service of its own accord. When you quit, Border-line has ended. Only the [orchestrator's window](orchestrator.md), which you have to ask for, runs in one, and that ends with its last window.
- It does not sign you in. That is a command of each official tool, which Border-line starts and hands your terminal to.

## Deleting it

- **One conversation:** Put the work you want to keep into your folder with `Ctrl+]` `k`, and quit. Then run `borderline clean`. **It goes through the copies of all your projects, and not only this one. So read each time which one it asks about.** `borderline sessions` shows the name of the session. Delete the file with that name in `~/.local/share/borderline/sessions`. The records of the official tools stay, and so does what git still has in the project. The name of the folder stays in `trusted.json`.
- **Everything:** the last part of [live-test.md](live-test.md#remove-it-again) goes through it step by step.
