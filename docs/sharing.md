# Sharing skills and tools

All three agents can use the same skills and the same MCP servers. You add each once.

**Skill first, MCP server second.** A skill is a short text and usually a script. An MCP server is a program that offers an agent more tools. Where a command line tool can do the job, a skill with a script needs fewer calls and far less context. Use an MCP server for what no command line tool does, such as using a browser.

## What it costs

Measured on 27 December 2026 with Claude Code 2.1.358 and Codex 0.180.0 (GPT-5.5), without an account. The sizes are the real ones. The count is by OpenAI's table, so for Claude Code it is only a yardstick.

At the start of a session, on top of the tool's own text:

| | Claude Code | Codex |
|---|---|---|
| The tool's own text | 19,494 | 7,727 |
| 10 skills | +331 | +248 |
| 4 MCP servers with more than 80 tools | +2,865 | +468 |
| The same servers, if the tool loaded everything at once | +29,163 | not possible any more |

Both tools now load only the names of MCP tools and fetch the rest when they need it. So a server that is on but not used costs little. Using it is what costs.

For two tasks:

| | Calls | Tokens |
|---|---|---|
| Why did the last GitHub check fail? With the starter skill | 2 | 332 |
| The same with GitHub's MCP server, the usual way | 4 | 13,240 |
| The same, with the best possible options | 3 | 5,401 |
| Which test fails? With the starter skill | 2 | 300 |
| The same with `go test` | 1 | 892 |
| The same with `go test -v` | 1 | 22,721 |

These are the sizes of what the tools really answered to calls that were chosen beforehand. How often an agent picks the short way by itself was not measured.

Four MCP servers take 289 MB of memory with one agent and 615 MB with three, before any browser opens. One shared service for all would save about 330 MB of that, and no context.

**When a skill does not pay off:** for one short command, such as `git diff`. Claude Code runs many of those without a question, but asks before each run of a script.

## Skills

```
borderline skills                list them
borderline skills starter        add the three that come with Border-line
borderline skills add FOLDER     share one
borderline skills remove NAME    take one out again
```

The starter skills run a project's tests and show only the failures, find out why a GitHub check failed, and teach an agent to write more such skills. You are asked about each.

- A skill is a folder with a `SKILL.md`: a name and a description at the top, then the steps. Before it is shared, you see all of it. If it is long, all of it is in a file that Border-line names until you answer. What is not text can't be shown, so Border-line names it.
- The name matters most. Codex sees only the names until it opens a skill, so `run-tests-and-show-failures` works and `test-helper` doesn't. Claude Code and Antigravity see the description too.
- Anything that would let an agent skip a question is left out, such as `allowed-tools` and `hooks`. Refused is a skill that makes Claude Code run commands while it loads, or read files outside the project. Border-line knows the ways to write that which tests with the real tool found.
- A script may do no more than any other command. Claude Code asks before it runs one. Codex runs it in its sandbox and asks when it needs more. If you say yes for the whole session to the script that runs tests, the agent can run anything it writes into a test.
- They go to `~/.agents/skills`. Codex and Antigravity look there, and so do Pi and OpenCode. Claude Code and Hermes get a link. A skill with the same name that Border-line did not add stays as it is, with one exception: when Claude Code has one of its own, and you share that one or have shared the name already, the link takes its place. Border-line tells you before you say yes. That way all agents have the same one.
- If a shared skill is changed later, also by an agent, or something else takes the place of a link to it, Border-line says so when you open a window, and asks before any agent starts. It doesn't look again while the window is open.
- Pi, OpenCode and Hermes have no tiles yet, but they get the shared skills when you start them yourself. Hermes only does if it was on this computer when you shared the skill. If not, share it once more. When Hermes has one of its own with that name, that one stays, unless you share just that one.
- Hermes changes skills by itself when it learns something. Through the link, that changes the shared one for all agents, and Border-line asks about it at the next start, as about any other change.
- A skill you remove or replace is kept. It goes to `~/.local/share/borderline/removed-skills`.

They are there for the agents outside of Border-line too.

## MCP servers

```
borderline mcp                                   list them
borderline mcp add NAME -- COMMAND ...           share a program, in this project
borderline mcp add NAME https://...              share one with an address
borderline mcp on NAME                           in this project; mcp off is the opposite
borderline mcp remove NAME
borderline mcp login NAME                        sign in, for one with an address
borderline mcp update                            be asked again about Antigravity's settings
```

For example, in the project's folder:

```
borderline mcp add playwright -- npx -y @playwright/mcp@1.2.3 --headless
```

Use the version you want. Without one, `npx` may fetch another each time.

- A server is on in the project where you add it, and off elsewhere. `add`, `on` and `off` take `--everywhere`. A git project inside another folder counts as a project of its own. After a change, restart a tile with `Ctrl+]` `r`.
- Claude Code and Codex ask before each use of a server's tools, also when the server says that a tool only reads. In auto, the provider's own reviewer decides.
- A server can also offer documents to read. Claude Code asks before it reads one, also in auto. **Codex reads them without a question**, and has no setting to change that. Such a request can carry text from your project to the server.
- **A server runs as you, outside of any sandbox, from the moment a tile starts.** Only add what you trust.
- It runs in a folder of its own, `~/.local/share/borderline/servers`, and not in your project. Otherwise an agent could put a file into the project that the server's command picks up. So Border-line writes places in the command out in full: what begins with `./` or `../`, and the names of files that are there, but not for `docker run` and `podman run`, where such a name can mean one in the container. There, write `./` before it. You see the result before you say yes. If a server needs to know your project, give it the folder.
- What a server runs from a project, an agent that works there can change, and the change runs as you. When you add a server or turn it on, Border-line names the places in its command and settings that lie in this project, or in another one with git, also when a link leads there. It leaves out the folders of nvm, pyenv and the like, which use git too. It can't see what a program loads by itself.
- Border-line believes its own list, `~/.config/borderline/mcp.json`. What is written there by hand starts without a question.
- Keys never go into the list. Set them in your shell and name the variable: `--pass GITHUB_TOKEN` for a program, `--bearer DOCS_KEY` for an address. If it isn't set, the server is left out and Border-line says so. For settings that are not secret there is `--env NAME=value`.
- Border-line refuses what looks like a key in a command, a setting or an address. It can't recognize every key. If it takes something harmless for one, put the command into a small script and share that.
- Claude Code and Codex get the servers as options when their tile starts. Their own settings stay as they are, and servers you set up there still work. A shared one can't have the name of one of those. If you add one there later with the same name, Codex may not start until one of the two has another name.
- When a server doesn't start or needs a sign-in, the built-in view says so once and what to do, and the agent goes on without it.
- Outside of Border-line, Claude Code and Codex don't have the shared servers.

**Antigravity** takes MCP servers only from its own settings file, `~/.gemini/config/mcp_config.json`. So it gets those that are on everywhere, after you have seen the change and said yes. The old file is kept beside it. If you say no, `borderline mcp` goes on telling you that the file differs. One that needs a key is left out, because the key would have to be written into that file. Whether Antigravity asks before it uses a server is up to its own settings. Sharing with Antigravity follows Google's documentation, but was not tried with the real tool yet.

`borderline mcp login` starts Codex's own command for the sign-in. For Claude Code and Antigravity, open their own CLI in a tile and type `/mcp`.

## Pi, Hermes and OpenCode

Border-line has no tiles for these three yet, so the shared MCP servers don't reach them today. What a tile needs for it is ready in `internal/mcp`, and was tried with Pi 1.12.0, Hermes 1.1.2 and OpenCode 2.6.7 on 28 December 2026.

None of the three asks before it uses a server unless it is told to. So each is told to:

| | How it gets the servers | Who asks | Where nobody can answer |
|---|---|---|---|
| Pi | A small extension for one start, `pi-shared-servers.js`. Nothing goes into its settings | The extension, because Pi has no questions of its own | It says no |
| OpenCode | A variable for one start. Nothing goes into its settings | OpenCode, by a rule for each server | It says no |
| Hermes | Its own settings file, `~/.hermes/config.yaml`, after you have seen the change and said yes | Hermes, because the entry says `trust: untrusted` | It says no |

- What a server offers to read is asked for too in Pi and OpenCode, also the list of it, and turned off in Hermes, which would read it without a question.
- OpenCode also takes settings from the project and every folder above it, and those could allow everything. So where there is an `opencode.json`, or an `.opencode` with agents, plugins, commands or tools, it does not get the shared servers, and Border-line says why. Your own settings in `~/.config/opencode` are fine. Settings that somebody writes into a project later don't count until OpenCode is started again.
- **A server can offer skills too, and OpenCode asks such a server for one before it asks you.** The name it asks for can carry text from your project. OpenCode has no setting to change that. Few servers offer skills.
- Agents that you defined in your own OpenCode settings keep their own rules: one that allows everything uses the shared servers without a question. OpenCode's `--auto` says yes to every question.
- Pi starts nothing from a project before you trust it. In a project that you trust, its `.pi/mcp.json` can put another server in the place of a shared one with the same name.
- Hermes offers to remember a yes for good, and asks nothing any more with `--yolo` or `approvals.mode: off`. Those are your choices there, and Border-line sets none of them.
- In Pi, questions come one after the other, with No first. An input that is too long for the screen is cut, and the answer then says that you don't see all of it.
- Pi asks for its own three tools that list and read what servers offer for your own servers too, while a shared one is on.
- Hermes gets only the servers that are on everywhere. The names of keys go into its file, but no key does.
