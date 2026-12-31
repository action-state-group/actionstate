// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// sealedReturnReceipt plays a return to its receipt: the buyer records it, the
// seller records receiving it, and the buyer holds that record.
func sealedReturnReceipt(t *testing.T) *handshakeV1 {
	t.Helper()
	h, _ := adjudicatedDeal(t)
	d := t.TempDir()
	said := func() {
		clockAt(t, cli.Clock().Add(time.Hour))
		dealRun(t, "note", "--deal", h.dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"unused"}`))
	}
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	said()
	sent := filepath.Join(d, "return.json")
	mine := dealRun(t, "perform", "--deal", h.dealID, "--act", "return_unused", "--observed", "carrier_scan", "--out", sent)
	h.seller.act(t)
	dealRun(t, "receive", sent)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	said()
	back := filepath.Join(d, "received.json")
	dealRun(t, "perform", "--deal", h.dealID, "--act", "return_received_unused", "--observed", "carrier_scan", "--answers", mine["record_id"].(string), "--out", back)
	checkpointDeals(t)
	h.buyer.act(t)
	dealRun(t, "receive", back)
	checkpointDeals(t)
	return h
}

type receiptCopy struct {
	report, section []byte
	read            xdealv1.ReportRead
	book            xdealv1.ReportBook
}

func readReceiptCopy(t *testing.T, path string) receiptCopy {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var bundle struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(data, &bundle))
	c := receiptCopy{report: bundle.Extensions[dealprofile.ReportExtension], section: bundle.Extensions[xdealv1.Profile]}
	c.read, err = xdealv1.VerifyReportBundle(c.report, c.section)
	require.NoError(t, err)
	var x xdealv1.ReportBundle
	require.NoError(t, json.Unmarshal(c.section, &x))
	c.book = x.Book
	return c
}

// carriedReceipts is the extension as the file written by `deal report` holds it.
func carriedReceipts(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var bundle struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(data, &bundle))
	return bundle.Extensions[xdealv1.ReturnReceiptsExtension]
}

func heldReceipts(t *testing.T, c receiptCopy) []byte {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	s, err := openDealSession(context.Background(), p)
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	ext, err := xdealv1.HeldReturnReceipts(context.Background(), s.shelf, c.read.Report, c.book)
	require.NoError(t, err)
	return ext
}

// The buyer's own copy can carry the seller's receipt of the return, and no
// other copy can (actionstate#4017).
func TestAV1BuyersCopyCarriesTheSellersReturnReceipt(t *testing.T) {
	h := sealedReturnReceipt(t)
	h.buyer.act(t)
	file := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	own := readReceiptCopy(t, file)
	ext := heldReceipts(t, own)
	require.NotNil(t, ext)
	// The report writes it into the file itself.
	assert.JSONEq(t, string(ext), string(carriedReceipts(t, file)))

	ids, err := xdealv1.VerifyReturnReceipts(own.report, own.section, ext)
	require.NoError(t, err)
	require.Len(t, ids, 1)
	var carried xdealv1.ReturnReceipts
	require.NoError(t, json.Unmarshal(ext, &carried))
	receipt := carried.Records[ids[0]]
	read, err := xdealv1.VerifyBook(receipt)
	require.NoError(t, err)
	assert.Equal(t, ids[0], read.RecordID)

	with := func(records map[string]json.RawMessage) []byte {
		b, err := json.Marshal(xdealv1.ReturnReceipts{Records: records})
		require.NoError(t, err)
		return b
	}
	for name, bad := range map[string]struct {
		ext  []byte
		want string
	}{
		"no record":                 {with(map[string]json.RawMessage{}), "carries no record"},
		"another id":                {with(map[string]json.RawMessage{"0000": receipt}), "holds the record"},
		"the holder's own record":   {with(map[string]json.RawMessage{own.bookID(t): own.book.Agreement}), "counterparty_key"},
		"a member nobody has named": {[]byte(`{"records":{},"more":1}`), "more"},
	} {
		_, err := xdealv1.VerifyReturnReceipts(own.report, own.section, bad.ext)
		assert.ErrorContains(t, err, bad.want, name)
	}

	// `deal verify` passes the copy with the receipts and fails one whose extension does not hold.
	whole, err := os.ReadFile(file)
	require.NoError(t, err)
	for name, records := range map[string][]byte{"verified": ext, "failed": with(map[string]json.RawMessage{"0000": receipt})} {
		var bundle map[string]any
		require.NoError(t, json.Unmarshal(whole, &bundle))
		var raw any
		require.NoError(t, json.Unmarshal(records, &raw))
		bundle["extensions"].(map[string]any)[xdealv1.ReturnReceiptsExtension] = raw
		changed, err := json.Marshal(bundle)
		require.NoError(t, err)
		path := filepath.Join(t.TempDir(), name+".json")
		require.NoError(t, os.WriteFile(path, changed, 0o600))
		out, err := invoke(t, "", "verify", "--bundle", path)
		if name == "verified" {
			require.NoError(t, err, out)
			assert.NotContains(t, out, DealV1ReturnReceiptsFailed)
		} else {
			assert.Error(t, err)
			assert.Contains(t, out, DealV1ReturnReceiptsFailed)
		}
	}

	// The same record on the copy made to send is refused, and the writer adds none to it.
	shared := filepath.Join(t.TempDir(), "shared.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", shared, "--share", "counterparty", "--to", "Kettle Shop")
	other := readReceiptCopy(t, shared)
	assert.Nil(t, heldReceipts(t, other))
	assert.Nil(t, carriedReceipts(t, shared))
	// A shared copy that carries the extension anyway is INVALID.
	sharedBytes, err := os.ReadFile(shared)
	require.NoError(t, err)
	var carrying map[string]any
	require.NoError(t, json.Unmarshal(sharedBytes, &carrying))
	carrying["extensions"].(map[string]any)[xdealv1.ReturnReceiptsExtension] = json.RawMessage(ext)
	changed, err := json.Marshal(carrying)
	require.NoError(t, err)
	stuffed := filepath.Join(t.TempDir(), "stuffed.json")
	require.NoError(t, os.WriteFile(stuffed, changed, 0o600))
	out, err := invoke(t, "", "verify", "--bundle", stuffed)
	assert.Error(t, err)
	assert.Contains(t, out, DealV1ReturnReceiptsFailed)
	_, err = xdealv1.VerifyReturnReceipts(other.report, other.section, ext)
	assert.ErrorContains(t, err, "only a buyer's own copy")

	// The rule reads the extension out of the bundle's extensions, and reads nothing where it is absent.
	got, err := dealV1ReturnReceipts([]byte(`{}`))
	require.NoError(t, err)
	assert.Nil(t, got)
	extensions, err := json.Marshal(map[string]json.RawMessage{
		dealprofile.ReportExtension: own.report, DealProfileV1: own.section, xdealv1.ReturnReceiptsExtension: ext,
	})
	require.NoError(t, err)
	got, err = dealV1ReturnReceipts(extensions)
	require.NoError(t, err)
	assert.Equal(t, ids, got)
}

func (c receiptCopy) bookID(t *testing.T) string {
	t.Helper()
	read, err := xdealv1.VerifyBook(c.book.Agreement)
	require.NoError(t, err)
	return read.RecordID
}
