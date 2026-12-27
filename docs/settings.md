# Settings and keys

The settings file is `~/.config/harness/config.toml`. It does not exist until you make it. A mistake in it stops harness with a message, so a typo in a safety setting can't go unnoticed.

```toml
leader = "ctrl+]"       # the key before all others
theme = "harness"       # or "omarchy", to follow your Omarchy theme
tiles = ["claude", "chatgpt", "antigravity"]
worktrees = true        # false: all agents work in your folder itself
use_api_keys = false    # true: tools see API keys such as ANTHROPIC_API_KEY, and may bill them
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

## Modes

| Mode | Claude | ChatGPT |
|---|---|---|
| `ask` | Asks before edits and commands. Commands that only read may run without a question. | The same in the built-in view. In its own CLI, a read-only sandbox makes it ask before it changes anything. |
| `auto` | Claude Code's own automatic reviewer decides. | Codex's own automatic reviewer decides. |

harness passes the mode every time it starts a tool, so a looser setting in the tool itself does not apply.

## Keys after the leader

| Name | Key | What it does |
|---|---|---|
| | `1` to `9` | Go to a tile |
| `next` | `tab` | Next tile |
| `previous` | `shift+tab` | Previous tile |
| `zoom` | `z` | Zoom this tile, or show all again |
| `all` | `a` | Write the next message to every agent |
| `view` | `v` | Switch between the built-in view and the tool's own CLI |
| `stop` | `s` | Stop what the agent is doing |
| `model` | `m` | Choose the model |
| `mode` | `o` | Ask first, or let the provider's reviewer decide |
| `handoff` | `h` | Hand this agent's work to another |
| `keep` | `k` | Put this agent's changes into your folder |
| `copy` | `y` | Copy the last reply |
| `expand` | `e` | Show more or less detail in the log |
| `new` | `n` | Start a new conversation |
| `restart` | `r` | Restart the tool, keeping the conversation |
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
| Esc | Stop the agent |
| `y`, `n`, `s` | Yes, no, or yes for this session. Only when the prompt is empty, the question is on screen in full and has been there for a moment |

## Files

| Where | What |
|---|---|
| `~/.config/harness/config.toml` | Settings |
| `~/.local/share/harness/sessions` | Saved sessions, readable only by you. They hold your conversations |
| `~/.local/share/harness/worktrees` | The agents' copies of your projects |
| `~/.local/share/harness/trusted.json` | Folders you said you trust |
| `refs/harness/…` in your repository | Keeps the state of a copy after you kept its changes. `harness clean` removes it with the copy |
