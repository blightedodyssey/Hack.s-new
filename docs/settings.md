# Settings and keys

You don't need any of this file to choose who orchestrates or which model an agent uses. Press `Alt+M`, and harness remembers what you chose for the next windows, in `~/.local/share/harness/choices.json`. What you chose there counts more than the lines `orchestrator` and `model` below. Delete that file to go back to them.

The settings file is `~/.config/harness/config.toml`. You don't need one. `harness setup` offers to make it, with every line below switched off. A mistake in it stops harness with a message, so a typo in a safety setting can't go unnoticed.

```toml
leader = "ctrl+]"       # the key before all others
theme = "harness"       # or "omarchy", to follow your Omarchy theme
tiles = ["claude", "chatgpt", "antigravity"]
orchestrator = "claude" # or "chatgpt": who plans until you choose somebody with Alt+M
worktrees = true        # false: all agents work in your folder itself
notify = "all"          # "needs-you": not when an agent is just done. "off": never
use_api_keys = false    # true: tools see API keys such as ANTHROPIC_API_KEY, and may bill them

# Where to look when no folder is given.
projects = ["~/Work", "~/code", "~/projects", "~/src", "~/dev", "~/.agentop"]

[tools.claude]
command = "claude"      # a name or a path
view = "built-in"       # or "cli"
model = ""              # empty: the tool's own default
mode = "ask"            # or "auto"

[tools.chatgpt]
command = "codex"
view = "built-in"
mode = "ask"

[tools.antigravity]
command = "agy"         # this one only has its own CLI, so it has no view, model or mode

[keys]
zoom = "f"              # any name from the table in docs/settings.md
```

An address such as `ANTHROPIC_BASE_URL` is always passed on to the tools, whatever `use_api_keys` says.

A key is written like `ctrl+]`, `Ctrl+G`, `alt+space`, `shift+tab` or `f5`. The leader needs Ctrl or Alt, or has to be a function key, because plain keys belong to the text you type. A name that no terminal can send, two actions on one key, or an action on the leader key stops harness with a message too. Only `actions`, `threads`, `waiting` and `halt` give way: when you use `space`, `t`, `w` or `!` for something else, they are on `alt+space`, `alt+t`, `alt+w` and `alt+!`.

## Modes

| Mode | Claude | ChatGPT |
|---|---|---|
| `ask` | Asks before edits and commands. Commands that only read may run without a question. | Looks around without a question, inside a sandbox that can only read. Asks before it changes a file, uses the network or leaves that sandbox. A command you say yes to may run outside the sandbox. |
| `auto` | Claude Code's own reviewer looks at each action and decides. | Changes files in its folder and in `/tmp`, and runs commands there, without a question or a review. Codex's own reviewer only decides about steps that need more, such as the network. |

- harness passes the mode every time it starts a tool, and to ChatGPT with every message, so another default in the tool's own settings does not apply. If Claude Code changes its mode by itself, harness puts it back and tells you.
- **Rules you saved in a tool's own settings still count**, in both modes. A command that Claude Code or Codex was once told to always allow (for Codex in `~/.codex/rules`) runs without a question here too.
- Claude takes on a new mode at once, ChatGPT with its next turn. Until then the tile shows the old one. Esc stops the turn. If a helper of ChatGPT still works in auto, changing to `ask` starts ChatGPT again with the same conversation.

## Notifications

While you are in another window, a notification says that an agent is done, needs you or has stopped. On Omarchy, a click on it goes to harness.

- It names the agent, the reason and the project. What the agent wrote or wants to do is never in it, because others may see your screen.
- Each agent has one notification at a time. A new one takes the place of the last.
- "Is done" means that its turn is over. Work that it started in the background can still go on, and the tile says so. When the agent then goes on by itself, you hear from it again. As long as one of its questions is open, it needs you and is not done.
- Without a program for notifications, and over SSH, the terminal rings instead.
- harness only knows that you are in another window if the terminal says so. Alacritty does. tmux needs `set -g focus-events on` in its settings. Without that, there are no notifications.
- In its own CLI, Antigravity and Codex say by themselves whether they work, wait or are done. The tile shows it, and you get the same notifications. Claude Code only says it to a terminal that answers its question, and harness never answers. So there only its bell counts, and Claude Code only rings with `"preferredNotifChannel": "terminal_bell"` in its settings (`/config`, Local notifications). Without that, its own CLI gives no notifications.

## Keys with Alt

Hold the left Alt key and press one of these. They work everywhere, also while a tool's own CLI has the keyboard.

| Key | What it does |
|---|---|
| `Alt+K` | Show all actions. Type a word to find one, and Enter does it. The list also says which key does the same |
| `Alt+0` | Go to the orchestrator |
| `Alt+C`, `Alt+G`, `Alt+A` | Go to Claude, ChatGPT or Antigravity. The key is at the top of each tile. The same one again shows the next thread of that agent |
| `Alt+N` | Go to the next one that needs you |
| `Alt+M` | Choose the model. On the orchestrator you also choose who that is |
| `Alt+L` | Show all threads, and go to one |
| `Alt+Z` | Zoom this tile, or show all again |
| `Alt+E` | Write the next message to every agent |
| `Alt+Q` | Quit. When that would cut something off, harness names it and asks first |

- Omarchy 4.6 uses none of these keys. The right Alt key can be the one you speak with there, if you have dictation.
- In a tool's own CLI these keys go to harness and not to the tool. Claude Code, Codex and Antigravity use none of them, except `Alt+M` in Antigravity. So `Alt+M` goes to the tool there. To send it one of the others, press the leader first.
- If one of them is the leader in your settings, it is only the leader.

## Keys after the leader

Everything else is on a key after `Ctrl+]`: press that, let go, and press the next key.

| Name | Key | What it does |
|---|---|---|
| | `1` to `9` | Go to a tile. With an orchestrator, the same number again shows the next thread of that agent |
| | `0` | Go to the orchestrator |
| `actions` | `space` | Show all actions, and find one by its name |
| `next` | `tab` | Go to the next tile |
| `previous` | `shift+tab` | Go to the tile before |
| `zoom` | `z` | Zoom this tile, or show all again |
| `all` | `a` | Write the next message to every agent |
| `view` | `v` | Switch between the built-in view and the tool's own CLI |
| `stop` | `s` | Stop what the agent is doing. When it isn't working: end the commands and helpers it left running |
| `model` | `m` | Choose the model, and for the orchestrator also who that is |
| `mode` | `o` | Ask first, or let the provider's reviewer decide |
| `handoff` | `h` | Hand this agent's work to another |
| `keep` | `k` | Put this agent's changes into your folder |
| `undo` | `x` | Take this agent's last changes back out of your folder |
| `copy` | `y` | Copy the last reply |
| `expand` | `e` | Show more or less detail in the log |
| `new` | `n` | Start a new conversation |
| `restart` | `r` | Restart the tool, keeping the conversation |
| `fresh` | `u` | Give this agent a fresh copy of your folder |
| `wider` | `>` | Make this tile larger. Right and down do the same |
| `narrower` | `<` | Make this tile smaller. Left and up do the same |
| `even` | `=` | Make all tiles the same size |
| `threads` | `t` | Show all threads, and go to one |
| `waiting` | `w` | Go to the next one that needs you |
| `halt` | `!` | Stop the orchestrator and all threads |
| `help` | `?` | Show all keys |
| `quit` | `q` | Quit |
| | `pgup`, `pgdown` | Scroll a tool's own CLI |
| | the leader again | Send the leader key itself to a tool's own CLI |

## Keys in the prompt

| Key | What it does |
|---|---|
| Enter | Send. While the agent works, the message waits its turn |
| Shift+Enter, Alt+Enter, Ctrl+J | New line |
| Up, Down | Earlier messages |
| PgUp, PgDn | Scroll the tile, or a long question |
| Esc | Stop the agent. When it isn't working: take back a message that waits |
| Ctrl+C | Empty the prompt. When it is empty: stop the agent. When it isn't working: press twice to quit |

In a tool's own CLI, all keys but the leader and those with Alt above go to the tool, also Ctrl+C.

## What a tile shows

At the bottom right it says how much is used, for example `context 62% · 5h 82%, resets 15:45 · 7d 31%`.

- **`context`** is how full the conversation is. When it gets full, Claude Code and Codex shorten the earlier part by themselves, and details can get lost. From 80% on it has the warning color. For something new, a new conversation (`Ctrl+]` `n`) is better than a full one. The number appears with an answer. An earlier conversation shows it when ChatGPT opens it, and with Claude's first answer. It costs nothing.
- **`5h`** and **`7d`** are the limits of your plan, with the time at which each starts again. `5h 6%` means that you have used 6% of the one for 5 hours. From 75% on, a limit has the warning color, and from 90% on a stronger one.
- Numbers older than six hours show their age instead, without a color.
- A narrow tile leaves out the times first, for the limits under 75% before the others. Then it leaves out the rest. Zoom it (`Alt+Z`) to see all of it.
- In a tool's own CLI, ask the tool how full the conversation is: `/context` in Claude Code, `/status` in Codex. The limits come from Omarchy's records there, if it keeps any.
- A tool's own CLI can ask if you trust the folder, although you told harness already. harness does not answer for you. In Claude Code, No is marked first and closes it, so go to Yes with the arrow before you press Enter.

A stop also ends the commands that the agent began in this turn. ChatGPT can't end them by itself, so harness then starts it again with the same conversation. A server from an earlier turn goes on. The tile names it, and the leader and `s` end it.

## Answering a question

An answer is typed into the prompt and sent with Enter, so no single key can approve anything.

| Answer | What it does |
|---|---|
| `y` or `yes` | Yes, once |
| `n` or `no` | No |
| `s` | Yes, and the same again for this session without asking. The box says what that covers: for an edit by Claude, more edits and new files in that agent's folder, but not deleting or moving. For a command, only what it names. Not every question offers it |
| a number, or your own words | Answers a question that is not about permission |

- A yes only counts when all of the command or change has been on your screen. Scroll with PgDn or the wheel. A no always counts.
- An answer that comes within a moment of the question appearing does not count, because it was probably meant for something else. The same text counts when you press Enter again.
- Anything else you write is a message for the agent, and waits until it is done.

harness has questions of its own, such as whether to put changes into your folder. They open in a box over the tiles.

- Up, Down or a number marks a choice. Enter takes the marked one, and so does a click on it. Esc closes the box.
- Where a yes would write, delete or allow something, the first choice is the no.
- If a box opens while you are typing a sentence, the sentence chooses nothing, and Enter tells you that the box is open. What was in the prompt before is still there.

## Files

| Where | What |
|---|---|
| `~/.config/harness/config.toml` | Settings |
| `~/.config/harness/mcp.json` | The MCP servers all agents share, and where they are on. `harness mcp` changes it |
| `~/.agents/skills` | The skills all agents share, with a link to each in `~/.claude/skills` |
| `~/.local/share/harness/skills.json` | Which of those skills harness added, and what they were |
| `~/.local/share/harness/removed-skills` | Skills you removed or replaced. Delete them when you like |
| `~/.local/share/harness/to-read` | A long skill, while harness asks you about it |
| `~/.local/share/harness/servers` | Where the shared MCP servers run. What is in it, they put there |
| `~/.local/share/harness/antigravity-servers.json` | What harness put into Antigravity's settings |
| `~/.local/share/harness/sessions` | Saved sessions, readable only by you. They hold your conversations. To forget one, run `harness clean` for its copies, and then delete its file. `harness sessions` shows its name. The official tools keep their own records of the same conversations |
| `~/.local/share/harness/worktrees` | The agents' copies of your projects |
| `~/.local/share/harness/sessions/ID.lock` | Shows that a window has the session open. It is empty |
| `~/.local/share/harness/trusted.json` | Folders you said you trust |
| Branches `harness/…` in your repository | One for each copy. If you have a branch called `harness`, they are `harness-copy/…` |
| `refs/harness/base/…` and `refs/harness/given/…` in your repository | Protect the starting point of each copy, work of other agents that was put into it, and your files as they were before each time you put changes into your folder. `harness clean` removes it with the copy |
| `refs/harness/before-keep/…` in your repository | Your files as they were, only while changes are put into your folder or taken out. When that was cut off they stay, until you delete them with `harness clean` |
