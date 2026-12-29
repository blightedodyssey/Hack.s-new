#!/usr/bin/env bash
# Runs a project's tests once and prints a short result. The full output goes
# to a file, which is deleted by a later run after a day.
#
#   run-tests.sh [options for the project's own test tool]
set -uo pipefail

most=60 # lines to print about failures
before=0

# part is set when only some of the tests should run.
part=
for word; do [[ $word == -* ]] || part=1; done

here() { [ -e "$1" ]; }
script() { here package.json && grep -qE '"test"[[:space:]]*:' package.json; }
# below adds the Go modules in folders below that have tests to the others.
others=
below() {
	while IFS= read -r f; do
		[ -z "$(find "${f%/*}" -name '*_test.go' -print -quit)" ] || others+=", ${f#./}"
	done < <(find . \( -name '[._]?*' -o -name testdata -o -name vendor -o -name node_modules \) -prune -o -path './*/go.mod' -print | sort)
}
# show is what to look for in the output when tests fail, and after is how many
# lines behind it belong to it. Tools can also end well without a single test:
# none is what they say then, and some is what they say when a test did run.
# mine are the files that belong to the tool.
if here go.mod; then
	run=(go test) after=8 mine=go.mod part=
	show='--- FAIL|^panic: |^fatal error: |^flag provided but not defined|^[^ ]+\.Test[^ ]*\(|^# |DATA RACE|\[(build|setup) failed\]'
	none='\[no tests to run\]|\[no test files\]' some='(^|")ok '
	# Unless a package is named, go tests only this folder. The value of an
	# option can be the next word, which is no package then. After an option that
	# go does not know, no word is one.
	named='' own='' list=''
	for ((i = 1; i <= $#; i++)); do
		word=${!i} word=${word/#--/-} word=${word/#-test./-}
		# With these a test speaks before its result, and go says which it skipped.
		case $word in -v | -v=[1Tt]* | -json | -json=[1Tt]*) before=8 none+='|--- SKIP' some='--- PASS' ;; esac
		case $word in -run* | -skip* | -list* | -bench | -bench=* | -fuzz | -fuzz=* | -C*) part=1 ;; esac
		case $word in
		-list) list=1 i=$((i + 1)) ;;
		-list=*) list=1 ;;
		-a | -artifacts | -asan | -benchmem | -buildvcs | -c | -cover | -failfast | -fullpath | -json | -linkshared | -modcacherw | -msan | -n | -race | -short | -trimpath | -v | -work | -x) ;;
		-C | -asmflags | -bench | -benchtime | -blockprofile | -blockprofilerate | -buildmode | -compiler | -count | -covermode | -coverpkg | -coverprofile | -cpu | -cpuprofile | -exec | -fuzz | -fuzzminimizetime | -fuzztime | -gccgoflags | -gcflags | -installsuffix | -ldflags | -memprofile | -memprofilerate | -mod | -modfile | -mutexprofile | -mutexprofilefraction | -o | -outputdir | -overlay | -p | -parallel | -pgo | -pkgdir | -run | -shuffle | -skip | -tags | -timeout | -toolexec | -trace | -vet) i=$((i + 1)) ;;
		-*=*) ;;
		-args) break ;;
		-*) own=1 ;;
		*) [ -n "$own" ] || named=1; [ -n "$own" ] || [ "$word" = ./... ] || part=1 ;;
		esac
	done
	[ -z "$list" ] || none='' # whatever it says then, it ran none
	if [ -z "$named" ]; then
		case ${1:-} in # go wants this one first
		-C | --C) set -- "${@:1:2}" ./... "${@:3}" ;;
		-C=* | --C=*) set -- "$1" ./... "${@:2}" ;;
		*) set -- ./... "$@" ;;
		esac
	fi
elif here Cargo.toml; then
	run=(cargo test) after=6 mine=Cargo.toml
	[[ " $* " == *" --no-fail-fast "* ]] || run+=(--no-fail-fast) # it takes it only once
	# In a workspace with a package of its own, cargo tests only that one.
	if grep -q '^\[workspace' Cargo.toml && ! grep -q '^default-members' Cargo.toml; then
		case " $* " in *" -p"* | *" --package"* | *" --workspace "* | *" --all "* | *" --manifest-path"*) ;; *) run+=(--workspace) ;; esac
	fi
	show='^error|panicked at|^test .* FAILED|^test result: FAILED'
	none='^test result: ok\. 0 passed' some='^test result: .* [1-9][0-9]* passed'
elif script; then
	run=(npm test) mine=package.json
	if here pnpm-lock.yaml; then run=(pnpm test); elif here yarn.lock; then run=(yarn test); elif here bun.lock || here bun.lockb; then run=(bun run test); fi
	# npm keeps options for itself unless they come after two dashes.
	[ $# -eq 0 ] || [ "${run[0]}" != npm ] || run+=(--)
	after=8
	show='✕|✖|×|●|^not ok|^ *FAIL|Error:'
	none='^(#|ℹ) (tests|pass) 0$|^ *0 passing|[Nn]o tests? (files? )?found|^ *Tests:? +([0-9]+ (skipped|todo)[ ,|]+)+(\(|[0-9]+ total)'
	some='^(#|ℹ) pass [1-9]|[1-9][0-9]* (tests? )?(pass|passed|passing)\b'
	# When no name fits, node counts each file as a test that passed.
	[[ "$*" != *--test-name-pattern* && "$*" != *--test-skip-pattern* ]] || files='^(ok [0-9]+ -|✔) [^ ]*\.[cm]?[jt]sx?( \([0-9.]+ms\))?$'
elif here gradlew || here build.gradle || here build.gradle.kts; then
	run=(gradle test --continue) after=6 mine='build\.gradle.*|pom.xml'
	here gradlew && run=(./gradlew test --continue)
	show='FAILED|error:|What went wrong'
	none='[tT]est NO-SOURCE$' some='[tT]est( UP-TO-DATE| FROM-CACHE)?$'
elif here pom.xml; then
	run=(mvn -B --fail-at-end test) after=3 mine=pom.xml
	here mvnw && run=(./mvnw -B --fail-at-end test)
	show='^\[ERROR\]'
	none='No tests to run|Tests run: ([0-9]+),.*Skipped: \1(,|$)' some='Tests run: [1-9]'
elif here pyproject.toml || here pytest.ini || here setup.py || here tox.ini; then
	run=(python3 -m pytest) after=0 mine='pyproject.toml|setup.py|pytest.ini|tox.ini'
	show='^(FAILED|ERROR|E  )|^[^ ]+\.py:[0-9]+: |: error: '
	none='^(=+ )?(no tests ran|([0-9]+ (skipped|deselected|warnings?)(, )?)+) in' some='^(=+ )?([0-9]+ [a-z]+, )*[1-9][0-9]* (passed|xfailed|xpassed)'
else
	! here go.work || below
	[ -z "$others" ] || { echo "Not run: tests that belong to ${others#, }. Run them by themselves."; exit 2; }
	echo "No tests found: there is no go.mod, Cargo.toml, package.json with a test script, Gradle or Maven file, or pyproject.toml in $PWD."
	exit 2
fi

# A folder can hold a second project, for example the web part of a server.
for f in Cargo.toml package.json build.gradle build.gradle.kts pom.xml pyproject.toml setup.py pytest.ini tox.ini; do
	if [ -n "$part" ] || ! here "$f" || [[ $f =~ ^($mine)$ ]]; then continue; fi
	[ $f != package.json ] || script || continue
	others+=", $f"
done
# Go leaves out the modules in folders below, also with a go.work.
if [ -z "$part" ] && { here go.mod || here go.work; }; then below; fi
others=${others:+"Not run: tests that belong to ${others#, }. Run them by themselves."}

tmp=${TMPDIR:-/tmp}
find "$tmp" -maxdepth 1 -type f -user "$(id -u)" -name 'borderline-tests.*' -mmin +1440 -delete 2>/dev/null
if ! log=$(mktemp "$tmp/borderline-tests.XXXXXXXX" 2>/dev/null); then
	echo "Not run: nothing can be written to $tmp, and tests need that. Ask the person to let this same command write files."
	exit 2
fi

# plain is the output without colors, which only cost space, and without the
# bytes that would make it look like something else than text.
plain() { tr -d '\000' <"$log" | sed 's/\x1b\[[0-9;]*[A-Za-z]//g'; }

start=$SECONDS
"${run[@]}" "$@" >"$log" 2>&1 </dev/null
code=$?
took=$((SECONDS - start))
lines=$(wc -l <"$log")

# says counts the lines that say $1 and not $2. When go is not asked for a
# package by name, it says some lines earlier that there was nothing to run.
says() { plain | sed -E '/warning: no tests to run/,/(^|")ok /s/(^|")ok /\1[no tests to run] /' | grep -avE -- "$2" | grep -acE -- "$1"; }

ran=$(says "$some" "$none")
if [ -n "${files:-}" ]; then
	passed=$(plain | sed -nE 's/^(#|ℹ) pass ([0-9]+)$/\2/p' | awk '{ n += $1 } END { if (NR) print n }')
	[ -z "$passed" ] || [ "$passed" -gt "$(says "$files" 'a^')" ] || ran=0 none=''
fi
# pytest ends with 5 when there was nothing to run, the others with 0.
if [[ "$code ${run[*]}" == "5 "*pytest* ]] || [[ $code == 0 && $ran == 0 && $(says "$none" 'a^') != 0 ]]; then
	echo "NO TESTS RAN, so nothing was checked: ${run[*]} $*"
	[ -z "$others" ] || echo "$others"
	echo "Full output, $lines lines: $log"
	exit 3
fi
if [ $code -eq 0 ]; then
	echo "PASSED in $took s: ${run[*]} $*"
	[ "$ran" -gt 0 ] || echo "But the output does not say that any test ran. Look into it before you count on this."
	[ -z "$others" ] || echo "$others"
	echo "Full output, $lines lines: $log"
	exit 0
fi
echo "FAILED with code $code in $took s: ${run[*]} $*"
[ -z "$others" ] || echo "$others"
echo
found=$(plain | grep -aE -B "$before" -A "$after" -- "$show" | grep -avE '^(--|=== (RUN|PAUSE|CONT|NAME).*|--- PASS.*|ok  .*|\?   .*)$' | cut -c 1-300)
[ -n "$found" ] || found=$(plain | tail -n 30 | cut -c 1-300)
head -n "$most" <<<"$found"
rest=$(($(wc -l <<<"$found") - most))
[ $rest -le 0 ] || echo "... and $rest more lines about failures"
echo
echo "Full output, $lines lines: $log"
exit $code
