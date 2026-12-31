# Messages: HTML anything

What Border-line says when an agent makes a page for your browser. `Ctrl+]` `j` starts one, or shows how far it is. How it works: [chapter 10](10-modes.md#html-anything).

In each message, `…` stands for a name, a number or a reason that changes.

- [Starting a page](#starting-a-page)
- [While it is made](#while-it-is-made)
- [The page is ready](#the-page-is-ready)
- [What doesn't fit the source](#what-doesnt-fit-the-source)
- [What the page needs from outside](#what-the-page-needs-from-outside)
- [Keys and passwords](#keys-and-passwords)
- [Into the project](#into-the-project)
- [My pages](#my-pages)

## Starting a page

**`Turns code, a plan, notes or a change into one page to look at and click through in your browser. It works offline.`**

- *Means:* What HTML anything is, in the list of modes.
- *Do:* Choose it to make a page.

**`What should become a page?`**\
**`A file or a folder`**\
**`You type its name.`**\
**`A text`**\
**`You type or paste it.`**\
**`The conversation with …`**\
**`What … changed`**\
**`Those that were made before.`**

- *Means:* The prompt was empty, so the mode asks what the page is about. A conversation or a change is only there if a tile has one.
- *Do:* Choose one.

**`Which file or folder?`**\
**`Its name from the top of the project, such as docs/plan.md.`**\
**`What should be on the page?`**\
**`Your notes, or what the page should explain.`**

- *Means:* The source of the page. You can write a wish with it, such as `a map of docs/plan.md`. If no file or folder of the project is named, your words are the source.
- *Do:* Type it, then Enter.

**`Border-line could not look at it: …`**\
**`There is nothing new in its copy.`**

- *Means:* The change of that agent can't become a page: it can't be read, or it is in your folder already.
- *Do:* Choose another source.

**`No tool here has a built-in view, so none can make a page.`**

- *Means:* Border-line never types into a tool's own CLI, so it can't give the job to one.
- *Do:* Use Claude Code, Codex or Antigravity in their built-in view.

**`This needs a git project, because the page is made in a copy of its own: …`**\
**`A page is made in a copy of its own, so that your project isn't changed.`**

- *Means:* The agent works in a copy, and copies need git. The second one is in its tile when the copy could not be made.
- *Do:* Run `git init` and commit, or open a git project.

**`Make a page?`**\
**`Made by: …`**\
**`What was said about it: …`**\
**`The agent that leads said about it: …`**\
**`The agent that leads wrote this for the page:`**\
**`One file. It loads nothing, and nothing on it can be sent anywhere.`**\
**`Each part says where it comes from. What was guessed says so.`**\
**`Your project isn't changed. The page goes into it only if you put it there.`**\
**`Make the page`**

- *Means:* The last look before an agent starts: what the page is made from, its form and who makes it. A long text is cut, and the agent is told so.
- *Do:* Choose Make the page. Not now changes nothing.

**`Rather this form: …`**\
**`Which form?`**\
**`How the parts belong together. Click one to look inside.`**\
**`Step by step through what happens.`**\
**`A plan or notes, sorted, with ticks and filters.`**\
**`Before and after`**\
**`A change that you can flip.`**\
**`Something to play with`**\
**`Move a value, see what happens.`**

- *Means:* The five forms: map, walk, board, before and after, something to play with. Two that fit the source are suggested. A form that you name in your words goes first.
- *Do:* Pick one. A page can get another form later too.

**`Another agent or model`**\
**`Who should make the page?`**

- *Means:* All agents with a built-in view, each with its own default and the models that its tiles have named.
- *Do:* Pick one. Then the box from before is back.

**`The page needs room for one more tile. Close one first.`**

- *Means:* There is room for six tiles, and the agent gets one of its own.
- *Do:* Close or put aside a tile with `Ctrl+]` `w`.

## While it is made

**`The page is being made`**\
**`… makes it, from ….`**\
**`Blocks go in on this side.`**\
**`See how far the page is`**

- *Means:* The agent works on it.
- *Do:* Nothing. You can use the other tiles.

**`It has a question for you, in its tile.`**

- *Means:* The agent asks something, such as whether it may run a command.
- *Do:* Answer it in its tile, as always.

**`It has stopped, and goes on when you say so.`**

- *Means:* You stopped it, paused the mode, or closed the window.
- *Do:* Choose Let it go on.

**`Border-line looked at the page and gave it back: …`**

- *Means:* Something on the page doesn't fit its source, or the file can't be used. The agent has one try to put it right.
- *Do:* Nothing.

**`… makes the page, and that only works in its built-in view.`**

- *Means:* In the tool's own CLI, Border-line could not see when the page is done.
- *Do:* Keep the page or throw it away first.

**`The page could not be made`**\
**`There is no page yet`**\
**`This one came out flat.`**\
**`… could not make it:`**\
**`You can also write to it in its tile.`**\
**`Let it try again`**

- *Means:* The agent has stopped, and there is nothing to show. The reason stands below.
- *Do:* Let it try again, or tell it in its tile what is missing.

**`Its agent has stopped.`**\
**`Its copy is gone.`**\
**`There is no file … at the top of the folder.`**\
**`… is no plain file.`**\
**`It is larger than 5 MB.`**\
**`The file is empty.`**\
**`The file is no HTML page.`**\
**`There is nothing to read on the page.`**\
**`it can't be read as a page`**

- *Means:* Why there is nothing to show.
- *Do:* Let it try again. For a page that got too large, ask for a smaller part.

**`Its agent is gone. End the mode and make a new page.`**\
**`The page could not be put into the agent's copy: …`**

- *Means:* What you want changed can't get to the agent, because its tile or its copy is not there any more.
- *Do:* The page is in your pages. `Ctrl+]` `j`, End HTML anything, then make it again from My pages.

## The page is ready

**`The page is ready`**\
**`The light is on. Have a look.`**\
**`Open, change or keep the page`**\
**`Open it? …`**\
**`…, made from …, …`**\
**`today at …`**\
**`the conversation with …`**\
**`your notes`**\
**`what the agent that leads wrote`**

- *Means:* The page is done, and is among your pages already. The line under it says the form, the source and the time.
- *Do:* Open it. Nothing opens by itself.

**`Open it in your browser`**\
**`The page opens in your browser.`**

- *Means:* Your default browser gets the file.
- *Do:* If no window comes to the front, look for a new tab.

**`The browser did not open`**\
**`The page is here. Open this file yourself:`**

- *Means:* `xdg-open` is missing, or it found no browser. The page is fine.
- *Do:* Open the file that the box names. A browser from a snap may not be allowed to read hidden folders. Then put the page into the project, or copy it.

**`Say what should be different`**\
**`What should be different?`**\
**`One sentence is enough.`**\
**`Make it in another form`**

- *Means:* The same agent changes the page. The version that you have now stays.
- *Do:* Write one sentence, or pick a form.

**`The page is as it was.`**

- *Means:* The agent is done, and has changed nothing on the page.
- *Do:* Read in its tile why, and say it in other words.

**`The last try can't be shown, so this is the version before it:`**

- *Means:* The newest change went wrong. Nothing is lost.
- *Do:* Read the reason, and ask again if you like.

**`This is version …. … more are there.`**\
**`This is version …. One more is there.`**\
**`Go back to another version`**\
**`Which version?`**\
**`Keep this one`**

- *Means:* Border-line keeps the last five versions of a page. The next change begins with the one that you go back to.
- *Do:* Pick one, or keep this one.

**`This could not be saved: …`**

- *Means:* The disk is full, or Border-line's folder can't be written. You still have the version from before.
- *Do:* Put the reason right, and try again.

**`Keep it in my pages`**\
**`That ends the mode. Only you can read it there.`**\
**`It is in your pages. … … and HTML anything show them.`**

- *Means:* The page stays in Border-line's own folder, and your project isn't touched.
- *Do:* Find it again with `Ctrl+]` `j`, HTML anything, My pages.

**`Throw it away`**\
**`Throw the page away?`**\
**`All its versions go. This can't be undone.`**\
**`No, leave it`**\
**`The page is gone.`**

- *Means:* The page and all its versions are deleted. One that you have put into a project stays there.
- *Do:* Only say yes if you don't need it.

**`That did not work: …`**

- *Means:* The page could not be deleted.
- *Do:* The reason says what is in the way.

**`the page is being worked on in another window`**

- *Means:* Another window has the mode on with this page, so it can't be thrown away here.
- *Do:* Keep it or throw it away in that window.

## What doesn't fit the source

**`This doesn't fit the source. It is marked on the page too:`**\
**`Border-line checked it: … that doesn't fit its source`**\
**`Border-line checked it: … that don't fit its source`**

- *Means:* Border-line has compared the files, the lines and the quotes that the page names with your project. These are not right, also after a second try. Whether a sentence is true, Border-line can't tell.
- *Do:* Don't rely on these parts. Say what should be different, or look into the source.

**`A quote from the notes isn't in them: ….`**\
**`The quote from … is not what is there.`**\
**`The quote from … is empty.`**

- *Means:* The page shows words or code as a quote that the source doesn't have like that.
- *Do:* Trust the source.

**`There is no file ….`**\
**`… is no file and no line of one.`**\
**`… has … lines, so there is no ….`**\
**`A part has an empty source.`**\
**`A part says that it comes from notes, and there were none.`**

- *Means:* The page names a place that doesn't exist.
- *Do:* Take what stands there as a guess.

**`The part … doesn't say where it comes from.`**\
**`No part of the page says where it comes from.`**\
**`The page has no title.`**

- *Means:* The agent left out what every page needs.
- *Do:* Ask for it, if it matters to you.

**`… names …, and nothing on the page has that id.`**

- *Means:* A button on the page does nothing.
- *Do:* Ask the agent to put it right.

**`The page names more than Border-line can check, so the rest of it is not checked.`**

- *Means:* The page has very many sources, or very large ones. Checking all would take too long.
- *Do:* Trust none of its sources without a look, or ask for a smaller page.

## What the page needs from outside

**`The page loads …. Everything has to be in the one file.`**\
**`The page has another page in it (…). …`**

- *Means:* The page wanted something from the internet or from another file. It would not get it, so the page goes back to the agent.
- *Do:* Nothing. If the second try has it too, there is no page.

**`The page has a script of its own, which does not run. Use the attributes for what moves.`**\
**`… on <…> does nothing. Use the attributes for what moves.`**

- *Means:* No script that an agent wrote runs on a page. Buttons, steps, filters and sliders are Border-line's own.
- *Do:* If something on the page doesn't react, ask for it once more.

## Keys and passwords

**`Be careful whom you send this page to:`**\
**`Row … of the page has what looks like ….`**\
**`a private key`**\
**`a key for GitHub`**\
**`a key for AWS`**\
**`a key for Google`**\
**`a key for Slack`**\
**`a key for a model`**\
**`a signed token`**\
**`an address with a password`**\
**`a password or key`**

- *Means:* The page shows something that looks like a secret, most likely because the source has it. The page itself can't send it anywhere, but you could send the page.
- *Do:* Look at it before you give the page to somebody. Say that it should go, or throw the page away with all its versions.

## Into the project

**`Put it into the project`**\
**`In the box that puts work into your folder, with undo as always.`**\
**`Which name in the project?`**\
**`From the top of the project. Folders that aren't there are made.`**\
**`Such as docs/map.html`**

- *Means:* The page becomes one file of your project. The usual box shows it before your yes.
- *Do:* Type a name, then Enter.

**`The name has to end in .html and stay in the project.`**\
**`Not into a hidden folder, please.`**\
**`… is in your project already`**\
**`The page could not be put there: …`**

- *Means:* Nothing was written.
- *Do:* Take another name.

**`Its copy is gone, so the page can't go through the usual box. It is still in your pages.`**

- *Means:* The usual box takes work from an agent's copy, and this one was closed for good.
- *Do:* Open the page, and save it from the browser into your project.

**`The page goes into your folder from its own box: … ….`**

- *Means:* You pressed `Ctrl+]` `k` in the tile of the agent that makes a page. The page needs a name first.
- *Do:* `Ctrl+]` `j`, then Open, change or keep the page.

## My pages

**`My pages`**\
**`Looking at your pages…`**\
**`Every window here was once a pile of words.`**\
**`There is none yet.`**\
**`A page without a title`**

- *Means:* All pages that were made on this computer, the newest first, of all projects.
- *Do:* Choose one to open it, make it again or throw it away.

**`Out of date. …`**\
**`out of date`**\
**`It is out of date. These have changed since: …`**

- *Means:* Files that the page is made from are different now, or gone.
- *Do:* Make it again if you need the new state.

**`Make it again`**\
**`With the files as they are now. This one stays.`**

- *Means:* The start box opens with the same source and form.
- *Do:* Say yes there. If another page is being made in this window, this choice is not there.

**`It was made in another project: …`**

- *Means:* It can be opened here, but not made again.
- *Do:* Open Border-line in that project for that.

**`the page is not there any more`**\
**`what is known about the page is damaged`**\
**`what was saved about the page is damaged`**

- *Means:* A page that was being made can't be gone on with: it was thrown away in another window, or its file is broken.
- *Do:* Make a new one.
