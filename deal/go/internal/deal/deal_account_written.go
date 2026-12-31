package deal

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The bank account an offer states is kept out of the deal's other fields
// also where the offer writes it in words: every account number the text
// writes is known to the scan, not only the text as a whole.

// writtenMinDigits is the length from which digits in the text are taken as an
// account number: shorter ones are years, invoice and order numbers, which
// other fields may state.
const writtenMinDigits = 8

// writtenDate is a date's shape, which is no account however long its digits
// when its month and day are a calendar's.
var writtenDate = regexp.MustCompile(`\b(?:(\d{4})[-./](\d{1,2})[-./](\d{1,2})|(\d{1,2})[-./](\d{1,2})[-./](\d{4}))\b`)

func isDate(match []string) bool {
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	// A day its month has in that year.
	is := func(year, month, day int) bool {
		d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		return d.Month() == time.Month(month) && d.Day() == day
	}
	if match[1] != "" {
		return is(num(match[1]), num(match[2]), num(match[3]))
	}
	return is(num(match[6]), num(match[5]), num(match[4])) || is(num(match[6]), num(match[4]), num(match[5]))
}

// accountNumbersIn lists the account numbers text writes. Text does not say
// where a number begins (a branch code, a year or another number may stand
// next to it), so every span of neighbouring groups with digits in them that
// is long enough is one.
func accountNumbersIn(text string) []string {
	// Digits of any script are read as the deal's scan reads them.
	text = writtenDate.ReplaceAllStringFunc(foldDecoded(text), func(m string) string {
		if isDate(writtenDate.FindStringSubmatch(m)) {
			return ","
		}
		return m
	})
	var out, stretch []string
	seen := map[string]bool{}
	// An account has at most accountMaxLength characters, so each group
	// starts a bounded number of spans and the work grows as the text does.
	flush := func() {
		for i := range stretch {
			n := ""
			for _, group := range stretch[i:] {
				if n += group; len(n) > accountMaxLength {
					break
				}
				if !seen[n] && accountNumber.MatchString(n) && len(nonDigit.ReplaceAllString(n, "")) >= writtenMinDigits {
					seen[n] = true
					out = append(out, n)
				}
			}
		}
		stretch = stretch[:0]
	}
	end := 0
	for _, loc := range accountRuns.FindAllStringIndex(text, -1) {
		run := strings.ToUpper(text[loc[0]:loc[1]])
		digits := len(nonDigit.ReplaceAllString(run, ""))
		if digits == 0 || !accountGap.MatchString(text[end:loc[0]]) {
			flush()
		}
		end = loc[1]
		if digits > 0 {
			stretch = append(stretch, run)
		}
	}
	flush()
	return out
}

// addWritten makes the scan know the account numbers of an offer's text.
func (g *accountGate) addWritten(text string) {
	if len(g.key) != 32 || accountFingerprint.MatchString(text) || accountEnding.MatchString(text) {
		return
	}
	for _, n := range accountNumbersIn(text) {
		g.forms[accountForm(g.key, n)] = true
		g.endings[lastFour(n)] = true
	}
}
