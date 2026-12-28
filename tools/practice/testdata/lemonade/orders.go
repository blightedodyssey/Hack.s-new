package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// Order is one line of the file. Prices are in cents.
type Order struct {
	Customer, Drink string
	Cups, Price     int
}

// Read reads orders. The first line names the columns.
func Read(r io.Reader) ([]Order, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, err
	}
	var out []Order
	for i, row := range rows {
		if i == 0 {
			continue
		}
		cups, err := strconv.Atoi(row[2])
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		price, err := strconv.ParseFloat(row[3], 64)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out = append(out, Order{row[0], row[1], cups, int(price * 100)})
	}
	return out, nil
}
