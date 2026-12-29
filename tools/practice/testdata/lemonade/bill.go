package main

// Bills adds up what each customer has to pay, in cents. Whoever takes ten
// cups or more of a drink gets 10% off for that drink.
func Bills(orders []Order) map[string]int {
	out := map[string]int{}
	for _, o := range orders {
		sum := o.Cups * o.Price
		if o.Cups > 10 {
			sum = sum * 9 / 10
		}
		out[o.Customer] += sum
	}
	return out
}

// Best is the drink of which the most cups were sold.
func Best(orders []Order) string {
	best, most := "", 0
	for _, o := range orders {
		if o.Cups > most {
			best, most = o.Drink, o.Cups
		}
	}
	return best
}
