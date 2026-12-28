#!/bin/sh
# Looks up the names that Border-line uses in what the makers of Claude Code and
# Codex publish about the installed version. It needs npm and the network, and
# no account. docs/after-tool-updates.md says what to do about a missing name.
#
# It can't notice a name that still stands somewhere else, or a new meaning.
# Not in the lists, because nobody publishes them: unifiedWindows of Claude
# Code, and availableDecisions, codex_approval_kind, tool_name,
# tool_description and tool_params of Codex.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

codex app-server generate-json-schema --out "$dir/codex"
# The types have the same last number as Claude Code itself.
last=$(claude --version | sed -n 's/^[0-9]*\.[0-9]*\.\([0-9]*\).*/\1/p')
npm pack --silent --pack-destination "$dir" "@anthropic-ai/claude-agent-sdk@0.3.$last" >/dev/null
mkdir "$dir/claude"
tar xzf "$dir"/*.tgz -C "$dir/claude"
cat "$dir"/claude/package/sdk*.d.ts >"$dir/claude.d.ts"

missing=0
while read -r name; do
	grep -rqwF -- "$name" "$dir/codex" || { echo "Codex no longer names $name"; missing=1; }
done <"$here/codex.txt"
while read -r name; do
	grep -qwF -- "$name" "$dir/claude.d.ts" || { echo "Claude Code no longer names $name"; missing=1; }
done <"$here/claude.txt"
[ $missing = 0 ] && echo "All names are still there."
exit $missing
