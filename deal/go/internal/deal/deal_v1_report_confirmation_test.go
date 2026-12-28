package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestV1ConfirmationLinesTellTheThreeStatesApart(t *testing.T) {
	assert.Equal(t, []string{v1NoConfirmation}, v1ConfirmationLines(nil))
	assert.Equal(t, v1ConfirmationSection{Lines: []string{v1NoConfirmation}}, v1ConfirmationOf(nil))

	all := func(total, quantity, date, duplicate string) []comparedValue {
		return []comparedValue{{What: "total", Result: total}, {What: "quantity", Result: quantity},
			{What: "charged_before_cancel_by", Result: date}, {What: "duplicate_charge", Result: duplicate}}
	}
	assert.Equal(t, []string{"The shop's email: no duplicate charge found among the confirmations and payments recorded before this email.",
		"The shop's email was compared and agrees on: total, quantity, charge date."},
		v1ConfirmationLines([]v1Confirmation{{SignedByShop: true, Compared: all("match", "match", "match", "none_found")}}))

	differs := all("differs", "within_limit", "not_compared", "none_found")
	differs[0].Detail = "Approved $48.00; the shop's email says $64.00"
	assert.Equal(t, []string{
		"The shop's email differs on total: Approved $48.00; the shop's email says $64.00.",
		"The shop's email: the quantity is within your limit; the deal records no price to compare it with.",
		"The shop's email: no duplicate charge found among the confirmations and payments recorded before this email.",
		"The shop's email, not compared: charge date.",
	}, v1ConfirmationLines([]v1Confirmation{{SignedByShop: true, Compared: differs}}))

	// Nothing compared never reads as agreement, and neither does a deal that
	// could not be read.
	assert.Equal(t, []string{
		"An email signed by other.example, not confirmed as the shop's (email 1 of 2), not compared: total, quantity, charge date, duplicate charge.",
		"The shop's email (email 2 of 2): nothing could be compared with this deal.",
	}, v1ConfirmationLines([]v1Confirmation{
		{From: "other.example", Compared: all("not_compared", "not_compared", "not_compared", "not_compared")},
		{SignedByShop: true},
	}))
}

// On a real x-deal-v1 deal, each recorded email is one confirmation.
func TestAV1DealsRecordedEmailsBecomeItsConfirmations(t *testing.T) {
	h := everydayBuyer(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	read := func() (got []v1Confirmation) {
		withSession(t, func(s *dealSession) {
			events, err := s.v1StoredEvents(t.Context(), h.dealID)
			require.NoError(t, err)
			got = v1Confirmations(events)
		})
		return got
	}
	assert.Empty(t, read())
	out := dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	got := read()
	require.Len(t, got, 1)
	assert.Equal(t, "shop.example", got[0].From)
	assert.Len(t, got[0].Compared, len(out["compared"].([]any)))
}

// An email's date is not the date money was taken.
func TestTheChargeDateIsNotCompared(t *testing.T) {
	got := withoutChargeDate([]comparedValue{{What: "charged_before_cancel_by", Result: "differs", Detail: "Charged on 2026-12-01"}})
	assert.Equal(t, []comparedValue{{What: "charged_before_cancel_by", Result: "not_compared"}}, got)
}

// An email that confirms nothing is not a charge to compare with.
func TestOtherEmailsAreLeftOutOfTheComparison(t *testing.T) {
	email := func(id, kind string) sealedEvent {
		return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{
			Email: &merchantEmail{Parsed: merchantEmailParsed{Kind: kind}}}}}
	}
	events := []sealedEvent{email("quote", "quote"), email("confirmation", "confirmation"), email("other", "")}
	assert.Equal(t, []sealedEvent{events[1]}, withoutOtherEmails(events))
	assert.Len(t, events, 3)
}

// A cancellation confirms nothing.
func TestACancellationEmailIsNotAConfirmation(t *testing.T) {
	events := []sealedEvent{{CapsuleID: "c", Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{
		Email: &merchantEmail{Parsed: merchantEmailParsed{Kind: "cancellation"}}}}}}
	assert.Equal(t, v1ConfirmationSection{Lines: []string{v1NoConfirmation}}, v1ConfirmationOf(events))
}

// Three orders for the same amount: the third differs from each of the first
// two, and each is its own line.
func TestEveryDuplicateChargeIsItsOwnLine(t *testing.T) {
	h := everydayBuyer(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), h.dealID)
		require.NoError(t, err)
		// Two more orders for the same amount, made from the sealed email.
		first := events[len(events)-1]
		for i, order := range []string{"B-2", "C-3"} {
			next := first
			evidence := *first.Event.Evidence
			email := *evidence.Email
			email.Parsed.OrderID = order
			email.Raw = append(slices.Clone(email.Raw), order...) // other bytes: another email
			evidence.Email = &email
			next.Event.Evidence, next.CapsuleID, next.Event.N = &evidence, order, first.Event.N+int64(i)+1
			events = append(events, next)
		}
		got := v1Confirmations(events)
		require.Len(t, got, 3)
		var duplicates int
		for _, v := range got[2].Compared {
			if v.What == "duplicate_charge" && v.Result == "differs" {
				duplicates++
			}
		}
		assert.Equal(t, 2, duplicates, "%v", got[2].Compared)

		// A total keeps its own sentence, which names the price as well as the
		// limit, although the report also flags this step's total.
		dearer := events[len(events)-1]
		evidence := *dearer.Event.Evidence
		email := *evidence.Email
		amount := *email.Parsed.TotalMinor * 10 // over the limit
		email.Parsed.TotalMinor, email.Parsed.OrderID = &amount, "D-4"
		email.Raw = nil // so the parsed total is what is read
		evidence.Email = &email
		dearer.Event.Evidence, dearer.CapsuleID, dearer.Event.N = &evidence, "D-4", dearer.Event.N+1
		events = append(events, dearer)
		state, err := foldDeal(events)
		require.NoError(t, err)
		_, anomalies := merchantReport(events, state)
		require.True(t, slices.ContainsFunc(anomalies, func(a dealReportItem) bool {
			return a.Kind == "charged_differs" && slices.Contains(a.Steps, "D-4")
		}), "%v", anomalies)
		total := []comparedValue{{What: "total", Result: "differs", Detail: "the total's own sentence"}}
		assert.Equal(t, total, everyDifference(total, events, "D-4"))
	})
}

// The report itself says the three states, in its output and on your own
// page; no copy for someone else carries them.
func TestAV1ReportSaysWhatTheConfirmationShows(t *testing.T) {
	h := everydayBuyer(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	report := func(extra ...string) (map[string]any, []string) {
		page := filepath.Join(t.TempDir(), "report.html")
		out := dealRun(t, append([]string{"report", "--deal", h.dealID, "--html", page}, extra...)...)
		raw, err := os.ReadFile(page)
		require.NoError(t, err)
		var notes []string
		if strings.Contains(string(raw), `"approvalNotes":[`) {
			require.NoError(t, json.Unmarshal(pageBootstrapField(t, raw, "approvalNotes"), &notes))
		}
		said, _ := out["confirmation"].(map[string]any)
		return said, notes
	}
	said, notes := report()
	assert.Equal(t, false, said["recorded"])
	assert.Contains(t, notes, v1NoConfirmation)

	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	said, notes = report()
	assert.Equal(t, true, said["recorded"])
	lines, _ := said["lines"].([]any)
	require.NotEmpty(t, lines)
	for _, line := range lines {
		assert.Contains(t, notes, line)
		// The deal's shop is another domain, so nothing reads as agreement.
		assert.NotContains(t, line, "agrees")
	}

	// The sealed report, the withheld form and the seller's own report say
	// nothing of the email.
	sealed := filepath.Join(t.TempDir(), "report.json")
	mine := dealRun(t, "report", "--deal", h.dealID, "--out", sealed)
	assert.Contains(t, mine, "confirmation")
	// The file's own bytes, payload included.
	file := string(readPair(t, sealed))
	assert.Contains(t, file, `"agent_input":`)
	assert.NotContains(t, file, `"confirmation"`)
	assert.NotContains(t, file, "not confirmed as the shop")
	withheld := dealRun(t, "report", "--deal", h.dealID, "--bundle", filepath.Join(t.TempDir(), "withheld.json"), "--withheld")
	assert.NotContains(t, withheld, "confirmation")
	h.seller.act(t)
	assert.NotContains(t, dealRun(t, "report", "--deal", h.dealID), "confirmation")
	h.buyer.act(t)

	bundle := filepath.Join(t.TempDir(), "shared.json")
	out := dealRun(t, "report", "--deal", h.dealID, "--bundle", bundle, "--share", "counterparty", "--to", "the shop")
	assert.NotContains(t, out, "confirmation")
	raw, err := os.ReadFile(bundle)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "not confirmed as the shop")
}
