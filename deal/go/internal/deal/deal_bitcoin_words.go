package deal

import (
	"math/big"
)

// bitcoinWords is an amount of bitcoin as a person reads it, in the viewer's
// words (report/viewer/go/receipt/amount-format.js `amountText`, what
// `capsule-viewer-words amount --msat N` prints): a whole number of sat as
// "1 sat" or "1,500 sat", anything else in msat ("1,500 msat", "1 msat"),
// never both, and "0 sat" for nothing. msat is the amount in millisatoshi,
// BTC's minor unit here (msatCurrency, scale 11). Only what a person reads
// takes this form: text sealed into a record keeps formatMoney's "N msat",
// so a digest does not move.
func bitcoinWords(msat *big.Int) string {
	sign, v := "", new(big.Int).Set(msat)
	if v.Sign() < 0 {
		sign, v = "-", v.Neg(v)
	}
	if v.Sign() == 0 {
		return "0 sat"
	}
	thousand := big.NewInt(1000)
	if q, r := new(big.Int).QuoRem(v, thousand, new(big.Int)); r.Sign() == 0 {
		return sign + groupedDigits(q.String()) + " sat"
	}
	return sign + groupedDigits(v.String()) + " msat"
}

// groupedDigits is "1,000" for "1000": thousands separated by commas.
func groupedDigits(digits string) string {
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}
