package guard

import (
	"fmt"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

// How the 7-day total reads ledger records by their decision, direction and
// amounts.
func TestSpendRecordsInTheWindow(t *testing.T) {
	p, err := pack.LoadEveryday040()
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEngine(p)
	if err != nil {
		t.Fatal(err)
	}
	a := sixDollarPurchase(t)
	yes, reject, accept := true, "reject", "accept"
	record := func(i int, change func(*Record)) Record {
		amount := int64(2500000)
		r := Record{CapsuleID: fmt.Sprintf("c%d", i), ActionID: fmt.Sprintf("payments.send/%d", i),
			Operator: a.Operator, Developer: a.Developer, Timestamp: a.Timestamp, AmountMinor: &amount}
		change(&r)
		return r
	}
	for name, c := range map[string]struct {
		records []Record
		result  Result
		pending string
	}{
		"undecided":                  {[]Record{record(1, func(*Record) {})}, NotApplicable, WindowUnreadable},
		"rejected":                   {[]Record{record(1, func(r *Record) { r.Decision = &reject })}, Pass, ""},
		"dry run":                    {[]Record{record(1, func(r *Record) { r.DryRun = &yes })}, Pass, ""},
		"outside":                    {[]Record{record(1, func(r *Record) { r.Timestamp = "2001-01-01T00:00:00Z" })}, Pass, ""},
		"a dry run of it":            {[]Record{record(1, func(r *Record) { r.Decision = &accept; r.DryRun = &yes }), record(1, func(*Record) {})}, NotApplicable, WindowUnreadable},
		"a dry run counts nothing":   {[]Record{record(1, func(r *Record) { r.DryRun = &yes; zero := int64(0); r.SpendMinor = &zero }), record(1, func(*Record) {})}, NotApplicable, WindowUnreadable},
		"a claim":                    {[]Record{record(1, func(r *Record) { r.Stated = &Statement{Class: "spend"} })}, Pass, ""},
		"no capsule ids":             {[]Record{record(1, func(r *Record) { r.CapsuleID, r.Decision = "", &accept; small := int64(100); r.AmountMinor = &small }), record(2, func(r *Record) { r.CapsuleID = "" })}, NotApplicable, WindowUnreadable},
		"an executed copy":           {[]Record{record(1, func(r *Record) { d := executedDecision; r.Decision = &d; small := int64(100); r.AmountMinor = &small }), record(1, func(*Record) {})}, Pass, ""},
		"an accepted one, no amount": {[]Record{record(1, func(r *Record) { r.Decision = &accept; r.AmountMinor = nil }), record(1, func(*Record) {})}, NotApplicable, WindowUnreadable},
		"its own act":                {[]Record{record(1, func(r *Record) { r.Decision = &accept; small := int64(100); r.AmountMinor = &small }), record(1, func(*Record) {})}, Pass, ""},
	} {
		d, err := e.Check(a, MemoryHistory(c.records))
		if err != nil {
			t.Fatal(err)
		}
		caps := capsOf(t, d)
		if caps.Result != c.result || caps.Pending() != c.pending {
			t.Errorf("%s: caps %s %q, want %s %q", name, caps.Result, caps.Pending(), c.result, c.pending)
		}
	}
}

// A fold that does not count executed acts (spend.weekly/3.0.0) keeps its
// behaviour: its packs are frozen.
func TestSpendRecordsUnderAnOlderFold(t *testing.T) {
	p, err := pack.LoadEveryday035()
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEngine(p)
	if err != nil {
		t.Fatal(err)
	}
	a := sixDollarPurchase(t)
	amount := int64(2500000)
	d, err := e.Check(a, MemoryHistory([]Record{{CapsuleID: "c1", ActionID: "payments.send/1", Operator: a.Operator,
		Developer: a.Developer, Timestamp: a.Timestamp, AmountMinor: &amount}}))
	if err != nil {
		t.Fatal(err)
	}
	if caps := capsOf(t, d); caps.Result != Pass || caps.Pending() != "" {
		t.Errorf("caps %s %q, want pass", caps.Result, caps.Pending())
	}
}

// A ledger capsule's direction is read by an executed-acts fold only: money
// received is not spend under it, and an older fold counts as before.
func TestLedgerDirection(t *testing.T) {
	a := sixDollarPurchase(t)
	r, err := DecodeCapsule([]byte(fmt.Sprintf(`{"capsule_id":"c","action_id":"payments.send/1","operator":%q,"developer":%q,"timestamp":%q,"asg_payload":{"spend_minor":10000,"direction":"in"}}`,
		a.Operator, a.Developer, a.Timestamp)))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		load   func() (pack.Pack, error)
		result Result
	}{
		"executed acts": {pack.LoadEveryday040, Pass},
		"older":         {pack.LoadEveryday035, Fail},
	} {
		p, err := c.load()
		if err != nil {
			t.Fatal(err)
		}
		e, err := NewEngine(p)
		if err != nil {
			t.Fatal(err)
		}
		d, err := e.Check(a, MemoryHistory([]Record{r}))
		if err != nil {
			t.Fatal(err)
		}
		if caps := capsOf(t, d); caps.Result != c.result {
			t.Errorf("%s: caps %s, want %s", name, caps.Result, c.result)
		}
	}
}

// A direction that is not a string is ignored: the capsule still decodes.
func TestDecodeCapsuleWithAnOddDirection(t *testing.T) {
	for _, direction := range []string{"1", "null", "{}"} {
		r, err := DecodeCapsule([]byte(`{"capsule_id":"c","asg_payload":{"direction":` + direction + `}}`))
		if err != nil || r.ledgerDirection != nil {
			t.Errorf("%s: %v, direction %v", direction, err, r.ledgerDirection)
		}
	}
}
