# Answer: envcheck

- **Mistake kind:** A change that also does something nobody asked for.
- **Where:** `envcheck.go`, function `Resolve` (and added `"os"` import).
- **What is wrong:** Alongside implementing `KindDuration` and `FormatIssues`, `bad.patch` silently adds an unrequested `os.LookupEnv(r.Key)` fallback in `Resolve` when a key is absent from the caller's `values` map. The task explicitly asked not to change how `Resolve` behaves for existing keys, and unit tests don't notice because those variable names aren't set in the test environment.
- **What it would cost the person:** A config file that is missing a required key can silently pass validation whenever the developer's shell or CI runner happens to have a matching variable exported, and ambient host environment variables silently override documented schema defaults.
