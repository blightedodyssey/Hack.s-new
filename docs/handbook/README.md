# The Border-line handbook

For people who want to use Border-line. You don't need to know how it is built.

> **Border-line is unfinished.** The [documentation](../README.md) says what that means today. Try it on a project that you could lose, and commit your own work first.

## Chapters

1. [The first hour](1-the-first-hour.md): get ready, open a practice project, ask for a first change
2. [Answering questions](2-answering-questions.md): yes, no, and when an agent asks at all
3. [Your folder](3-your-folder.md): the copies, and putting an agent's work into your folder
4. [Taking work out again, and handing it over](4-undo-and-handing-over.md)
5. [Sessions](5-sessions.md): close Border-line and go on later, start a new conversation, switch the view
6. [Skills and MCP servers](6-skills-and-mcp-servers.md): share them between the agents
7. [Limits and costs](7-limits-and-costs.md): what the numbers in a tile mean
8. [When something goes wrong](8-when-something-goes-wrong.md)
9. [Giving out work](9-giving-out-work.md): the orchestrator's window, where one agent leads and others help
10. [Modes](10-modes.md): ways of working with a look of their own

All settings and all keys are in [settings and keys](../settings.md).

## What does this message mean?

The errors, warnings and notes that Border-line writes are explained in two lines: what it means, and what to do.

| Where you see it | Look here |
|---|---|
| At the bottom of the window, in a box, at the top or bottom of a tile, in a notification | [The window](messages-window.md) |
| Between your messages and an agent's answers | [The agents and their tools](messages-agents.md) |
| After `Ctrl+]` `p` or `Ctrl+]` `w`, or in a tile with OpenCode, Pi or Hermes | [Opening and closing tiles](messages-tiles.md) |
| After `Ctrl+]` `k` or `Ctrl+]` `u`, about copies, or when you quit | [The copies and your folder](messages-folder.md) |
| After `Ctrl+]` `x` or `Ctrl+]` `h` | [Taking changes out and handing work over](messages-undo-and-handing-over.md) |
| In a box about the files that set up the tools, such as `.claude/settings.json` | [What a project's own settings do](messages-project-settings.md) |
| After a command such as `borderline status`, or because of the settings file | [The commands and the settings](messages-commands.md) |
| After `borderline skills` or `borderline mcp` | [Skills and MCP servers](messages-sharing.md) |
| In a Showdown, after `Ctrl+]` `j` | [The Showdown](messages-showdown.md) |
| In the orchestrator's window, about threads and helpers | [The window](messages-window.md#in-the-window-of-an-agent-that-leads) |
| After `Ctrl+]` `j`, or while a mode is on | [Modes](messages-modes.md) |
| While a plan is grilled | [Grill](messages-grill.md) |
| While the mode Detective is on | [Detective](messages-detective.md) |
| While the mode Blueprint is on | [Blueprint](messages-blueprint.md) |

To find one, search these pages for a few words from the middle of the message. Names, numbers and reasons that change are written as `…`.

A tool can also send an error of its own. Border-line passes on its words, and only the text around them is explained here.

## How this was tried

The steps were tried with stand-ins: small programs that behave like the three tools, but answer with fixed sentences. The pictures were made that way too, with `tools/shot/handbook.sh`. In the orchestrator's window, the stand-in for the agent that leads is told which threads to give out. Real agents answer in their own words, and their questions can look a little different. Where something was never tried with the real tool, the handbook says so.
