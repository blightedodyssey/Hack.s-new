# After an update of Claude Code, Codex or Antigravity

Border-line depends on the way these tools talk to it, and they change every few days. This page says how to notice a change that matters.

GitHub does steps 2 and 3 every Monday with the newest versions of Claude Code and Codex: [real-tools](https://github.com/blightedodyssey/Hack.s-new/actions/workflows/real-tools.yml). When that is green for your versions, only Antigravity is left. GitHub stops such weekly runs after 60 days without a change in the repository.

## 1. Which versions are there now?

`borderline status` names each version, and says when it is newer than the last one tested. For Antigravity it says that no version was ever tested. The window itself says nothing about it.

## 2. Do the real tools still do what Border-line expects?

About two minutes, no account. In the folder of Border-line's source:

```
BORDERLINE_REAL_TOOLS=PATH go test -p 1 -count=1 -v -run Real ./internal/agents ./internal/provider/... | grep -E -- '^ *--- (FAIL|SKIP)|^(ok|FAIL)'
```

- **Only lines with `ok`:** go on.
- **A SKIP:** that tool was not found, so nothing was tested.
- **A test fails:** run it alone, twice. If it fails again, something changed. The comment above the test says what it watches over. Don't change the test to make it pass.
- **One of these fails:** SessionYes, ModeIsPutBack, HelperAsks, PlanAsks, FilesNamed, StopEndsCommands, StopAtAnyTime, Policies, SignIns, KeysInTheProject, Links, Repositories, SharedServers, SharedServerAtAnAddress, CloudAccounts or a Skills test. Don't use that tool in Border-line until it is mended. These tests watch over questions, stops and who pays.

## 3. Are the names still the same?

A few seconds, no account. It needs npm.

```
tools/names/check.sh
```

The makers publish the names in the messages of their tools. This looks for most of those that Border-line uses. Search the code for a name that is missing: that is what no longer works, often without a word. It can't notice a name that got a new meaning.

## 4. What does no test see?

Look through what is new since the last tested version.

- [Claude Code](https://code.claude.com/docs/en/changelog) and [Codex](https://github.com/openai/codex/releases): permission, auto mode, plan mode, `stream-json`, skill, `@`, background, sandbox, approval, app-server, daemon.
- [Antigravity](https://github.com/google-antigravity/antigravity-cli/blob/main/CHANGELOG.md): the same, and `mcp_config`, `.agents/skills`, `OSC7501`, `--continue`, `--settings`, `agentMode`, `--no-server`, `_agents`, `plugins.json`, `API_KEY` and `ADC_AUTH`. This is all there is, because no test runs the real one.
- Who pays: "Authentication precedence" in [Claude Code's documentation](https://code.claude.com/docs/en/authentication). Each variable there that ranks above a sign-in with the plan has to stand under `APIKeys` in `internal/agents/agents.go`.

## 5. Before you call a version tested

This needs your account.

1. Claude Code and Codex: one prompt each. The numbers of the plan at the bottom of the tile fit those of the tool.
2. Claude Code and Codex: one question answered with no. Nothing ran.
3. Antigravity: it asks before its first change and its first command, a notification comes when it is done, and a shared server asks before its first use.
4. Raise the last number of `Tested` in `internal/agents/agents.go`.

## Dates to look again

- 6 January 2027: behind a proxy or with a certificate of your own, Claude Code sends some requests to other addresses. The model inside the tests may have to answer there too.
- 16 February 2027: auto mode in Claude Code needs 2.1.345 or later and a review on Anthropic's server. Otherwise it can ask or refuse. In a plan, with a cloud provider or a gateway, questions can take the place of that review.
