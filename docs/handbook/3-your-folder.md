# 3. Your folder

## Each agent has a copy

In a git project, Border-line makes a copy of the project for each agent. So two agents can't overwrite each other, and your own files stay as they are until you say otherwise.

- A copy starts with your files as they are right now, also with edits that you have not committed.
- Files that git ignores are **not** in it, such as `.env` or installed packages. An agent may have to install packages again in its copy.
- Submodules, and other git projects inside yours, are empty in it, or not there at all.
- The copies are in `~/.local/share/borderline/worktrees`. You can look at them with any program.

When an agent has changed something, its tile says so:

```
1 file not in your folder yet · Ctrl+] k
```

A narrow tile, or one that shows a tool's own CLI, says `1 file in its copy · Ctrl+] k` instead.

## When an agent changes what sets up a tool

An agent can write a file that makes a tool run something, such as `.claude/settings.json`. Then Border-line shows what the file does, before your next message goes to that agent and also when you open the session again. Read it. With `Not now` your message comes back into the prompt, and nothing runs. [What a project's own settings do](messages-project-settings.md) explains each line.

## Put an agent's work into your folder

1. **Commit your own work first.** Then you can always see what came from the agent, and go back.
2. Go to the agent's tile and wait until it is done. While it works, Border-line says `… is still working.`
3. Press `Ctrl+]` `k`. The box lists the files (`M` changed, `A` new, `D` deleted) and shows the changes.
4. Scroll through all of it with PgDn, and read the list of files too. If there is something you did not ask for, choose `Not now` and ask the agent about it.
5. Press `2`, then Enter. If some of the files can make a tool run something, there are two such lines: `2` leaves these files out, and `3` puts them there too. Read what the box says about them first. If they name a script that was in your folder already, you are asked about that script too, because the box has not shown what is in it.

![The box with the change, Not now, and Put 1 file there](pictures/keep.svg)

The changes are now in your folder as edits that are not committed. Look at them there, run your tests, and commit when you are content. To take them out again, see [chapter 4](4-undo-and-handing-over.md).

If the agent goes on working, the tile counts only what is new since then.

**New files that git ignores stay in the copy.** Border-line names them. If you need one, copy it over yourself.

## When changes don't fit

If the same place changed in your folder and in the copy, **nothing** is written, not even the files that would fit. The tile says which file it is and where the agent's version is:

![Nothing was written, because notes.txt also changed in your folder too](pictures/clash.svg)

There are three ways to go on:

- **You put another agent's work there before:** let that agent put both together. In the tile that says `Nothing was written`, press `Ctrl+]` `h` and choose the agent whose work you kept. Then write `put both together`. When it is done, go to its tile and press `Ctrl+]` `k`. Then give the first agent a fresh copy with `Ctrl+]` `u`, because its work is in your folder now.
- **You changed the file yourself:** open the file in the copy that the tile names, and put the two together by hand.
- **You want to start clean:** press `Ctrl+]` `u` for a fresh copy and ask the agent again. This deletes the work in its copy, so open the file named in the tile first if you want to save a part of it.

## Give an agent your newest files

An agent does not see what you changed after its copy was made, nor what you kept from another agent. `Ctrl+]` `u` makes its copy again from your folder as it is now. The conversation stays.

If its copy still holds work, Border-line counts it and asks:

```
This would be deleted for good: 1 changed file.
```

`Leave it` is marked. Close the box and press `Ctrl+]` `k` if you want that work first.

## Without copies

git makes copies only of a project that has a commit. When yours has none, Border-line asks if it should make an empty one. Before you say yes, it shows what the copies would get. [The first commit](messages-folder.md#the-first-commit) explains that box.

There are no copies when the folder is not a git project, when you answer that question with `Not now`, or when your whole home folder is one git project. There are none either when the project's own git settings name a filter program, git-lfs aside. The tile names the setting: move it to your own `~/.gitconfig`, where it works, and press Enter in the tile again. Then at most one agent works in your folder itself, and the others wait:

![Without git there are no copies: Codex waits because Claude Code already works in the folder, Antigravity because it needs a copy](pictures/held.svg)

- Best is a git project with a first commit: `git init`, `git add .` and `git commit -m 'First commit'` in that folder. Then go to each waiting tile and press Enter: that agent gets a copy. The first agent stays in your folder until you quit and start `borderline` again.
- Or, for another agent than Antigravity, press Enter anyway and choose to start it in your folder. Then both change the same files, and you have to keep an eye on that.

There are two more ways to work without copies:

- `borderline claude` (or `codex`) opens one agent alone, directly in your folder.
- `worktrees = false` in the [settings](../settings.md) lets agents work in your folder. Antigravity's built-in view still gets a copy, because Border-line can't make it ask before it writes. In a folder without git it does not start.

When an agent works directly in your folder, its changes are there at once. `Ctrl+]` `k`, `x` and `u` don't apply, and Border-line says so. Use git to look at the changes and to take them back.

## What happens to the copies when you quit

- A copy without new work is deleted.
- A copy with work stays, and Border-line prints where it is. `borderline resume` opens it again.
- `borderline clean` goes through the copies of all sessions that are not open, also of one that you want to resume. It lists the files in each and asks before it deletes one. `y` deletes that work for good. Anything else leaves it alone.

Folders that tools can make again, such as `node_modules`, `build` or `dist`, don't count as work when git ignores them. Don't let an agent keep anything there that you need.

## Before you push

For the copies, Border-line stores your files as they are, also new ones you have not committed, in branches called `borderline/…`. Pushing your own branch does not send them. `git push --all` and `git push --mirror` do. So push single branches by name while Border-line's branches are there, and don't ask an agent to push from its copy.

**Every message about this is explained in** [the copies and your folder](messages-folder.md).

**Next:** [taking work out again, and handing it over](4-undo-and-handing-over.md)
