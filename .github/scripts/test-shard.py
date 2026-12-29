#!/usr/bin/env python3
"""Deterministic Go test sharding and completeness checks for .github/workflows/test.yml."""

from __future__ import annotations

import argparse
import collections
import json
import re
import subprocess
import sys
from pathlib import Path

WORKFLOW_PATH = Path(".github/workflows/test.yml")
RUNNABLE_RE = re.compile(r"^(?:Test|Fuzz|Example)\S*$")
SKIP_LIST_LINE_RE = re.compile(r"^(?:Benchmark\S*|ok\s+\S+.*|\?\s+\S+\s+\[no test files\])$")


def run_cmd(cmd: list[str]) -> subprocess.CompletedProcess[str]:
    proc = subprocess.run(cmd, text=True, capture_output=True)
    if proc.returncode != 0:
        sys.stderr.write(f"command failed ({proc.returncode}): {' '.join(cmd)}\n")
        if proc.stdout:
            sys.stderr.write(proc.stdout)
        if proc.stderr:
            sys.stderr.write(proc.stderr)
        sys.exit(proc.returncode)
    return proc


def module_path() -> str:
    return run_cmd(["go", "list", "-m"]).stdout.strip()


def all_packages() -> list[str]:
    return [line.strip() for line in run_cmd(["go", "list", "./..."]).stdout.splitlines() if line.strip()]


def normalize_pkg(pkg: str, mod: str) -> str:
    if pkg == ".":
        return mod
    if pkg.startswith("./"):
        return f"{mod}/{pkg[2:]}"
    return pkg


def list_runnable_tests(pkgs: list[str]) -> dict[str, list[str]]:
    """Return sorted top-level runnable tests (Test*, Fuzz*, Example*) per package."""
    proc = run_cmd(["go", "test", "-list", ".", "-json", *pkgs])
    by_pkg: dict[str, list[str]] = {p: [] for p in pkgs}
    seen_pkgs: set[str] = set()
    for raw in proc.stdout.splitlines():
        if not raw.strip():
            continue
        ev = json.loads(raw)
        pkg = ev.get("Package", "")
        if pkg:
            seen_pkgs.add(pkg)
            by_pkg.setdefault(pkg, [])
        if ev.get("Action") != "output":
            continue
        for line in ev.get("Output", "").splitlines():
            s = line.strip()
            if not s or SKIP_LIST_LINE_RE.match(s):
                continue
            if RUNNABLE_RE.match(s):
                by_pkg[pkg].append(s)
            else:
                sys.stderr.write(f"unexpected line from go test -list . in {pkg}: {s!r}\n")
                sys.exit(1)

    missing_pkgs = set(pkgs) - seen_pkgs
    if missing_pkgs:
        sys.stderr.write(f"packages missing from go test -list . output: {sorted(missing_pkgs)}\n")
        sys.exit(1)

    result: dict[str, list[str]] = {}
    for pkg, names in by_pkg.items():
        if len(names) != len(set(names)):
            dupes = [n for n, c in collections.Counter(names).items() if c > 1]
            sys.stderr.write(f"duplicate test names in {pkg}: {dupes}\n")
            sys.exit(1)
        result[pkg] = sorted(names)
    return result


def partition(names: list[str], total: int) -> list[list[str]]:
    if total < 2:
        sys.stderr.write(f"total shards must be >= 2, got {total}\n")
        sys.exit(1)
    # Round-robin across sorted names spreads tests from the same file/prefix evenly.
    shards = [names[i::total] for i in range(total)]
    flattened = [n for s in shards for n in s]
    if len(flattened) != len(names) or set(flattened) != set(names):
        sys.stderr.write("shard partition invariant failed\n")
        sys.exit(1)
    return shards


def stream_go_test(cmd: list[str], expected: dict[str, set[str]]) -> None:
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    assert proc.stdout is not None

    buffers: dict[tuple[str, str], list[str]] = collections.defaultdict(list)
    ran_top: dict[str, set[str]] = collections.defaultdict(set)
    ran_all: set[tuple[str, str]] = set()
    test_times: list[tuple[float, str, str]] = []
    pkg_lines: list[str] = []

    for raw in proc.stdout:
        line = raw.rstrip("\n")
        if not line:
            continue
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            print(line, flush=True)
            continue

        action = ev.get("Action")
        pkg = ev.get("Package", "")
        test = ev.get("Test", "")

        if action == "output":
            out = ev.get("Output", "")
            if test:
                buffers[(pkg, test)].append(out)
            else:
                # Print package-level failure or compiler output immediately.
                if out.startswith("FAIL") or out.startswith("# "):
                    sys.stdout.write(out)
                    sys.stdout.flush()
                else:
                    buffers[(pkg, "")].append(out)
        elif action == "run" and test:
            ran_all.add((pkg, test))
            ran_top[pkg].add(test.split("/", 1)[0])
        elif action == "fail":
            if test:
                sys.stdout.write(f"--- FAIL: {pkg} {test}\n")
                for chunk in buffers.get((pkg, test), []):
                    sys.stdout.write(chunk)
                sys.stdout.flush()
            else:
                for chunk in buffers.get((pkg, ""), []):
                    sys.stdout.write(chunk)
                elapsed = ev.get("Elapsed", 0.0)
                pkg_lines.append(f"FAIL\t{pkg}\t{elapsed:.3f}s")
                print(pkg_lines[-1], flush=True)
        elif action == "pass":
            if test:
                if "/" not in test:
                    test_times.append((float(ev.get("Elapsed", 0.0)), pkg, test))
                buffers.pop((pkg, test), None)
            else:
                buffers.pop((pkg, ""), None)
                elapsed = ev.get("Elapsed", 0.0)
                pkg_lines.append(f"ok  \t{pkg}\t{elapsed:.3f}s")
                print(pkg_lines[-1], flush=True)
        elif action == "skip":
            if test:
                ran_all.add((pkg, test))
                ran_top[pkg].add(test.split("/", 1)[0])
                buffers.pop((pkg, test), None)
            else:
                buffers.pop((pkg, ""), None)
                pkg_lines.append(f"?   \t{pkg}\t[no test files]")
                print(pkg_lines[-1], flush=True)

    rc = proc.wait()
    if rc != 0:
        sys.exit(rc)

    # Verify that every expected top-level test ran and no unexpected test ran.
    errors: list[str] = []
    for pkg in sorted(set(expected) | set(ran_top)):
        want = expected.get(pkg, set())
        got = ran_top.get(pkg, set())
        missing = sorted(want - got)
        extra = sorted(got - want)
        if missing:
            errors.append(f"{pkg}: assigned tests did not run: {missing}")
        if extra:
            errors.append(f"{pkg}: unexpected tests ran: {extra}")
    if errors:
        for e in errors:
            sys.stderr.write(e + "\n")
        sys.exit(1)

    top_count = sum(len(v) for v in ran_top.values())
    print(f"Verified {top_count} top-level tests ({len(ran_all)} total including subtests/seeds/examples).")

    test_times.sort(reverse=True)
    if test_times:
        print("::group::Slowest tests in this job")
        for elapsed, pkg, test in test_times[:15]:
            print(f"{elapsed:7.2f}s  {pkg} {test}")
        print("::endgroup::")

    print(f"::group::Executed tests ({len(ran_all)})")
    for pkg, test in sorted(ran_all):
        print(f"TEST_RAN {pkg} {test}")
    print("::endgroup::")


def cmd_shard(args: argparse.Namespace) -> None:
    mod = module_path()
    pkg = normalize_pkg(args.pkg, mod)
    if pkg not in set(all_packages()):
        sys.stderr.write(f"package not found in go list ./...: {pkg}\n")
        sys.exit(1)

    names = list_runnable_tests([pkg])[pkg]
    shards = partition(names, args.total)
    if not (0 <= args.shard < args.total):
        sys.stderr.write(f"invalid shard index {args.shard} for total {args.total}\n")
        sys.exit(1)

    mine = shards[args.shard]
    print(f"{pkg}: shard {args.shard + 1}/{args.total} running {len(mine)} of {len(names)} top-level tests")
    if not mine:
        print("No tests assigned to this shard.")
        return

    pattern = "^(" + "|".join(re.escape(name) for name in mine) + ")$"
    cmd = ["go", "test", "-race", "-count=1", "-timeout", "13m", "-json", "-run", pattern, pkg]
    stream_go_test(cmd, {pkg: set(mine)})


def cmd_other(args: argparse.Namespace) -> None:
    mod = module_path()
    pkgs = all_packages()
    excluded = [normalize_pkg(p.strip(), mod) for p in args.exclude.split(",") if p.strip()]
    pkg_set = set(pkgs)
    missing_excluded = [p for p in excluded if p not in pkg_set]
    if missing_excluded:
        sys.stderr.write(f"excluded sharded packages do not exist: {missing_excluded}\n")
        sys.exit(1)

    other = [p for p in pkgs if p not in set(excluded)]
    if not other:
        sys.stderr.write("no remaining packages to run in other job\n")
        sys.exit(1)

    expected_lists = list_runnable_tests(other)
    expected = {p: set(names) for p, names in expected_lists.items()}
    print(f"other: running {len(other)} packages ({sum(len(v) for v in expected.values())} top-level tests)")
    cmd = ["go", "test", "-race", "-count=1", "-timeout", "13m", "-json", *other]
    stream_go_test(cmd, expected)


def parse_workflow(text: str) -> dict[str, object]:
    """Parse the jobs, needs, test if-condition, Go version, and matrix include entries."""
    lines = text.splitlines()

    # Verify tools/cloud/test.sh's sed extractor returns exactly one Go version matching GO_VERSION.
    sed_matches = re.findall(r"go-version: '([^']*)'", text)
    go_env = re.findall(r"^\s+GO_VERSION:\s*'([^']+)'", text, flags=re.M)

    jobs: list[str] = []
    job_lines: dict[str, list[str]] = {}
    in_jobs = False
    current_job: str | None = None
    for line in lines:
        if re.match(r"^jobs:\s*$", line):
            in_jobs = True
            continue
        if in_jobs and line and not line.startswith(" ") and not line.startswith("#"):
            break
        if not in_jobs:
            continue
        m = re.match(r"^  ([A-Za-z0-9_-]+):\s*$", line)
        if m:
            current_job = m.group(1)
            jobs.append(current_job)
            job_lines[current_job] = []
            continue
        if current_job is not None:
            job_lines[current_job].append(line)

    # Parse matrix.include items under the `tests` job.
    includes: list[dict[str, str]] = []
    cur_item: dict[str, str] | None = None
    in_include = False
    for line in job_lines.get("tests", []):
        if re.match(r"^        include:\s*$", line):
            in_include = True
            continue
        if in_include:
            if line.strip() == "" or line.lstrip().startswith("#"):
                continue
            if not line.startswith("          "):
                break
            m_first = re.match(r"^          - ([A-Za-z0-9_-]+):\s*(.+?)\s*$", line)
            m_rest = re.match(r"^            ([A-Za-z0-9_-]+):\s*(.+?)\s*$", line)
            if m_first:
                cur_item = {m_first.group(1): m_first.group(2).strip("'\"")}
                includes.append(cur_item)
            elif m_rest and cur_item is not None:
                cur_item[m_rest.group(1)] = m_rest.group(2).strip("'\"")

    # Parse `test` job's `needs:` and `if:`.
    test_text = "\n".join(job_lines.get("test", []))
    needs_m = re.search(r"^\s+needs:\s*\[([^\]]+)\]", test_text, flags=re.M)
    test_needs = [x.strip() for x in needs_m.group(1).split(",")] if needs_m else []
    test_if_m = re.search(r"^\s+if:\s*(.+?)\s*$", test_text, flags=re.M)
    test_if = test_if_m.group(1) if test_if_m else ""

    return {
        "sed_matches": sed_matches,
        "go_env": go_env,
        "jobs": jobs,
        "includes": includes,
        "test_needs": test_needs,
        "test_if": test_if,
    }


def cmd_check_workflow(_: argparse.Namespace) -> None:
    text = WORKFLOW_PATH.read_text(encoding="utf-8")
    wf = parse_workflow(text)

    if len(wf["sed_matches"]) != 1 or len(wf["go_env"]) != 1 or wf["sed_matches"][0] != wf["go_env"][0]:
        sys.stderr.write(
            f"workflow go-version mismatch (tools/cloud/test.sh relies on one match): "
            f"sed={wf['sed_matches']} env={wf['go_env']}\n"
        )
        sys.exit(1)

    jobs: list[str] = wf["jobs"]  # type: ignore[assignment]
    if "test" not in jobs:
        sys.stderr.write("workflow missing required final job 'test'\n")
        sys.exit(1)
    if wf["test_if"] != "always()":
        sys.stderr.write(f"final 'test' job must have `if: always()`, got {wf['test_if']!r}\n")
        sys.exit(1)
    expected_needs = [j for j in jobs if j != "test"]
    if set(wf["test_needs"]) != set(expected_needs):  # type: ignore[arg-type]
        sys.stderr.write(f"'test' job needs {wf['test_needs']}, expected all other jobs {expected_needs}\n")
        sys.exit(1)

    mod = module_path()
    pkg_set = set(all_packages())

    sharded: dict[str, list[tuple[int, int]]] = collections.defaultdict(list)
    other_entries: list[dict[str, str]] = []
    for item in wf["includes"]:  # type: ignore[attr-defined]
        mode = item.get("mode")
        if mode == "shard":
            pkg = normalize_pkg(item["pkg"], mod)
            sharded[pkg].append((int(item["shard"]), int(item["total"])))
        elif mode == "other":
            other_entries.append(item)
        else:
            sys.stderr.write(f"unknown matrix entry mode: {item}\n")
            sys.exit(1)

    if len(other_entries) != 1:
        sys.stderr.write(f"expected exactly 1 'other' matrix entry, got {len(other_entries)}\n")
        sys.exit(1)
    excluded = {normalize_pkg(p.strip(), mod) for p in other_entries[0]["exclude"].split(",") if p.strip()}
    if excluded != set(sharded):
        sys.stderr.write(f"sharded packages {sorted(sharded)} != other exclude list {sorted(excluded)}\n")
        sys.exit(1)

    for pkg, pairs in sorted(sharded.items()):
        if pkg not in pkg_set:
            sys.stderr.write(f"sharded package does not exist: {pkg}\n")
            sys.exit(1)
        totals = {t for _, t in pairs}
        if len(totals) != 1:
            sys.stderr.write(f"{pkg}: inconsistent shard totals {totals}\n")
            sys.exit(1)
        total = next(iter(totals))
        indices = [s for s, _ in pairs]
        if sorted(indices) != list(range(total)):
            sys.stderr.write(f"{pkg}: shard indices {indices} do not cover 0..{total - 1} exactly once\n")
            sys.exit(1)
        names = list_runnable_tests([pkg])[pkg]
        shards = partition(names, total)
        print(f"Verified {pkg}: {len(names)} tests -> {[len(s) for s in shards]}")

    other_pkgs = [p for p in sorted(pkg_set) if p not in excluded]
    other_tests = list_runnable_tests(other_pkgs)
    print(f"Verified other: {len(other_pkgs)} packages ({sum(len(v) for v in other_tests.values())} top-level tests)")
    print("Workflow split verification passed.")


def main() -> None:
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="cmd", required=True)

    s_shard = sub.add_parser("shard")
    s_shard.add_argument("--pkg", required=True)
    s_shard.add_argument("--shard", type=int, required=True)
    s_shard.add_argument("--total", type=int, required=True)
    s_shard.set_defaults(func=cmd_shard)

    s_other = sub.add_parser("other")
    s_other.add_argument("--exclude", required=True)
    s_other.set_defaults(func=cmd_other)

    s_check = sub.add_parser("check-workflow")
    s_check.set_defaults(func=cmd_check_workflow)

    args = p.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
