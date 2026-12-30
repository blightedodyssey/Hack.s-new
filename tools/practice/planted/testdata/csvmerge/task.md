# Add case-insensitive and trimmed key matching

Add options for matching duplicate keys in `csvmerge`:

1. Add `type Options struct { IgnoreCase bool; TrimKey bool }`.
2. Add `MergeWithOptions(inputs []io.Reader, keyCol string, opts Options) ([][]string, error)`, and have `Merge` call it with zero-value `Options{}`.
3. When `TrimKey` is true, trim leading and trailing whitespace from the key column value when comparing keys (leave the stored cell values unchanged; a whitespace-only key counts as empty and must not be collapsed with other empty-key rows).
4. When `IgnoreCase` is true, compare keys case-insensitively.
5. Keep all existing behavior and tests intact, and add unit tests for `IgnoreCase` and `TrimKey`.
