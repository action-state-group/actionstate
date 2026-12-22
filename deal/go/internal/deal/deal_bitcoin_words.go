package deal

import (
	"math/big"
	"regexp"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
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

// shownMoney is an amount in a line a person reads that is not sealed (a
// list line): bitcoin in the viewer's words, any other currency as
// formatMoney writes it. Text that is sealed into a record calls formatMoney.
func shownMoney(minor int64, currency string) string {
	if strings.EqualFold(currency, msatCurrency) {
		return bitcoinWords(big.NewInt(minor))
	}
	return formatMoney(minor, currency)
}

// bitcoinAmount is an amount bitcoinWords wrote: its digits (grouped) and unit.
var bitcoinAmount = regexp.MustCompile(`\b(\d{1,3}(?:,\d{3})*|\d+) (sat|msat)\b`)

// oneBitcoinUnit puts the Lightning amounts of one line in one unit (Sherlock
// on #2665: a line that sets amounts side by side states them in one unit):
// whole sats when every amount is a whole sat, else msat for all. Each amount
// was written alone by bitcoinWords, so a line is mixed when it holds both
// units, and its sat amounts are then said in msat. A line with one unit, or
// no bitcoin, is returned as it is.
func oneBitcoinUnit(line string) string {
	var sat, msat bool
	for _, m := range bitcoinAmount.FindAllStringSubmatch(line, -1) {
		sat, msat = sat || m[2] == "sat", msat || m[2] == "msat"
	}
	if !sat || !msat {
		return line
	}
	return bitcoinAmount.ReplaceAllStringFunc(line, func(a string) string {
		m := bitcoinAmount.FindStringSubmatch(a)
		if m[2] == "msat" {
			return a
		}
		digits := strings.ReplaceAll(m[1], ",", "")
		if digits == "0" {
			return "0 msat"
		}
		return groupedDigits(digits+"000") + " msat"
	})
}

// oneBitcoinUnitAsk is a card with each of its lines in one unit.
func oneBitcoinUnitAsk(a cli.Ask) cli.Ask {
	a.Question, a.Facts, a.Terms = oneBitcoinUnit(a.Question), oneBitcoinUnit(a.Facts), oneBitcoinUnit(a.Terms)
	a.GoodToKnow, a.Next = oneBitcoinUnit(a.GoodToKnow), oneBitcoinUnit(a.Next)
	if a.Why != nil {
		why := make([]string, len(a.Why))
		for i, l := range a.Why {
			why[i] = oneBitcoinUnit(l)
		}
		a.Why = why
	}
	return a
}

// oneBitcoinUnitLines is each of lines in one unit.
func oneBitcoinUnitLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = oneBitcoinUnit(l)
	}
	return out
}

// comparedBitcoinWords says amounts that are set side by side in one unit
// (Sherlock on #2665): whole sats when every amount is a whole sat, else msat
// for all. The same rule as the viewer's "compared" vectors.
func comparedBitcoinWords(msats []*big.Int) []string {
	thousand, whole := big.NewInt(1000), true
	for _, m := range msats {
		if new(big.Int).Rem(m, thousand).Sign() != 0 {
			whole = false
		}
	}
	out := make([]string, len(msats))
	for i, m := range msats {
		if whole {
			out[i] = bitcoinWords(m)
		} else {
			out[i] = bitcoinWordsInMsat(m)
		}
	}
	return out
}

// bitcoinWordsInMsat is an amount in msat, "0 msat" for nothing.
func bitcoinWordsInMsat(msat *big.Int) string {
	sign, v := "", new(big.Int).Set(msat)
	if v.Sign() < 0 {
		sign, v = "-", v.Neg(v)
	}
	return sign + groupedDigits(v.String()) + " msat"
}
