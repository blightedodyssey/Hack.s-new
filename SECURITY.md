# Reporting a security fault

**Please report it in private, and not in an issue, a pull request or a discussion.** Everybody can read those.

1. Open [Report a vulnerability](https://github.com/blightedodyssey/Hack.s-new/security/advisories/new). You need a GitHub account for it. The same form is behind the button "Report a vulnerability" on the security page of this repository.
2. Write down what you found, as described below, and send it. Only you and the people who look after this repository can read it there.

If GitHub shows you no such form, open an issue that only says that you have something to report in private. Leave out what it is about.

## What helps

- What `borderline version` says, and the versions of git and of the tool in the tile.
- The steps, as few as possible, and what happened. A harmless sign is enough to show it, such as an empty file that should not be there.
- What you think should have happened.

Leave out keys, sign-ins and other people's data. Don't attach a saved session: it holds your conversations. Try things only on your own computer, with your own accounts.

## What counts

Border-line starts agents that can change files and run commands. Its [rules](docs/architecture.md#rules-to-keep) say what has to hold then. Whatever breaks one of them is a fault, for example when

- something runs or changes without the question that should come first
- a question leaves out what a yes would do, or an answer counts for something else
- work is gone, and nobody asked
- a key, a sign-in or a conversation gets to a place where it doesn't belong
- text from a project, a web page or an agent controls the terminal, or gets typed into a tool

If you are not sure, report it in private all the same.

Claude Code, Codex and Antigravity belong to Anthropic, OpenAI and Google. Report a fault in one of those tools to its maker. If Border-line makes it worse or hides it, report it here too.

## Which version

Only the newest release gets corrections. They go into `main` first and come out with the next release. Older releases stay as they are. The note at the top of the [documentation](docs/README.md) says how far Border-line is: it is unfinished, and not safe for real work yet.

## What you can expect

This is a personal project. Nobody can promise how soon you get an answer, and there is no money for reports. You get the answer in the report itself. Please give it time to be corrected before you write about it in public.
