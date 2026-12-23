package deal

import (
	"strings"
	"testing"
	"time"
)

func foundAt(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestFoundLaterCardPerStatus(t *testing.T) {
	amount := int64(1100)
	for _, c := range []struct {
		source, observed, status string
		title, statusLine, date  string
	}{
		{foundSourceMuse, "approval", "succeeded", "Approval found later", "Approval seen, payment not confirmed", "Approved "},
		{foundSourceMuse, "approval", "unknown", "Approval found later", "Approval seen, payment not confirmed", "Dated "},
		{foundSourceMuse, "approval", "declined", "Approval found later", "Not paid (declined)", "Dated "},
		{foundSourceMuse, "approval", "expired", "Approval found later", "Not paid (expired)", "Dated "},
		{foundSourceMuse, "approval", "failed", "Approval found later", "Not paid (failed)", "Dated "},
		{foundSourceMuse, "action", "succeeded", "Approval found later", "Approval seen, payment not confirmed", "Dated "},
		{foundSourceGoose, "action", "succeeded", "Purchase found later", "Paid", "Dated "},
		{foundSourceGoose, "", "succeeded", "Purchase found later", "Paid", "Dated "},
		{foundSourceGoose, "approval", "succeeded", "Approval found later", "Approval seen, payment not confirmed", "Approved "},
		{foundSourceGoose, "action", "failed", "Approval found later", "Not paid (failed)", "Dated "},
	} {
		r := foundRow{Source: c.source, SourceID: "lsr_1", SourceAt: foundAt("2026-10-03T18:01:00Z"), FoundAt: foundAt("2026-12-22T10:00:00Z"),
			MerchantDomain: "www.Stickers.example", AmountMinor: &amount, AmountKind: "ceiling", Currency: "usd", Status: c.status, Observed: c.observed}
		card, err := r.card()
		if err != nil {
			t.Fatal(err)
		}
		if card.Title != c.title || card.Lines[0] != "Shop: stickers.example" || card.Lines[2] != c.statusLine ||
			card.Lines[4] != c.date+"Oct 3, 2026 · found Dec 22, 2026" {
			t.Errorf("%s %s %s: %q %q", c.source, c.observed, c.status, card.Title, card.Lines)
		}
		want := "Up to $11.00 · amount charged not known"
		if c.date == "Approved " {
			want = "Approved up to $11.00 · amount charged not known"
		}
		if card.Lines[1] != want {
			t.Errorf("%s %s: amount %q", c.source, c.status, card.Lines[1])
		}
		standing := card.Lines[len(card.Lines)-1]
		if r.paid() != strings.Contains(standing, "made this purchase") {
			t.Errorf("%s %s: standing line %q", c.source, c.status, standing)
		}
	}
}

func TestFoundLaterCardChargedAndUnknown(t *testing.T) {
	amount := int64(627)
	r := foundRow{Source: foundSourceGoose, Status: "succeeded", AmountMinor: &amount, AmountKind: "charged", Currency: "USD"}
	card, err := r.card()
	if err != nil {
		t.Fatal(err)
	}
	if card.Lines[1] != "Charged $6.27, from Goose's activity list" || card.Lines[0] != "Shop: not known" {
		t.Errorf("%q", card.Lines)
	}
	card, err = foundRow{Source: foundSourceMuse, Status: "unknown", Observed: "approval"}.card()
	if err != nil {
		t.Fatal(err)
	}
	if card.Lines[1] != "Amount not known" {
		t.Errorf("%q", card.Lines)
	}
	if _, err := (foundRow{Source: "other"}).card(); err == nil {
		t.Error("an unknown source made a card")
	}
}

func TestFoundLaterCountLine(t *testing.T) {
	paid := foundRow{Source: foundSourceGoose, Status: "succeeded"}
	approval := foundRow{Source: foundSourceMuse, Status: "succeeded"}
	for want, rows := range map[string][]foundRow{
		"":                                       nil,
		"1 purchase found later":                 {paid},
		"2 approvals found later":                {approval, approval},
		"1 purchase and 2 approvals found later": {paid, approval, approval},
	} {
		if got := foundCountLine(rows); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestFoundLaterRowRules(t *testing.T) {
	from, to := foundAt("2026-10-03T00:00:00Z"), foundAt("2026-10-04T00:00:00Z")
	amount := int64(1100)
	row := func(id, at, status string) dealExecutionRecord {
		return dealExecutionRecord{ID: id, At: at, at: foundAt(at), Action: "pay", Status: status, AmountMinor: &amount,
			AmountKind: "ceiling", Currency: "USD", MerchantDomain: "stickers.example"}
	}
	step := func(kind, at string) *dealCoverStep {
		return &dealCoverStep{dealID: "deal-0123456789abcdef", kind: kind, action: "pay", domain: "stickers.example", n: 3, at: foundAt(at)}
	}
	const noon = "2026-10-03T12:00:00Z"
	other := row("b", "2026-10-03T12:01:00Z", "succeeded")
	for name, c := range map[string]struct {
		records []dealExecutionRecord
		steps   []*dealCoverStep
		refused string
	}{
		"unrecorded":                  {[]dealExecutionRecord{row("a", noon, "succeeded")}, nil, ""},
		"declined":                    {[]dealExecutionRecord{row("a", noon, "declined")}, nil, ""},
		"failed, check long before":   {[]dealExecutionRecord{row("a", noon, "failed")}, []*dealCoverStep{step("check", "2026-09-01T00:00:00Z")}, "checked before"},
		"check after does not refuse": {[]dealExecutionRecord{row("a", noon, "failed")}, []*dealCoverStep{step("check", "2026-10-03T13:00:00Z")}, ""},
		"act in window":               {[]dealExecutionRecord{row("a", noon, "succeeded")}, []*dealCoverStep{step("act", noon)}, "already has"},
		"act outside window":          {[]dealExecutionRecord{row("a", noon, "succeeded")}, []*dealCoverStep{step("act", "2026-10-03T12:31:00Z")}, ""},
		"one step, the earlier takes": {[]dealExecutionRecord{row("a", noon, "succeeded"), other}, []*dealCoverStep{step("act", noon)}, "already has"},
		"one step, the later is free": {[]dealExecutionRecord{other, row("a", "2026-10-03T12:02:00Z", "succeeded")}, []*dealCoverStep{step("act", noon)}, ""},
		"outside period":              {[]dealExecutionRecord{row("a", "2026-10-05T00:00:00Z", "succeeded")}, nil, "outside the period"},
		"no such row":                 {[]dealExecutionRecord{other}, nil, "no row"},
		"duplicate id":                {[]dealExecutionRecord{row("a", noon, "succeeded"), row("a", noon, "failed")}, nil, "two rows"},
	} {
		_, err := foundLaterRow(c.records, nil, c.steps, from, to, 30*time.Minute, "a")
		if c.refused == "" && err != nil || c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)) {
			t.Errorf("%s: %v", name, err)
		}
		for _, s := range c.steps {
			if s.used {
				t.Errorf("%s: the caller's step was marked used", name)
			}
		}
	}
}

func TestAuditHostListsDeclinedAndExpiredAsFailedAttempts(t *testing.T) {
	var records []dealExecutionRecord
	for i, status := range []string{"declined", "expired"} {
		r := dealExecutionRecord{ID: status, At: "2026-10-03T12:00:00Z", Tool: "t", Action: "pay", Status: status}
		if err := r.validate(); err != nil {
			t.Fatal(i, err)
		}
		records = append(records, r)
	}
	out := auditHostActions(records, nil, nil, foundAt("2026-10-03T00:00:00Z"), foundAt("2026-10-04T00:00:00Z"), time.Minute)
	if len(out["failed_attempts"].([]map[string]any)) != 2 || len(out["unrecorded"].([]map[string]any)) != 0 {
		t.Errorf("%v", out)
	}
}
