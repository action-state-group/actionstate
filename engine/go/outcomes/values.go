package outcomes

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The rules of Python's values the check follows (see the package comment).

// Past these, Python refuses a number or may refuse a nesting that Go reads.
const (
	maxDigits = 4300
	maxDepth  = 500
)

// ordinary says whether a decoded value is one Python reads the same way: no
// number of more than maxDigits characters, no nesting past maxDepth, and no
// U+FFFD, which is what Go makes of a lone surrogate that Python keeps.
func ordinary(v any, depth int) bool {
	if depth > maxDepth {
		return false
	}
	switch x := v.(type) {
	case string:
		return !strings.ContainsRune(x, utf8.RuneError)
	case json.Number:
		return len(x) <= maxDigits
	case []any:
		for _, item := range x {
			if !ordinary(item, depth+1) {
				return false
			}
		}
	case object:
		for k, item := range x {
			if !ordinary(k, depth) || !ordinary(item, depth+1) {
				return false
			}
		}
	}
	return true
}

// truthy is Python's truth of a decoded JSON value.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		n, finite := number(x)
		return !finite || n.Sign() != 0
	case []any:
		return len(x) > 0
	case object:
		return len(x) > 0
	}
	return true
}

// hashable says whether a value can be a lookup key: a list or an object cannot.
func hashable(v any) bool {
	switch v.(type) {
	case []any, object:
		return false
	}
	return true
}

// number is a JSON number exactly: an integer keeps every digit, one written
// with a point or an exponent is the float64 nearest it. finite is false for one
// past float64's range.
func number(x json.Number) (*big.Rat, bool) {
	if !strings.ContainsAny(x.String(), ".eE") {
		return new(big.Rat).SetString(x.String())
	}
	f, _ := strconv.ParseFloat(x.String(), 64)
	if math.IsInf(f, 0) {
		return nil, false
	}
	return new(big.Rat).SetFloat64(f), true
}

// numeric reads a number or a boolean, which counts as 0 or 1.
func numeric(v any) (*big.Rat, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return big.NewRat(1, 1), true
		}
		return new(big.Rat), true
	case json.Number:
		return number(x)
	}
	return nil, false
}

// idKey is a value used as a lookup key: true, 1 and 1.0 are one key.
func idKey(v any) (string, error) {
	if !hashable(v) {
		return "", fmt.Errorf("%w: an id is a list or an object", errShape)
	}
	if n, ok := numeric(v); ok {
		return "n" + n.RatString(), nil
	}
	b, err := json.Marshal(v)
	return string(b), err
}

// equal is Python's == on decoded JSON values.
func equal(a, b any) bool {
	if x, ok := numeric(a); ok {
		y, ok := numeric(b)
		return ok && x.Cmp(y) == 0
	}
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case object:
		y, ok := b.(object)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, has := y[k]
			if !has || !equal(v, w) {
				return false
			}
		}
		return true
	}
	return hashable(b) && a == b
}

// positiveAmount reads a certificate amount: a number above zero, not a boolean.
// The value is nil for one past float64's range.
func positiveAmount(v any) (*big.Rat, bool) {
	x, ok := v.(json.Number)
	if !ok {
		return nil, false
	}
	n, finite := number(x)
	if !finite {
		return nil, !strings.HasPrefix(x.String(), "-")
	}
	return n, n.Sign() > 0
}

func multiple(amount *big.Rat, of int64) bool {
	return amount != nil && new(big.Rat).Quo(amount, big.NewRat(of, 1)).IsInt()
}

// dottedI folds the dotted and dotless I to i, as Python's case-blind match does.
var dottedI = strings.NewReplacer("\u0130", "i", "\u0131", "i")

// isoTime is what Python's datetime.fromisoformat reads: a calendar or week
// date, then optionally any one character and a time, with or without a zone.
var isoTime = regexp.MustCompile(`^(?:(\d{4})-(\d{2})-(\d{2})|(\d{4})(\d{2})(\d{2})|(\d{4})-W(\d{2})(?:-(\d))?|(\d{4})W(\d{2})(\d)?)` +
	`(?:(?s:.)(?:(\d{2})(?::(\d{2})(?::(\d{2})(?:[.,](\d+))?)?)?|(\d{2})(\d{2})(?:(\d{2})(?:[.,](\d+))?)?)` +
	`(Z|[+-](?:\d{2}(?::\d{2}(?::\d{2}(?:\.\d+)?)?)?|\d{4}(?:\d{2}(?:\.\d+)?)?))?)?$`)

// parseTime reads an ISO 8601 time; aware says it names a zone.
func parseTime(s string) (t time.Time, aware, ok bool) {
	m := isoTime.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false, false
	}
	n := func(groups ...int) int {
		for _, g := range groups {
			if m[g] != "" {
				v, _ := strconv.Atoi(m[g])
				return v
			}
		}
		return 0
	}
	hour, minute, second := n(13, 17), n(14, 18), n(15, 19)
	micro, _ := strconv.Atoi((m[16] + m[20] + "000000")[:6])
	if hour > 23 || minute > 59 || second > 59 {
		return time.Time{}, false, false
	}
	var day time.Time
	if year := n(7, 10); m[7] != "" || m[10] != "" {
		week, weekday := n(8, 11), n(9, 12)
		if m[9] == "" && m[12] == "" {
			weekday = 1
		}
		// The week that holds 4 January is week 1, and weeks start on Monday.
		jan4 := time.Date(year, 1, 4, 0, 0, 0, 0, time.UTC)
		day = jan4.AddDate(0, 0, -(int(jan4.Weekday())+6)%7+(week-1)*7+weekday-1)
		if y, w := day.ISOWeek(); year < 1 || y != year || w != week || weekday < 1 || weekday > 7 {
			return time.Time{}, false, false
		}
	} else {
		year, month, date := n(1, 4), n(2, 5), n(3, 6)
		day = time.Date(year, time.Month(month), date, 0, 0, 0, 0, time.UTC)
		if year < 1 || day.Month() != time.Month(month) || day.Day() != date {
			return time.Time{}, false, false
		}
	}
	at := day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute +
		time.Duration(second)*time.Second + time.Duration(micro)*time.Microsecond)
	return at, m[21] != "", true
}
