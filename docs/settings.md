# Settings and keys

The settings file is `~/.config/harness/config.toml`. It does not exist until you make it. A mistake in it stops harness with a message, so a typo in a safety setting can't go unnoticed.

```toml
leader = "ctrl+]"       # the key before all others
theme = "harness"       # or "omarchy", to follow your Omarchy theme
tiles = ["claude", "chatgpt", "antigravity"]
worktrees = true        # false: all agents work in your folder itself
use_api_keys = false    # true: tools see API keys such as ANTHROPIC_API_KEY, and may bill them
                        # An address such as ANTHROPIC_BASE_URL is always passed on
projects = ["~/Work", "~/code", "~/projects", "~/src", "~/dev", "~/.agentop"]  # where to look when no folder is given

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
zoom = "f"              # any name from the table below
```

A key is written like `ctrl+]`, `Ctrl+G`, `alt+space`, `shift+tab` or `f5`. The leader needs Ctrl or Alt, or has to be a function key, because plain keys belong to the text you type. Names that no terminal can send, and two actions on one key, stop harness with a message too.

## Modes

| Mode | Claude | ChatGPT |
|---|---|---|
| `ask` | Asks before edits and commands. Commands that only read may run without a question. | Looks around without a question, inside a sandbox that can only read. Asks before it changes a file, uses the network or leaves that sandbox. A command you say yes to may run outside the sandbox. |
| `auto` | Claude Code's own reviewer looks at each action and decides. | Changes files in its folder and in `/tmp`, and runs commands there, without a question or a review. Codex's own reviewer only decides about steps that need more, such as the network. |

- harness passes the mode every time it starts a tool, and to ChatGPT with every message, so another default in the tool's own settings does not apply. If Claude Code changes its mode by itself, harness puts it back and tells you.
- **Rules you saved in a tool's own settings still count**, in both modes. A command that Claude Code or Codex was once told to always allow (for Codex in `~/.codex/rules`) runs without a question here too.
- Claude takes on a new mode at once, ChatGPT with its next turn. Until then the tile shows the old one. Esc stops the turn. If a helper of ChatGPT still works in auto, changing to `ask` starts ChatGPT again with the same conversation.

## Keys after the leader

| Name | Key | What it does |
|---|---|---|
| | `1` to `9` | Go to a tile |
| `next` | `tab` | Next tile |
| `previous` | `shift+tab` | Previous tile |
| `zoom` | `z` | Zoom this tile, or show all again |
| `all` | `a` | Write the next message to every agent |
| `view` | `v` | Switch between the built-in view and the tool's own CLI |
| `stop` | `s` | Stop what the agent is doing. When it isn't working: end the commands and helpers it left running |
| `model` | `m` | Choose the model |
| `mode` | `o` | Ask first, or let the provider's reviewer decide |
| `handoff` | `h` | Hand this agent's work to another |
| `keep` | `k` | Put this agent's changes into your folder |
| `copy` | `y` | Copy the last reply |
| `expand` | `e` | Show more or less detail in the log |
| `new` | `n` | Start a new conversation |
| `restart` | `r` | Restart the tool, keeping the conversation |
| `fresh` | `u` | Give this agent a fresh copy of your folder |
| `wider` | `>` | Make this tile larger. Right and down do the same |
| `narrower` | `<` | Make this tile smaller. Left and up do the same |
| `even` | `=` | Make all tiles the same size |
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

## Files

| Where | What |
|---|---|
| `~/.config/harness/config.toml` | Settings |
| `~/.local/share/harness/sessions` | Saved sessions, readable only by you. They hold your conversations |
| `~/.local/share/harness/worktrees` | The agents' copies of your projects |
| `~/.local/share/harness/sessions/ID.lock` | Shows that a window has the session open. It is empty |
| `~/.local/share/harness/trusted.json` | Folders you said you trust |
| Branches `harness/…` in your repository | One for each copy. If you have a branch called `harness`, they are `harness-copy/…` |
| `refs/harness/base/…` in your repository | Protects the starting point of each copy. `harness clean` removes it with the copy |
| `refs/harness/before-keep/…` in your repository | Your files as they were, only while changes are put into your folder |
