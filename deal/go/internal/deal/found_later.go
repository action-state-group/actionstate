package deal

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// "Found later" (evidencebook#2712): an action the host's own list shows that
// was never agreed through a deal. This file holds which rows of an audit-host
// input may be recorded so, and the words a person reads. The wording is the
// issue's agreed text.

// The sources a row can come from.
const (
	foundSourceMuse  = "muse_stripe_link"
	foundSourceGoose = "goose_activity"
)

// foundRow is what a card is made from: one host row and when it was found.
type foundRow struct {
	Source, SourceID     string
	SourceAt, FoundAt    time.Time
	MerchantDomain       string
	AmountMinor          *int64
	AmountKind, Currency string
	Status, Observed     string
}

// paid: only a Goose action the source says succeeded. A Muse row never shows
// "Paid": what `succeeded` means there is not known (actionstate-muse#432).
func (r foundRow) paid() bool {
	return r.Source == foundSourceGoose && r.Status == "succeeded" && r.Observed != "approval"
}

// approvalShown reports whether the source shows an approval that was given.
func (r foundRow) approvalShown() bool {
	return r.Observed == "approval" && r.Status == "succeeded"
}

type foundCard struct {
	Title   string
	Lines   []string
	Details []string
}

func (r foundRow) card() (foundCard, error) {
	var host, list string
	switch r.Source {
	case foundSourceMuse:
		host, list = "Muse", "Muse's Stripe Link list"
	case foundSourceGoose:
		host, list = "Goose", "Goose's activity list"
	default:
		return foundCard{}, fmt.Errorf("unknown source %q", r.Source)
	}
	title := "Approval found later"
	standing := host + "'s list shows this approval without the deal check, so it wasn't checked against your rules. This only records what " + host + "'s list shows."
	if r.paid() {
		title = "Purchase found later"
		standing = host + " made this purchase without the deal check, so it wasn't checked against your rules before you bought. This only records what " + host + "'s list shows."
	}
	status := "Approval seen, payment not confirmed"
	switch {
	case r.paid():
		status = "Paid"
	case r.Status == "declined" || r.Status == "expired" || r.Status == "failed":
		status = "Not paid (" + r.Status + ")"
	}
	shop := normalDomain(r.MerchantDomain)
	if shop == "" {
		shop = "not known"
	}
	// TODO(#2712): the date and amount words for a row that shows no approval
	// are with Sherlock; this is the proposal.
	dated, upTo := "Dated ", "Up to "
	if r.approvalShown() {
		dated, upTo = "Approved ", "Approved up to "
	}
	amount := "Amount not known"
	if r.AmountMinor != nil {
		money := shownMoney(*r.AmountMinor, strings.ToUpper(r.Currency))
		if r.AmountKind == "charged" {
			amount = "Charged " + money + ", from " + list
		} else {
			amount = upTo + money + " · amount charged not known"
		}
	}
	const day = "Jan 2, 2006"
	return foundCard{
		Title: title,
		Lines: []string{
			"Shop: " + shop,
			amount,
			status,
			"Item: not known",
			dated + r.SourceAt.UTC().Format(day) + " · found " + r.FoundAt.UTC().Format(day),
			"Seen in " + list,
			"Refundable: not known",
			standing,
		},
		Details: []string{host + "'s id: " + r.SourceID},
	}, nil
}

// foundCountLine counts each kind, a zero count left out; "" when there is
// nothing.
func foundCountLine(rows []foundRow) string {
	purchases := 0
	for _, r := range rows {
		if r.paid() {
			purchases++
		}
	}
	count := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	var parts []string
	if purchases > 0 {
		parts = append(parts, count(purchases, "purchase"))
	}
	if approvals := len(rows) - purchases; approvals > 0 {
		parts = append(parts, count(approvals, "approval"))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " and ") + " found later"
}

// foundLaterRow picks the row id of an audit-host input that may be recorded
// as found later: a payment inside the period that the audit matches to no
// deal step, and that no deal's earlier check names, however long before it.
// The card says there was no deal check, so any doubt refuses.
func foundLaterRow(records []dealExecutionRecord, approvals []dealHostApproval, steps []*dealCoverStep, from, to time.Time, window time.Duration, id string) (dealExecutionRecord, error) {
	var target *dealExecutionRecord
	seen := map[string]bool{}
	for i := range records {
		if seen[records[i].ID] {
			return dealExecutionRecord{}, cli.InputError("the executions file has two rows with id " + records[i].ID)
		}
		seen[records[i].ID] = true
		if records[i].ID == id {
			r := records[i]
			target = &r
		}
	}
	switch {
	case target == nil:
		return dealExecutionRecord{}, cli.InputError("the executions file has no row with id " + id)
	case target.Action != "pay":
		return dealExecutionRecord{}, cli.InputError("only a payment row can be recorded as found later")
	case target.at.Before(from) || !target.at.Before(to):
		return dealExecutionRecord{}, cli.InputError("row " + id + " is outside the period")
	}
	for _, s := range steps {
		if s.kind == "check" && !s.at.After(target.at) && s.matchesFacts(*target) &&
			(target.DealID == "" || target.DealID == s.dealID) {
			return dealExecutionRecord{}, cli.InputError(fmt.Sprintf("row %s was checked before it was made: deal %s, step %d (see `deal report`)", id, s.dealID, s.n))
		}
	}
	// auditHostActions sorts its records and marks steps used: give it copies.
	copies := make([]*dealCoverStep, len(steps))
	for i, s := range steps {
		c := *s
		copies[i] = &c
	}
	result := auditHostActions(slices.Clone(records), approvals, copies, from, to, window)
	for _, key := range []string{"unrecorded", "failed_attempts"} {
		rows, ok := result[key].([]map[string]any)
		if !ok {
			return dealExecutionRecord{}, errors.New("audit result has no " + key)
		}
		for _, row := range rows {
			if row["id"] == id {
				return *target, nil
			}
		}
	}
	return dealExecutionRecord{}, cli.InputError("row " + id + " already has a deal record (see `deal audit-host`)")
}
