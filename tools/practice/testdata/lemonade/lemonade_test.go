package main

import (
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	got, err := Read(strings.NewReader("customer,drink,cups,price\nAda,mint,3,2.25\n"))
	if err != nil || len(got) != 1 || got[0] != (Order{"Ada", "mint", 3, 225}) {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestTenCupsAreCheaper(t *testing.T) {
	if got := Bills([]Order{{"Linus", "ginger", 10, 100}})["Linus"]; got != 900 {
		t.Errorf("ten cups cost %d cents, and should cost 900", got)
	}
}

func TestBestCountsAllOrders(t *testing.T) {
	orders := []Order{{"Ada", "mint", 3, 225}, {"Grace", "classic", 2, 150}, {"Linus", "classic", 2, 150}}
	if got := Best(orders); got != "classic" {
		t.Errorf("the best seller is %q, and should be classic", got)
	}
}
