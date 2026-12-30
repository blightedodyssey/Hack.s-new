# For agents that work on this code

People: see the [documentation](docs/README.md). This is what an agent has to know.

**You may be running in a tile of the Border-line that the person is using.**

- Never stop programs by their name, as `pkill borderline` or `killall claude` do. That closes the person's window or another agent. Stop only what you started, by its number.
- Never run `borderline service stop` for the person's own service. It ends their agents. To try the orchestrator's window, give it an empty `HOME`, which also gets it a service of its own.
- Never build over the installed command, install, or update anything, unless the person asked for just that. `go build -o "$(mktemp -d)/borderline" ./cmd/borderline` is enough to try something.
- Leave these alone: `~/.config/borderline`, `~/.local/share/borderline`, and the folders of the official tools, such as `~/.claude` and `~/.codex`. To try the window or a command that writes, give it an empty folder as `HOME`, and unset the `XDG_` variables.
- Use the stand-ins for the official tools (`tools/fake`). Never sign in or out.

**Tests**

- On the person's laptop, run only those of the packages you changed, one package at a time and slowly, or it gets hot: `GOMAXPROCS=2 go test -p 2 ./internal/session`. After a change in `docs/` also `go test ./cmd/borderline -run 'TestTheList|TestTheWay'`.
- Send everything bigger to a computer at GitHub: `tools/cloud/test.sh ./internal/ui ./cmd/borderline`. That is `go test` with the race detector on the files as they are in your folder, also those you have not committed. It pushes nothing. Give the command 30 minutes, because it waits when another agent is testing there. If your branch doesn't have it yet: `git fetch origin main && bash <(git show origin/main:tools/cloud/test.sh) ./internal/ui`.
- All of them take ten minutes and several gigabytes of memory. GitHub runs them for every push to a branch, for free, so never run all on the laptop. The hours of the computer above are limited, so don't use it for all either.
- What must stay private, such as a security fault that is not fixed, is not pushed: the repository is public.
- They have their own home folders and change nothing of the person's.
- A test that fails shows a mistake. Find its cause. Never skip, loosen or repeat a test to get past it.

**Changes**

- Read [docs/architecture.md](docs/architecture.md) first. Its rules come before every feature, above all this one: Border-line never types into a tool's own CLI.
- Write a test that fails without your change.
- Write like the rest: short sentences, plain words, comments that say why.
- Commit, push or merge only when the person asks.
