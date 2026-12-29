#!/usr/bin/env bash
# Prints why the newest GitHub checks of a branch failed. It only reads. Full
# logs go to files, which are deleted by a later run after a day.
#
#   explain-checks.sh [branch]
set -uo pipefail

most=40 # lines to print about each failed job

command -v gh >/dev/null || { echo "The GitHub command line tool gh is not installed."; exit 2; }
branch=${1:-$(git branch --show-current 2>/dev/null)}
[ -n "$branch" ] || { echo "Say which branch: explain-checks.sh BRANCH"; exit 2; }

ask() { gh api -X GET "$@"; }
no() { echo "GitHub did not answer: $(head -n 3 <<<"$1" | cut -c 1-300)"; exit 2; }
# The newest finished or running run of each workflow.
runs=$(ask 'repos/{owner}/{repo}/actions/runs' -f branch="$branch" -f per_page=30 --jq '
	[.workflow_runs[] | select(.conclusion != "skipped")] | group_by(.workflow_id) | map(max_by(.run_number)) | .[]
	| [.id, .conclusion // .status, .head_sha[:7], .created_at, .name] | @tsv' 2>&1) || no "$runs"
[ -n "$runs" ] || { echo "GitHub Actions has run nothing for the branch $branch. Checks of other services are not looked at here."; exit 0; }

tmp=${TMPDIR:-/tmp}
find "$tmp" -maxdepth 1 -type f -user "$(id -u)" -name 'borderline-checks.*' -mmin +1440 -delete 2>/dev/null
bad=0
while IFS=$'\t' read -r id result sha when name; do
	echo "$name: $result ($sha, $when)"
	case $result in success | neutral | queued | in_progress | waiting | pending | requested) continue ;; esac
	bad=1
	jobs=$(ask "repos/{owner}/{repo}/actions/runs/$id/jobs" -f per_page=100 --jq '
		.jobs[] | select(.conclusion == "failure" or .conclusion == "timed_out" or .conclusion == "cancelled")
		| [.id, .name, ([.steps[]? | select(.conclusion == "failure" or .conclusion == "timed_out" or .conclusion == "cancelled") | .name][0] // "unknown")] | @tsv' 2>&1) || no "$jobs"
	while IFS=$'\t' read -r job title step; do
		[ -n "$job" ] || continue
		echo "  failed: $title, step \"$step\""
		log=$(mktemp "$tmp/borderline-checks.XXXXXXXX" 2>/dev/null) || log=/dev/null
		# Without the time stamps, colors and marks of GitHub.
		if ! text=$(ask "repos/{owner}/{repo}/actions/jobs/$job/logs" 2>&1 | tr -d '\000' | sed -E 's/^\xEF\xBB\xBF//; s/^[0-9TZ:.-]+ //; s/\x1b\[[0-9;]*[A-Za-z]//g' | sed '/^Post job cleanup\.$/,$d' | tee "$log"); then
			echo "    GitHub did not give its log: $(tail -n 1 <<<"$text" | cut -c 1-300)"
			[ "$log" = /dev/null ] || rm -f "$log"
			continue
		fi
		found=$(grep -aE -A 6 -- '^ *--- FAIL|^panic: |DATA RACE|^error(\[|:)|panicked at|^(FAILED|ERROR|E  )|✕|✖|●|^not ok|^\[ERROR\]|: error:|##\[error\]' <<<"$text" | grep -avE '^(--|=== .*|ok  .*|\?   .*|##\[(group|endgroup)\].*)$' | cut -c 1-300)
		[ -n "$found" ] || found=$(tail -n 30 <<<"$text" | cut -c 1-300)
		head -n "$most" <<<"$found" | sed 's/^/    /'
		rest=$(($(wc -l <<<"$found") - most))
		[ $rest -le 0 ] || echo "    ... and $rest more lines about failures"
		[ "$log" = /dev/null ] || echo "  full log, $(wc -l <<<"$text") lines: $log"
	done <<<"$jobs"
done <<<"$runs"
exit $bad
