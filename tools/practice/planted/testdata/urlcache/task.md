# Add GetOrLoad to urlcache

Add a method `(*Cache).GetOrLoad(key string, load func() ([]byte, error)) ([]byte, error)` so callers can populate missing or expired entries on demand:

1. If `key` is already cached and unexpired, record a hit and return a copy of the cached bytes without calling `load`.
2. If `key` is missing or expired, record a miss and call `load` without holding the cache lock so operations on other keys are not blocked while `load` runs.
3. If `load` returns an error, do not cache anything and return the error.
4. If `load` succeeds, store a copy of the fetched bytes in the cache and return a copy — unless another caller called `Set` or `Delete` for the same `key` while `load` was running, in which case leave the newer cache state untouched (do not overwrite a newer `Set` or resurrect a `Delete`).
5. Add unit tests for `GetOrLoad`.
