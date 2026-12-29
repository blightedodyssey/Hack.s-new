package skills

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// starts runs the script of a starter skill in a folder, with stand-ins for
// the tools it calls. Each stand-in is the body of a shell script.
func starts(t *testing.T, script, dir string, tools map[string]string, args ...string) (string, int) {
	t.Helper()
	bin, tmp := t.TempDir(), t.TempDir()
	for name, body := range tools {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/bash\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at, err := filepath.Abs(filepath.Join("starter", script))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{at}, args...)...)
	cmd.Dir = dir
	// Without the settings of whoever runs this test.
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TMPDIR="+tmp, "LC_ALL=C", "GOFLAGS=")
	out, err := cmd.CombinedOutput()
	if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
		t.Fatal(err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

const runTests = "run-tests-and-show-failures/scripts/run-tests.sh"

func TestRunTests(t *testing.T) {
	// What the tools really say, as recorded on 27 December 2026.
	for _, c := range []struct {
		name, project, tool, says string
		ends, want                int
		has, hasNot               string
	}{
		{"go", "go.mod", "go", "ok  \tx\t0.002s\n?   \tx/y\t[no test files]", 0, 0, "PASSED", ""},
		{"go, from its cache", "go.mod", "go", "ok  \tx\t(cached)\nok  \tx/y\t0.1s [no tests to run]", 0, 0, "PASSED", ""},
		{"go, a wrong name", "go.mod", "go", "ok  \tx\t0.002s [no tests to run]\n?   \tx/y\t[no test files]", 0, 3, "NO TESTS RAN", "PASSED"},
		{"go, a wrong name in this folder", "go.mod", "go", "testing: warning: no tests to run\nPASS\nok  \tx\t0.003s", 0, 3, "NO TESTS RAN", "PASSED"},
		{"go, a wrong name in one of two", "go.mod", "go", "testing: warning: no tests to run\nPASS\nok  \tx\t0.003s [no tests to run]\n--- PASS: TestA (0.00s)\nPASS\nok  \ty\t0.003s", 0, 0, "PASSED", "But the output"},
		{"go, nothing to run as JSON", "go.mod", "go", `{"Action":"output","Output":"testing: warning: no tests to run\n"}` + "\n" + `{"Action":"output","Output":"ok  \tx\t0.1s\n"}`, 0, 3, "NO TESTS RAN", ""},
		{"go, as JSON", "go.mod", "go", `{"Action":"output","Output":"ok  \tx\t0.1s\n"}` + "\n" + `{"Action":"output","Output":"ok  \ty\t0.1s [no tests to run]\n"}`, 0, 0, "PASSED", ""},
		{"go fails", "go.mod", "go", "=== RUN   TestA\n--- FAIL: TestA (0.00s)\n    a_test.go:3: bad\xff\x00line\nok  \ty\t0.1s\nFAIL", 1, 1, "bad\xffline", "=== RUN"},
		{"go skips all", "go.mod", "go", "=== RUN   TestA\n--- SKIP: TestA (0.00s)\nPASS\nok  \tx\t0.002s", 0, 0, "PASSED", ""}, // only known with -v
		{"rust", "Cargo.toml", "cargo", "running 2 tests\ntest result: ok. 2 passed; 0 failed; 1 ignored\nrunning 0 tests\ntest result: ok. 0 passed; 0 failed", 0, 0, "PASSED", "But the output"},
		{"rust, a wrong name", "Cargo.toml", "cargo", "running 0 tests\ntest result: ok. 0 passed; 0 failed", 0, 3, "NO TESTS RAN", ""},
		{"rust ignores all", "Cargo.toml", "cargo", "running 1 test\ntest good ... ignored\ntest result: ok. 0 passed; 0 failed; 1 ignored", 0, 3, "NO TESTS RAN", ""},
		{"node", "package.json", "npm", "ℹ tests 1\nℹ pass 1", 0, 0, "PASSED", "But the output"},
		{"node skips all", "package.json", "npm", "# tests 1\n# suites 0\n# pass 0\n# fail 0\n# skipped 1", 0, 3, "NO TESTS RAN", ""},
		{"node without tests", "package.json", "npm", "TAP version 13\n1..0\n# tests 0\n# pass 0", 0, 3, "NO TESTS RAN", ""},
		{"node with something else", "package.json", "npm", "all good", 0, 0, "But the output does not say that any test ran", ""},
		{"jest", "package.json", "npm", "PASS ./a.test.js\nTests:       1 skipped, 1 passed, 2 total", 0, 0, "PASSED", "But the output"},
		{"jest, a wrong name", "package.json", "npm", "Test Suites: 1 skipped, 0 of 1 total\nTests:       1 skipped, 1 total\nSnapshots:   0 total", 0, 3, "NO TESTS RAN", ""},
		{"jest without tests", "package.json", "npm", "No tests found, exiting with code 0", 0, 3, "NO TESTS RAN", ""},
		{"vitest", "package.json", "npm", " Test Files  1 passed (1)\n      Tests  1 passed (1)", 0, 0, "PASSED", "But the output"},
		{"vitest, a wrong name", "package.json", "npm", " Test Files  1 skipped (1)\n      Tests  1 skipped (1)", 0, 3, "NO TESTS RAN", ""},
		{"vitest without tests", "package.json", "npm", "No test files found, exiting with code 0", 0, 3, "NO TESTS RAN", ""},
		{"mocha, a wrong name", "package.json", "npm", "\n\n  0 passing (1ms)\n", 0, 3, "NO TESTS RAN", ""},
		{"bun", "package.json", "npm", " 1 pass\n 0 fail", 0, 0, "PASSED", "But the output"},
		{"gradle", "build.gradle", "gradle", "> Task :testClasses UP-TO-DATE\n> Task :test", 0, 0, "PASSED", ""},
		{"gradle without tests", "build.gradle", "gradle", "> Task :testClasses UP-TO-DATE\n> Task :test NO-SOURCE", 0, 3, "NO TESTS RAN", ""},
		{"maven", "pom.xml", "mvn", "[INFO] No tests to run.\n[WARNING] Tests run: 12, Failures: 0, Errors: 0, Skipped: 1", 0, 0, "PASSED", "But the output"},
		{"maven skips all", "pom.xml", "mvn", "[WARNING] Tests run: 1, Failures: 0, Errors: 0, Skipped: 1, Time elapsed: 0.02 s -- in ATest\n[WARNING] Tests run: 1, Failures: 0, Errors: 0, Skipped: 1", 0, 3, "NO TESTS RAN", ""},
		{"maven without tests", "pom.xml", "mvn", "[INFO] No tests to run.\n[INFO] BUILD SUCCESS", 0, 3, "NO TESTS RAN", ""},
		{"python", "pytest.ini", "python3", ".  [100%]\n1 passed, 1 deselected in 0.01s", 0, 0, "PASSED", ""},
		{"python, a wrong name", "pytest.ini", "python3", "\n1 deselected in 0.00s", 5, 3, "NO TESTS RAN", ""},
		{"python says nothing", "pytest.ini", "python3", "", 5, 3, "NO TESTS RAN", ""},
		{"python skips all", "pytest.ini", "python3", "ss  [100%]\n2 skipped, 1 deselected in 0.01s", 0, 3, "NO TESTS RAN", ""},
		{"python with more to say", "pytest.ini", "python3", "=== 1 passed, 1 warning in 0.01s ===", 0, 0, "PASSED", "But the output"},
		{"python skips all, with more to say", "pytest.ini", "python3", "=== 1 skipped, 1 warning in 0.01s ===", 0, 3, "NO TESTS RAN", ""},
		{"python with an option it lacks", "pytest.ini", "python3", "ERROR: usage: python -m pytest [options]\npython -m pytest: error: unrecognized arguments: -n", 4, 4, "error: unrecognized arguments: -n", ""},
		{"go ends by itself", "go.mod", "go", "fatal error: stack overflow\n\n" + strings.Repeat("goroutine\n", 40) + "m.TestDeep(0x1)\n" + strings.Repeat("goroutine\n", 40), 1, 1, "fatal error: stack overflow", ""},
		{"go ends in a test", "go.mod", "go", "fatal error: stack overflow\n\n" + strings.Repeat("goroutine\n", 40) + "m.TestDeep(0x1)\n" + strings.Repeat("goroutine\n", 40), 1, 1, "m.TestDeep(0x1)", ""},
		{"python only lists", "pytest.ini", "python3", "test_a.py::test_a\n\n1 test collected in 0.00s", 0, 0, "But the output does not say that any test ran", ""},
		{"python fails", "pytest.ini", "python3", "E   assert 1 == 2\ntest_a.py:1: AssertionError\nFAILED test_a.py::test_a", 1, 1, "E   assert 1 == 2", ""},
		{"nothing to look for", "go.mod", "go", "go: no such tool", 2, 2, "go: no such tool", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			said := filepath.Join(t.TempDir(), "said")
			if err := os.WriteFile(said, []byte(c.says+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			tool := map[string]string{c.tool: "cat '" + said + "'; exit " + string(rune('0'+c.ends))}
			out, code := starts(t, runTests, folder(t, map[string]string{c.project: `{"scripts": {"test": "x"}}`}), tool)
			if code != c.want || !strings.Contains(out, c.has) || c.hasNot != "" && strings.Contains(out, c.hasNot) || strings.Contains(out, "null byte") {
				t.Errorf("ended with %d:\n%s", code, out)
			}
			_, log, _ := strings.Cut(out, " lines: ")
			if b, err := os.ReadFile(strings.TrimSpace(log)); err != nil || string(b) != c.says+"\n" {
				t.Errorf("%v: the full output is not in the file it names:\n%s", err, out)
			}
		})
	}
	if out, code := starts(t, runTests, t.TempDir(), nil); code != 2 || !strings.HasPrefix(out, "No tests found") {
		t.Errorf("%d %s", code, out)
	}
}

// The same with the real go, which speaks in another order with -v.
func TestRunTestsWithGo(t *testing.T) {
	dir := folder(t, map[string]string{
		"go.mod":         "module x\n",
		"a_test.go":      "package x\n\nimport \"testing\"\n\nfunc TestGood(t *testing.T) {}\nfunc TestLazy(t *testing.T) { t.Skip() }\n",
		"y/b_test.go":    "package y\n\nimport (\n\t\"flag\"\n\t\"testing\"\n)\n\nvar _ = flag.Bool(\"update\", false, \"\")\n\nfunc TestBad(t *testing.T) { t.Error(\"the reason\") }\nfunc TestIdle(t *testing.T) { t.Skip() }\n",
		"z/z.go":         "package z\n",
		"loud/l_test.go": "package loud\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc TestLoud(t *testing.T) { fmt.Print(\"hello\") }\n",
	})
	for args, want := range map[string]string{
		"":                       "the reason",
		"./... -v":               "the reason",
		"./... -v -run TestGood": "PASSED",
		"-v -run TestLazy":       "NO TESTS RAN",
		// Without a name of a package it is all of them.
		"-count=1":                "the reason",
		"-race --timeout 50s":     "the reason",
		"-v .":                    "PASSED",
		"-run . ./y":              "the reason",
		"-args ./x":               "the reason",
		"-artifacts -run TestBad": "the reason",
		// An option of a test. It needs the names of the packages that know it.
		"-update -run TestBad":     "go test ./... -update -run TestBad\n\nflag provided but not defined: -update",
		"-update -run TestBad ./y": "go test ./... -update",
		"./y -update -run TestBad": "the reason",
		// It can stand before one of go, which counts all the same.
		"./y -update -v -run TestBad":  "the reason",
		"./y -update -run TestIdle -v": "NO TESTS RAN",
		"-shuffle=on -update -count 1": "go test ./... -shuffle=on",
		"./... -run TestGoood":         "NO TESTS RAN",
		"-run TestGoood":               "NO TESTS RAN",
		"-list .":                      "NO TESTS RAN",
		"--list .":                     "NO TESTS RAN",
		"-v -list=. .":                 "NO TESTS RAN",
		// One without tests beside one that passes, in each way to say it.
		"-v . ./z":              "PASSED",
		"--v -json . ./z":       "PASSED",
		"-json -run TestLazy .": "NO TESTS RAN",
		"-v ./loud":             "PASSED",
		// Go wants this one first.
		"-C y":           "the reason",
		"-C=y -count=1":  "the reason",
		"--C z -count=1": "NO TESTS RAN",
	} {
		if out, _ := starts(t, runTests, dir, nil, strings.Fields(args)...); !strings.Contains(out, want) || strings.Contains(out, "TestGood (") {
			t.Errorf("%s:\n%s", args, out)
		}
	}
}

func TestRunTestsWithOptions(t *testing.T) {
	for _, c := range []struct {
		project, tool, says, args, want string
	}{
		// npm would keep them for itself.
		{"package.json", "npm", `echo "npm: $*"`, "--grep x", "npm: test -- --grep x\n"},
		{"go.mod", "go", `echo "go: $*"`, "./a", "go: test ./a\n"},
		{"Cargo.toml", "cargo", `echo "cargo: $*"`, "a_test", "cargo: test --no-fail-fast --workspace a_test\n"},
		{"Cargo.toml", "cargo", `echo "cargo: $*"`, "-p a", "cargo: test --no-fail-fast -p a\n"},
		{"Cargo.toml", "cargo", `echo "cargo: $*"`, "-p a --no-fail-fast", "cargo: test -p a --no-fail-fast\n"},
		// All of a project, also after the first part that fails.
		{"build.gradle", "gradle", `echo "gradle: $*"`, "", "gradle: test --continue\n"},
		{"pom.xml", "mvn", `echo "mvn: $*"`, "", "mvn: -B --fail-at-end test\n"},
		// What makes it worth having.
		{"go.mod", "go", `for i in $(seq 200); do echo "--- FAIL: Test$i"; done`, "", "--- FAIL: Test60\n... and 140 more lines"},
	} {
		dir := folder(t, map[string]string{c.project: "[workspace]\nmembers = []\n# \"test\":"})
		if out, _ := starts(t, runTests, dir, map[string]string{c.tool: c.says + "; exit 1"}, strings.Fields(c.args)...); !strings.Contains(out, c.want) {
			t.Errorf("%s %s:\n%s", c.tool, c.args, out)
		}
	}
}

// Node counts a file as a test that passed when no name in it fits.
func TestRunTestsByNameWithNode(t *testing.T) {
	const wrong = "1..0\nok 1 - a.test.js\nok 2 - b.test.mjs\n# tests 2\n# pass 2"
	for _, c := range []struct{ says, args, want string }{
		{wrong, "--test-name-pattern=nope", "NO TESTS RAN"},
		{"✔ a.test.js (39.8ms)\nℹ tests 1\nℹ pass 1", "--test-skip-pattern .", "NO TESTS RAN"},
		{"✔ good (0.6ms)\n✔ a.test.js (39.8ms)\nℹ tests 2\nℹ pass 2", "--test-name-pattern=good", "PASSED"},
		// More than one run, another test tool or none of node's own lines, and a
		// test with such a name.
		{"ok 1 - a.test.js\n# pass 1\n✔ good (0.6ms)\nℹ pass 1\nok 1 - a.test.js\n# pass 1", "--test-name-pattern=good", "PASSED"},
		{"1 pass", "--test-name-pattern=good", "PASSED"},
		{".", "--test-name-pattern=good", "PASSED"},
		{"✔ finds index.js (0.6ms)\nℹ pass 1", "--test-name-pattern=finds", "PASSED"},
		// Without a name they can be files that test something by themselves.
		{wrong, "", "PASSED"},
	} {
		dir := folder(t, map[string]string{"package.json": `{"scripts": {"test": "node --test"}}`})
		if out, _ := starts(t, runTests, dir, map[string]string{"npm": "echo '" + c.says + "'"}, strings.Fields(c.args)...); !strings.HasPrefix(out, c.want) {
			t.Errorf("%s:\n%s", c.args, out)
		}
	}
}

// A folder can hold more than one project.
func TestRunTestsOfOneProject(t *testing.T) {
	both := map[string]string{"go.mod": "", "package.json": `{"scripts": {"test": "jest"}}`, "pyproject.toml": ""}
	tool := map[string]string{"go": "echo 'ok  \tx\t0.1s'"}
	const note = "Not run: tests that belong to package.json, pyproject.toml."
	if out, _ := starts(t, runTests, folder(t, both), tool); !strings.Contains(out, note) {
		t.Error(out)
	}
	for args, all := range map[string]bool{
		"-v": true, "-count 1": true, "./...": true, "-C=.": false, "./a": false, "-run X": false, "-skip=X": false,
	} {
		if out, _ := starts(t, runTests, folder(t, both), tool, strings.Fields(args)...); strings.Contains(out, note) != all {
			t.Errorf("%s:\n%s", args, out)
		}
	}
	delete(both, "pyproject.toml")
	both["tox.ini"] = ""
	if out, _ := starts(t, runTests, folder(t, both), tool); !strings.Contains(out, "package.json, tox.ini.") {
		t.Error(out)
	}
	delete(both, "tox.ini")
	both["package.json"] = "{}"
	if out, _ := starts(t, runTests, folder(t, both), tool); strings.Contains(out, "Not run") {
		t.Errorf("there are no others:\n%s", out)
	}
	// It takes the one that has tests.
	delete(both, "go.mod")
	both["setup.py"] = ""
	if out, _ := starts(t, runTests, folder(t, both), map[string]string{"python3": "echo '1 passed in 0.1s'"}); !strings.HasPrefix(out, "PASSED in 0 s: python3 -m pytest") {
		t.Error(out)
	}
	// A word is no script.
	word := map[string]string{"package.json": `{"keywords": ["test"]}`}
	if out, code := starts(t, runTests, folder(t, word), nil); code != 2 || !strings.HasPrefix(out, "No tests found") {
		t.Errorf("%d %s", code, out)
	}
	word["go.mod"] = ""
	if out, _ := starts(t, runTests, folder(t, word), tool); strings.Contains(out, "Not run") {
		t.Error(out)
	}
	// Go does not test the modules in folders below.
	both = map[string]string{
		"go.mod": "", "tools/gen/go.mod": "", "tools/gen/x/a_test.go": "", "docs/go.mod": "",
		"testdata/a/go.mod": "", "testdata/a/a_test.go": "", ".old/go.mod": "", ".old/a_test.go": "",
	}
	if out, _ := starts(t, runTests, folder(t, both), tool); !strings.Contains(out, "Not run: tests that belong to tools/gen/go.mod. ") {
		t.Error(out)
	}
	delete(both, "go.mod")
	both["go.work"] = ""
	if out, code := starts(t, runTests, folder(t, both), tool); code != 2 || out != "Not run: tests that belong to tools/gen/go.mod. Run them by themselves.\n" {
		t.Errorf("only a go.work: %d %s", code, out)
	}
	both["package.json"] = `{"scripts": {"test": "x"}}`
	if out, _ := starts(t, runTests, folder(t, both), map[string]string{"npm": "echo '1 passed'"}); !strings.Contains(out, "Not run: tests that belong to tools/gen/go.mod. ") {
		t.Error(out)
	}
}

func TestExplainChecks(t *testing.T) {
	const script = "explain-failed-github-checks/scripts/explain-checks.sh"
	// A stand-in for gh, which answers what GitHub would after --jq.
	gh := func(runs, jobs, log string) map[string]string {
		return map[string]string{"gh": `case "$*" in
*/actions/runs\ *) ` + runs + `;;
*/actions/runs/7/jobs*) ` + jobs + `;;
*/actions/jobs/8/logs*) ` + log + `;;
*) echo "not expected: $*"; exit 1;;
esac`}
	}
	const (
		run  = `printf '7\tfailure\tabc1234\t2026-12-27T20:00:00Z\tCI\n5\tsuccess\tabc1234\t2026-12-27T20:00:00Z\tLint\n'`
		job  = `printf '8\ttest\tRun go test\n'`
		log  = `printf '2026-12-27T20:00:00.1Z ok  \tx\n2026-12-27T20:00:01.1Z --- FAIL: TestA\n2026-12-27T20:00:01.2Z     bad\377\000line\n'`
		down = `echo 'gh: Service Unavailable (HTTP 503)'; exit 1`
	)
	for name, c := range map[string]struct {
		tools       map[string]string
		code        int
		has, hasNot string
	}{
		"a failure":         {gh(run, job, log), 1, "CI: failure (abc1234, 2026-12-27T20:00:00Z)\n  failed: test, step \"Run go test\"\n    --- FAIL: TestA\n        bad\xffline\n", "ok  "},
		"all is well":       {gh(`printf '5\tsuccess\tabc1234\tnow\tLint\n'`, down, down), 0, "Lint: success", "failed"},
		"no checks":         {gh("true", down, down), 0, "GitHub Actions has run nothing for the branch main. Checks of other services", ""},
		"no answer":         {gh(down, job, log), 2, "GitHub did not answer: gh: Service Unavailable", ""},
		"no answer on jobs": {gh(run, down, log), 2, "GitHub did not answer: gh: Service Unavailable", "failed:"},
		"no log":            {gh(run, job, down), 1, "GitHub did not give its log: gh: Service Unavailable", "full log"},
	} {
		if out, code := starts(t, script, t.TempDir(), c.tools, "main"); code != c.code || !strings.Contains(out, c.has) || c.hasNot != "" && strings.Contains(out, c.hasNot) || strings.Contains(out, "null byte") {
			t.Errorf("%s: ended with %d:\n%s", name, code, out)
		}
	}
}
