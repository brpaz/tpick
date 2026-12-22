// Package money is the sample code tested in the tpick demo.
package money

import "fmt"

// Format renders cents as euros.
func Format(cents int) string {
	return fmt.Sprintf("%d.%02d €", cents/100, cents%100)
}
