#!/bin/sh
# Makes a small git project to try Border-line on:
#
#	tools/practice/new.sh ~/.agentop/practice
#
# Nothing in it matters. Delete the folder and run this again for a new one.
set -eu
to=${1:?name the folder to make}
if [ -e "$to" ]; then
	echo "$to is already there" >&2
	exit 1
fi
mkdir -p "$(dirname "$to")"
cp -R "$(dirname "$0")/testdata/lemonade" "$to"
cd "$to"
mv go.mod.txt go.mod
git init -q -b main
git add -A
git -c user.name=practice -c user.email=practice@localhost -c commit.gpgsign=false commit -qm "A lemonade stand"
echo "Made $PWD. TRY.md in it has things to ask."
