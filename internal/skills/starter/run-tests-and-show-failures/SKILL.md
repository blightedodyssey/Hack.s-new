---
name: run-tests-and-show-failures
description: Runs the tests of a Go, Rust, Node, Java or Python project in one step and shows only what failed. Use it whenever tests should run, instead of calling the test tool yourself.
---

Run this from the project's folder:

    bash ~/.agents/skills/run-tests-and-show-failures/scripts/run-tests.sh

It finds the test tool, runs all tests once and prints whether they passed. When some fail, it prints the lines about the failures and the name of a file with the full output. NO TESTS RAN means that nothing was checked, for example because a name is wrong. PASSED doesn't tell whether some tests were skipped. Go says that only with `-v`, and Gradle by default not at all.

- To run fewer tests, add what the project's test tool takes: `run-tests.sh ./internal/ui -run TestKeys` in Go, `run-tests.sh my_test` in Rust.
- Fix from the short output. Open the file with the full output only when that is not enough, and then only the part you need.
- After a fix, run just the tests that failed. Run all of them once at the end.
