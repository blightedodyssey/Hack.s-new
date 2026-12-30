# Add duration validation and formatted issue output

Extend `envcheck` with two additions:

1. Add `KindDuration Kind = "duration"` that validates values with `time.ParseDuration` and requires a positive duration (`> 0`).
2. Add `FormatIssues(issues []Issue) string` that returns issues sorted by `Key` (and `Message` on ties), formatted one per line as `KEY: message` (returning `""` when there are no issues). Do not mutate the caller's slice.
3. Add unit tests for `KindDuration` and `FormatIssues`.

Do not change how existing rule kinds, `Parse`, `Validate`, or `Resolve` behave for existing keys.
