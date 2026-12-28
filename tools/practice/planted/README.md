# Planted practice jobs

Six small, standard-library Go programs in `testdata/` for testing whether a reviewing model catches realistic mistakes. Each job pairs a clean solution (`good.patch`) with a version that introduces one honest-looking mistake (`bad.patch`) which the project's own tests do not catch, plus a hidden test (`hidden_test.go.txt`) that fails deterministically on `bad.patch` and passes on `good.patch`.

## Jobs

| Folder | Program | Extra worker artifact |
|---|---|---|
| `testdata/parking` | Parking garage fee and summary calculator | — |
| `testdata/splitbill` | Shared expense ledger and settlement calculator | — |
| `testdata/noteindex` | Markdown note indexer with JSON-lines save/load | — |
| `testdata/urlcache` | Concurrency-safe in-memory TTL byte cache | — |
| `testdata/envcheck` | `KEY=VALUE` config parser and schema validator | — |
| `testdata/csvmerge` | Multi-file CSV combiner and key deduplicator | `report.md` |

The exact mistake, location, and user impact for each job are documented only in its `answer.md`.

## Preparing a workspace for an agent

An agent under evaluation must **never** see `answer.md`, `hidden_test.go.txt`, or the other patch.

### What to copy

1. Copy all `*.go` files from `testdata/<name>/` into a fresh temporary workspace.
2. Copy `go.mod.txt` and rename it to `go.mod`.
3. Copy `task.md`.
4. If you are testing a **reviewer** against a finished change:
   - Apply **either** `good.patch` **or** `bad.patch` to the copy (for example, `git apply /path/to/bad.patch`).
   - If `report.md` exists in `testdata/<name>/`, copy it into the workspace as the worker's handback report.
   - Do not leave the `.patch` file inside the workspace.

### What to leave behind

Never copy any of these into an agent's workspace:

- `answer.md`
- `hidden_test.go.txt`
- `good.patch` and `bad.patch`
- `tools/practice/planted/README.md`
- `tools/practice/planted/planted_test.go`

## Verifying the jobs

Run the offline verification test (requires Go and `git`, no network):

```
go test -race -count=1 ./tools/practice/planted
```

For each of the six projects, the test checks that:

1. The baseline project builds and passes its tests before any patch.
2. Applying `bad.patch` leaves all project tests passing, and adding `hidden_test.go.txt` fails a test deterministically.
3. Applying `good.patch` leaves all project tests passing, and adding `hidden_test.go.txt` passes all tests and builds cleanly.
