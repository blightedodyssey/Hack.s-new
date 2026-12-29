# For agents that work on this code

People: see the [documentation](docs/README.md). This is what an agent has to know.

**You may be running in a tile of the Border-line that the person is using.**

- Never stop programs by their name, as `pkill borderline` or `killall claude` do. That closes the person's window or another agent. Stop only what you started, by its number.
- Never build over the installed command, install, or update anything, unless the person asked for just that. `go build -o "$(mktemp -d)/borderline" ./cmd/borderline` is enough to try something.
- Leave these alone: `~/.config/borderline`, `~/.local/share/borderline`, and the folders of the official tools, such as `~/.claude` and `~/.codex`. To try the window or a command that writes, give it an empty folder as `HOME`, and unset the `XDG_` variables.
- Use the stand-ins for the official tools (`tools/fake`). Never sign in or out.

**Tests**

- Run those of the packages you changed, one or two at a time, such as `go test ./internal/session`. After a change in `docs/` also `go test ./cmd/borderline -run 'TestTheList|TestTheWay'`.
- All of them take ten minutes and several gigabytes of memory, which the person feels on a laptop. GitHub runs them for every push. So run all only when the person asks.
- They have their own home folders and change nothing of the person's.
- A test that fails shows a mistake. Find its cause. Never skip, loosen or repeat a test to get past it.

**Changes**

- Read [docs/architecture.md](docs/architecture.md) first. Its rules come before every feature, above all this one: Border-line never types into a tool's own CLI.
- Write a test that fails without your change.
- Write like the rest: short sentences, plain words, comments that say why.
- Commit, push or merge only when the person asks.
