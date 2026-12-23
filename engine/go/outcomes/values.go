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

// withinLimits says whether raw, read as JSON, holds no number of more than
// maxDigits digits and opens no more than maxDepth brackets at once. What a
// string holds counts for neither. It reads cut-short input the same way.
func withinLimits(raw []byte) bool {
	digits, depth := 0, 0
	inString, escaped := false, false
	for _, c := range raw {
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		if c >= '0' && c <= '9' {
			if digits++; digits > maxDigits {
				return false
			}
			continue
		}
		digits = 0
		switch c {
		case '"':
			inString = true
		case '[', '{':
			if depth++; depth > maxDepth {
				return false
			}
		case ']', '}':
			depth--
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

// isoTime is the plain forms of an ISO 8601 time, each of which Python's
// datetime.fromisoformat reads the same way. It reads more forms than these; one
// of those is an unknown time here, which leaves a row undecided at most.
var isoTime = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2})(?::(\d{2})(?::(\d{2})(?:\.(\d{1,6}))?)?)?` +
	`(Z|[+-]\d{2}:\d{2})?)?$`)

// parseTime reads an ISO 8601 time; aware says it names a zone.
func parseTime(s string) (t time.Time, aware, ok bool) {
	m := isoTime.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false, false
	}
	n := func(group int) int {
		v, _ := strconv.Atoi(m[group])
		return v
	}
	year, month, day, hour, minute, second := n(1), n(2), n(3), n(4), n(5), n(6)
	micro, _ := strconv.Atoi((m[7] + "000000")[:6])
	at := time.Date(year, time.Month(month), day, hour, minute, second, micro*1000, time.UTC)
	// time.Date carries an out of range part over; such a time is not one.
	if year < 1 || hour > 23 || minute > 59 || second > 59 || at.Month() != time.Month(month) || at.Day() != day {
		return time.Time{}, false, false
	}
	return at, m[8] != "", true
}
