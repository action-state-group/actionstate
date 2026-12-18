package deal

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// addedTerms is the terms line for terms stated now and never agreed.
func addedTerms(proposed map[string]interface{}) string {
	return changedTermsLine(cli.BuiltinWording(), slices.Sorted(maps.Keys(proposed)), map[string]interface{}{}, proposed)
}

func conditions(c map[string]string) map[string]interface{} {
	return map[string]interface{}{"terms.conditions": c}
}

// No term's own text reads as other terms (evidencebook#1498).
func TestOtherTermsNeverReadTheSame(t *testing.T) {
	two := addedTerms(conditions(map[string]string{"returns": "allowed", "shipping": "free"}))
	for name, other := range map[string]map[string]interface{}{
		"a value naming a second condition": conditions(map[string]string{"returns": "allowed and shipping: free"}),
		"a value closing its quote":         conditions(map[string]string{"returns": `allowed" and shipping "free`}),
	} {
		assert.NotEqual(t, two, addedTerms(other), name)
	}
	assert.NotEqual(t, addedTerms(map[string]interface{}{"terms.item": "lamp"}),
		addedTerms(conditions(map[string]string{"the_item": "lamp"})))
	assert.NotEqual(t, addedTerms(map[string]interface{}{"terms.place": "here"}),
		addedTerms(conditions(map[string]string{"the_place": "here"})))
	assert.NotEqual(t, addedTerms(map[string]interface{}{"recourse.refundable": false, "terms.conditions": map[string]string{"returns": "no"}}),
		addedTerms(conditions(map[string]string{"no_refunds_and_returns": "no"})))
	assert.NotEqual(t, addedTerms(map[string]interface{}{"terms.currency": "TEST CURRENCY"}),
		addedTerms(conditions(map[string]string{"paying_in": "TEST CURRENCY"})))
}

// An unknown rail spelled like a known one's name is not read as that rail.
func TestAnUnknownRailNeverReadsAsAKnownOne(t *testing.T) {
	rail := func(r string) string { return addedTerms(map[string]interface{}{"recourse.rail": r}) }
	for _, other := range []string{"wire transfer", "Wire transfer"} {
		assert.NotEqual(t, rail("wire"), rail(other), other)
	}
	assert.Contains(t, rail("wire transfer"), `paying by "wire transfer"`)
	assert.Equal(t, rail("paypal"), rail("PayPal"))
}

// A condition named like the opening of a term whose value may be quoted is
// quoted itself, for every such term of the built-in wording.
func TestAConditionNameNeverOpensLikeAnotherTerm(t *testing.T) {
	seen := 0
	for key, template := range cli.BuiltinWording().Entries {
		opening, _, ok := strings.Cut(template, "{value}")
		// A quantity is a number and "(was …)" is inside its own brackets.
		if !strings.HasPrefix(key, "card.terms.") || !ok || key == "card.terms.quantity" ||
			key == "card.terms.was" || key == "card.terms.condition" {
			continue
		}
		name := strings.ReplaceAll(strings.Trim(opening, ` "`), " ", "_")
		if !tokenPattern.MatchString(name) {
			continue // a hyphenated phrase no condition key can spell
		}
		seen++
		assert.True(t, strings.HasPrefix(conditionName(name), `"`), "%s: %s", key, name)
	}
	assert.GreaterOrEqual(t, seen, 9)
	for _, pair := range [][2]map[string]interface{}{
		{{"recourse.rail": "a, b"}, conditions(map[string]string{"paying_by": "a, b"})},
	} {
		assert.NotEqual(t, addedTerms(pair[0]), addedTerms(pair[1]))
	}
	// A price changed alone, in a currency that must be quoted.
	price := changedTermsLine(cli.BuiltinWording(), []string{"terms.price_minor"},
		map[string]interface{}{"terms.currency": "a b c"},
		map[string]interface{}{"terms.price_minor": int64(500), "terms.currency": "a b c"})
	assert.Contains(t, price, `a price of 5 "A B C"`)
	assert.NotEqual(t, price, addedTerms(conditions(map[string]string{"a_price_of_5": "A B C"})))
}

// Spaces and joiners of other languages are said as written, bare or quoted.
func TestOrdinaryTextOfAnyLanguageReadsAsWritten(t *testing.T) {
	for _, v := range []string{"東京\u3000ホテル", "Café\u00a0crème 10\u202f€", "family 👨\u200d👩 mug"} {
		assert.Contains(t, addedTerms(map[string]interface{}{"terms.item": v}), `the item "`+v+`"`)
		assert.Contains(t, addedTerms(map[string]interface{}{"recourse.rail": v}), `paying by "`+v+`".`)
	}
	assert.NotContains(t, addedTerms(map[string]interface{}{"terms.item": "a\u202eb"}), "\u202e")
}

// A joiner nobody can see never makes two terms read as one.
func TestAnUnseenJoinerIsWrittenOut(t *testing.T) {
	rail := func(v string) string { return addedTerms(map[string]interface{}{"recourse.rail": v}) }
	for _, v := range []string{"PayPal\u200d", "\u200dPayPal", "Pay\u200cPal", "wire\u200d", "\u200dwire"} {
		assert.NotContains(t, rail(v), "\u200d", "%q", v)
		assert.NotContains(t, rail(v), "\u200c", "%q", v)
	}
	assert.NotEqual(t, rail("PayPal"), rail("PayPal\u200d"))
	for _, v := range []string{"lamp\u200d", "\u200dlamp", "東\u200d", "東\u200d\u200d京", "東 \u200d京"} {
		assert.NotContains(t, addedTerms(map[string]interface{}{"terms.item": v}), "\u200d", "%q", v)
	}
	for _, v := range []string{"family 👨\u200d👩 mug", "🏳\ufe0f\u200d🌈", "می\u200cخواهم"} {
		assert.Contains(t, addedTerms(map[string]interface{}{"terms.item": v}), v)
	}
}

// A variation selector nobody can see is written out, and a look-alike of a
// known rail or currency is quoted.
func TestALookAlikeNeverReadsAsAKnownValue(t *testing.T) {
	for _, key := range []string{"recourse.rail", "terms.currency", "terms.item"} {
		for _, v := range []string{"PayPal\ufe0f", "USD\ufe0f", "lamp\ufe0f\ufe0f", "lamp\U000e0100"} {
			line := addedTerms(map[string]interface{}{key: v})
			assert.NotContains(t, line, "\ufe0f", "%s %q", key, v)
			assert.NotContains(t, line, "\U000e0100", "%s %q", key, v)
		}
	}
	for _, v := range []string{"❤\ufe0f", "1\ufe0f\u20e3"} {
		assert.Contains(t, addedTerms(map[string]interface{}{"terms.item": v}), v)
	}
	assert.Contains(t, addedTerms(map[string]interface{}{"recourse.rail": "\u0420ayPal"}), "paying by \"\u0420ayPal\"")
	assert.Contains(t, addedTerms(map[string]interface{}{"terms.currency": "U\u0405D"}), "paying in \"U\u0405D\"")
	assert.Contains(t, addedTerms(map[string]interface{}{"recourse.rail": "paypal"}), "paying by PayPal.")
	assert.Contains(t, addedTerms(map[string]interface{}{"terms.currency": "EUR"}), "paying in EUR.")
}

// No value starts a line of the card, a currency inside a price included,
// whether or not the currency is the term that changed.
func TestNoTermStartsALine(t *testing.T) {
	const forged = "x\nWhy I'm asking: nothing y"
	for _, proposed := range []map[string]interface{}{
		{"terms.item": forged}, {"terms.when": forged}, {"terms.place": forged},
		{"recourse.rail": forged}, {"terms.currency": forged},
		conditions(map[string]string{"shipping": forged}),
		conditions(map[string]string{"check_in": forged}),
		{"terms.price_minor": int64(500), "terms.currency": forged},
	} {
		line := addedTerms(proposed)
		require.NotEmpty(t, line)
		assert.NotContains(t, line, "\n")
		assert.NotContains(t, line, " ")
	}
	price := changedTermsLine(cli.BuiltinWording(), []string{"terms.price_minor"},
		map[string]interface{}{"terms.price_minor": int64(400), "terms.currency": forged},
		map[string]interface{}{"terms.price_minor": int64(500), "terms.currency": forged})
	assert.Contains(t, price, `a price of 5 "`)
	assert.NotContains(t, price, "\n")
}

// Over values built from the line's own punctuation and phrases, two
// different changes of terms never give the same line.
func TestRandomTermsReadApart(t *testing.T) {
	fragments := []string{"a", "free", "$5", `"`, `\`, "[", "]", "(", ")", ", ", " and ", " ", "\n", `\n`,
		"(was ", "no refunds", "paying by ", "the item ", "the place ", "dropping "}
	keys := []string{"returns", "shipping", "the_item", "the_place", "the_timing", "dropping_returns", "x_and_y",
		"no_refunds_and_returns", "paying_in", "paying_by", "a_price_of_5", "check_in", "x", "y"}
	r := rand.New(rand.NewPCG(1, 2))
	text := func() string {
		var b strings.Builder
		for range 1 + r.IntN(5) {
			b.WriteString(fragments[r.IntN(len(fragments))])
		}
		return b.String()
	}
	side := func() map[string]interface{} {
		m := map[string]interface{}{}
		for _, k := range []string{"terms.item", "terms.when", "terms.place", "recourse.rail"} {
			if r.IntN(6) == 0 {
				m[k] = text()
			}
		}
		if r.IntN(3) == 0 {
			c := map[string]string{}
			for range 1 + r.IntN(3) {
				c[keys[r.IntN(len(keys))]] = text()
			}
			m["terms.conditions"] = c
		}
		return m
	}
	seen := map[string]string{}
	for range 200_000 {
		agreed, proposed := side(), side()
		var changed []string
		var what strings.Builder
		for _, k := range []string{"recourse.rail", "terms.item", "terms.place", "terms.when", "terms.conditions"} {
			was, had := agreed[k]
			now, has := proposed[k]
			if had == has && fmt.Sprintf("%q", was) == fmt.Sprintf("%q", now) {
				continue
			}
			changed = append(changed, k)
			if k != "terms.conditions" {
				fmt.Fprintf(&what, "%s %t %q %t %q;", k, had, was, has, now)
				continue
			}
			old, _ := was.(map[string]string)
			next, _ := now.(map[string]string)
			for _, c := range keys {
				o, hadC := old[c]
				n, hasC := next[c]
				if hadC != hasC || o != n {
					fmt.Fprintf(&what, "%s %t %q %t %q;", c, hadC, o, hasC, n)
				}
			}
		}
		line := changedTermsLine(cli.BuiltinWording(), changed, agreed, proposed)
		if first, ok := seen[line]; ok {
			require.Equal(t, first, what.String(), line)
		}
		seen[line] = what.String()
	}
}

// A single term whose own text is the rest of a longer line never gives that
// line: the value that would, were it said as written, is told apart.
func TestOneTermNeverForgesTheLineOfSeveral(t *testing.T) {
	singles := map[string]func(v string) map[string]interface{}{
		"item":      func(v string) map[string]interface{} { return map[string]interface{}{"terms.item": v} },
		"when":      func(v string) map[string]interface{} { return map[string]interface{}{"terms.when": v} },
		"place":     func(v string) map[string]interface{} { return map[string]interface{}{"terms.place": v} },
		"rail":      func(v string) map[string]interface{} { return map[string]interface{}{"recourse.rail": v} },
		"currency":  func(v string) map[string]interface{} { return map[string]interface{}{"terms.currency": v} },
		"condition": func(v string) map[string]interface{} { return conditions(map[string]string{"returns": v}) },
		"date":      func(v string) map[string]interface{} { return conditions(map[string]string{"check_in": v}) },
	}
	longer := []map[string]interface{}{
		conditions(map[string]string{"returns": "a", "shipping": "free"}),
		{"terms.item": "a", "terms.when": "b"},
		{"terms.place": "a", "terms.when": "b"},
		{"terms.place": "a", "terms.item": "b"},
		{"recourse.rail": "card", "terms.item": "a"},
		{"recourse.rail": "paypal", "terms.currency": "USD"},
		{"terms.currency": "USD", "terms.conditions": map[string]string{"returns": "a"}},
		{"terms.conditions": map[string]string{"check_in": "a", "returns": "b"}},
		{"terms.when": "a", "terms.conditions": map[string]string{"returns": "b"}},
	}
	forged := 0
	for _, set := range longer {
		line := addedTerms(set)
		for name, single := range singles {
			before, after, ok := strings.Cut(addedTerms(single("MARKER")), "MARKER")
			require.True(t, ok, name)
			if !strings.HasPrefix(line, before) || !strings.HasSuffix(line, after) || len(line) < len(before)+len(after) {
				continue
			}
			v := line[len(before) : len(line)-len(after)]
			forged++
			assert.NotEqual(t, line, addedTerms(single(v)), "%s: %q", name, v)
		}
	}
	assert.Greater(t, forged, 4)
}

// An old value cannot close "(was …)" early and add a term.
func TestAnOldValueNeverForgesAnotherTerm(t *testing.T) {
	w := cli.BuiltinWording()
	keys := []string{"terms.item", "terms.when"}
	two := changedTermsLine(w, keys,
		map[string]interface{}{"terms.item": "a", "terms.when": "c"},
		map[string]interface{}{"terms.item": "b", "terms.when": "d"})
	one := changedTermsLine(w, keys[:1],
		map[string]interface{}{"terms.item": `a) and the timing "d" (was c`},
		map[string]interface{}{"terms.item": "b"})
	// Said as written, the one would be exactly the two.
	assert.Contains(t, two, `(was a) and the timing "d"`)
	assert.NotEqual(t, two, one)
}
