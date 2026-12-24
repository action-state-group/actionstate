package report

import (
	"errors"
	stdhtml "html"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/report/viewer/go/presentation"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A settlement report (the inference-deals contract or its requirements, the
// settlement card, or any page that discloses a Mesh record) is
// made to be passed on, and its deals' records hold their amounts, models and
// the other side's node id, which the page never shows. So the page it builds
// embeds no record payload (actionstate#2908): each record stays as its
// Capsule, header and digests, and the Result, which holds none of those, stays
// whole. Every check, and the pairing of receipts with deals, runs on the
// bundle as given, before anything is left out.

const (
	inferenceDealsContract = "inference-deals@"
	payloadsExtension      = "evidencebook/payloads"
	producerKeyExtension   = "producer-key/v1"

	sharedPageNotice         = "The deal records are not in this file. It can show that this report hasn't changed since it was sealed, not that its results are right. To check a deal, ask the sender for its receipt."
	sharedPageReceiptsNotice = "Apart from the receipts included here, the deal records are not in this file. It can show that this report hasn't changed since it was sealed, not that its results are right. To check a deal, ask the sender for its receipt."
	ownerPageNotice          = "This is your own page. Don't forward it: the file holds your full deal records, including amounts, models and the other side's node id, even where the page doesn't show them. To share, use the report without them."
)

// inferenceDealsRequirements are the three terms the inference-deals
// evaluator answers, the same under any name a copy of the contract takes.
var inferenceDealsRequirements = []string{"come_through.paid_as_agreed", "come_through.served_as_agreed", "come_through.served_named_model"}

// settlementPage reports whether a page is a settlement report: of the
// inference-deals contract or its requirements under any card, drawn under the
// settlement card, or disclosing a Mesh record. The requirements decide it even
// when the records that would show it are withheld.
func settlementPage(card string, contracts, requirements []string, disclosed map[string]map[string]interface{}) bool {
	if card == "settlement" || slices.ContainsFunc(contracts, func(c string) bool {
		return strings.HasPrefix(c, inferenceDealsContract)
	}) {
		return true
	}
	if slices.ContainsFunc(requirements, func(r string) bool { return slices.Contains(inferenceDealsRequirements, r) }) {
		return true
	}
	for _, payload := range disclosed {
		if isPaymentRecord(payload) {
			return true
		}
		for name := range computeAttestation(payload) {
			if strings.HasPrefix(name, "x-mesh-") || strings.HasPrefix(name, "adjudication_") {
				return true
			}
		}
	}
	return false
}

// withoutRecords takes every record payload out of the bundle a settlement page
// embeds: all disclosures but the root member the Result is read from, and every
// extension but the ones the page is drawn from, so a payload carried under a name added
// later is left out too.
func withoutRecords(bundle map[string]interface{}, root, member string) {
	if disclosures, ok := bundle["disclosures"].(map[string]interface{}); ok {
		for id := range disclosures {
			if id != root {
				delete(disclosures, id)
			}
		}
		if members, ok := disclosures[root].(map[string]interface{}); ok {
			for name := range members {
				if name != member {
					delete(members, name)
				}
			}
		}
	}
	extensions, ok := bundle["extensions"].(map[string]interface{})
	if !ok {
		return
	}
	for name := range extensions {
		switch name {
		case presentation.CardExtension, presentation.PresentationExtension, contractReportExtension, producerKeyExtension:
		default:
			delete(extensions, name)
		}
	}
}

// pageNotice is the sentence, and on the owner's page the list of exchanges,
// put at the top of a settlement report. It is part of the page's own HTML, so
// the page's seal covers it.
func pageNotice(sentence string, lines []string, owner bool) string {
	var b strings.Builder
	mark := `data-settlement-shared role="status"`
	if owner {
		// The page's caution colours, so it does not read as the notice of a
		// page that may be passed on.
		mark = `data-settlement-owner role="status" data-state="partial"`
	}
	b.WriteString(`<div class="aac-banner" ` + mark + `><strong>` + stdhtml.EscapeString(sentence) + `</strong>`)
	if len(lines) > 0 {
		b.WriteString("<ul>")
		for _, line := range lines {
			b.WriteString("<li>" + stdhtml.EscapeString(line) + "</li>")
		}
		b.WriteString("</ul>")
	}
	b.WriteString("</div>")
	return b.String()
}

// withPageNotice puts notice first in the page's body.
func withPageNotice(page, notice string) (string, error) {
	start := strings.Index(page, "<body")
	if start >= 0 {
		if end := strings.Index(page[start:], ">"); end >= 0 {
			at := start + end + 1
			return page[:at] + notice + page[at:], nil
		}
	}
	return "", cli.Hint(errors.New("page has no body"), "the settlement report's page has no body to carry its notice; nothing was written")
}
