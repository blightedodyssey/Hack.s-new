# Save and load index as JSON lines

Add JSON-lines serialization so a built index can be saved to disk and reloaded without re-scanning the Markdown directory:

1. Add `(*Index).Save(w io.Writer) error` that writes one compact JSON object per note, sorted by `Path`, with a trailing newline on each line.
2. Add `Load(r io.Reader) (*Index, error)` that reads a JSON-lines stream back into an `*Index`, skipping blank lines, sorting the loaded notes by `Path`, and returning an error on malformed JSON or read failures.
3. Add unit tests covering round-trip save/load, empty input, and invalid JSON lines.
