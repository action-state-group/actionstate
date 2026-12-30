package deal

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// dealWithCondition is an agreed deal whose offer holds one more condition.
func dealWithCondition(t *testing.T, value string) string {
	t.Helper()
	return noLayerAgreedWith(t, func(o string) string {
		return strings.Replace(o, `"terms": {`, `"terms": {"conditions": {"refund_terms":"30 days","refund_page_sha256":"`+value+`"},`, 1)
	})
}

func pageFingerprint(seed string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(seed)))
}

// A saved page's fingerprint in a condition is no personal detail, and both
// copies are written (actionstate#4317).
func TestAPageFingerprintDoesNotBlockACopy(t *testing.T) {
	for name, value := range map[string]string{
		"plain":       pageFingerprint("refund page a"),
		"prefixed":    "sha256:" + pageFingerprint("refund page b"),
		"upper case":  strings.ToUpper(pageFingerprint("refund page c")),
		"among words": "page " + pageFingerprint("refund page a") + " as saved",
		"two of them": pageFingerprint("refund page b") + " " + pageFingerprint("refund page c"),
	} {
		t.Run(name, func(t *testing.T) {
			id := dealWithCondition(t, value)
			dealRun(t, "report", "--deal", id, "--share", "audit", "--to", "the reader", "--bundle", filepath.Join(t.TempDir(), "audit.json"))
		})
	}
}

// The other side's copy, of a completed purchase, is written too.
func TestAPageFingerprintDoesNotBlockTheCounterpartyCopy(t *testing.T) {
	id := dealWithCondition(t, "sha256:"+pageFingerprint("refund page a"))
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+v1LnHash+`"`)))["check_id"].(string)
	dealRun(t, "settle", "--deal", id, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", id, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	dealRun(t, "tick", "--now")
	dealRun(t, "report", "--deal", id, "--share", "counterparty", "--to", "the shop", "--bundle", filepath.Join(t.TempDir(), "copy.json"))
}

// Any other digit beside or joined to a fingerprint keeps the whole value
// read, and the copy is refused as before.
func TestANumberWithAFingerprintIsStillRefused(t *testing.T) {
	fp := pageFingerprint("refund page c")
	for _, value := range []string{
		fp + " 4111111111111111", "sha256:" + fp + " call +14155550134", "GB29NWBK60161331926819 " + fp,
		fp + "4111111111111111", "4111111111111111" + fp[:40], strings.Repeat("7", 64),
		fp + "/482913", fp + "／482913", fp + "％2F482913", fp + " ４８２９１３",
		fp + "@example.org", "sha256@example.org " + fp,
	} {
		assert.Equal(t, value, withoutFingerprints(value))
		id := dealWithCondition(t, value)
		msg := v1Err(t, "report", "--deal", id, "--share", "audit", "--to", "the reader", "--bundle", filepath.Join(t.TempDir(), "audit.json"))
		assert.Contains(t, msg, "refusing to write the audit copy", value)
	}
}

// The refusal of either copy names the condition.
func TestARefusedCopyNamesTheCondition(t *testing.T) {
	id := dealWithCondition(t, pageFingerprint("refund page a")+" card 4111111111111111")
	msg := v1Err(t, "report", "--deal", id, "--share", "audit", "--to", "the reader", "--bundle", filepath.Join(t.TempDir(), "audit.json"))
	assert.Contains(t, msg, "refusing to write the audit copy")
	assert.Contains(t, msg, "terms.conditions.refund_page_sha256")
	assert.NotContains(t, msg, "4111111111111111")
}
