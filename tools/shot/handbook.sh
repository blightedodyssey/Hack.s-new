#!/bin/bash
# Makes the pictures of the handbook again, with the stand-ins and in a home of
# its own:
#
#	tools/shot/handbook.sh [folder for the pictures]
set -e
cd "$(dirname "$0")/../.."
out=$(realpath "${1:-docs/handbook/pictures}")
t=$(mktemp -d /tmp/pictures-XXXX)
trap 'rm -rf "$t"' EXIT
mkdir -p "$t/bin"
go build -o "$t/bin/borderline" ./cmd/borderline
go build -o "$t/shot" ./tools/shot
for name in claude codex agy; do go build -o "$t/bin/$name" ./tools/fake; done

# in_new HOME-NAME COMMAND... runs a command in the practice project of a new
# home, without anything from this one.
in_new() {
	h=$t/$1
	shift
	mkdir -p "$h/log" "$h/code/first-try"
	env -i HOME="$h" FAKE_LOG="$h/log" PATH="$t/bin:$PATH" LC_ALL=C.UTF-8 TERM=xterm-256color t="$t" out="$out" "$@"
}
git_project='cd ~/code/first-try; git config --global user.name You; git config --global user.email you@example.com
git init -q -b main; printf "one\ntwo\n" > notes.txt; echo "# First try" > README.md; git add .; git commit -qm "First commit"; '
window='"$t/shot" -w 160 -h 45 "$@" -- borderline'
open=(wait:trust sleep:1500ms press:2 press:enter wait:Antigravity wait:asleep sleep:1500ms)
key='press:ctrl+]'
edit=('type:edit notes.txt: add a line' press:enter 'wait:Make this edit?' sleep:1s)
kept=(type:y press:enter 'wait:not in your folder yet')
yes=(sleep:1200ms press:2 press:enter)
put=("${yes[@]}" 'wait:takes that back out' sleep:1s)

in_new a bash -c "$git_project$window" _ wait:trust sleep:1500ms "shot:$out/trust.svg" "${open[@]:2}" sleep:1s "shot:$out/window.svg" \
	"$key" press:a sleep:300ms "shot:$out/all.svg" "$key" press:a "$key" press:1 \
	"$key" press:o 'wait:without asking you' sleep:500ms "shot:$out/auto.svg" press:esc \
	"$key" press:v sleep:2s "shot:$out/owncli.svg" &
in_new b bash -c "$git_project$window" _ "${open[@]}" "${edit[@]}" "shot:$out/question.svg" "${kept[@]}" \
	"$key" press:k 'wait:Not now' "shot:$out/keep.svg" press:esc \
	"$key" press:h 'wait:goes with your next' "shot:$out/who.svg" press:enter 'wait:work, 1 file' sleep:300ms "shot:$out/gift.svg" press:backspace \
	"$key" press:1 "$key" press:k 'wait:Not now' "${put[@]}" "$key" press:x 'wait:Not now' "shot:$out/undo.svg" &
in_new c bash -c "$git_project$window" _ "${open[@]}" 'type:question about the color' press:enter 'wait:Which color' sleep:1s "shot:$out/choice.svg" &
in_new d bash -c "$git_project$window" _ "${open[@]}" "${edit[@]}" "${kept[@]}" "$key" press:2 "${edit[0]}" press:enter 'wait:Make these edits?' sleep:1s "${kept[@]:0:2}" 'wait:line from Codex' sleep:2s \
	"$key" press:k 'wait:Not now' "${put[@]}" "$key" press:1 "$key" press:k 'wait:Not now' "${yes[@]}" 'wait:Two ways to go on' "shot:$out/clash.svg" &
in_new e bash -c "$git_project$window" _ "${open[@]}" 'type:limits please' press:enter wait:Noted sleep:300ms 'type:full 87' press:enter 'wait:a lot to keep' sleep:500ms "shot:$out/numbers.svg" &
in_new f bash -c "$git_project$window" _ "${open[@]}" 'type:crash now' press:enter 'wait:Enter starts it again' sleep:300ms "shot:$out/stopped.svg" press:enter sleep:3s \
	'type:serve a page' press:enter 'wait:still running' "$key" press:q sleep:500ms "shot:$out/quit.svg" &
in_new g bash -c "cd ~/code/first-try; echo hi > notes.txt; $window" _ wait:trust sleep:1500ms press:2 press:enter sleep:3s "shot:$out/held.svg" &
in_new h bash -c "export FAKE_SIGNED_OUT=1; $git_project$window" _ "${open[@]}" "$key" press:2 "$key" press:r 'wait:signed out' sleep:1s "shot:$out/signedout.svg" &
in_new i bash -c "$git_project"'mkdir ~/skill
printf -- "---\nname: tidy-notes\ndescription: Sort the notes by date.\n---\nSort them.\n" > ~/skill/SKILL.md
echo y | borderline skills add ~/skill > ~/said; echo "one more line" >> ~/.agents/skills/tidy-notes/SKILL.md; '"$window" _ \
	wait:trust sleep:1500ms press:2 press:enter 'wait:Start the agents anyway' "shot:$out/changed.svg" &
wrong=0
for job in $(jobs -p); do wait "$job" || wrong=1; done
exit $wrong
