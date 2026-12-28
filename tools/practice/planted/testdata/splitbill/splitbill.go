package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Cents represents a signed monetary amount in hundredths of a dollar.
type Cents int64

// ParseCents parses a non-negative dollar string such as "12.50" or "7".
func ParseCents(s string) (Cents, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "$"))
	if s == "" || strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	wholeStr, fracStr, hasDot := strings.Cut(s, ".")
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if wholeStr == "" || err != nil || whole < 0 {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	var frac int64
	if hasDot {
		if len(fracStr) == 0 || len(fracStr) > 2 {
			return 0, fmt.Errorf("invalid cents in %q", s)
		}
		if len(fracStr) == 1 {
			fracStr += "0"
		}
		frac, err = strconv.ParseInt(fracStr, 10, 64)
		if err != nil || frac < 0 {
			return 0, fmt.Errorf("invalid cents in %q", s)
		}
	}
	return Cents(whole*100 + frac), nil
}

// FormatCents renders cents as a signed dollar amount.
func FormatCents(c Cents) string {
	if c < 0 {
		return fmt.Sprintf("-$%d.%02d", (-c)/100, (-c)%100)
	}
	return fmt.Sprintf("$%d.%02d", c/100, c%100)
}

// SplitEqual divides amount evenly across unique participant names.
// Leftover cents go one each to the earliest names alphabetically.
func SplitEqual(amount Cents, names []string) (map[string]Cents, error) {
	if amount < 0 || len(names) == 0 {
		return nil, errors.New("amount must be non-negative with at least one participant")
	}
	sorted := make([]string, len(names))
	for i, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, errors.New("participant name must not be empty")
		}
		sorted[i] = name
	}
	slices.Sort(sorted)
	for i := 1; i < len(sorted); i++ {
		if sorted[i] == sorted[i-1] {
			return nil, fmt.Errorf("duplicate participant %q", sorted[i])
		}
	}
	n := Cents(len(sorted))
	base, rem := amount/n, int(amount%n)
	shares := make(map[string]Cents, len(sorted))
	for i, name := range sorted {
		shares[name] = base
		if i < rem {
			shares[name]++
		}
	}
	return shares, nil
}

// Expense records one shared bill.
type Expense struct {
	Title, Payer string
	Amount       Cents
	Shares       map[string]Cents
}

// Transfer settles debt from one participant to another.
type Transfer struct {
	From, To string
	Amount   Cents
}

// Ledger tracks shared expenses and computes settlements.
type Ledger struct {
	Expenses []Expense
}

// AddEqual adds an expense split equally among members.
func (l *Ledger) AddEqual(title, payer string, amount Cents, members []string) error {
	payer = strings.TrimSpace(payer)
	if payer == "" {
		return errors.New("payer must not be empty")
	}
	shares, err := SplitEqual(amount, members)
	if err != nil {
		return err
	}
	l.Expenses = append(l.Expenses, Expense{Title: strings.TrimSpace(title), Payer: payer, Amount: amount, Shares: shares})
	return nil
}

// AddExact adds an expense with explicit cent shares for each participant.
func (l *Ledger) AddExact(title, payer string, shares map[string]Cents) error {
	payer = strings.TrimSpace(payer)
	if payer == "" || len(shares) == 0 {
		return errors.New("payer and at least one share are required")
	}
	var total Cents
	clean := make(map[string]Cents, len(shares))
	for name, share := range shares {
		name = strings.TrimSpace(name)
		if name == "" || share < 0 {
			return errors.New("invalid share entry")
		}
		clean[name] = share
		total += share
	}
	l.Expenses = append(l.Expenses, Expense{Title: strings.TrimSpace(title), Payer: payer, Amount: total, Shares: clean})
	return nil
}

// Balances returns each person's net balance (positive means owed money).
func (l *Ledger) Balances() map[string]Cents {
	bal := map[string]Cents{}
	for _, exp := range l.Expenses {
		bal[exp.Payer] += exp.Amount
		for name, share := range exp.Shares {
			bal[name] -= share
		}
	}
	return bal
}

// Settle computes deterministic transfers that clear all non-zero balances.
func (l *Ledger) Settle() []Transfer {
	type entry struct {
		name string
		amt  Cents
	}
	var debtors, creditors []entry
	for name, amt := range l.Balances() {
		if amt < 0 {
			debtors = append(debtors, entry{name, -amt})
		} else if amt > 0 {
			creditors = append(creditors, entry{name, amt})
		}
	}
	cmp := func(a, b entry) int { return strings.Compare(a.name, b.name) }
	slices.SortFunc(debtors, cmp)
	slices.SortFunc(creditors, cmp)

	var out []Transfer
	for i, j := 0, 0; i < len(debtors) && j < len(creditors); {
		pay := min(debtors[i].amt, creditors[j].amt)
		out = append(out, Transfer{From: debtors[i].name, To: creditors[j].name, Amount: pay})
		debtors[i].amt -= pay
		creditors[j].amt -= pay
		if debtors[i].amt == 0 {
			i++
		}
		if creditors[j].amt == 0 {
			j++
		}
	}
	return out
}
