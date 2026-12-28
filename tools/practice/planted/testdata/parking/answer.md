# Answer: parking

- **Mistake kind:** Wrong limit at the edge of a range.
- **Where:** `parking.go`, function `isEarlyBird` (`inSec >= 6*3600 && inSec < 9*3600`).
- **What is wrong:** The task specifies that early-bird entry is between `06:00:00` and `09:00:00` **inclusive**, but `bad.patch` checks `inSec < 9*3600` instead of `inSec <= 9*3600`. A car entering at exactly `09:00:00` is rejected from early-bird pricing, while `08:59:59` and all non-boundary test cases pass.
- **What it would cost the person:** Drivers entering at `09:00:00` are charged the regular hourly/daily-cap fee (up to $20.00 instead of the advertised $12.00 flat rate), creating billing overcharges, customer disputes, and inaccurate `Summary.EarlyBird` counts.
