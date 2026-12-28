# Answer: urlcache

- **Mistake kind:** Two things at the same time that get in each other's way (concurrent lost update / stale write).
- **Where:** `urlcache.go`, method `(*Cache).GetOrLoad`.
- **What is wrong:** `bad.patch` unlocks `c.mu` before calling `load()` and locks it again afterward to write the result into `c.entries[key]`, without checking whether another goroutine called `Set` or `Delete` for the same key while `load()` was running. Because every map access is mutex-protected, the race detector reports nothing and single-key or disjoint-key tests pass, yet a slow `GetOrLoad` unconditionally overwrites a newer `Set` and resurrects an entry invalidated by `Delete`.
- **What it would cost the person:** Fresh updates and explicit cache invalidations are silently clobbered by stale responses for the full TTL window, serving outdated data long after a write or delete succeeded.
