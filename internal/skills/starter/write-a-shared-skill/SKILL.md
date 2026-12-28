---
name: write-a-shared-skill
description: Turns steps that keep coming back into one skill with a script that Claude Code, Codex and Antigravity can all use. Use it when the person asks for a shared skill, or to save tool calls or context.
---

Make a folder with this in the project, not in the agents' own folders:

    <name>/SKILL.md
    <name>/scripts/<script>.sh

1. The name says what it does and when, in small letters and dashes: `explain-failed-github-checks`, not `gh-helper`. Codex sees only the names until it opens a skill.
2. The description is one or two sentences: what it does, and when to use it. It goes into every session, so keep it short.
3. Put the steps into one script when they are always the same. One call instead of five is where the saving comes from. For a single short command, a skill costs more than it saves.
4. The script prints only what the next step needs, at most about 40 lines. Everything else goes to a file made with `mktemp`, and the script prints its name.
5. Exit with a code other than 0 on failure, and print one line that says what is missing. Never print or ask for a password or token. Use a command line tool the person signed in to.
6. In SKILL.md write the call with its full path, `bash ~/.agents/skills/<name>/scripts/<script>.sh`, what it prints, and when to stop. Under 30 lines.
7. Leave out `allowed-tools`, `hooks`, commands that run when the skill is loaded, and files named with an @ before them. They are not shared, or stop the skill from being added.

Run the script once and show the person its output. Then ask them to run `borderline skills add <folder>` themselves. They see all of it before it is shared.
