# Add weighted expense splits

Add support for splitting a bill by weights or ratios (such as room sizes `60:40` or `1:2:3`):

1. Add `SplitWeighted(amount Cents, weights map[string]int) (map[string]Cents, error)`:
   - Reject negative `amount`, empty `weights`, empty participant names, or any weight `<= 0`.
   - Every cent of `amount` must be accounted for: the returned shares must sum to `amount` exactly.
   - Distribute leftover fractional cents using the largest-remainder method (one extra cent each to the participants with the largest remainders, breaking ties alphabetically by name).
2. Add `(*Ledger).AddWeighted(title, payer string, amount Cents, weights map[string]int) error` that records a weighted expense so `Balances()` and `Settle()` include it.
3. Add unit tests for `SplitWeighted` and `Ledger.AddWeighted`.
