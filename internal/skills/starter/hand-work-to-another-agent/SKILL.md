---
name: hand-work-to-another-agent
description: Writes a short note about unfinished work so that another agent can go on without this conversation. Use it when the person wants to switch agents, or the conversation gets full.
---

The next agent sees the project's files and your note, and nothing else.

1. Run `git status --short` and the tests, so that the note says what is true now and not what you remember.
2. Write the note as `HANDOVER.md` in the project's folder, unless the person names another place. If there is one already that you did not write for this work, leave it and take `HANDOVER-2.md`. At most 40 lines, in this order:
   - **Goal:** what the person asked for, in their own words, with every limit they set.
   - **State:** what works, what doesn't, and the exact command that shows it with its result.
   - **Next step:** the one thing to do first, with file and function.
   - **Decided:** each decision with its reason, and who made it: the person or you.
   - **Tried and dropped:** what did not work and why, so that nobody tries it again.
   - **Still open:** what only the person can answer.
3. Leave out what the files show anyway, the story of how you got there, and praise.
4. Mark what you did not check with "not checked".
5. Never write a password, key or token into it, nor where one is kept.
6. Commit nothing for this. Tell the person the file's name, and that they can delete it when the work is taken over. In Border-line each agent works in a copy of its own, so tell them too that `Ctrl+]` `h` hands your work with this note to another one.
