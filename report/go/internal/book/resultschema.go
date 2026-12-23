package book

import (
	"fmt"

	"github.com/action-state-group/actionstate/internal/plugin/resultplugin"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The Evidence Result v0 document gate -- the schema, the cross-checks of
// its headline values, the close and calibration rules over the records
// they cite, and its canonical form -- is the core's (cli/result.go,
// capsule-cli#324, #473), so `book result build`,
// `deal terms-result` and the core's `result build` check and canonicalize a
// Result the same way and write the same bytes for it. These are the
// plugin's names for it; the book adds the checks that need the book
// (resultbuild.go).

const (
	resultVersion    = evidenceresult.Version
	resultRecordType = evidencebook.RecordTypeEvidenceResult

	claimTypeRequirement = evidenceresult.TypeRequirement
	claimTypeReconcile   = evidenceresult.TypeReconcile
	claimTypeClose       = evidenceresult.TypeClose
	// claimTypeCalibration is the Result v0 type of a claim that reports one
	// judge's calibration summary (section 4.1).
	claimTypeCalibration = evidenceresult.TypeCalibration
)

// resultClaim is one claim as the gate read it, flattened to the members the
// book's checks use.
type resultClaim struct {
	Index       int
	ID          string
	Type        string
	ContractRef string
	Sufficiency string
	Verdict     string
	// Evidence is claims[].evidence[].digest in order; CarrierEvidence is
	// presentation.evidence[].digest when the carrier is a disclosure.
	Evidence        []string
	CarrierEvidence []string
	// close members, when Type is close.
	CloseState   string
	CloseRef     string
	ClosePeer    string
	ClosePeerRef string
	// reconcile members, when Type is reconcile.
	ReconcilePeer    string
	ReconcileTallies map[string]int64
	// PeriodStart and PeriodEnd are close.period or reconcile.period, as
	// stated.
	PeriodStart, PeriodEnd string
}

// Label names the claim in a refusal by its position only: the id is the
// Result file's own text (evidencebook#2796).
func (c resultClaim) Label() string { return fmt.Sprintf("claims[%d]", c.Index) }

func claimOf(c evidenceresult.Claim) resultClaim {
	claim := resultClaim{
		Index: c.Index, ID: c.ID, Type: c.Type, ContractRef: c.ContractRef,
		Sufficiency: c.Sufficiency, Verdict: c.Verdict,
		Evidence: c.Evidence, CarrierEvidence: c.CarrierEvidence,
	}
	if c.Close != nil {
		claim.CloseState, claim.CloseRef, claim.ClosePeer, claim.ClosePeerRef = c.Close.State, c.Close.Ref, c.Close.Peer, c.Close.PeerRef
		claim.PeriodStart, claim.PeriodEnd = c.Close.PeriodStart, c.Close.PeriodEnd
	}
	if c.Reconcile != nil {
		claim.ReconcilePeer = c.Reconcile.Peer
		claim.PeriodStart, claim.PeriodEnd = c.Reconcile.PeriodStart, c.Reconcile.PeriodEnd
		claim.ReconcileTallies = make(map[string]int64, len(c.Reconcile.Tallies))
		for name, n := range c.Reconcile.Tallies {
			claim.ReconcileTallies[name] = n.Int64()
		}
	}
	return claim
}

// resultDocument is what the gate establishes about a Result: the contracts
// its claims name, the one contract it reports (if any), and its claims.
type resultDocument struct {
	contracts   []string
	contractRef string
	claims      []resultClaim
}

func documentOf(checked resultplugin.CheckedResult) resultDocument {
	claims := make([]resultClaim, len(checked.Claims))
	for i, c := range checked.Claims {
		claims[i] = claimOf(c)
	}
	return resultDocument{contracts: checked.Contracts, contractRef: checked.ContractRef, claims: claims}
}

// checkResult is the whole document gate: the schema, the cross-checks, and
// a close or calibration claim's rules over the records it cites. records
// are those records (resultrecords.go); a Result with such a claim is
// refused without them.
func checkResult(doc map[string]interface{}, contract string, records []evidenceresult.Record) (resultDocument, error) {
	checked, err := resultplugin.CheckResult(doc, contract, records)
	return documentOf(checked), err
}

// statementDigest is the document's canonical (JCS) bytes and their
// SHA-256: the bytes `--out` writes, and the bytes the header carries as its
// statement.
func statementDigest(doc map[string]interface{}) ([]byte, string, error) {
	return resultplugin.ResultStatement(doc)
}

func decodeResultDocument(raw []byte) (map[string]interface{}, error) {
	return resultplugin.DecodeResult(raw)
}

// writeOutput is resultplugin.WriteOutput for a file written after a book record is
// sealed.
func writeOutput(flag, path string, data []byte) error {
	return resultplugin.WriteOutput(flag, path, data, "the record is sealed: see record_id")
}
