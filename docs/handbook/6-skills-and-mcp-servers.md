# 6. Skills and MCP servers

Both give the agents something extra, and both you add once for all.

- A **skill** is a short text with steps, and often a script. It costs little.
- An **MCP server** is a program that offers more tools, such as a browser. Use one for what no command can do.

If you are not sure, begin with skills. [Sharing skills and tools](../sharing.md) has numbers and details.

## Begin with the five starter skills

```
borderline skills starter
```

They run a project's tests and show only what failed, find out why a GitHub check failed, help an agent to write more skills, hand work to another agent, and make a plan with questions first. Border-line shows all of each one and asks. `y` shares it, anything else leaves it out.

New sessions of every agent see a skill from then on. In a window that is open, restart the tile with `Ctrl+]` `r`.

## Add, list, remove

| Command | What it does |
|---|---|
| `borderline skills` | Lists the shared skills, and who sees them |
| `borderline skills add FOLDER` | Shares one. The folder needs a `SKILL.md` |
| `borderline skills remove NAME` | Takes one out. It is kept in `~/.local/share/borderline/removed-skills` |

A `SKILL.md` begins like this:

```
---
name: tidy-notes
description: Sort the notes by date. Use it when notes are out of order.
---

1. Read notes.txt.
2. Sort the lines by date.
```

**Before you say `y`, read all of it.** Share only what you understand. A long skill is not shown in the terminal. Border-line names a file in which you can read it.

Border-line leaves some things out of a skill, or does not share it at all, and says why. All the reasons are [explained here](messages-sharing.md#why-a-skill-cant-be-shared).

## A shared skill has changed, or a new one is there

If a shared skill is not what you added any more, or a new one is in `~/.agents/skills` that Border-line did not add, it asks before any agent starts:

![Start the agents anyway? The shared skill was changed](pictures/changed.svg)

- **You changed it yourself:** choose `Yes, start them`. Confirm the change with the command that Border-line names, or it asks again the next time.
- **You did not:** choose `No, close` and take it out with `borderline skills remove NAME`.
- **There is a new one that Border-line did not add:** another program or an agent put it there, and all agents would follow it. Choose `No, close` and read the `SKILL.md` in its folder. If you don't know it, delete that folder yourself, because `borderline skills remove` does not work for it. If you know it, say yes. You are not asked about it again.

## Share an MCP server

**A server runs as you, and nothing holds it back.** Add only what you trust, and name an exact version.

Go to the project's folder. For a program:

```
borderline mcp add playwright -- npx -y @playwright/mcp@1.2.3 --headless
```

Put the version you want in place of `1.2.3`. For a server with an address:

```
borderline mcp add docs https://docs.example/mcp
```

Border-line shows what would run and asks. The server is then on **in this project** and off elsewhere. Tiles that start from now on have it, so restart open ones with `Ctrl+]` `r`.

| Command | What it does |
|---|---|
| `borderline mcp` | Lists the servers, and where each is on |
| `borderline mcp on NAME`, `borderline mcp off NAME` | In this project |
| `borderline mcp remove NAME` | Takes it out of the list |
| `borderline mcp login NAME` | Signs Codex in to a server with an address. For Claude Code and Antigravity it says how: type `/mcp` in the tool's own CLI |

`add`, `on` and `off` also take `--everywhere`.

## When a server needs a key

Never write a key into the command. Border-line refuses what looks like one. Set it as a variable in your shell, and give Border-line only its name:

```
borderline mcp add notes --pass NOTES_KEY -- notes-server
```

For a server with an address it is `--bearer NAME`. If the variable is not set when you open Border-line, the server is left out, and the tile says so.

## What each agent does with it

- **Claude Code and Codex** ask before each use of a server's tools, unless you answered `s` for that tool. In auto, the provider's own reviewer decides. Codex reads the documents that a server offers without a question.
- **Antigravity** gets only servers that are on everywhere. They go into Antigravity's own settings file, so Border-line shows the change and asks. If you said no and want to be asked again: `borderline mcp update`. This was not tried with the real Antigravity.
- A server that wants you to fill in a form or open an address: see [the agents and their tools](messages-agents.md#mcp-servers-seen-from-a-tile).

**Every message about this is explained in** [skills and MCP servers](messages-sharing.md).

**Next:** [limits and costs](7-limits-and-costs.md)
