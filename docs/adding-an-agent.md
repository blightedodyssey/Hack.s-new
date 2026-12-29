# Adding an agent

## Its own CLI only

This is enough for any tool that runs in a terminal.

1. Add an entry to `More` in `internal/agents/agents.go`, as those in `clis.go` are, or to `All` if `setup`, `login` and `status` should ask for the tool too. The comments of `Agent` explain every field.
   - `Key`, `Name`, `Command`, `Args` and `Missing` are needed. So is a way for the shared MCP servers (see `Servers` below) for a tool in `All`. Leave `Start` and `Modes` out.
   - `Letter` goes to its tile together with Alt. Take one that neither Omarchy nor Border-line nor any of the tools uses with Alt. `TestDirectKeys` has the lists.
   - `APIKeys` are the variables that would make the tool bill an API or cloud account. Look them up in its documentation. Nothing can check this list for you, and as long as one is missing, the promise that nobody is billed by surprise does not hold.
   - Try what the tool does without a question, and say it in `Asks`, which its tile shows. `Unasked` marks that as a warning. If the tool can be told to ask, do that in `Args` or `Env`.
   - Set `AnyKey` if the tool picks an account by any variable it knows. It then gets none that looks like a key.
   - The tool has to find its conversation again. Best is an id that Border-line makes (`NewID`). Without one, `Last` looks up the newest conversation of exactly this folder. Try the tool's own way to go on with the last one in two copies of a project: it may open the one of the other copy, and then work there.
   - `Unlimited` are the files of a project that the tool goes by, if it has no option against that. Add its files to the list in `internal/toolfiles/toolfiles.go`.
   - `Tested` are the versions you tried Border-line with. `borderline status` then asks the tool for its own with `--version`, and tells people when theirs is older. Leave it out until you have tried the real tool.
   - `Default: true` opens its tile for everyone who has no `tiles` in the settings. Without it, `borderline <key>` or `tiles` opens it.
   - If the tool can hand its work to a background service that all its windows share, turn that off in `Args`, or with a variable in `Always`, which every start of a tool gets. Otherwise closing a tile can end work in other windows.
   - `Inside` are the variables that the tool sets for the commands it starts, so that another one of it knows where it runs. Border-line removes them, because it can be started from such a command too.
   - If the tool can say how it is doing with OSC 7501, its tile shows that. Should it need a variable to do so, put it in `Env`, which only its own screen gets.
   - Set `Login`, `Logout` and `Status` if the tool has such commands. `Status` must end with code 0 only when signed in.
   - `Servers` in `CLI` are the shared MCP servers. Turn them into options in `Args`, in a form that makes the tool ask before each use. If the tool takes none that way, set `Shared`, as Antigravity does. If it takes them, set `Has` too, so that a name is never used twice. A test asks for one of the two ways: `borderline mcp` has no words yet for an agent that can't use servers.
   - Shared skills need nothing if the tool reads `~/.agents/skills`. If it doesn't, it needs a link to each skill, as Claude Code has: see `internal/skills/pool.go`, and `listSkills` in `cmd/borderline/share.go`.
2. Add its look to `Warm` in `internal/theme/theme.go` under the same key. A test asks for the entry. What it leaves out comes from the window, so you can start with `{}` and add:
   - `Glyph`, `Greeting`, the six colors from `Bg` to `Accent`, and a `Mascot` (see `mascot.go`)
   - `Touches`: small bright colors for lists and marks
   - `ANSI`: the sixteen colors its CLI draws with
   - `Omarchy`: the color of an Omarchy theme that stands for it, such as `"green"`. Not red or yellow, because errors and warnings have those. Where it looks like the color of another agent, it gets one that is still free
   - `Drawn`: draws the mascot in the colors of an Omarchy theme
3. Teach the stand-in to play it: its command in `Names` in `internal/fake/faketest/faketest.go`, and a color and a title in `internal/fake/screen.go`. If signing in works with other words than `login`, `login status` and `logout`, with or without `auth` before them, add them to `Main` in `internal/fake/fake.go`.
4. Name it where people read: `usage` and the first comment in `cmd/borderline/main.go`, `README.md`, and the example in `docs/settings.md`. `internal/config/sample.toml` holds the same example with every setting switched off. `TestSample` compares the two, and has a list of the agents that needs the new one, if it has a table there.

It is now in the list on `Ctrl+]` `p`, a tile, a command (`borderline <key>`), and a `[tools.<key>]` table in the settings. "Send to all" and hand-over use the clipboard for it.

## With a built-in view

Read the provider's terms first. If driving the tool from another program is a risk for the account, stop here.

Otherwise do the four steps above, with `Login` and `Status`. In `Modes`, name the options that say each mode to its own CLI. Then write an adapter in `internal/provider/<name>` with a type that is a `provider.Session`, set `Start`, and add the package to the list in `docs/architecture.md`.

### Start and end

- `provider.StartPipe` runs the tool. Store the `Pipe` it returns, then call its `Listen` once. Nothing is read before that, so your functions can use the pipe.
- `Listen` calls your first function for each line of JSON, one after the other. It calls the second one when the tool has ended. That one ends a turn that is still open with `TurnEnded` and an `Err`, and then sends `Exited` with the text it was given.
- `Write` queues a message for the tool and never waits, so any of your functions may call it. The messages arrive in that order. If the tool no longer takes them, the pipe ends it, because it could not hear of a stop either.
- `Events` and `Close` come from the pipe. It closes the events after `Exited`, and `Close` also ends everything the tool started.
- Send events with `Emit`. It waits when the window is behind. The window asks for the `ID` between two events, so never hold a lock that `ID` needs while you call `Emit`.
- The window calls your other functions from goroutines of their own. They can run at the same time as each other and as the two functions of `Listen`, so protect what they share. `SetMode`, `SetModel` and `Interrupt` can come before `Ready`. They may wait for a lock that is held during `Emit`, as `change` in the Claude Code adapter does to send the beginning and the end of a turn in the right order.
- Return `provider.ErrSignedOut` from `Start` if you can tell that early.
- Open the conversation `Options.Resume`. If it is gone, start a new one and say so with a `Notice`. Any other error is a `Notice` with `Bad` set: the conversation may open the next time, and with a new one its id would be lost. With `Latest` and no `Resume`, open the newest one in this folder, if the tool can look that up.

### Events

1. `Ready` when it can take a prompt, or `SignedOut`. Before that only `Limits`, `Context`, `Notice`, `Status`, `ModeChanged` and `ModelChanged` may come. A `Notice` with `Bad` set tells the window that the start has failed.
2. For each prompt `TurnStarted`, any number of steps and texts, and exactly one `TurnEnded`. The same goes for a turn the tool begins by itself.
3. `Exited`, as the last one.

- Give each `Text` and `Tool…` event the tool's own id. `TextDone` replaces what the deltas built up.
- `Approval` and `Question` wait for an answer. If the tool takes one back, send `Closed` with its id.
- `Forgot` says that the person began a new conversation in the tool itself, such as with `/clear`.
- `Lost` says that the tool could not open the conversation it was to go on with, and began a new one. Send it before `Ready`, so that an orchestrator gets the whole story with its first prompt. A tool that ends instead only needs `Gone` in the list of agents.
- `Status` says what the tool waits for, such as a busy server. Whatever comes next replaces it.
- `Limits` replaces the limits before it, so send all of them each time.
- `Behind` lists the commands and helpers that go on without a turn. Send it whenever that changes, also when nothing is left. The tile shows them, and quitting asks about them.
- `Renew` has the window start the tool again with the same conversation. Send it when only that does what the person chose, such as ending a command.
- Set `Once` on a `Notice` that the tool repeats at every start.
- `TextDone` without a text takes back what the deltas built up.
- `Context` says how full the conversation is. Send it after each answer, and when the conversation gets shorter. Only do that if the tool can tell without asking the model. A tool that can't needs an exception in `contracttest`, because the tests wait for a count. For an earlier conversation, send nothing until the count is right. Leave out what helpers use, if they have conversations of their own.

### What the window asks for

- `Send` starts a turn. `others` is what the person did not write, such as the report of another agent. Put it first, and in a way that the tool does nothing by itself with what is in it, such as reading a file that is named with an `@`. If the prompt can't be sent, return the error and end the turn as well, or the tile works forever.
- `Interrupt` stops the turn, its helpers and the commands it began. When the tool has stopped, send `TurnEnded` with `Interrupted`, and `Closed` for every question of that turn that is still open. The window leaves them on the screen until then, and a yes to one of them must not reach the tool. What an earlier turn left running goes on. Without a turn, `Interrupt` ends that too, and when nothing runs it is no error.
- `Approve` and `Reply` answer once. For an id that does not wait, or no longer does, return `provider.ErrStale` and send the tool nothing.
- `SetMode` changes the mode. The tile shows the new one only after `ModeChanged`. If the tool refuses, send it with the mode that still holds and the reason in `Refused`. Send it too when the tool changes its mode by itself, and say `auto` when you are not sure. `SetModel` and `ModelChanged` work the same way.
- `ID` returns what the tool needs to open the conversation again, or "" while there is nothing to open. It is saved with the session and can come back to the tool as an argument. So only letters, digits, `-` and `_` are allowed in it, and `-` not at the beginning. If the ids of a tool have other characters, the adapter has to translate them.
- `Options.Tools` are Border-line's own tools, with which an agent starts threads. Offer them to the tool, send `Call` when it uses one, and let `Result` answer it. Send `Closed` when the tool no longer waits. A tool that can't take any goes without, and then only works as a thread.
- `Options.Apart` and `Options.Alone` are for a tool whose sessions can write to each other by themselves. With the first, nobody else may write to this session. With the second, it can't write to others either.
- `Options.Brief` is for an agent that only plans. Give it to the tool as its instructions, and make sure that such an agent can't change a file or run a command that does. Refuse that in the adapter, without an `Approval`.

### Rules that tests can't check for you

- Give the tool `Options.Servers`, the shared MCP servers, and make sure that it asks before each use, also when the server says that a tool only reads, and before it reads a document of a server. Start them in `mcp.Folder`.
- Pass the mode on every start, and make `ask` really ask. Find out what the tool allows without a question in that mode, and write it in `docs/settings.md`.
- Every request from the tool needs an answer. Refuse what you don't know, and say so with `provider.NotShown`. Never approve it.
- If a request comes with an id that already waits for an answer, refuse both and send `Closed`. A yes to the one that is on the screen could count for the other.
- Look at what is still running after a stop. Tools leave commands behind, and some don't say so.
- Put everything that would happen in `Approval.Subject` and `Diff`. Don't shorten or clean it: the window makes hidden characters visible. Use `provider.Place` for file names, so a file outside the agent's folder stands out, and `provider.Replaced` where a tool writes a whole file, so the person sees what would be lost.
- If the tool said too little to know what a yes would do, set `OnlyNo`. Then only no is offered.
- Set `Approval.Session` only if the tool can really limit a yes to this session. It says what such a yes covers.

### Tests

- Record real messages and play them in a new file in `internal/fake`. Start it from the `switch` at the end of `Main` in `fake.go`. The stand-in has to know the prompts that `internal/provider/contracttest` describes. It also has to write down what it was sent (`lines` does that) and call `ran` for each command it would run. That is how the tests see whether a no was a no, and whether the mode, the model and the conversation reached the tool.
- Copy the option checks too (`refused` in `fake.go`): a stand-in that takes everything hides mistakes.
- `go test ./internal/agents` then checks the promises above with every adapter in the list. It finds the new one by itself.
- Copy the tests of an existing adapter for what is special about the tool: streaming, its kinds of approval, broken messages.
- The tests in `cmd/borderline` that open the window name the same three agents in the settings, so a new one does not change them. Only `TestNoSettings` opens every agent with `Default`. Those that list the agents, such as the ones for skills, take them from `All`.
- `internal/agents/real_test.go` asks the real tool about the options in the list. Add a check of the options that `Start` uses.
