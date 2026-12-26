package core

import (
	"cmp"
	"encoding/json"
	"math/big"
	"strings"
)

// decimal is a number taken apart so that numbers of any size compare
// exactly and at once: its value is 0.digits × 10^exp. The digits start and
// end with one that is not 0; zero has none.
type decimal struct {
	negative bool
	digits   string
	exp      *big.Int
}

// decimalOf takes apart n, which is a number as JSON writes it.
func decimalOf(n json.Number) decimal {
	text, negative := strings.CutPrefix(n.String(), "-")
	mantissa, exponent := text, "0"
	if i := strings.IndexAny(text, "eE"); i >= 0 {
		mantissa, exponent = text[:i], text[i+1:]
	}
	exp, _ := new(big.Int).SetString(exponent, 10) // JSON writes no other
	whole, fraction, _ := strings.Cut(mantissa, ".")
	all := whole + fraction
	digits := strings.TrimLeft(all, "0")
	exp.Add(exp, big.NewInt(int64(len(whole)-(len(all)-len(digits)))))
	digits = strings.TrimRight(digits, "0")
	return decimal{negative: negative && digits != "", digits: digits, exp: exp}
}

// sign is -1, 0 or 1.
func (d decimal) sign() int {
	switch {
	case d.digits == "":
		return 0
	case d.negative:
		return -1
	}
	return 1
}

// compareNumbers is -1 when a is less than b, 1 when it is more, and 0 when
// they are the same number, however each is written.
func compareNumbers(a, b json.Number) int {
	x, y := decimalOf(a), decimalOf(b)
	if s, t := x.sign(), y.sign(); s != t || s == 0 {
		return cmp.Compare(s, t)
	}
	size := x.exp.Cmp(y.exp)
	if size == 0 {
		size = strings.Compare(x.digits, y.digits)
	}
	return size * x.sign()
}
