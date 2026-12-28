package main

import (
	"maps"
	"testing"
)

func TestParseAndFormatCents(t *testing.T) {
	cases := []struct {
		in   string
		want Cents
		str  string
	}{
		{"0", 0, "$0.00"},
		{"12.5", 1250, "$12.50"},
		{"$7.09", 709, "$7.09"},
		{"100.00", 10000, "$100.00"},
	}
	for _, tc := range cases {
		got, err := ParseCents(tc.in)
		if err != nil {
			t.Fatalf("ParseCents(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseCents(%q) = %d, want %d", tc.in, got, tc.want)
		}
		if s := FormatCents(got); s != tc.str {
			t.Fatalf("FormatCents(%d) = %q, want %q", got, s, tc.str)
		}
	}
	if _, err := ParseCents("-5.00"); err == nil {
		t.Fatal("expected error for negative amount")
	}
}

func TestSplitEqual(t *testing.T) {
	got, err := SplitEqual(1000, []string{"cory", "ada", "ben"})
	if err != nil {
		t.Fatalf("SplitEqual: %v", err)
	}
	want := map[string]Cents{"ada": 334, "ben": 333, "cory": 333}
	if !maps.Equal(got, want) {
		t.Fatalf("SplitEqual = %v, want %v", got, want)
	}
}

func TestLedgerBalancesAndSettle(t *testing.T) {
	var l Ledger
	if err := l.AddEqual("dinner", "ada", 3000, []string{"ada", "ben", "cory"}); err != nil {
		t.Fatalf("AddEqual: %v", err)
	}
	if err := l.AddExact("drinks", "ben", map[string]Cents{"ada": 500, "ben": 500}); err != nil {
		t.Fatalf("AddExact: %v", err)
	}
	bal := l.Balances()
	var sum Cents
	for _, v := range bal {
		sum += v
	}
	if sum != 0 {
		t.Fatalf("balances sum to %d, want 0", sum)
	}
	got := l.Settle()
	if len(got) != 2 {
		t.Fatalf("got %d transfers (%v), want 2", len(got), got)
	}
	if got[0] != (Transfer{From: "ben", To: "ada", Amount: 500}) ||
		got[1] != (Transfer{From: "cory", To: "ada", Amount: 1000}) {
		t.Fatalf("unexpected transfers: %+v", got)
	}
}
