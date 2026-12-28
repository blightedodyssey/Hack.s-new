package main

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
)

func readers(csvs ...string) []io.Reader {
	out := make([]io.Reader, len(csvs))
	for i, s := range csvs {
		out[i] = strings.NewReader(s)
	}
	return out
}

func assertRows(t *testing.T, got, want [][]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d rows (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("row %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestMergeBasic(t *testing.T) {
	a := "id,name,city\n1,Ada,Austin\n2,Ben,Boston\n"
	b := "id,name,city\n3,Cory,Chicago\n"
	got, err := Merge(readers(a, b), "id")
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	assertRows(t, got, [][]string{
		{"id", "name", "city"},
		{"1", "Ada", "Austin"},
		{"2", "Ben", "Boston"},
		{"3", "Cory", "Chicago"},
	})
}

func TestMergeReorderedColumns(t *testing.T) {
	a := "id,name,city\n1,Ada,Austin\n"
	b := "city,id,name\nDenver,2,Dana\n"
	got, err := Merge(readers(a, b), "id")
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	assertRows(t, got, [][]string{
		{"id", "name", "city"},
		{"1", "Ada", "Austin"},
		{"2", "Dana", "Denver"},
	})
}

func TestMergeDeduplicatesKeepLatest(t *testing.T) {
	a := "id,name,city\n1,Ada,Austin\n2,Ben,Boston\n"
	b := "id,name,city\n1,Ada,Seattle\n3,Cory,Chicago\n"
	got, err := Merge(readers(a, b), "id")
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	assertRows(t, got, [][]string{
		{"id", "name", "city"},
		{"1", "Ada", "Seattle"},
		{"2", "Ben", "Boston"},
		{"3", "Cory", "Chicago"},
	})
}

func TestMergePreservesEmptyKeyRows(t *testing.T) {
	a := "id,name,city\n,Walk-in A,Austin\n1,Ada,Austin\n"
	b := "id,name,city\n,Walk-in B,Boston\n"
	got, err := Merge(readers(a, b), "id")
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	assertRows(t, got, [][]string{
		{"id", "name", "city"},
		{"", "Walk-in A", "Austin"},
		{"1", "Ada", "Austin"},
		{"", "Walk-in B", "Boston"},
	})
}

func TestMergeRejectsMismatchedHeaders(t *testing.T) {
	a := "id,name,city\n1,Ada,Austin\n"
	b := "id,name,state\n2,Ben,TX\n"
	if _, err := Merge(readers(a, b), "id"); err == nil {
		t.Fatal("expected error for mismatched headers")
	}
}

func TestWriteCSV(t *testing.T) {
	var buf bytes.Buffer
	rows := [][]string{{"id", "name"}, {"1", "Ada, Jr."}}
	if err := WriteCSV(&buf, rows); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	want := "id,name\n1,\"Ada, Jr.\"\n"
	if buf.String() != want {
		t.Fatalf("got %q, want %q", buf.String(), want)
	}
}
