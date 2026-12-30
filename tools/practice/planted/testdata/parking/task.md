# Add early-bird flat rate

Add support for an early-bird flat rate to the garage calculator:

1. Add `EarlyBirdCents int` to `Rates` with a default of `1200` ($12.00) in `DefaultRates()`.
2. Add `EarlyBird int` to `Summary`, and include it in the summary line printed by `main.go`.
3. A stay qualifies for the early-bird flat rate when all of these hold:
   - it is not a lost ticket and not covered by the grace period,
   - `r.EarlyBirdCents > 0`,
   - the car enters between `06:00:00` and `09:00:00` inclusive,
   - the car leaves on the same calendar day at or before `18:00:00` inclusive, and
   - `r.EarlyBirdCents` is cheaper than the regular hourly fee for that stay.
4. When a stay gets the early-bird rate, `Charge` returns `r.EarlyBirdCents`, and `Summarize` counts it in `Summary.EarlyBird` (not `Summary.Capped`).
5. Add unit tests covering early-bird stays and non-qualifying stays.
