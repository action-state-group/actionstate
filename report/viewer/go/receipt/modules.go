// SPDX-License-Identifier: Apache-2.0

package receipt

import "sort"

// receiptModuleIDs mirrors RECEIPT_MODULE_IDS in ts/src/evidence-graph-view.ts;
// TestReceiptModuleIDsMatchTypeScript fails when the two differ.
var receiptModuleIDs = map[string]struct{}{
	"capsuleviewer.receipt.unilateral/v0": {},
	"capsuleviewer.receipt.seller/v0":     {},
	"capsuleviewer.receipt.bilateral/v0":  {},
	"capsuleviewer.receipt.deal/v1":       {},
	// evidencebook's deal view (capsulectl/internal/deal/assets), until
	// evidencebook's pages have moved to this package's modules.
	"capsulectl.deal-view/v0":          {},
	"capsulectl.deal-view-composed/v0": {},
}

// ReceiptModuleIDs are the presentation module ids a report line may open a
// carried receipt with, sorted. It is the set the viewer's report page checks
// (RECEIPT_MODULE_IDS in ts/src/evidence-graph-view.ts): this package's deal
// receipt modules and evidencebook's two deal-view modules.
//
// It is not Kinds, the receipt modules this package ships
// (RECEIPT_PAGE_MODULE_IDS in the TypeScript), which includes
// capsuleviewer.receipt.provider/v0 and leaves out evidencebook's modules.
//
// The slice is a fresh copy on each call.
func ReceiptModuleIDs() []string {
	out := make([]string, 0, len(receiptModuleIDs))
	for id := range receiptModuleIDs {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// IsReceiptModule reports whether id is one of ReceiptModuleIDs.
//
// It is only the last step of the report page's decision, the membership test
// on a module id already resolved: the page first verifies the carried bundle
// and resolves its module for an audience and a format (presentation.Matches
// and the registry), and only then asks whether the resolved id is a receipt
// module. It takes the id alone, with no audience or format.
func IsReceiptModule(id string) bool {
	_, ok := receiptModuleIDs[id]
	return ok
}
