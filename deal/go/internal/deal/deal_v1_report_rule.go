package deal

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// verifyV1Report is the x-deal-v1 report rule the core's `verify --bundle`
// runs in the plugin's own deal-format reader (evidencebook#735; it once ran
// through capsule-cli's SetDealV1ReportVerifier, evidencebook-deal#233): the
// core checks a v1 report's neutral part and cannot import EvidenceBook, so
// without this a passing report reads report_rule_not_checked. report is the
// report pair and ext the bundle's x-deal-v1 extension, both as
// xdealv1.VerifyReportBundle takes them: it runs VerifyReport against the
// extension's seq 1 agreement and checks the records the rows rely on. The
// returned read is not needed here, the core shows the report it already read.
func verifyV1Report(report, ext []byte) error {
	_, err := xdealv1.VerifyReportBundle(report, ext)
	return err
}

// dealV1CounterpartyHalf reads a v1 copy's counterparty half
// (evidencebook#850): nil when the copy carries none (the entry then has no
// counterparty_half member, which reads absent, so a copy without one
// reads as before),
// {"status": "verified", "key": <their key's first 16 hex digits>,
// "record": <their agreement's record id>, "size": <their records the
// checkpoint covers>} when it verifies against the agreement the copy's
// book carries, and an error otherwise, which fails the copy. Only the
// holder's own copy (audience keep) may carry one. A verified half shows
// that the other party signed this deal's agreement and stamped it in its
// own book, as of their checkpoint; it says nothing of their later records.
func dealV1CounterpartyHalf(section map[string]interface{}, audience string, exts map[string]interface{}) (map[string]any, error) {
	raw, carried := exts[xdealv1.CounterpartyHalfExtension]
	if !carried {
		return nil, nil
	}
	failed := map[string]any{"status": "failed"}
	if audience != dealprofile.AudienceKeep {
		return failed, errors.New("only the holder's own copy carries the other party's half; this copy is for " + audience)
	}
	book, _ := section["book"].(map[string]interface{})
	agreement, err := json.Marshal(book["agreement"])
	if err != nil {
		return failed, err
	}
	half, err := json.Marshal(raw)
	if err != nil {
		return failed, err
	}
	read, err := xdealv1.VerifyCounterpartyHalf(agreement, half)
	if err != nil {
		return failed, err
	}
	return map[string]any{"status": "verified", "key": read.Key[:16], "record": read.RecordID, "size": read.Size}, nil
}

// What a command says of the two agents' signatures on the agreement
// (actionstate#4284), by what a copy carries. The page says the same
// (receipt_core.js, P.signatures).
const (
	buyerAgentSignedSentence = "The buyer's agent signed this."
	noPersonSentence         = "Nothing here shows that a person approved it."
	sellerSaysSignedSentence = "The seller says both sides signed."
	buyerSaysSignedSentence  = "The buyer says both sides signed."
	buyerNotCarriedSentence  = "This copy does not carry the buyer's signature on the agreement."
	sellerNotCarriedSentence = "This copy does not carry the seller's signature on the agreement."
)

// copySignatureNote is the note for a copy whose records verified: book is its
// x-deal-v1 book, report its sealed report and halfCarried whether it carries
// the other side's verified half. It is "" for the buyer's own copy and for a
// deal whose counterparty signs no records.
func copySignatureNote(book, report map[string]any, halfCarried bool) string {
	agreement, _ := book["agreement"].(map[string]any)
	record, _ := agreement["record"].(map[string]any)
	payload, _ := agreement["payload"].(map[string]any)
	body, _ := payload["body"].(map[string]any)
	role, _ := body["role"].(string)
	theirKey, _ := body["counterparty_key"].(string)
	audience, _ := report["audience"].(string)
	if theirKey == "" || role != xdealv1.RoleSeller && role != xdealv1.RoleBuyer ||
		role == xdealv1.RoleBuyer && audience == dealprofile.AudienceKeep {
		return ""
	}
	buyerKey := theirKey
	if role == xdealv1.RoleBuyer {
		buyerKey, _ = record["key_id"].(string)
	}
	// An approval of the buyer's person, or the notice of one (actionstate#4283):
	// where the copy carries it, it does not say that nothing shows one.
	approved := carriesRecord(book, func(key, kind string) bool {
		return kind == "approval_notice" || kind == xdealv1.TypeApproval && key == buyerKey
	})
	var said []string
	noPerson := func() {
		if !approved {
			said = append(said, noPersonSentence)
		}
	}
	if halfCarried || carriesRecord(book, func(key, kind string) bool { return kind == xdealv1.TypeAgree && key == theirKey }) {
		said = append(said, buyerAgentSignedSentence)
		noPerson()
		return strings.Join(said, " ")
	}
	start, _ := report["start"].(map[string]any)
	saysSigned := start["state"] == xdealv1.StateStarted && start["by"] != xdealv1.ByFirstAct
	if role == xdealv1.RoleSeller {
		if saysSigned {
			said = append(said, sellerSaysSignedSentence)
		}
		said = append(said, buyerNotCarriedSentence)
		noPerson()
		return strings.Join(said, " ")
	}
	if saysSigned {
		said = append(said, buyerSaysSignedSentence)
	}
	// The buyer's copy carries the buyer's own agreement.
	said = append(said, sellerNotCarriedSentence)
	said = append(said, buyerAgentSignedSentence)
	noPerson()
	return strings.Join(said, " ")
}

// carriesRecord is whether v, a book or a part of one, holds a record of which
// is says yes to the signing key and the record type.
func carriesRecord(v any, is func(key, kind string) bool) bool {
	switch m := v.(type) {
	case []any:
		return slices.ContainsFunc(m, func(e any) bool { return carriesRecord(e, is) })
	case map[string]any:
		record, _ := m["record"].(map[string]any)
		payload, _ := m["payload"].(map[string]any)
		block, _ := payload[xdealv1.Profile].(map[string]any)
		key, _ := record["key_id"].(string)
		kind, _ := block["record_type"].(string)
		if kind != "" && is(key, kind) {
			return true
		}
		for _, e := range m {
			if carriesRecord(e, is) {
				return true
			}
		}
	}
	return false
}

// sellerSignatureNote is what deal report says to a seller: of the copy it
// wrote (the bundle, or the bare sealed report when bundle is nil and wrote is
// set), else of the buyer's agreement the seller holds. pair is the sealed
// report and agreement the seller's own.
func sellerSignatureNote(bundle, pair, agreement []byte, wrote, holdsBuyers bool) (string, error) {
	if !wrote {
		if holdsBuyers {
			return buyerAgentSignedSentence + " " + noPersonSentence, nil
		}
		return "", nil
	}
	var report struct {
		Input map[string]any `json:"agent_input"`
	}
	if err := json.Unmarshal(pair, &report); err != nil {
		return "", err
	}
	book, half := map[string]any{}, false
	if bundle != nil {
		var carried struct {
			Extensions map[string]any `json:"extensions"`
		}
		if err := json.Unmarshal(bundle, &carried); err != nil {
			return "", err
		}
		section, _ := carried.Extensions[DealProfileV1].(map[string]any)
		book, _ = section["book"].(map[string]any)
		_, half = carried.Extensions[xdealv1.CounterpartyHalfExtension]
	} else {
		var own any
		if err := json.Unmarshal(agreement, &own); err != nil {
			return "", err
		}
		book["agreement"] = own
	}
	return copySignatureNote(book, report.Input, half), nil
}
