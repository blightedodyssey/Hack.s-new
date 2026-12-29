---
name: plan-with-questions-first
description: Plans a larger change before any file is touched, and asks only the questions whose answers change the plan. Use it when a request is large, or can mean several things.
---

Change no file until the person has said yes to the plan.

1. Read what the request touches: the code, its tests, the README and the project's rules. Never ask what the project itself can answer.
2. Write down for yourself where the request can mean two things. Keep a question only if the two answers lead to different work, or to a loss that can't be undone. Settle the rest yourself.
3. Ask at most three questions, all at once, the most important first. Each one names its choices, says which you would take and why, in two lines at most.
4. Below them, give the plan that follows from your own choices, so that "yes" is enough to begin:
   - what will be different for the person, in one or two sentences
   - the steps, each small enough to check by itself, with the files it changes and how you will know that it works
   - what you settled yourself, one line each
   - what stays as it is, if the person could expect otherwise
5. Say plainly what can lose data or break for others, and the step that prevents it.

Keep all of it under 40 lines. Stop there and wait.
