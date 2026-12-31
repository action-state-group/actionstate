// SPDX-License-Identifier: Apache-2.0

package report

import (
	"strconv"

	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// Shorter forms of calls the package makes, kept for its tests.

// checkReceipts judges receipts against the Result's claims before anything
// is rendered: each module is a receipt module, a receipt's exchange capsule is
// cited by the claims of at most one deal (one no deal cites is ignored), a
// deal has one receipt (entries for several of its exchange records that agree,
// by state or bundle digest, are one; ones that differ, or that name one
// exchange record twice, are refused), and each carried bundle of a deal on the page
// passes the page gate and is one that one of the page's receipt modules takes.
// records are the bundle's records as evidencebook.VerifyBundle read them.
func checkReceipts(receipts *Receipts, claims []evidenceresult.Claim, records []evidencebook.PeerRecord) (checkedReceipts, error) {
	return checkReceiptsWithKeys(receipts, claims, records, nil, nil, nil)
}

// checkReceiptBundle holds one carried receipt to what the page then shows:
// it passes the page gate (the verdict a deal page is written under) and a
// module the page carries takes it. checkReceipts also holds it to the
// exchange it is given for (receiptNames).
func checkReceiptBundle(deal string, r Receipt, modules []presentation.Manifest) error {
	_, err := checkReceiptBundleWithKeys("deal "+strconv.Quote(deal), r, modules, nil)
	return err
}

// receiptPageGate is the verdict of the page that opens a carried receipt:
// capsule-cli's page gate, or, for a producer-selected bundle only (a Mesh
// node's receipt: its interval coverage is withheld as
// selection_not_checkable, by design), agent-action-capsule's page verdict,
// which the page runtime and the receipt modules apply
// (bundle.VerifyBundleForPage and bundle.Verified; capsule-viewer#386), when
// every record's producer signature also verifies (evidencebook#1543). Any
// other bundle the page gate refuses stays refused, with its reason.
func receiptPageGate(value map[string]interface{}) error {
	_, err := receiptPageVerdict(value, nil)
	return err
}

// producerSigned requires every record of value to carry a producer signature
// that verifies: the page verdict rejects an invalid one but admits a record
// with none, or one whose key is not available (evidencebook#1543). Such a
// record is named; anything else is gate, the page gate's own refusal.
func producerSigned(value map[string]interface{}, gate error) error {
	return producerSignedWithKeys(value, gate, nil)
}
