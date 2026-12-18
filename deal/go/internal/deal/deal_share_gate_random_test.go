package deal

import (
	"encoding/base64"
	"encoding/hex"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Random identifiers are not card numbers. A 13-19 digit run inside a hex id,
// a UUID or a base64 value passes the Luhn check one time in ten, so before
// the run had to stand alone the gate refused a shared copy at random: about
// 1 in 300 for a 40-character hex id, 1 in 600 for a UUID. Seeded, so a
// failure here reproduces. Left out on purpose: an id of 19 characters or
// fewer that is all digits (one 8-byte hex id in about 2,000) is a bare
// number, as a card number is, and is still read as one.
func TestDealShareGateIgnoresRandomIdentifiers(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	random := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(r.UintN(256))
		}
		return b
	}
	// A slice, not a map: map order would change which kind draws which
	// random bytes, and the run would not reproduce.
	kinds := []struct {
		name string
		gen  func() string
	}{
		{"hex id (16 bytes)", func() string { return hex.EncodeToString(random(16)) }},
		{"hex id (20 bytes)", func() string { return hex.EncodeToString(random(20)) }},
		{"uuid", func() string {
			h := hex.EncodeToString(random(16))
			return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
		}},
		{"base64 (16 bytes)", func() string { return base64.StdEncoding.EncodeToString(random(16)) }},
		{"base64url (32 bytes)", func() string { return base64.RawURLEncoding.EncodeToString(random(32)) }},
		{"hex id, all digits (32)", func() string { return strings.Repeat("4111", 8) }},
		// A log id as a book carries it: a path-like id whose last segment is
		// 32 hex characters (a deal book "deal/…", an x-deal-v1 case book
		// "case/…", evidencebook#615).
		{"deal log id", func() string { return "deal/" + hex.EncodeToString(random(16)) }},
		{"case log id", func() string { return "case/" + hex.EncodeToString(random(16)) }},
		{"RFC 3339 time", func() string {
			return time.Unix(1_700_000_000+r.Int64N(400_000_000), r.Int64N(1e9)).UTC().Format(time.RFC3339Nano)
		}},
		{"RFC 3339 time, millis", func() string {
			return time.UnixMilli(1_700_000_000_000 + r.Int64N(400_000_000_000)).UTC().Format("2006-01-02T15:04:05.000Z07:00")
		}},
	}
	for _, k := range kinds {
		for range raceRounds(3000) {
			id := k.gen()
			for _, page := range [][]byte{
				gatePage(t, "Reference "+id+" on file"),
				[]byte(`<!doctype html><script>window.__BUNDLE__ = {"line":"Did: pay $6.27 on the card rail","id":"` + id + `"};</script>`),
			} {
				if err := dealPageGate(page, nil); err != nil {
					assert.Fail(t, "a random identifier was refused", "%s %q: %v", k.name, id, err)
					return
				}
			}
		}
	}
	// A written card number is still refused: alone, with separators, joined
	// to a label or glued to a word on one side, folded from fullwidth digits
	// or split by zero-width spaces, whether or not it is this deal's.
	for _, card := range []string{
		"4111111111111111", "4111 1111 1111 1111", "4111-1111-1111-1111", "4242 4242 4242 4242",
		"card 5555555555554444.", "(378282246310005)",
		"pan=4111111111111111", "?card_number=4111111111111111", "VISA-4111-1111-1111-1111",
		"ref-4111111111111111", "pan_4111111111111111", "PAN4111111111111111", "4111111111111111x",
		"card:4111111111111111", "4111111111111111=", "/4111111111111111/", "deal/4111111111111111",
		"\uff14\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11",
		"4111\u200b1111\u200b1111\u200b1111",
		// followed or preceded by a code or a date
		"4111111111111111123", "4111 1111 1111 1111 123", "4111-1111-1111-1111-0428", "123 4111 1111 1111 1111",
		"0428 4111111111111111", "4111111111111111 12/28",
	} {
		assert.Error(t, dealPageGate(gatePage(t, "Paid with "+card), nil), card)
		assert.Error(t, dealPageGate([]byte(`<!doctype html><script>window.__BUNDLE__ = {"line":"Paid with `+card+`"};</script>`), nil), card)
	}
}

// How often a bare number is read as a card number. By its digits a bare
// 13-19 digit number is one, and the anchored windows try up to fourteen
// readings of a longer run, so this is not zero. Logged, not asserted: pages
// carry times as RFC 3339 text (above, never refused), not as epoch numbers.
func TestDealShareGateBareNumberRate(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, k := range []struct {
		name string
		gen  func() string
	}{
		{"epoch milliseconds (13)", func() string { return strconv.FormatInt(1_700_000_000_000+r.Int64N(400_000_000_000), 10) }},
		{"epoch nanoseconds (19)", func() string {
			return strconv.FormatInt(1_700_000_000_000_000_000+r.Int64N(400_000_000_000_000_000), 10)
		}},
		{"random uint64 (mostly 20)", func() string { return strconv.FormatUint(r.Uint64(), 10) }},
	} {
		n := raceRounds(5000)
		refused := 0
		for range n {
			if dealPageGate(gatePage(t, "at "+k.gen()), nil) != nil {
				refused++
			}
		}
		t.Logf("%-26s refused %4d/%d (%.1f%%)", k.name, refused, n, 100*float64(refused)/float64(n))
	}
}

// A deal id is 16 random hex characters, and one whose hex is a letter then a
// Luhn-valid digit run (this one, seen in a real run) read as a card number: the
// deal could never be shared. The deal's own id, and its log id deal/<id>, are
// taken out before the check; a card number on the same page is still refused.
func TestDealShareGateTakesTheDealsOwnIDOut(t *testing.T) {
	const dealID = "deal-b416473025966117"
	events := []sealedEvent{{Event: dealEvent{DealID: dealID, Kind: "open", Open: &dealOpen{}}}}
	page := []byte(`<!doctype html><script>window.__BUNDLE__ = {"deal_id":"` + dealID +
		`","checkpoint":{"log_id":"deal/` + dealID + `"},"line":"Did: pay $6.27 on the card rail"};</script>`)
	assert.ErrorContains(t, dealPageGate(page, nil), "card number", "without the deal's own id, its digits read as a card number")
	assert.NoError(t, dealShareGate(page, events, dealprofile.AudienceCounterparty))
	assert.NoError(t, dealShareGate(page, events, dealprofile.AudienceAdjudicator))
	leaked := []byte(strings.Replace(string(page), "Did: pay $6.27 on the card rail", "Paid with 4111 1111 1111 1111", 1))
	assert.ErrorContains(t, dealShareGate(leaked, events, dealprofile.AudienceCounterparty), "card number")
}

// The deal's own id is taken out only as a whole token: a card number that
// continues it, or is glued to it, is still read whole and refused.
func TestDealShareGateTakesTheDealsOwnIDOutOnlyAsAWholeToken(t *testing.T) {
	gate := func(dealID, text string) error {
		events := []sealedEvent{{Event: dealEvent{DealID: dealID, Kind: "open", Open: &dealOpen{}}}}
		return dealShareGate(gatePage(t, text), events, dealprofile.AudienceCounterparty)
	}
	// The card 6117411111111114 overlaps the id's tail: deleting the id as a
	// substring would leave only 411111111114 behind, too short to be a card.
	assert.ErrorContains(t, gate("deal-b416473025966117", "see deal-b416473025966117411111111114"), "card number", "a card that continues the id")
	// The id's digits alone, without deal-, are a card number by themselves.
	assert.ErrorContains(t, gate("deal-b416473025966117", "ref 416473025966117"), "card number", "the id's digits alone")
	// The id immediately followed by a card number: glued, after a dash, after
	// a space.
	assert.ErrorContains(t, gate("deal-b16473025966", "deal-b164730259664111111111111111"), "card number", "a card glued to the id")
	assert.ErrorContains(t, gate("deal-b16473025966", "deal-b16473025966-4111111111111111"), "card number", "a card after the id and a dash")
	assert.ErrorContains(t, gate("deal-b416473025966117", "deal-b416473025966117 4111 1111 1111 1111"), "card number", "a card right after the id")
	// The same overlap with the continuation in characters the scan folds: a
	// zero-width space, a soft hyphen, fullwidth digits, Arabic-Indic digits.
	for name, rest := range map[string]string{
		"a zero-width space":  "\u200b411111111114",
		"a soft hyphen":       "\u00ad411111111114",
		"fullwidth digits":    "\uff14\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff11\uff14",
		"Arabic-Indic digits": "\u0664\u0661\u0661\u0661\u0661\u0661\u0661\u0661\u0661\u0661\u0661\u0664",
	} {
		assert.ErrorContains(t, gate("deal-b416473025966117", "see deal-b416473025966117"+rest), "card number", "a card that continues the id after "+name)
	}
	// The bare id alone is allowed, in text and as the log id.
	assert.NoError(t, gate("deal-b416473025966117", "deal deal-b416473025966117, log deal/deal-b416473025966117."))
	// A card elsewhere on the page is refused.
	assert.ErrorContains(t, gate("deal-b416473025966117", "deal-b416473025966117 paid with 5555555555554444"), "card number")
}

// A Luhn-valid number with no card network's prefix, such as a merchant's
// order number, is not a card number: the gate reads a card as cardLike does,
// prefix and checksum (evidencebook#787, #772). Card numbers of each network
// are still refused, alone and with a code after them.
func TestDealShareGateReadsACardByItsNetworkPrefix(t *testing.T) {
	for _, order := range []string{"1002003004005005", "7000000000000005", "9999999999999995", "0000000000000000"} {
		require.True(t, luhn(order), order)
		assert.NoError(t, dealPageGate(gatePage(t, "Order "+order+" received"), nil), order)
		assert.NoError(t, dealPageGate([]byte(`<!doctype html><script>window.__BUNDLE__ = {"payment_ref":"`+order+`"};</script>`), nil), order)
	}
	for _, card := range []string{
		"4111111111111111",        // Visa
		"5555555555554444",        // Mastercard
		"2223003122003222",        // Mastercard 2-series
		"378282246310005",         // American Express
		"6011111111111117",        // Discover
		"3530111333300000",        // JCB
		"30569309025904",          // Diners Club
		"6200000000000005",        // UnionPay
		"9792000000000003",        // Troy
		"30600000000001",          // Diners Club 306
		"2200123456789019",        // Mir
		"2205000000000009",        // BORICA
		"3100000000000003",        // China T-Union
		"1946000000000005",        // GPN
		"8600000000000007",        // Uzcard
		"9704000000000000",        // Napas
		"9860000000000000",        // HUMO
		"4111111111111111123",     // with a code after it
		"123 4111 1111 1111 1111", // with a code before it
	} {
		assert.Error(t, dealPageGate(gatePage(t, "Paid with "+card), nil), card)
	}
}
