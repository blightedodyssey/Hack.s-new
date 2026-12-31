# Settings and keys

The settings file is `~/.config/borderline/config.toml`. You don't need one. `borderline setup` offers to make it, with every line below switched off. A mistake in it stops Border-line with a message, so a typo in a safety setting can't go unnoticed.

```toml
leader = "ctrl+]"       # the key before all others
theme = "omarchy"       # follow your Omarchy theme, if there is one. "own": always Border-line's own colors
tiles = ["claude", "codex", "antigravity"]  # also "opencode", "pi", "hermes". See "Tools and tiles"
worktrees = true        # false: all agents work in your folder itself
notify = "all"          # "needs-you": not when an agent is just done. "off": never
helpers = 1             # with "borderline orchestrator": how many helpers work at once
use_api_keys = false    # true: tools see API keys such as ANTHROPIC_API_KEY, and may bill them
modes = ["showdown"]    # the modes that are on. []: none, and Border-line works as without them

# Which projects to offer when you start in your home folder.
projects = ["~/Work", "~/code", "~/projects", "~/src", "~/dev", "~/.agentop"]

[tools.claude]
command = "claude"      # a name, or a full path
view = "built-in"       # or "cli"
model = ""              # empty: the tool's own default
mode = "ask"            # or "auto"

[tools.codex]
command = "codex"
view = "built-in"
mode = "ask"

[tools.antigravity]
command = "agy"
view = "built-in"       # or "cli", its own CLI
mode = "ask"            # no auto mode. "own": its own CLI goes by its own settings

[showdown]
together = false        # true: both fighters work at once. false: one after the other

[keys]
zoom = "f"              # any name from the table in docs/settings.md
```

An address such as `ANTHROPIC_BASE_URL` is always passed on to the tools, whatever `use_api_keys` says. The one exception is `AGY_LLM_GATEWAY_URL`, because it switches Antigravity to a company's account. If your company wants your work to go through its gateway, set `use_api_keys = true`. Antigravity's built-in view never gets that address, so use its own CLI for this (`view = "cli"`).

Some settings in your terminal make a tool charge a company or API account instead of your plan. Unless `use_api_keys` is true, Border-line keeps those it knows from the tools and tells you which were set. It can't see what is in the tools' own files. Claude Code can find another account there too (`apiKeyHelper` or `env` in its settings, or a profile in `~/.config/anthropic`). To see which account it uses, type `/status` in Claude Code's own CLI.

`CLAUDE_CONFIG_DIR` and `CODEX_HOME` move the folder of Claude Code or Codex, and with it the sign-in that the tool uses. When you set one in your shell, the tools get it, and the window says at every start which folder each one uses. A project never chooses it: a value that is no full path, or that lies in the project, is left out, and the window says so. In a project's own settings it is listed first in the question whether you trust the folder.

A key is written like `ctrl+]`, `Ctrl+G`, `alt+space`, `shift+tab` or `f5`. The leader needs Ctrl or Alt, or has to be a function key, because plain keys belong to the text you type. A name that no terminal can send, two actions on one key, or an action on the leader key stops Border-line with a message too.

## Modes

| Mode | Claude Code | Codex |
|---|---|---|
| `ask` | Asks before edits and commands. Commands that only read may run without a question. | Looks around without a question, inside a sandbox that can only read. Asks before it changes a file, uses the network or leaves that sandbox. A command you say yes to may run outside the sandbox. |
| `auto` | Claude Code's own reviewer looks at each action and decides. | Changes files in its folder and in `/tmp`, and runs commands there, without a question or a review. Codex's own reviewer only decides about steps that need more, such as the network. |

- Border-line passes the mode every time it starts a tool, and to Codex with every message, so another default in the tool's own settings does not apply. Nor do the network access and the extra folders that `[sandbox_workspace_write]` in Codex's settings can give to every sandbox. If Claude Code changes to a mode that asks less by itself, Border-line puts it back and tells you.
- **Rules you saved in a tool's own settings still count**, in both modes. A command that Claude Code or Codex was once told to always allow (for Codex in `~/.codex/rules`) runs without a question here too.
- **Codex reads by itself only what work on a project needs**, in either mode: the project and its repository, the agents' copies of it, the system (such as `/usr` and `/etc`), programming tools and what they have fetched, skills, how your desktop looks, and `Pictures`. The rest of your home folder isn't there for it, so also not `~/.ssh`, sign-in files, browsers and documents. It has to ask for that. The whole list is in `internal/provider/codex/reads.go`.
  - A command that you say yes to runs outside of the sandbox. It can read everything, so it can push over SSH or use `gh`. In auto, its reviewer can say yes too.
  - Your other projects are not among them, also not those in the folders of `projects` above: they can hold keys of their own, such as a `.env` that git ignores. Codex asks before it reads one.
  - If you open such a folder as the project, Codex can read all of it but the keys and sign-ins that Border-line knows of. They stay closed after a yes as well, and such a command has no network and can't reach your desktop. So `git push` doesn't work there. The same goes for a folder that a link from there leads to, such as one for your dotfiles. A sign-in that you make after the tile was opened is not closed until the next start.
  - What lies in a project, such as a `.env`, it can read. The same goes for `~/.gitconfig` and the `config.toml` of Cargo and mise, unless one of them holds a key or a password. Then Codex asks before it reads that file, also when git needs it for your name. A command also sees the variables that you set in your shell. Shared servers run outside of its sandbox.
  - Git works in there without a question, also in its worktrees and submodules. It doesn't where git's own folder lies elsewhere and doesn't name the project, as after `git init --separate-git-dir`, nor in a worktree of a project with `*`, `?`, `[` or `]` in its path.
  - If `.git`, `.codex` or `.agents` in the project is a link, Codex itself refuses to work in auto. In `ask` it works, but git doesn't if `.git` leads out of the project.
- How much Codex thinks is set with `/model` in its own CLI. If nothing is set there and the model would think at `low`, its built-in view asks for `medium`. That uses more of your limit than `low`.
- Claude Code takes on a new mode at once, Codex with its next turn. Until then the tile shows the old one. Esc stops the turn. If Codex had just gone on by itself in auto when you send your next message, Border-line stops that and sends the message again. If one of its helpers still works in auto, changing to `ask` starts Codex again with the same conversation.
- A session does not remember the mode. After `borderline resume` each tile begins with the one in your settings.

## Tools and tiles

`Ctrl+]` `p` shows the tools that a tile can run. The one you pick opens in a new tile, or in place of the tile you are in. The same tool can be open twice. The second one is then `Claude Code 2`, with a conversation and a copy of the project of its own. There is room for six tiles. In place of an agent that works directly in your folder, the new one does too, and the box says so.

| Tool | When it asks you |
|---|---|
| Claude Code, Codex | As the mode says, see above |
| Antigravity, built-in view | Before it writes a file, and before commands and tools. You can allow one once, or deny it. **Border-line can't make it ask**, and it goes by your own Antigravity settings too, so what they always allow may happen without a question. So it only starts in a copy of its own, also with `worktrees = false` or when you open it alone by its name, and only [inside a lock](architecture.md#antigravity-as-a-helper). It starts at the top of the copy, also when you opened a folder inside the project. What it changes comes into your folder only with `Ctrl+]` `k`. There is no auto mode. The servers in `.agents/mcp_config.json` start by themselves, so you are asked about that file first |
| Antigravity, its own CLI | It is told to ask before it changes a file or runs a command. By itself it begins in an automatic mode that asks less, also outside of its copy. So Border-line starts it with `--settings '{"agentMode":""}'`, which comes before its own settings. That needs version 1.6 or newer. **Nobody has tried yet whether it then really asks**, so look at its first change. What you told it to always allow, it still does without a question. With `mode = "own"` it goes by its own settings alone, and its tile says so |
| OpenCode | Before it changes a file, runs a command or loads a web page. By itself it would not, so Border-line tells it at every start. Agents that you have set up in OpenCode yourself keep their own rules |
| Pi | **Never.** It changes files and runs commands right away. Its tile says so all the time |
| Hermes | **Only before commands that it finds dangerous.** It changes files right away. Its tile says so all the time |

- OpenCode, Pi and Hermes run in their own CLI only. You type there, and Border-line never does. Their model and their sign-in are set there too.
- These three look through all variables for the key of some account, and use what they find. So they get no variable that looks like a key, unless `use_api_keys` is on. The window names those it left out.
- One that can change files without asking never starts directly in your folder before you said yes to that, unless copies are switched off in the settings. A saved session that already worked in your folder goes on there.
- They don't get the [shared MCP servers](sharing.md). The shared skills they do get.
- `Ctrl+]` `w` closes a tile. **Put aside**, it stops and keeps its conversation, its copy and its changes. `Ctrl+]` `p` brings it back, also after you closed the window and opened it with `borderline resume`. **Closed for good**, its copy is deleted. The box says before what would be lost, and what of it you can't undo any more. A message that did not go out stays with its tile, and comes back with Up. The next one with that tool gets another number.
- When a tool takes the place of another, that one is put aside. If nothing was said in it, it is closed.
- A new window opens with the tools of the last window in which you opened or closed one. That counts before `tiles` in the settings. `borderline pi` opens only that one.
- Without copies, tiles with the same tool work in the same folder, and Antigravity, OpenCode, Hermes and Codex's own CLI only go on with the last conversation of a folder. Before a second one starts there, Border-line asks OpenCode or Hermes which conversation the first one is in, and remembers it. When it can't tell which conversation was whose, the tile begins a new one and says so. It never opens the one of another tile, also not when that one is closed for good.
- Antigravity's own CLI goes on with a conversation in a way that also looks in the folders above. If you have used it in one of them since, such as your home folder, it can open that conversation instead. So look at what it shows before you write.
- Antigravity's built-in view and its own CLI do not share conversations. `Ctrl+]` `p` offers the own CLI as a choice of its own, and `Ctrl+]` `v` changes a tile between the two.

## Showdown

A Showdown gives two agents the same job. Each works in its own copy of your folder, and neither sees the other's work. You see both results side by side and pick the winner. Only the winner's work can go into your folder.

1. `Ctrl+]` `d`, then type the job once and press Enter.
2. Pick the two fighters: any tool with a built-in view, with the model of your settings, its own default, or a model that one of its tiles has named. Two different tools are offered first. The same tool twice is allowed.
3. The start box shows the job, both fighters and that this uses about double the usage. One yes starts both.
4. They take turns by default, which is easier on a small computer: the right one starts when the left one is done. `together = true` under `[showdown]` has both work at once. The first result stays hidden until both are done.
5. The result box shows what each says it did, the files and lines it changed, how long it took, and the last test command that its tool reported, with whether it passed. Border-line runs no tests itself. You can read the full changes of either one.
6. You pick left, right, neither, or a rematch with one more sentence, which both get in the same conversation and copy.
7. The winner's work goes through the usual box of `Ctrl+]` `k`, with undo as always. Then the usual box offers to close the other tile and delete its copy.

While the fight is on, a fighter gets nothing else from you, so that both get the same words. Your answers to its questions still go to it. A fighter that fails or is stopped can't win, and the other one still can. After you quit in the middle, the Showdown comes back with the session, and nothing goes on before you say so. `Ctrl+]` `d` always shows where the Showdown is.

**To switch it off,** write `modes = []` in the settings file. Border-line then has no Showdown key and works as before.

## Colors

On Omarchy, the whole window has the colors of your theme: the frame, the tiles, the agents' characters, and a tool's own CLI as far as it draws with the terminal's colors. When you change the theme, also with Aether, the window changes within a second.

- Each agent has its own color out of the theme, and none has the one of another as long as the theme has enough of them. A lighter and a darker shade of one color count as the same, and where the theme has no other left, two of its colors are mixed.
- Text that would be hard to read on the theme's background is made lighter or darker. So are the colors that a tool's own CLI writes with.
- Red, yellow and green always mean wrong, careful and fine. If a theme uses other colors under those names, or ones so weak that they would look gray once they can be read, Border-line takes its own there. A word or a sign always says the same.
- `Ctrl+]` `c` goes back to Border-line's own colors, and to the theme again.

Border-line only reads the theme, from `~/.local/state/omarchy/current/theme/colors.toml`. If that is no theme it can read, the window says so and keeps the colors it has.

## Notifications

While you are in another window, a notification says that an agent is done, needs you or has stopped. On Omarchy, a click on it goes to Border-line.

- It names the agent, the reason and the project. What the agent wrote or wants to do is never in it, because others may see your screen.
- Each agent has one notification at a time. A new one takes the place of the last.
- "Is done" means that its turn is over. Work that it started in the background can still go on, and the tile says so. When the agent then goes on by itself, you hear from it again. As long as one of its questions is open, it needs you and is not done.
- Without a program for notifications, and over SSH, the terminal rings instead.
- Border-line only knows that you are in another window if the terminal says so. Alacritty does. tmux needs `set -g focus-events on` in its settings. Without that, there are no notifications.
- In its own CLI, Antigravity and Codex say by themselves whether they work, wait or are done. The tile shows it, and you get the same notifications. Claude Code only says it to a terminal that answers its question, and Border-line never answers. So there only its bell counts, and Claude Code only rings with `"preferredNotifChannel": "terminal_bell"` in its settings (`/config`, Local notifications). Without that, its own CLI gives no notifications.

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
| `mode` | `o` | Switch between asking first and auto, where the agent works by itself |
| `handoff` | `h` | Hand this agent's work to another |
| `keep` | `k` | Put this agent's changes into your folder |
| `undo` | `x` | Take this agent's last changes back out of your folder |
| `copy` | `y` | Copy the last reply |
| `expand` | `e` | Show more or less detail in the log |
| `new` | `n` | Start a new conversation |
| `tool` | `p` | Pick a tool, for a new tile or in place of this one. Also brings back a tile you put aside |
| `close` | `w` | Close this tile, or put it aside for later |
| `restart` | `r` | Restart the tool, keeping the conversation. What it does and what it left running ends at once, without a question |
| `fresh` | `u` | Give this agent a fresh copy of your folder |
| `trust` | `t` | Decide again if this project's own programs may run |
| `wider` | `>` | Make this tile larger. Right and down do the same |
| `narrower` | `<` | Make this tile smaller. Left and up do the same |
| `even` | `=` | Make all tiles the same size |
| `colors` | `c` | Follow your Omarchy theme, or go back to Border-line's own colors. It stays that way for new windows |
| `helpers` | `g` | With `borderline orchestrator`: choose how many helpers work at once. New windows keep your choice |
| `showdown` | `d` | Start a [Showdown](#showdown), or show the one that goes on. Only while it is in `modes` |
| `help` | `?` | Show all keys |
| `quit` | `q` | Quit |
| | `pgup`, `pgdown` | Scroll a tool's own CLI |
| | the leader again | Send the leader key itself to a tool's own CLI |

A click, a paste or going to another window takes the leader back, and the next key is an ordinary one.

## Keys in the prompt

| Key | What it does |
|---|---|
| Enter | Send. While the agent works, the message waits its turn |
| Shift+Enter, Alt+Enter, Ctrl+J | New line |
| Up, Down | Earlier messages |
| PgUp, PgDn | Scroll the tile, or a long question |
| Esc | Stop the agent, and take back a message that waits. What it left running in the background goes on. While you write to all agents: only end that |
| Ctrl+C | Empty the prompt. When it is empty: stop the agent. When it isn't working, or while you write to all: press twice to quit |

The agent gets what you typed or pasted, also tabs and joined emoji. Only escape sequences and control characters are taken out. In the prompt a tab is four spaces wide, and a hidden character shows as a code such as `\u202e`.

In a tool's own CLI, all keys but the leader go to the tool, also Ctrl+C. In a window that is too small to show a tile, keys, pastes and clicks do nothing, and the window says so. Only pressing Ctrl+C twice still quits.

## The question about a folder

A project can bring files that make a tool run something by itself: hooks, servers, helpers, and scripts that these name. The first time you open a folder, Border-line shows what is in them and asks:

| Answer | What it means |
|---|---|
| No, close | Nothing starts |
| Yes, I trust it and run its programs | The agents start, and the tools go by those files |
| Yes, but don't run its programs | The agents start without those files. Claude Code then doesn't read the project's `CLAUDE.md`, its skills and its helpers, and Codex doesn't read its `AGENTS.md`. Pi doesn't read its `.pi` folder. Antigravity's built-in view doesn't start at all, because it needs a trusted project. Its own CLI and OpenCode have no option for this, so they don't start in a project with files for them (`.agents`, `.agent`, `_agents`, `_agent` or `.gemini`, and `.opencode`, `opencode.json` or `tui.json`, also with `.jsonc` at the end). Hermes has none that count here: Border-line always keeps it from starting the plugins of a project |

When such a file is new or has changed, Border-line asks again: when you open the folder, before a tool starts, and before an agent gets your next message. Until you say yes, your message stays in the prompt.

What you say yes to when you put an agent's work into your folder, or hand it to another agent, isn't asked about a second time. A file that was put together with what the folder already had is, because you haven't seen it like that. So is a script that was there already and that the new files only name.

- It looks at `.claude`, `.mcp.json`, `.codex`, `.agents`, `.agent`, `_agents`, `_agent`, `.gemini`, `.opencode`, `opencode.json`, `tui.json`, `.pi`, `.vscode`, `.envrc` and `.husky`, in the folder and above it up to the top of the repository. In `.opencode` it skips `node_modules`, which OpenCode fills itself. `.mcp.json` counts in every folder above, because Claude Code takes it from there. Without a repository so do the helpers, commands and skills in `.claude`, and in an agent's copy Claude Code also takes these and `settings.local.json` from the project itself.
- A `plugins.json` for Antigravity can name any folder of the project as a plugin. With one of them, every `plugin.json`, `hooks.json`, `mcp_config.json`, `mcp.json`, `sidecars.json` and `sidecar.json` in the project counts, wherever it lies, and the scripts that these name. `node_modules`, `.git` and `.claude/worktrees` only count where the list names a folder in them. Where a link leads out of the project, Border-line looks in the folder that it leads to and in those right below, but no deeper.
- It follows a command to the scripts that it names, but not from one script to the next. What a command only reads or fills, such as a database or a log, doesn't count. Nor does a program that you start yourself from `.vscode`.
- What it can't look at, it tells you once in each window.
- A file that comes while an agent works is only seen before your next message.
- In a tool's own CLI, Border-line only looks before the tool starts.
- A project's settings can change where Claude Code sends what you write and your sign-in, with variables such as `ANTHROPIC_BASE_URL` or `HTTPS_PROXY`, or with a hook of the type `http` or `mcp_tool`. That comes first when Border-line asks about a project. A server with an address can also get variables of yours, and Border-line names them. Only say yes if you know the address, for example that of your company.
- Folders below can have settings of their own, which Border-line does not look at. Claude Code takes them when you type `/cd` in its own CLI, and does not ask you about them.
- To answer differently, press `Ctrl+]` `t`. The agents then start again and keep their conversations.
- When the project's programs don't run, each tile says so at the bottom, if there is room.

## What a tile shows

At the bottom right it says how much is used, for example `context 62% · 5h 82%, resets 15:45 · 7d 31%`.

- **`context`** is how full the conversation is. When it gets full, Claude Code and Codex shorten the earlier part by themselves, and details can get lost. From 80% on it has the warning color. For something new, a new conversation (`Ctrl+]` `n`) is better than a full one. The number appears with an answer. An earlier conversation shows it when Codex opens it, and with Claude Code's first answer. It costs nothing.
- **`5h`** and **`7d`** are the limits of your plan, with the time at which each starts again. `5h 6%` means that you have used 6% of the one for 5 hours. From 75% on, a limit has the warning color, and from 90% on a stronger one.
- Numbers older than six hours show their age instead, without a color.
- A narrow tile leaves out the times first, for the limits under 75% before the others. Then it leaves out the rest. Zoom it (`Ctrl+]` `z`) to see all of it.
- In a tool's own CLI, ask the tool how full the conversation is: `/context` in Claude Code, `/status` in Codex. The limits come from Omarchy's records there, if it keeps any.
- A tool's own CLI can ask if you trust the folder, although you told Border-line already. Border-line does not answer for you. In Claude Code, No is marked first and closes it, so go to Yes with the arrow before you press Enter.

A stop also ends the commands that the agent began in this turn. Codex can't always end them by itself. Then Border-line starts it again with the same conversation, **and that also ends what it had started in earlier turns, such as a server.** Otherwise a server from an earlier turn goes on. The tile names it, and the leader and `s` end it.

## Answering a question

An answer is typed into the prompt and sent with Enter, so no single key can approve anything.

| Answer | What it does |
|---|---|
| `y` or `yes` | Yes, once |
| `n` or `no` | No |
| `s` | Yes, and the same again for this session without asking. The box says what that covers: for an edit by Claude Code, more edits and new files in that agent's folder, but not deleting or moving. For a command, only what it names. Not every question offers it |
| a number, or your own words | Answers a question that is not about permission |

- A yes only counts when all of the command or change has been on your screen. Scroll with PgDn or the wheel. A no counts without that. An answer in your own words counts when you have had all of the question on your screen, and a number when you have had that choice there too.
- An answer that comes within a moment of the question appearing does not count, because it was probably meant for something else. It stays in the prompt, and Enter alone does not make it count: delete it and type your answer again. Longer text of your own counts once you change it, a moment after Border-line has said so. A no only needs Enter again after a moment. The same goes for what you type while the window is not responding.
- Once you have told an agent to stop, its questions take no yes any more, until its turn has ended. A question that is not about permission is then out of the way: what you type is a message.
- Anything else you write is a message for the agent, and waits until it is done.
- When a question goes away before you press Enter, what you typed as its answer is not sent. Press Enter again to send it as a message.

Border-line has questions of its own, such as whether to put changes into your folder. They open in a box over the tiles.

- Up, Down or a number marks a choice. Enter takes the marked one, and so does a click on it. Esc closes the box. In the questions before the agents start, Esc closes Border-line.
- Where a yes would write, delete or allow something, the first choice is the no. The box for handing work over has no such line: it lists the agents, and Esc closes it.
- A yes that puts changes into your folder, or takes them out again, only counts when all that the box shows has been on your screen, as with a command. The box says how many rows are still to come. PgDn, held down, goes through a long change quickly. Of a very long change it shows the first 3000 rows and a line for each file, and says how many lines are missing and where the files are.
- If a box opens while you are typing a sentence, the sentence chooses nothing, and Enter tells you that the box is open. What was in the prompt before is still there.

## What goes with a copy

When a copy is deleted, Border-line names what would be lost and asks. It doesn't ask about these, because tools make them again. That only holds when git ignores them and the project has no files of its own in them. A `.gitkeep` or `.gitignore` is no such file.

- Folders: `node_modules`, `target`, `dist`, `build`, `out`, `.next`, `.nuxt`, `.svelte-kit`, `.turbo`, `.parcel-cache`, `.venv`, `venv`, `__pycache__`, `.pytest_cache`, `.mypy_cache`, `.ruff_cache`, `.tox`, `.gradle`, `.cache`
- Files: `*.pyc`, `*.o`, `*.class`, `*.tsbuildinfo`, `.DS_Store`, `.eslintcache`

## Files

With `XDG_CONFIG_HOME` or `XDG_DATA_HOME` set, Border-line's own files are there instead of in `~/.config` and `~/.local/share`.

| Where | What |
|---|---|
| `~/.config/borderline/config.toml` | Settings |
| `~/.local/share/borderline/choices.json` | What you chose inside the window: the colors, the tools of the tiles, and the model of each tool that the tool took. It counts before the settings. Delete it to go by the settings again |
| `~/.config/borderline/mcp.json` | The MCP servers all agents share, and where they are on. `borderline mcp` changes it |
| `~/.agents/skills` | The skills all agents share, with a link to each in `~/.claude/skills`, and in `~/.hermes/skills` (or where `HERMES_HOME` says) if Hermes is there |
| `~/.local/share/borderline/skills.json` | Which of those skills Border-line added, and what they were |
| `~/.local/share/borderline/other-skills` | The names of the skills there that Border-line did not add, to tell you about new ones |
| `~/.local/share/borderline/removed-skills` | Skills you removed or replaced. Delete them when you like |
| `~/.local/share/borderline/to-read` | A long skill, while Border-line asks you about it |
| `~/.local/share/borderline/servers` | Where the shared MCP servers run. What is in it, they put there |
| `~/.local/share/borderline/antigravity-servers.json` | What Border-line put into Antigravity's settings |
| `~/.local/share/borderline/antigravity-helper` | What Antigravity remembers of each copy in its built-in view, and an empty `settings.json` for those who have none. `borderline clean` leaves it |
| `~/.local/share/borderline/sessions` | Saved sessions, readable only by you. They hold the last 400 entries of each tile. To forget one, run `borderline clean` for its copies, and then delete its file. `borderline sessions` shows its name. If Border-line can't read a file, `borderline clean` leaves its copies alone until you delete the file. The official tools keep their own records of the same conversations |
| `~/.local/share/borderline/worktrees` | The agents' copies of your projects |
| `~/.local/share/borderline/sessions/ID.lock` | How Border-line notices that a window has the session open. The file stays when the window closes, so finding it says nothing. Don't delete it while Border-line runs. `borderline sessions` shows what is open |
| `~/.local/share/borderline/service.log` | What goes wrong with the background service of the orchestrator's window |
| `~/.local/share/borderline/trusted.json` | Folders you said you trust, and which files that set up the tools you agreed to there |
| Branches `borderline/…` in your repository | One for each copy. If you have a branch called `borderline`, they are `borderline-copy/…` |
| `refs/borderline/base/…` in your repository | Protects the starting point of each copy, and your files as they were before each time you put changes into your folder. `borderline clean` removes it with the copy |
| `refs/borderline/had/…` in your repository | The files of each copy when it was made and whenever its work was handed over or kept. Goes with the copy |
| `refs/borderline/before-keep/…` in your repository | Your files as they were, only while changes are put into your folder or taken out. When that was cut off they stay, until you delete them with `borderline clean` |
