// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const orderChecksSentence = "checks of the merchant's order are not in this copy."

var orderDigest = strings.Repeat("ab", 32)

// orderChecksJSON is the protocol's vector in testdata/deal-v1/order-checks.
func orderChecksJSON(t *testing.T, protocol string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "deal-v1", "order-checks", protocol+".json"))
	require.NoError(t, err)
	var b bytes.Buffer
	require.NoError(t, json.Compact(&b, raw))
	return b.String()
}

// noteOrder records the held order's digest, as the host does.
func noteOrder(t *testing.T, dealID, source string) {
	t.Helper()
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input",
		writeJSON(t, fmt.Sprintf(`{"about":"merchant order","source":%q,"detail":"order-91, sha256:%s; octets kept on this device"}`, source, orderDigest)))
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
}

func keepOrderChecks(t *testing.T, dealID, body string) (string, error) {
	t.Helper()
	return invoke(t, "", "--profile", "deal", "deal", "order-checks", "--deal", dealID, "--file", writeJSON(t, body))
}

func reportFile(t *testing.T, dealID, flag string, extra ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report")
	dealRun(t, append([]string{"report", "--deal", dealID, flag, path}, extra...)...)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(raw)
}

func TestOrderChecksAreOnTheHoldersPageAlone(t *testing.T) {
	for protocol, source := range map[string]string{"ucp": "ucp_order", "acp": "acp_checkout"} {
		t.Run(protocol, func(t *testing.T) {
			dealID := noLayerAgreed(t)
			noteOrder(t, dealID, source)

			// No record: no rows and no sentence.
			assert.NotContains(t, reportFile(t, dealID, "--bundle"), orderChecksSentence)
			assert.NotContains(t, reportFile(t, dealID, "--html"), `"orderChecks":`)

			out, err := keepOrderChecks(t, dealID, orderChecksJSON(t, protocol))
			require.NoError(t, err, out)
			assert.Contains(t, out, dealOrderLogID(dealID))

			page := reportFile(t, dealID, "--html")
			assert.Contains(t, page, `"orderChecks":{`)
			assert.Contains(t, page, "a fulfillment event")
			assert.NotContains(t, page, orderChecksSentence)

			for name, extra := range map[string][]string{
				"own bundle":   nil,
				"counterparty": {"--share", "counterparty", "--to", "the shop"},
				"audit":        {"--share", "audit", "--to", "the auditor"},
			} {
				got := reportFile(t, dealID, "--bundle", extra...)
				assert.Contains(t, got, `"x-deal-order-checks-withheld/v0":{"note":"The buyer's own checks of the merchant's order are not in this copy."}`, name)
				for _, private := range []string{"adapt-order", "a fulfillment event", "the order says delivered", `"order_checks"`, `"orderChecks"`} {
					assert.NotContains(t, got, private, name)
				}
				path := filepath.Join(t.TempDir(), "copy.json")
				require.NoError(t, os.WriteFile(path, []byte(got), 0o600))
				verified, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", path)
				require.NoError(t, err, verified)
				assert.Contains(t, verified, `"VALID"`, name)
				if extra == nil {
					continue
				}
				// The page built from a copy made for someone else carries neither the option nor what it holds.
				sent := filepath.Join(t.TempDir(), "copy.html")
				dealRun(t, "report", "--copy", path, "--html", sent)
				drawn := withoutViewerRuntime(mustRead(t, sent))
				for _, private := range []string{"adapt-order", "a fulfillment event", "the order says delivered", `"order_checks"`, `"orderChecks":`} {
					assert.NotContains(t, drawn, private, name)
				}
			}
		})
	}
}

func TestOrderChecksRefusals(t *testing.T) {
	dealID := noLayerAgreed(t)
	good := orderChecksJSON(t, "ucp")

	out, err := keepOrderChecks(t, dealID, good)
	require.Error(t, err, "no evidence note records the digest: %s", out)
	noteOrder(t, dealID, "ucp_order")

	for name, body := range map[string]string{
		"another digest":     strings.Replace(good, orderDigest, strings.Repeat("cd", 32), 1),
		"the other protocol": orderChecksJSON(t, "acp"),
		"unknown status":     strings.Replace(good, `"PASS"`, `"OK"`, 1),
		"unknown verdict":    strings.Replace(good, `"not_evaluable"`, `"maybe"`, 1),
		"nothing to settle":  strings.Replace(good, `,"would_settle":"a fulfillment event"`, "", 1),
		"an overall result":  strings.Replace(good, `{"protocol"`, `{"overall":"met","protocol"`, 1),
		"ucp delegation":     strings.Replace(orderChecksJSON(t, "acp"), `"acp"`, `"ucp"`, 1),
		"two values":         good + good,
		"a longer digest":    strings.Replace(good, orderDigest, orderDigest[:62], 1),
		"no checks":          strings.Replace(good, `[{"property":"possession","status":"PASS","method":"SHA-256 of the held bytes"}]`, "[]", 1),
	} {
		out, err := keepOrderChecks(t, dealID, body)
		assert.Error(t, err, "%s: %s", name, out)
	}
}

func TestOrderNotedTakesTheWholeDigest(t *testing.T) {
	c := orderChecks{Protocol: "ucp", OrderSHA256: orderDigest}
	for detail, want := range map[string]bool{
		"sha256:" + orderDigest:              true,
		"bytes, sha256:" + orderDigest + ";": true,
		"sha256:" + orderDigest + "ff":       false,
		"x-sha256:" + orderDigest:            false,
		"payment_sha256:" + orderDigest:      false,
	} {
		ev := dealEvidence{Source: "ucp_order", Detail: detail}
		assert.Equal(t, want, orderNoted([]sealedEvent{{Event: dealEvent{Kind: "evidence", Evidence: &ev}}}, c), detail)
	}
}

func TestOrderChecksNewestWinsAndTheDealStillReads(t *testing.T) {
	dealID := noLayerAgreed(t)
	noteOrder(t, dealID, "ucp_order")
	for _, body := range []string{orderChecksJSON(t, "ucp"), strings.Replace(orderChecksJSON(t, "ucp"), "a fulfillment event", "a second event", 1)} {
		out, err := keepOrderChecks(t, dealID, body)
		require.NoError(t, err, out)
	}
	page := reportFile(t, dealID, "--html")
	assert.Contains(t, page, "a second event")
	assert.NotContains(t, page, "a fulfillment event")
	listed, err := invoke(t, "", "--profile", "deal", "deal", "list")
	require.NoError(t, err, listed)
	assert.Equal(t, 1, strings.Count(listed, "\tdeal\topen\t"), "the order book is no deal of its own: %s", listed)
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	assert.NotContains(t, reportFile(t, dealID, "--bundle", "--withheld"), "a second event")
}

func TestOrderChecksDelegationNeedsEveryMember(t *testing.T) {
	good := orderChecksJSON(t, "acp")
	_, err := parseOrderChecks([]byte(good))
	require.NoError(t, err)
	for _, member := range []string{`"max_amount":6000,`, `,"expires_at":"2026-12-25T00:00:00Z"`, `"currency":"usd",`, `"reason":"one_time",`, `"psp":"mock",`} {
		require.Contains(t, good, member)
		_, err := parseOrderChecks([]byte(strings.Replace(good, member, "", 1)))
		assert.ErrorContains(t, err, "delegation needs", member)
	}
}

func TestASellerKeepsNoOrderChecks(t *testing.T) {
	h := newHandshakeV1(t)
	h.seller.act(t)
	out, err := keepOrderChecks(t, h.dealID, orderChecksJSON(t, "ucp"))
	require.Error(t, err, out)
	assert.Contains(t, err.Error()+out, "order checks are the buyer's")
}
