package deal

import (
	"crypto/rand"
	"encoding/hex"
	"math/big"
	"regexp"
	"sort"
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

// A line that sets amounts side by side states them in one unit (Sherlock on
// #2665). The lines of a card are built from parts said one amount at a time,
// so a Lightning amount is first carried as markedMoney (its msat between two
// mathematical brackets (printable, so the line checks keep them)) and resolveBitcoin says every mark of a line together,
// by comparedBitcoinWords. Only an amount this code marked is touched: shop
// and user text is never read for amounts.
var (
	// The marks carry a nonce made when the process starts, so no text a shop
	// or a person wrote can hold one: only an amount this code marked is read.
	moneyMarkNonce = func() string {
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			panic(err)
		}
		return hex.EncodeToString(b[:])
	}()
	moneyMarkOpen  = "\u27e6" + moneyMarkNonce + ":"
	moneyMarkClose = ":" + moneyMarkNonce + "\u27e7"
	moneyMark      = regexp.MustCompile(regexp.QuoteMeta(moneyMarkOpen) + `(-?\d+)` + regexp.QuoteMeta(moneyMarkClose))
)

// markedMoney is spokenMoney with a Lightning amount left for resolveBitcoin;
// any other currency is said at once.
func markedMoney(minor int64, currency string) string {
	if strings.EqualFold(currency, msatCurrency) {
		return moneyMarkOpen + big.NewInt(minor).String() + moneyMarkClose
	}
	return spokenMoney(minor, currency)
}

// resolveBitcoin says the marked amounts of a line in one unit and removes
// every mark.
func resolveBitcoin(line string) string {
	marks := moneyMark.FindAllStringSubmatch(line, -1)
	if len(marks) > 0 {
		in := make([]*big.Int, len(marks))
		for i, m := range marks {
			in[i], _ = new(big.Int).SetString(m[1], 10)
		}
		words, i := comparedBitcoinWords(in), 0
		line = moneyMark.ReplaceAllStringFunc(line, func(string) string { i++; return words[i-1] })
	}
	return strings.NewReplacer(moneyMarkOpen, "", moneyMarkClose, "").Replace(line)
}

// marksNeedMsat reports whether an amount marked in any of texts is not a
// whole number of sat.
func marksNeedMsat(texts ...string) bool {
	thousand := big.NewInt(1000)
	for _, text := range texts {
		for _, m := range moneyMark.FindAllStringSubmatch(text, -1) {
			if n, ok := new(big.Int).SetString(m[1], 10); ok && new(big.Int).Rem(n, thousand).Sign() != 0 {
				return true
			}
		}
	}
	return false
}

// resolveBitcoinBeside says line's marked amounts in the unit they share with
// those of beside, a line set next to it (#2868).
func resolveBitcoinBeside(line, beside string) string {
	if marksNeedMsat(beside) {
		line = sealedFromMarks(line)
	}
	return resolveBitcoin(line)
}

// resolveBitcoinAsk is a card with each of its lines resolved.
func resolveBitcoinAsk(a cli.Ask) cli.Ask {
	a.Question, a.Facts, a.Terms = resolveBitcoin(a.Question), resolveBitcoin(a.Facts), resolveBitcoin(a.Terms)
	a.GoodToKnow, a.Next = resolveBitcoin(a.GoodToKnow), resolveBitcoin(a.Next)
	if a.Why != nil {
		why := make([]string, len(a.Why))
		for i, l := range a.Why {
			why[i] = resolveBitcoin(l)
		}
		a.Why = why
	}
	return a
}

// resolveBitcoinLines is each of lines resolved.
func resolveBitcoinLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = resolveBitcoin(l)
	}
	return out
}

// pairMoney says two amounts of a line in one unit.
func pairMoney(a, b int64, currency string) (string, string) {
	if strings.EqualFold(currency, msatCurrency) {
		w := comparedBitcoinWords([]*big.Int{big.NewInt(a), big.NewInt(b)})
		return w[0], w[1]
	}
	return spokenMoney(a, currency), spokenMoney(b, currency)
}

// sealedFromMarks is a value with its marked amounts in msat: the form the
// report seals. Anything else is returned as it is.
func sealedFromMarks(v string) string {
	return moneyMark.ReplaceAllStringFunc(v, func(m string) string {
		n, _ := new(big.Int).SetString(moneyMark.FindStringSubmatch(m)[1], 10)
		return bitcoinWordsInMsat(n)
	})
}

// resolveValues says the marked amounts across a step's values in one unit.
// Only a value holding a mark takes part; the others are returned as they are.
func resolveValues(vals cli.V) cli.V {
	if vals == nil {
		return nil
	}
	out := cli.V{}
	var keys []string
	for k, v := range vals {
		out[k] = v
		if moneyMark.MatchString(v) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = vals[k]
	}
	// One unit across the values: resolve them as one line, then split it back.
	const sep = "\x00"
	said := strings.Split(resolveBitcoin(strings.Join(parts, sep)), sep)
	if len(said) == len(keys) {
		for i, k := range keys {
			out[k] = said[i]
		}
		return out
	}
	for _, k := range keys {
		out[k] = resolveBitcoin(vals[k])
	}
	return out
}
