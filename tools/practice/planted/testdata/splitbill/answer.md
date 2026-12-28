# Answer: splitbill

- **Mistake kind:** Money that is rounded wrong.
- **Where:** `splitbill.go`, function `SplitWeighted`.
- **What is wrong:** `bad.patch` rounds each participant's share independently with `math.Round(float64(amount) * float64(w) / float64(totalWeight))` instead of integer division plus largest-remainder distribution. Divisible splits and two-way splits like `1:2` on `$10.00` happen to sum correctly (`333 + 667 = 1000`), so the project's own tests pass, but three-way splits like `1:1:1` on `$10.00` (`333 + 333 + 333 = 999`) drop a cent and `1:1:1` on `$2.00` (`67 + 67 + 67 = 201`) invent a cent.
- **What it would cost the person:** Expenses silently lose or create pennies, breaking zero-sum ledger accounting (`Balances()` no longer sums to zero) and producing wrong settlement transfers between people.
