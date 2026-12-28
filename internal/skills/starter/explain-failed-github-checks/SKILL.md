---
name: explain-failed-github-checks
description: Finds out in one step why the last GitHub check of a branch failed, with the failed step and the lines that matter from its log. Use it instead of listing runs, jobs and logs one by one.
---

Run this from the project's folder:

    bash ~/.agents/skills/explain-failed-github-checks/scripts/explain-checks.sh [branch]

Without a branch it takes the current one. It needs the GitHub command line tool `gh`, signed in by the person, and the network. It only reads.

It prints the newest run of each workflow, the steps that failed, and the lines about the failure. The full log is in the file it names. Open that only when the short output is not enough.

If `gh` is missing or not signed in, say so and stop. Never ask for a token.
