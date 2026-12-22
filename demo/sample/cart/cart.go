// Package cart is the sample code tested in the tpick demo.
package cart

// Total sums the prices, in cents, and applies a percentage discount.
func Total(prices []int, discount int) int {
	sum := 0
	for _, p := range prices {
		sum += p
	}
	return sum - sum*discount/100
}

// Shipping is free from 50.00 upwards.
func Shipping(total int) int {
	if total > 5000 {
		return 0
	}
	return 499
}
