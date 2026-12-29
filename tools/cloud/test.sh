#!/usr/bin/env bash
# Runs tests on a computer at GitHub (a codespace), so that this one stays cool:
#
#   tools/cloud/test.sh ./internal/ui ./internal/term
#   tools/cloud/test.sh -run TestQuit ./cmd/borderline
#
# What comes after the name goes to "go test". The files are sent as they are in
# this folder, also the ones that are not committed. Nothing is pushed.
# All agents share one codespace. It is made when there is none, stops five
# minutes after the last test, and is deleted after a week without one. So it
# keeps nothing that is not in this folder too.
set -euo pipefail
repo=blightedodyssey/Hack.s-new title=border-line-tests

if [ $# = 0 ]; then
  echo "Say which packages, such as: tools/cloud/test.sh ./internal/ui" >&2
  exit 2
fi
cd "$(git rev-parse --show-toplevel)"
command -v gh >/dev/null || { echo "This needs GitHub's program gh: https://cli.github.com" >&2; exit 1; }

find_it() {
  gh codespace list -R "$repo" --json name,displayName -q "map(select(.displayName == \"$title\"))[0].name // empty"
}
# Two agents that start at the same time must not make two of them.
exec 9>"${XDG_RUNTIME_DIR:-/tmp}/$title-$UID.lock"
flock 9
if ! name=$(find_it); then
  echo "gh can't see the codespaces. The person has to allow it once, in a terminal:" >&2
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
setsid go test -race -count=1 -timeout 13m "$@" 8>&- &
test=$!
# When nobody listens any more, the test ends too. The next one waits for it.
(trap '' PIPE; while sleep 30 >/dev/null && echo "... still testing"; do :; done; kill -- -$test) 2>/dev/null 8>&- &
beat=$!
code=0; wait $test || code=$?
kill $beat
[ $code = 0 ] && echo "All passed."
# With -e, a line of ~/.bash_logout that fails would make this a failure.
set +e
exit $code
END
)
git ls-files -z -co --exclude-standard |
  while IFS= read -r -d '' file; do
    if [ -e "$file" ] || [ -L "$file" ]; then printf '%s\0' "$file"; fi
  done |
  tar -cz --null -T - |
  gh codespace ssh -c "$name" -- "$(printf 'bash -lc %q test' "$there")$(printf ' %q' "$@")"
