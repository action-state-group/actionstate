// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// honestDeal is one side's deal of the stores honestScenario writes.
type honestDeal struct {
	config, dealID string
}

// honestScenario runs honest deals that write every kind of record this suite
// can reach. It uses only what the released v0.51.0 suite also has, so that the
// same file writes that release's stores (testdata/v0510-stores/README.md).
func honestScenario(t *testing.T) []honestDeal {
	t.Helper()
	// A buyer's agreed deal: notes, a check the person answers, a payment
	// sent and settled, and a second check.
	h := agreedBoth(t, offerTo)
	id := h.dealID
	h.buyer.act(t)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	note(t, id, "message", `{"from":"counterparty","text":"It ships Monday."}`)
	note(t, id, "searched", `{"where":"ebay","results":2}`)
	note(t, id, "change", `{"source":"counterparty","terms":{"when":"2026-12-01"}}`)
	note(t, id, "evidence", `{"about":"the listing","source":"agent"}`)
	first := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, strings.Replace(payInput, "%s", `,"payment_ref":"`+v1LnHash+`"`, 1)))
	check := first["check_id"].(string)
	if first["verdict"] != "pass" {
		dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check, "--choice", "proceed", "--said", "yes",
			"--shown-card", shownCard(t, first["card"].(string)))
	}
	dealRun(t, "settle", "--deal", id, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", id, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	over := strings.ReplaceAll(strings.Replace(payInput, "%s", `,"payment_ref":"`+strings.Repeat("cd", 32)+`"`, 1), "4500", "9000")
	held := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, over))
	dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", held["check_id"].(string), "--choice", "hold", "--said", "no, hold on",
		"--shown-card", shownCard(t, held["card"].(string)))
	out := []honestDeal{{h.buyer.party.config, id}, {h.seller.party.config, id}}

	// A seller's deal: a lower floor confirmed, a statement checked, approved
	// and claimed.
	seller, buyer := newV1Side(t), newV1Side(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	sale := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["deal_id"].(string)
	buyer.act(t)
	seller.act(t)
	dealRun(t, "receive", file)
	dealRun(t, "note", "--deal", sale, "--kind", "intent", "--opening", writeJSON(t, v1Opening),
		"--input", writeJSON(t, `{"verbatim":"sell the lamp, at least 70","party_role":"seller","min_total_minor":7000,"ordered_representations":[]}`))
	lower := note(t, sale, "intent", `{"verbatim":"60 is fine","min_total_minor":6000}`)
	dealRun(t, "note", "--deal", sale, "--kind", "approval", "--check", lower["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
	said := dealRun(t, "check", "--deal", sale, "--input", writeJSON(t, `{"action":"represent","representing":{"class":"condition","text":"a scratch on the base"}}`))
	of := said["capsule_id"].(string)
	dealRun(t, "note", "--deal", sale, "--kind", "approval", "--check", of, "--choice", "proceed",
		"--said", "yes, tell them", "--shown-card", writeJSON(t, said["card"].(string)))
	claimed := dealRun(t, "note", "--deal", sale, "--kind", "claim", "--check", of,
		"--input", writeJSON(t, `{"class":"condition","text":"a scratch on the base","source_kind":"agent"}`))
	require.NotEmpty(t, claimed["capsule_id"], "%v", claimed)
	return append(out, honestDeal{seller.party.config, sale})
}

// honestLightning is a seller's deal whose Lightning payment was received with
// its proof. The proof is drawn here and is never part of a committed store.
func honestLightning(t *testing.T) honestDeal {
	t.Helper()
	h := agreedBoth(t, offerTo)
	h.seller.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	_, hash, node, pfile := syntheticLightning(t, "sale")
	dealRun(t, lnReceived(h, hash, "--preimage-file", pfile, "--received-to", node, "--out", filepath.Join(t.TempDir(), "leg.json"))...)
	return honestDeal{h.seller.party.config, h.dealID}
}
