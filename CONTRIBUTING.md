# Taking part

Thank you for looking at Border-line. It is a personal project and unfinished, so please read this first. It saves both of us work.

- **You found a security fault:** don't open an issue. [SECURITY.md](SECURITY.md) says how to report it in private.
- **Something else is wrong, or you have an idea:** open an issue.
- **You want to change the code:** describe it in an issue first, so that nobody works on it in vain. Much is still changing.

## Reporting what is wrong

- What you did, what you saw, what you expected, and how large the window was. A picture of the window helps most. Look first if there is something in it that nobody should see.
- What `borderline status` prints. It names none of your projects, but it shows where the tools are on your computer. Read it before you post it.
- Don't attach a saved session. It holds your conversations.

## Before you suggest something new

Some things are left out on purpose. Border-line never types into a tool's own CLI. It has no switch to approve everything, no account switching and no telemetry. Only the orchestrator's window runs in the background. The [documentation](docs/README.md#what-it-never-does) has the list.

## Setting up

You need Linux, Go 1.27, git 2.40 or newer, and for the tests a C compiler such as gcc. You need none of the official tools and no account.

```
git clone https://github.com/blightedodyssey/Hack.s-new borderline
cd borderline
go build -o borderline ./cmd/borderline
```

To see your change in the window, use the stand-ins for the three tools. They come with the code. The first comment in `internal/fake/fake.go` lists what they understand, such as `edit`, `question` or `slow`. In the folder of the code:

```
bin=$(mktemp -d) try=$(mktemp -d)
for name in claude codex agy; do go build -o "$bin/$name" ./tools/fake; done
go build -o "$bin/borderline" ./cmd/borderline
mkdir "$try/home" "$try/demo"
git -C "$try/demo" init -q
echo "A project to try things on" > "$try/demo/README.md"
git -C "$try/demo" add .
git -C "$try/demo" -c user.name=Me -c user.email=me@example.com commit -qm "First commit"
env -u XDG_CONFIG_HOME -u XDG_DATA_HOME -u XDG_STATE_HOME -u CLAUDE_CONFIG_DIR \
  -u HERMES_HOME HOME="$try/home" PATH="$bin:$PATH" borderline "$try/demo"
```

The last command gives Border-line an empty home folder. So it doesn't touch your own settings, sessions or sign-ins.

## Changing something

1. Read [docs/architecture.md](docs/architecture.md). Its eight rules come before every feature.
2. For a fault, first write a test that shows it. It has to fail without your change.
3. Keep one change to one subject. Put anything else into a change of its own.
4. If you add or change a setting, a key, a command or a file that Border-line keeps, change the documents too. Tests compare many of them with the code. What Border-line stores or sends is described in [docs/privacy.md](docs/privacy.md).
5. If you change what is saved in a session, follow [the rule for its format](docs/releasing.md#the-format-of-saved-sessions).
6. If people will notice the change, add a line to `CHANGELOG.md` under "Unreleased", in their words.

A new agent needs more than that. [docs/adding-an-agent.md](docs/adding-an-agent.md) goes through it.

Write as the rest is written: short sentences, plain words, and comments that say why. The title of a commit says what it does, such as "Keep every tile in place when a tool shows an emoji". The text below says why.

## Checking it

```
gofmt -l .
go vet ./...
go test -race -count=1 -timeout 30m ./...
```

- The first two print nothing when all is well. The tests take around ten minutes and up to 6 GB of memory. While you work, one package is enough, such as `go test ./internal/session`.
- They use the stand-ins and no account.
- If your computer is too slow or gets too hot, `tools/cloud/test.sh ./internal/ui` runs them in a [codespace](https://docs.github.com/en/codespaces) of your own GitHub account, with the files as they are in your folder. It says what it needs. GitHub gives each account some hours a month.
- If you have Claude Code or Codex, run them against the real tools as well. The [documentation](docs/README.md#for-developers) says how. That uses no account either.

**Never put a key into the code, not even an invented one that looks real.** The check on GitHub reads every commit, also the ones in between, and fails when it finds one. But it only runs after the push, when everybody can read the key already. So make such a key invalid first. Taking it out of the code is not enough.

## Pull requests

- A pull request from a fork gets no check on GitHub. That is on purpose: the check only runs on branches of this repository, so somebody has to read the change first. Say in the pull request what you ran and what came out.
- Copy no code from other projects. If an idea comes from somewhere, name the place.
- Border-line is under the [Apache License 2.0](LICENSE). By sending a change, you agree that it comes under the same licence, and you confirm that you may give it.
- A new or changed message needs its explanation in `docs/handbook/messages-*.md`. The test in `tools/messages` names those that have none. When the window looks different, `tools/shot/handbook.sh` makes the pictures of the handbook again.
- After adding or updating a module, run `go run ./tools/notices`. It writes the licences of all modules into `THIRD-PARTY-NOTICES.txt`, and stops at one that nobody has looked at yet.
