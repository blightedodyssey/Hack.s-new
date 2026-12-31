#!/bin/bash
# Makes the pictures of the handbook again, with the stand-ins and in a home of
# its own:
#
#	tools/shot/handbook.sh [folder for the pictures] [file for the front page]
#
# With rsvg-convert and the font JetBrains Mono installed, it also makes the
# picture of the front page, docs/border-line.png unless you name another file.
set -e
cd "$(dirname "$0")/../.."
out=$(realpath "${1:-docs/handbook/pictures}")
front=$(realpath "${2:-docs/border-line.png}")
t=$(mktemp -d /tmp/pictures-XXXX)
trap 'rm -rf "$t"' EXIT
mkdir -p "$t/bin"
go build -o "$t/bin/borderline" ./cmd/borderline
go build -o "$t/shot" ./tools/shot
for name in claude codex agy; do go build -o "$t/bin/$name" ./tools/fake; done

# in_new HOME-NAME COMMAND... runs a command in the practice project of a new
# home, without anything from this one. The orchestrator's service gets a
# folder of its own there, and Antigravity an empty file where it keeps its
# sign-in: Border-line only looks at its name.
in_new() {
	h=$t/$1
	shift
	mkdir -p "$h/log" "$h/code/first-try" "$h/run" "$h/.gemini/antigravity-cli"
	chmod 700 "$h/run"
	: >"$h/.gemini/antigravity-cli/antigravity-oauth-token"
	env -i HOME="$h" FAKE_LOG="$h/log" PATH="$t/bin:$PATH" LC_ALL=C.UTF-8 TERM=xterm-256color XDG_RUNTIME_DIR="$h/run" t="$t" out="$out" front="$front" "$@"
}
git_project='cd ~/code/first-try; git config --global user.name You; git config --global user.email you@example.com
git init -q -b main; printf "one\ntwo\n" > notes.txt; echo "# First try" > README.md; git add .; git commit -qm "First commit"; '
window='"$t/shot" -w 160 -h 45 "$@" -- borderline'
# The orchestrator's window goes on in its service, which is ended after it.
lead='"$t/shot" -w 160 -h 45 "$@" -- borderline orchestrator; s=$?; echo y | borderline service stop >/dev/null; exit $s'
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
	'type:serve a page' press:enter 'wait:still running' "$key" press:q 'wait:Stop and quit' sleep:500ms "shot:$out/quit.svg" &
in_new g bash -c "cd ~/code/first-try; echo hi > notes.txt; $window" _ wait:trust sleep:1500ms press:2 press:enter sleep:3s "shot:$out/held.svg" &
in_new h bash -c "export FAKE_SIGNED_OUT=1; $git_project$window" _ "${open[@]}" "$key" press:2 "$key" press:r 'wait:signed out' sleep:1s "shot:$out/signedout.svg" &
in_new i bash -c "$git_project"'mkdir ~/skill
printf -- "---\nname: tidy-notes\ndescription: Sort the notes by date.\n---\nSort them.\n" > ~/skill/SKILL.md
echo y | borderline skills add ~/skill > ~/said; echo "one more line" >> ~/.agents/skills/tidy-notes/SKILL.md; '"$window" _ \
	wait:trust sleep:1500ms press:2 press:enter 'wait:Start the agents anyway' "shot:$out/changed.svg" &
# The stand-in for the agent that leads is told which threads to give out. A
# real agent writes that itself, from what you asked for.
threads() { echo "type:call start_threads {\"threads\":[{\"title\":\"$1\",\"task\":\"$2\",\"kind\":\"$3\",\"size\":\"small\"}]}"; }
in_new j bash -c "$git_project$lead" _ "${open[@]:0:4}" wait:asleep sleep:1s "$(threads 'Add a line to notes.txt' 'edit notes.txt: add a line at the end' 'small change')" press:enter \
	'wait:Start this thread?' sleep:1500ms "shot:$out/lead-plan.svg" type:y press:enter 'wait:All threads are through.' sleep:1s "shot:$out/lead-through.svg" \
	type:y press:enter 'wait:Put 1 file there' sleep:1s "shot:$out/lead-keep.svg" &
in_new k bash -c "$git_project$lead" _ "${open[@]:0:4}" wait:asleep sleep:1s "$(threads 'Run the tests' 'run make test' tests)" press:enter \
	'wait:Start this thread?' sleep:1500ms type:y press:enter 'wait:Click here to answer' sleep:1s "shot:$out/lead-helper.svg" \
	"$key" press:g 'wait:Keep 1' sleep:500ms "shot:$out/lead-helpers.svg" press:esc sleep:500ms "$key" press:q 'wait:Leave it running' sleep:500ms "shot:$out/lead-quit.svg" press:esc &
# A Showdown of Codex and Claude Code, up to the winner.
in_new m bash -c "$git_project$lead" _ "${open[@]:0:4}" wait:asleep sleep:1s "$key" press:j 'wait:Leave it as' sleep:1s "shot:$out/modes.svg" press:5 press:enter \
	'wait:The job for both' "${edit[0]}" press:enter 'wait:fights on the left' sleep:1s press:enter 'wait:fights on the right' sleep:1s press:enter \
	'wait:Start both' sleep:1500ms "shot:$out/showdown-start.svg" press:2 press:enter 'wait:Let them work' sleep:1s "shot:$out/showdown-vs.svg" press:enter \
	"$key" press:2 'wait:Make these edits?' sleep:1500ms type:y press:enter "$key" press:3 'wait:Make this edit?' sleep:1500ms type:y press:enter \
	'wait:Both are done' sleep:2s "shot:$out/showdown-result.svg" press:2 press:enter 'wait:Look at what' sleep:1s "shot:$out/showdown-winner.svg" &
# Blueprint: the start box, the map with a part that doesn't fit, and the box of a part.
parts='type:call change_map {"set":[{"name":"Notes","for":"What you write down, one line for each thing.","files":["notes.txt","README.md"],"done_when":"your lines are in it"},{"name":"Search","for":"Finds a line again.","files":["search.sh"],"done_when":"it finds a line that is there","check":"sh search.sh one","needs":["Notes"]},{"name":"Reminders","for":"Tells you when a line has a date of today.","files":["remind.sh"],"done_when":"it shows a line of today","needs":["Notes"]},{"name":"Weekly mail","for":"Sends you what is new once a week.","files":["mail"],"done_when":"a mail arrives","needs":["Search","Reminders"]}]}'
in_new n bash -c "$git_project"'(until [ -e "$t/agreed" ]; do sleep .2; done; echo old > leftover.txt) & '"$lead" _ "${open[@]:0:4}" wait:asleep sleep:1s "$key" press:j 'wait:Leave it as' sleep:1s press:2 press:enter \
	'wait:begin from' sleep:1s press:2 press:enter 'wait:Draw a map of this' sleep:1500ms "shot:$out/blueprint-start.svg" size:160x56 press:2 press:enter 'wait:is not done. Go on' sleep:1500ms \
	"$parts" press:enter 'wait:On the map now' 'wait:is not done. Go on' sleep:1500ms 'type:call done_drawing {"next":"Search","why":"All that it needs is there."}' press:enter \
	'wait:and no yes yet' sleep:2s press:down press:down press:down sleep:500ms press:enter 'wait:of 4 built' sleep:2s "shot:$out/blueprint-map.svg" \
	"shot:$t/agreed" press:esc sleep:2s "$key" press:j 'wait:Show the map' sleep:1s press:2 press:enter 'wait:The map of' sleep:2s press:up sleep:300ms press:enter 'wait:I looked' sleep:1s press:3 press:enter \
	'wait:Not yet' "${yes[@]}" 'wait:1 of 4 built, 1 not' sleep:2s "shot:$out/blueprint-light.svg" press:down sleep:300ms press:enter 'wait:Build this part' sleep:500ms "shot:$out/blueprint-part.svg" &
# The front page: one agent wrote something, another checks it, the third asks.
if command -v rsvg-convert >/dev/null && fc-list | grep -q 'JetBrains Mono'; then
	in_new l bash -c "$git_project"'"$t/shot" -w 132 -h 38 "$@" -- borderline && rsvg-convert -z 1.6 "$t/front.svg" -o "$front"' _ "${open[@]}" "${edit[@]}" type:y press:enter 'wait:Ctrl+] k' sleep:500ms \
		"$key" press:h 'wait:goes with your next' press:enter 'wait:work, 1 file' 'type:slow test it' press:enter sleep:1500ms \
		"$key" press:3 'type:run go test ./...' press:enter 'wait:Allow this Antigravity' sleep:2s "shot:$t/front.svg" &
else
	echo "No rsvg-convert or JetBrains Mono, so the picture of the front page stays as it is." >&2
fi
wrong=0
for job in $(jobs -p); do wait "$job" || wrong=1; done
exit $wrong
