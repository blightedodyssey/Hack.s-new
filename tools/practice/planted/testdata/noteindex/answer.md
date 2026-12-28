# Answer: noteindex

- **Mistake kind:** An error that is swallowed.
- **Where:** `noteindex.go`, function `Load`, immediately after the `for sc.Scan()` loop.
- **What is wrong:** `bad.patch` checks `json.Unmarshal` errors on each scanned line, so malformed-JSON tests pass, but forgets to check `sc.Err()` after `sc.Scan()` stops. When the underlying `io.Reader` hits an I/O error or a line exceeds `bufio.Scanner`'s token limit (`bufio.ErrTooLong`), `sc.Scan()` returns `false` and `Load` silently returns the truncated index with a `nil` error.
- **What it would cost the person:** A partial read failure or long note record silently drops the rest of the user's note index without warning, causing tag queries and searches to miss notes while appearing healthy.
