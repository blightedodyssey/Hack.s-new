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
in_new m bash -c "$git_project$lead" _ "${open[@]:0:4}" wait:asleep sleep:1s "$key" press:j 'wait:Leave it as' sleep:1s "shot:$out/modes.svg" press:3 press:enter \
	'wait:The job for both' "${edit[0]}" press:enter 'wait:fights on the left' sleep:1s press:enter 'wait:fights on the right' sleep:1s press:enter \
	'wait:Start both' sleep:1500ms "shot:$out/showdown-start.svg" press:2 press:enter 'wait:Let them work' sleep:1s "shot:$out/showdown-vs.svg" press:enter \
	"$key" press:2 'wait:Make these edits?' sleep:1500ms type:y press:enter "$key" press:3 'wait:Make this edit?' sleep:1500ms type:y press:enter \
	'wait:Both are done' sleep:2s "shot:$out/showdown-result.svg" press:2 press:enter 'wait:Look at what' sleep:1s "shot:$out/showdown-winner.svg" &
# A Night shift. Where nobody knows the heat it rests two minutes between jobs, so
# this takes about five. The stand-in for systemd-inhibit keeps nothing awake.
printf '#!/bin/sh\nexec cat\n' >"$t/bin/systemd-inhibit"
chmod +x "$t/bin/systemd-inhibit"
job() { echo "{\"title\":\"$1\",\"task\":\"$2\",\"done\":\"$3\"}"; }
jobs_tonight="type:call plan_night {\"jobs\":[$(job 'Pick a color for the button' 'question about the color' 'The button has it, and go test ./... passes'),$(job 'Fix the parser' 'run go test ./...' 'go test ./... passes'),$(job 'Tidy the notes' 'slow and careful' 'The notes are sorted'),$(job 'Write the changelog' 'edit notes.txt: add a line' 'It names every change')]}"
in_new n bash -c 'mkdir -p ~/.config/borderline; printf "[tools.claude]\nmode = \"auto\"\n[tools.codex]\nmode = \"auto\"\n" > ~/.config/borderline/config.toml
'"$git_project$lead" _ "${open[@]:0:4}" wait:asleep sleep:1s "$key" press:j 'wait:Leave it as' sleep:1s press:2 press:enter 'wait:Turn on Night shift' sleep:1500ms press:2 press:enter \
	'wait:Border-line · Night shift' sleep:1s "$jobs_tonight" press:enter 'wait:Start this night?' 'wait:Start the night' sleep:1500ms "shot:$out/night-start.svg" press:pgdown press:pgdown sleep:500ms press:down press:enter \
	'wait:0 of 4 finished' 'wait:needs you' sleep:50s sleep:80s 'wait:1 of 4 finished' sleep:125s 'wait:● running' sleep:2s "shot:$out/night-on.svg" \
	"$key" press:j 'wait:End the night' sleep:1s press:3 press:enter 'wait:Morning report' sleep:2s "shot:$out/night-report.svg" press:enter &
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
