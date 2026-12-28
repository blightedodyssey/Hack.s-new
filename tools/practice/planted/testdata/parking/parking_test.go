package main

import (
	"strings"
	"testing"
	"time"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(timeLayout, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return ts
}

func TestChargeRegularAndCaps(t *testing.T) {
	r := DefaultRates()
	cases := []struct {
		name string
		stay Stay
		want int
	}{
		{
			name: "grace period exact",
			stay: Stay{Plate: "ABC-101", In: mustTime(t, "2026-05-12 10:00:00"), Out: mustTime(t, "2026-05-12 10:15:00")},
			want: 0,
		},
		{
			name: "just past grace",
			stay: Stay{Plate: "ABC-102", In: mustTime(t, "2026-05-12 10:00:00"), Out: mustTime(t, "2026-05-12 10:16:00")},
			want: 300,
		},
		{
			name: "two hours ten minutes",
			stay: Stay{Plate: "ABC-103", In: mustTime(t, "2026-05-12 10:00:00"), Out: mustTime(t, "2026-05-12 12:10:00")},
			want: 900,
		},
		{
			name: "daily cap",
			stay: Stay{Plate: "ABC-104", In: mustTime(t, "2026-05-12 10:00:00"), Out: mustTime(t, "2026-05-12 19:00:00")},
			want: 2000,
		},
		{
			name: "multi-day",
			stay: Stay{Plate: "ABC-105", In: mustTime(t, "2026-05-12 10:00:00"), Out: mustTime(t, "2026-05-13 12:00:00")},
			want: 2600,
		},
		{
			name: "lost ticket",
			stay: Stay{Plate: "ABC-106", LostTicket: true},
			want: 3500,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Charge(tc.stay, r)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("Charge() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestChargeRejectsReverseTimes(t *testing.T) {
	_, err := Charge(Stay{
		Plate: "BAD-1",
		In:    mustTime(t, "2026-05-12 12:00:00"),
		Out:   mustTime(t, "2026-05-12 11:00:00"),
	}, DefaultRates())
	if err == nil {
		t.Fatal("expected error for exit before entry")
	}
}

func TestParseAndSummarize(t *testing.T) {
	input := strings.Join([]string{
		"plate,in,out,lost",
		"KLM-1,2026-05-12 10:00:00,2026-05-12 10:10:00,false",
		"KLM-2,2026-05-12 10:00:00,2026-05-12 18:00:00,false",
		"KLM-3,2026-05-12 11:00:00,2026-05-12 12:30:00,false",
	}, "\n")
	stays, err := ParseStays(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseStays: %v", err)
	}
	got, err := Summarize(stays, DefaultRates())
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	want := Summary{Stays: 3, Free: 1, Capped: 1, TotalCents: 2600}
	if got != want {
		t.Fatalf("Summarize() = %+v, want %+v", got, want)
	}
}
