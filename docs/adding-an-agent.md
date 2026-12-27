# Adding an agent

## Its own CLI only

This is enough for any tool that runs in a terminal.

1. Add an entry to `All` in `internal/agents/agents.go`: `Key`, `Name`, `Command`, `Args` and `Missing`. Leave `Start` nil.
2. Add its look to `Warm` in `internal/theme/theme.go` under the same key: colors, greeting and a mascot (`mascot.go`). Without one it gets the window's colors and mascot, and a test reminds you.
3. Teach the stand-in its name in `internal/fake/screen.go` and `faketest.go`, so the tests can run it.

It is now a tile, a command (`harness <key>`), and a `[tools.<key>]` table in the settings. "Send to all" and hand-over use the clipboard for it.

Set `Login`, `Logout` and `Status` if the tool has such commands. `Status` must end with code 0 only when signed in.

## With a built-in view

Write an adapter in `internal/provider/<name>` with a type that is a `provider.Session`, and set `Start`.

- Start the tool with `provider.StartPipe`. It runs the process, splits its output into JSON lines, and ends it and its children.
- Send events in this order: `Ready` or `SignedOut` first, then for each prompt `TurnStarted`, any number of steps and texts, and exactly one `TurnEnded`.
- Give each `Text` and `Tool…` event the tool's own id. `TextDone` replaces what the deltas built up.
- Return `provider.ErrSignedOut` from `Start` if you can tell that early.
- `ID` returns what the tool needs to open the conversation again, or "" while there is nothing to open.

Rules that tests can't check for you:

- Pass the mode on every start, and make `ask` really ask. Find out what the tool allows without a question in that mode, and write it in `docs/settings.md`.
- Every request from the tool needs an answer. Refuse what you don't know. Never approve it.
- Put everything that would happen in `Approval.Subject` and `Diff`. Use `provider.Place` for file names, so a file outside the agent's folder stands out.
- Set `Approval.Session` only if the tool can really limit a yes to this session.
- Read the provider's terms first. If driving the tool from another program is a risk for the account, leave `Start` nil.

Then test it:

- Record real messages and add a stand-in for them to `internal/fake`. Copy the option checks too (`refused` in `fake.go`): a stand-in that takes everything hides mistakes.
- Copy the tests of an existing adapter. They cover streaming, approvals, stopping, crashes and broken messages.
- `internal/agents/real_test.go` picks the new agent up by itself, apart from the check at its end that shows the test can fail.
