#!/usr/bin/env bash
# Runs tests on a computer at GitHub (a codespace), so that this one stays cool:
#
#   tools/cloud/test.sh ./internal/ui ./internal/term
#   tools/cloud/test.sh -run TestQuit ./cmd/borderline
#
# What comes after the name goes to "go test". The files are sent as they are in
# this folder, also the ones that are not committed. Nothing is pushed.
# What git ignores is not sent, and no .git. A repository or worktree inside the
# folder is left out as a whole. When the script can't be sure about a folder
# inside, it sends nothing and says which one. What is about to be sent is also
# scanned for secrets with betterleaks before anything leaves this computer.
# All agents share one codespace. It is made when there is none, stops five
# minutes after the last test, and is deleted after a week without one. So it
# keeps nothing that is not in this folder too.
set -euo pipefail
repo=blightedodyssey/Hack.s-new title=border-line-tests

if [ $# = 0 ]; then
  echo "Say which packages, such as: tools/cloud/test.sh ./internal/ui" >&2
  exit 2
fi
# A hook can leave these set, and git would then answer about another project.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
cd "$(git rev-parse --show-toplevel)"
command -v gh >/dev/null || { echo "This needs GitHub's program gh: https://cli.github.com" >&2; exit 1; }

stop() { echo "Nothing was sent. $*" >&2; exit 1; }
command -v betterleaks >/dev/null || stop "This needs betterleaks to check for secrets before anything leaves this computer. Install it with:
  go install github.com/betterleaks/betterleaks/v2@v2.0.3"
# A folder is sure when git sees it as a plain part of this one. Otherwise what
# git says is ignored in it can't be trusted.
declare -A seen=()
sure() {
  [ -z "${seen[$1]:-}" ] || return 0
  seen[$1]=1
  [[ $1 != */* ]] || sure "${1%/*}"
  [ ! -L "$1" ] || stop "$1 is a link now, and git has files in it as in a folder."
  [ -d "$1" ] || return 0
  [ -x "$1" ] || stop "$1 can't be read."
  [ ! -e "$1/.git" ] && [ ! -L "$1/.git" ] || stop "$1 has a .git, but git lists its files as part of this folder."
  if [ -e "$1/HEAD" ] && { [ -d "$1/objects" ] || [ -e "$1/gitdir" ] || [ -e "$1/commondir" ]; }; then
    stop "$1 looks like a git repository."
  fi
}

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
git ls-files -z -co --exclude-standard >"$tmp/all" 2>"$tmp/warnings" || stop "$(<"$tmp/warnings")"
[ ! -s "$tmp/warnings" ] || stop "git could not look at all of this folder. $(<"$tmp/warnings")"
: >"$tmp/list"
while IFS= read -r -d '' file; do
  # git lists a folder only when it is a repository of its own.
  if [[ $file == */ ]]; then
    echo "Not sent: $file (a repository of its own)" >&2
    continue
  fi
  [[ $file != */* ]] || sure "${file%/*}"
  if [ -d "$file" ] && [ ! -L "$file" ]; then
    # A submodule, or a file of git's that is a folder now. What git sees in
    # such a folder is listed by itself.
    [ ! -e "$file/.git" ] || echo "Not sent: $file/ (a repository of its own)" >&2
  elif [ -e "$file" ] || [ -L "$file" ]; then
    printf '%s\0' "$file" >>"$tmp/list"
  fi
done <"$tmp/all"
# Never a folder, only the names above. And packed before it is sent, so that
# what changes during the sending does not slip in.
tar -czf "$tmp/packed" --null --no-recursion -T "$tmp/list"

# Scan the exact archive about to be sent before anything leaves this computer.
scan_cfg=()
[ ! -e "$PWD/.betterleaks.toml" ] || scan_cfg=(--config "$PWD/.betterleaks.toml")
betterleaks filesystem "${scan_cfg[@]}" --log-level warn \
  --no-allow-signatures --redact --no-banner "$tmp/packed" ||
  stop "betterleaks found a secret or could not scan what would be sent."

find_it() {
  gh codespace list -R "$repo" --json name,displayName -q "map(select(.displayName == \"$title\"))[0].name // empty"
}
# Two agents that start at the same time must not make two of them.
exec 9>"${XDG_RUNTIME_DIR:-/tmp}/$title-$UID.lock"
flock 9
if ! name=$(find_it); then
  echo "gh can't see the codespaces, see above. If it lacks the right, the person has to allow it once, in a terminal:" >&2
  echo "  gh auth refresh -h github.com -s codespace" >&2
  exit 1
fi
if [ -z "$name" ]; then
  echo "Making the codespace. This takes a few minutes, but only this time." >&2
  # Four cores, as in the check on GitHub.
  gh codespace create -R "$repo" -b main -m standardLinux32gb -d "$title" \
    --idle-timeout 5m --retention-period 168h --default-permissions >/dev/null </dev/null
  name=$(find_it)
fi
exec 9>&-

# This part runs there. Its input is the packed folder.
there=$(cat <<'END'
set -euo pipefail
# One after the other, because tests that share a computer disturb each other.
exec 8>~/.testing
flock -n 8 || { echo "Another test is running there. This one comes next."; flock 8; }
# Always the same folder, so that Go only builds what is new.
rm -rf ~/tested; mkdir ~/tested; cd ~/tested
# And one for what the tests write, in /tmp as everywhere else. In a codespace
# /tmp hands a rule down (a default ACL) that lets everybody change each new
# file, and the tests notice. So the rule is taken off this folder. A test that
# was broken off can leave a locked folder there.
export TMPDIR=/tmp/tests
[ ! -e $TMPDIR ] || chmod -R u+rwx $TMPDIR
rm -rf $TMPDIR; mkdir $TMPDIR; chmod 755 $TMPDIR
python3 -c 'import os, sys
folder, rule = sys.argv[1], "system.posix_acl_default"
if rule in os.listxattr(folder): os.removexattr(folder, rule)' $TMPDIR
tar -xz
export GOTOOLCHAIN=go$(sed -n "s/.*go-version: '\(.*\)'/\1/p" .github/workflows/test.yml)
# The limit of go is for the tests alone, not for what comes before them.
setsid timeout 25m go test -race -count=1 -timeout 13m "$@" 8>&- &
test=$!
# When nobody listens any more, the test ends too. The next one waits for it.
(trap '' PIPE; while sleep 30 >/dev/null && echo "... still testing"; do :; done; kill -- -$test) 2>/dev/null 8>&- &
beat=$!
code=0; wait $test || code=$?
kill $beat
[ $code != 124 ] || echo "Stopped after 25 minutes."
[ $code = 0 ] && echo "All passed."
# With -e, a line of ~/.bash_logout that fails would make this a failure.
set +e
exit $code
END
)
gh codespace ssh -c "$name" -- "$(printf 'bash -lc %q test' "$there")$(printf ' %q' "$@")" <"$tmp/packed"
