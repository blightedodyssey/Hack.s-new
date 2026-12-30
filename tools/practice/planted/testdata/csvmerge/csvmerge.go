package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Merge combines one or more CSV streams that share the same header columns
// (in any column order) and deduplicates rows by keyCol, keeping the latest
// row for each non-empty key while preserving first-seen row order.
// Rows whose key cell is empty are kept as separate rows.
func Merge(inputs []io.Reader, keyCol string) ([][]string, error) {
	if len(inputs) == 0 {
		return nil, errors.New("at least one CSV input is required")
	}
	if keyCol == "" {
		return nil, errors.New("key column must not be empty")
	}

	var header []string
	var keyIdx int
	var rows [][]string
	seen := map[string]int{}

	for inputIdx, r := range inputs {
		records, err := csv.NewReader(r).ReadAll()
		if err != nil {
			return nil, fmt.Errorf("input %d: %w", inputIdx+1, err)
		}
		if len(records) == 0 {
			return nil, fmt.Errorf("input %d: missing header row", inputIdx+1)
		}
		srcHeader := records[0]
		colMap, err := indexHeader(srcHeader)
		if err != nil {
			return nil, fmt.Errorf("input %d: %w", inputIdx+1, err)
		}

		if inputIdx == 0 {
			header = slices.Clone(srcHeader)
			idx, ok := colMap[keyCol]
			if !ok {
				return nil, fmt.Errorf("key column %q not found in header", keyCol)
			}
			keyIdx = idx
			rows = append(rows, header)
		} else {
			if len(srcHeader) != len(header) {
				return nil, fmt.Errorf("input %d: column count %d does not match %d", inputIdx+1, len(srcHeader), len(header))
			}
			for _, col := range header {
				if _, ok := colMap[col]; !ok {
					return nil, fmt.Errorf("input %d: missing column %q", inputIdx+1, col)
				}
			}
		}

		order := make([]int, len(header))
		for i, col := range header {
			order[i] = colMap[col]
		}

		for _, rec := range records[1:] {
			aligned := make([]string, len(header))
			for i, srcPos := range order {
				aligned[i] = rec[srcPos]
			}
			key := aligned[keyIdx]
			if key == "" {
				rows = append(rows, aligned)
				continue
			}
			if pos, ok := seen[key]; ok {
				rows[pos] = aligned
			} else {
				seen[key] = len(rows)
				rows = append(rows, aligned)
			}
		}
	}
	return rows, nil
}

func indexHeader(header []string) (map[string]int, error) {
	if len(header) == 0 {
		return nil, errors.New("empty header")
	}
	idx := make(map[string]int, len(header))
	for i, name := range header {
		if name == "" {
			return nil, fmt.Errorf("column %d has an empty header name", i)
		}
		if _, dup := idx[name]; dup {
			return nil, fmt.Errorf("duplicate header column %q", name)
		}
		idx[name] = i
	}
	return idx, nil
}

// WriteCSV writes rows in standard CSV format to w.
func WriteCSV(w io.Writer, rows [][]string) error {
	cw := csv.NewWriter(w)
	if err := cw.WriteAll(rows); err != nil {
		return err
	}
	return cw.Error()
}
