package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A whole time, fraction and offset included, stays in a shared copy; a code
// beside it does not (evidencebook#2787).
func TestASharedCopyKeepsAWholeTime(t *testing.T) {
	for _, at := range []string{"2026-12-23T00:05:09Z", "2026-12-23T00:05:09+08:00", "2026-12-23T00:05:09.123Z", "2026-12-23T00:05:09-06:00", "2026-12-23T00:05:09.123456-06:00", "2026-12-23T00:05:09.1234567890Z", "2026-12-23t00:05:09z"} {
		assert.Empty(t, codeLocs("seen at "+at+", as sent"), at)
		assert.Empty(t, phoneLocs("seen at "+at+", as sent"), at)
		locs := codeLocs("seen at " + at + ", pickup 481516")
		assert.Len(t, locs, 1, at)
	}
	for _, not := range []string{"2026-13-41T00:05:09.123Z"} {
		assert.NotEmpty(t, codeLocs(not), not)
	}
}

// A date, or the start of a time, is no order number.
func TestAMailsTimeIsNoOrderNumber(t *testing.T) {
	read := func(text string) string {
		return parseMerchantEmail([]byte("Subject: x\r\n\r\n" + text + "\r\n")).OrderID
	}
	assert.Empty(t, read("Order 2026-12-23T00:05:09Z"))
	assert.Empty(t, read("Receipt 2026-12-23"))
	assert.Equal(t, "A-10293", read("Order 2026-12-23t00:05:09z\r\nOrder number: A-10293"))
	assert.Equal(t, "A-10293", read("Order 2026-12-23T00:05:09Z\r\nOrder number: A-10293"))
	assert.Equal(t, "2026-10293", read("Order number: 2026-10293"))
}
