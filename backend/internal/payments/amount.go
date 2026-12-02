package payments

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// FormatAmount renders minor units as a decimal string, e.g. 155000 -> "1550.00".
func FormatAmount(minor int64) string { return fmt.Sprintf("%d.%02d", minor/100, minor%100) }

// ParseAmount reads a non-negative provider amount such as "20", "20.5" or
// "20.00" into minor units, rejecting signs, non-digits, or more than two
// decimal places.
func ParseAmount(s string) (int64, error) {
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || !allDigits(whole) || (hasDot && (frac == "" || len(frac) > 2 || !allDigits(frac))) {
		return 0, fmt.Errorf("amount %q is not a valid decimal", s)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount %q: %w", s, err)
	}
	var f int64
	if len(frac) > 0 {
		f = int64(frac[0]-'0') * 10
	}
	if len(frac) == 2 {
		f += int64(frac[1] - '0')
	}
	if w > (math.MaxInt64-f)/100 {
		return 0, fmt.Errorf("amount %q overflows", s)
	}
	return w*100 + f, nil
}

func allDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
