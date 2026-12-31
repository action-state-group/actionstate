package deal

import (
	"slices"
	"strings"
	"unicode"
)

// Reading an account out of a text as papers and offers write it
// (actionstate#4513). The rule is the same whatever number is being paid: a
// bank's name before the number is dropped, nothing else is, and a text that
// could be read two ways reads as no account, so it is never called the same
// account or another one.

// ibanLength is the length each country's IBAN has (SWIFT's IBAN registry).
var ibanLength = map[string]int{
	"AD": 24, "AE": 23, "AL": 28, "AT": 20, "AZ": 28, "BA": 20, "BE": 16, "BG": 22, "BH": 22, "BI": 27,
	"BR": 29, "BY": 28, "CH": 21, "CR": 22, "CY": 28, "CZ": 24, "DE": 22, "DJ": 27, "DK": 18, "DO": 28,
	"EE": 20, "EG": 29, "ES": 24, "FI": 18, "FK": 18, "FO": 18, "FR": 27, "GB": 22, "GE": 22, "GI": 23,
	"GL": 18, "GR": 27, "GT": 28, "HR": 21, "HU": 28, "IE": 22, "IL": 23, "IQ": 23, "IS": 26, "IT": 27,
	"JO": 30, "KW": 30, "KZ": 20, "LB": 28, "LC": 32, "LI": 21, "LT": 20, "LU": 20, "LV": 21, "LY": 25,
	"MC": 27, "MD": 24, "ME": 22, "MK": 19, "MN": 20, "MR": 27, "MT": 31, "MU": 30, "NI": 28, "NL": 18,
	"NO": 15, "OM": 23, "PK": 24, "PL": 28, "PS": 29, "PT": 25, "QA": 29, "RO": 24, "RS": 22, "RU": 33,
	"SA": 24, "SC": 31, "SD": 18, "SE": 24, "SI": 19, "SK": 24, "SM": 27, "SO": 23, "ST": 25, "SV": 28,
	"TL": 23, "TN": 24, "TR": 26, "UA": 29, "VA": 22, "VG": 24, "XK": 20, "YE": 30,
}

// wholeIBAN reports that v is an IBAN of its country's length with its check
// digits right.
func wholeIBAN(v string) bool {
	f := referenceForm(v)
	return len(f) > 2 && ibanLength[f[:2]] == len(f) && isIBAN(f)
}

// accountText is the account number value writes, without the bank's name in
// front of it, and whether it reads as exactly one.
func accountText(value string) (string, bool) {
	if accountEnding.MatchString(value) || accountFingerprint.MatchString(value) {
		return "", false
	}
	// An ending with space around it is read as it was before this rule.
	if accountEnding.MatchString(strings.TrimSpace(value)) {
		return normalizedAccount(value)
	}
	value = strings.TrimSpace(value)
	start, ok := accountBegin(value)
	if !ok {
		return "", false
	}
	rest := value[start:]
	n, ok := normalizedAccount(rest)
	if !ok {
		return "", false
	}
	// A word after the number may be part of it or not: only an IBAN, which
	// its check digits close, is read with words inside.
	if !wholeIBAN(n) {
		for _, w := range strings.Fields(rest) {
			if !strings.ContainsFunc(w, unicode.IsNumber) {
				return "", false
			}
		}
	}
	// A whole IBAN with further numbers beside it is two readings.
	parts := strings.FieldsFunc(rest, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("-./", r) })
	if !wholeIBAN(n) {
		for i := range parts {
			for j := i + 1; j <= len(parts); j++ {
				outside := strings.Join(parts[:i], "") + strings.Join(parts[j:], "")
				if strings.ContainsFunc(outside, unicode.IsNumber) && wholeIBAN(strings.Join(parts[i:j], "")) {
					return "", false
				}
			}
		}
	}
	return n, true
}

// accountBegin is where the account begins in value, false when it has no
// number or its start can be read two ways.
func accountBegin(value string) (int, bool) {
	start := accountStart(value)
	if start <= 0 {
		return start, start == 0
	}
	// An IBAN opening with a word of its own, its country code, is one.
	for i := range value[:start] {
		if i == 0 || value[i-1] == ' ' || value[i-1] == ',' {
			if wholeIBAN(accountSeparators.Replace(value[i:])) {
				return i, true
			}
		}
	}
	// Two capitals before the number may be part of it.
	before := strings.FieldsFunc(value[:start], func(r rune) bool { return unicode.IsSpace(r) || r == ',' })
	if len(before) == 0 {
		return 0, false
	}
	if last := before[len(before)-1]; len(last) == 2 && strings.ToUpper(last) == last && strings.ToLower(last) != last {
		return 0, false
	}
	return start, true
}

// accountStart is where the first word with a number in it starts, -1 when no
// word has one.
func accountStart(value string) int {
	start := 0
	for i, r := range value {
		switch {
		case unicode.IsSpace(r) || r == ',':
			start = i + len(string(r))
		case unicode.IsNumber(r):
			return start
		}
	}
	return -1
}

// accountAlone reports that value is an account number with nothing before it.
func accountAlone(value string) bool {
	_, ok := accountText(value)
	start, _ := accountBegin(strings.TrimSpace(value))
	return ok && (start == 0 || accountEnding.MatchString(strings.TrimSpace(value)))
}

// accountUnreadText is the difference of an account that reads as none.
const accountUnreadText = "The bank account was not compared: what was agreed is not written as one account number"

// askedAccountUnreadText is the same for the account the person asked for.
const askedAccountUnreadText = "The bank account was not compared with what you asked: it is not written as one account number"

// accountAskedUnread is whether both the request and the proposal state an
// account and either is one no number could be read from.
func accountAskedUnread(asked, proposed dealTerms) bool {
	a, b := asked.Conditions[bankAccountCondition], proposed.Conditions[bankAccountCondition]
	return a != "" && b != "" && (unreadAccount(a) || unreadAccount(b))
}

// askedAccountUnread reports the difference of an asked account not compared.
func askedAccountUnread(r dealCheckResult) bool {
	return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Text == askedAccountUnreadText })
}

// accountUnread reports that difference among r's.
func accountUnread(r dealCheckResult) bool {
	return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Text == accountUnreadText })
}

// refuseNamedOfferAccounts is false only in tests of offers signed before the
// rule, and the other side's.
var refuseNamedOfferAccounts = true

// unreadAccountMark follows the sealed form of a text no account could be read
// from: fingerprinted, so it is never carried in full, and never compared.
// The form before it is as any other, so the scan for an account written
// elsewhere knows it too.
const unreadAccountMark = " unread"

func unreadAccount(v string) bool { return strings.HasSuffix(v, unreadAccountMark) }
