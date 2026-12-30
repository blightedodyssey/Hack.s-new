# Making a release

For whoever publishes a version of Border-line. The first is `v0.1.0-alpha.1`.

## Version numbers

A version is a tag such as `v0.1.0` on a commit of `main`. It needs the `v` and all three numbers. Go writes the tag into the program, and `borderline version` shows it. Go ignores `0.1.0` and `v0.1`.

| Number | Goes up when |
|---|---|
| The first | It stays 0 until Border-line is safe for real work. `v1.0.0` is the promise that it is |
| The second | Something is new, or people have to know something before they update. That is so when saved sessions have a new format, when a setting, a key or a command is gone or means something else, and when a newer git, Go or official tool is needed |
| The third | Only faults were corrected |

- When a number goes up, the ones after it start at 0 again.
- **As long as the note "not safe for real work" is in the README, a version ends with `-alpha.1`, `-alpha.2` and so on**, such as `v0.1.0-alpha.1`. On GitHub it is marked as a pre-release.
- A tag is never moved or used again. If something is wrong with a release, make the next one.

That follows [Semantic Versioning](https://semver.org), where everything may still change while the first number is 0.

## The format of saved sessions

A session holds people's conversations, and says where their work is. So a new version must never lose one. The format has a number of its own, `version` in `internal/session/session.go`. It has nothing to do with the version of the program. Today it is 4.

**The rule: whoever changes what is saved raises that number by one, in the same change.** That holds for every field of `Session`, `Tile`, `Entry` and `worktree.Tree`: a new one, one that goes, one with a new name, and one that means something else.

1. Raise `version`.
2. Add `internal/session/testdata/versionN.json`, a whole session in the new format with something in every field. Never change the files of the older versions.
3. Add the same session to `TestVersions`. All older ones have to open as before.
4. If a field goes, or gets another name or another meaning, `Load` has to turn the older formats into the new one first. It refuses a field that it doesn't know.
5. Say in the changelog that an older Border-line can't open sessions that this one has saved.

What comes of that:

| Border-line | Session | What happens |
|---|---|---|
| newer | older | It opens, with all it holds. The next save writes the new format |
| older | newer | It is not opened and not changed. Border-line says that it needs an update. `borderline clean` leaves its copies alone |
| any | with a number, and a field it doesn't know | It is not opened and not changed either, so that nothing gets lost |

- `TestVersions` fails when a field is new, gone or has another name and the number is the same. **It can't notice a field that only means something else.** That is for the person who reads the change.
- Two branches can both take the next number. Whoever is merged second takes the one after it.
- Going back to an older Border-line works, except for the sessions that the newer one has saved.

The other files have no number:

- With a setting in `config.toml` that it doesn't know, an older Border-line stops and names it.
- With something unknown in `mcp.json`, its tiles start without the shared servers and say so.
- For the others, such as `trusted.json` and `skills.json`, there is no rule yet. If one of them has to change, first try what the last release does with the new file.

A new setting belongs into the changelog.

## Checklist

**Is it ready?**

- [ ] No fault is open that could lose work, run something unasked or give away a key. That includes the private reports on GitHub, under Security.
- [ ] The notes in the README and at the top of `docs/README.md` are still right. They only go after a second audit.
- [ ] `LICENSE`, `NOTICE` and `THIRD-PARTY-NOTICES.txt` come along with the program. A test checks that the last one has the licences of all modules that are built in.

**Is it written down?**

- [ ] In `CHANGELOG.md`, "Unreleased" has become the new version with its date, and a new, empty "Unreleased" stands above it. It says first what people have to do when they update.
- [ ] `SECURITY.md` still says rightly which version gets corrections.
- [ ] [privacy.md](privacy.md) is still true. As long as Border-line can't use the network itself, the first line prints nothing, and the second only files in `internal/feed`, which is for the panel on the same computer, and in `internal/service`, which carries the orchestrator's window to its terminal on the same computer:

```
go list -deps ./cmd/borderline | grep -x net/http
grep -rl '"net"' --include=*.go cmd internal | grep -v _test.go
```

**Does it work?**

- [ ] The check on GitHub is green for exactly this commit.
- [ ] The tests with the real tools pass, with the newest Claude Code and Codex (see the [documentation](README.md#for-developers)). Their versions stand under `Tested` in `internal/agents/agents.go`.
- [ ] A session saved with the last release opens with this one. If `version` went up: the last release refuses one that this one has saved, and says why.
- [ ] Somebody has gone through "Try it" in [live-test.md](live-test.md) with real accounts.

**Make it**

- [ ] Tag the commit that was checked, in a fresh clone, so that nothing else gets in. Put its hash where `COMMIT` stands. The tag holds the name and the address from your git settings, and everybody can read them. Then build it there:

```
git clone https://github.com/blightedodyssey/Hack.s-new release
cd release
git checkout COMMIT
git tag -a v0.1.0-alpha.1 -m "Border-line v0.1.0-alpha.1"
CGO_ENABLED=0 go build -trimpath -o borderline ./cmd/borderline
./borderline version
tar czf ../borderline.tar.gz borderline LICENSE NOTICE THIRD-PARTY-NOTICES.txt
cd ..
sha256sum borderline.tar.gz > borderline.sha256
```

- [ ] `borderline version` says exactly the tag. With `+dirty` at the end, something in the folder was changed or added.
- [ ] `-trimpath` was there. Without it, the program holds the names of the folders it was built in, and so often the name of a person.
- [ ] Start this program once in an empty home folder, and look at `borderline status`.
- [ ] Push the tag. On GitHub, make a draft of the release from it, with the part of the changelog, the archive and the checksum. Mark it as a pre-release if it is one. Read it once more, then publish it.

**Afterwards**

- [ ] Download it from GitHub, check the checksum and start it.
- [ ] Put the version and the checksum of GitHub's archive into `packaging/arch/borderline/PKGBUILD` on `main`. That checksum is only there once the tag is, so the file inside a release never has its own.
- [ ] If the release corrects a fault that was reported in private, publish the report on GitHub now.

## For people who make packages

- `packaging/arch` has what Arch needs: a package of the newest state, and one of a release. The checksum in that one is made of zeros until the first release is out.
- GitHub's own archive of the source has no git data, so Go can't know the version, and `borderline version` says `dev`. Give it by hand:

```
go build -trimpath -ldflags "-X github.com/blightedodyssey/hack.s/internal/brand.Version=v0.1.0" ./cmd/borderline
```

- `go install` with the name of the module does not work, because the repository has another name than the module.
