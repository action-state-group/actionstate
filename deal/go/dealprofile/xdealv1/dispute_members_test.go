package xdealv1_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The referee members (actionstate#668), a ruling's dispute and stepped_in,
// and committed files (actionstate#3420), as vectors the three readers share.
// EB_WRITE_MEMBER_VECTORS=1 rewrites them.
const memberVectors = "../../../../testdata/deal-v1/referee/vectors.json"

type memberCase struct {
	Name   string         `json:"name"`
	Record map[string]any `json:"record"`
	// With is the offer an agreement is checked against.
	With map[string]any `json:"with,omitempty"`
	// Want is "ok", or the stage that refuses.
	Want string `json:"want"`
}

func fixtureRecord(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../x-deal-v1/fixtures/appendix-a/" + path)
	require.NoError(t, err)
	var f struct {
		Record map[string]any `json:"record"`
	}
	require.NoError(t, json.Unmarshal(raw, &f))
	return f.Record
}

// with is record with its body's members set, or removed when nil is given as
// absent.
type absent struct{}

func with(record map[string]any, members map[string]any) map[string]any {
	out := maps.Clone(record)
	body := maps.Clone(out["body"].(map[string]any))
	for k, v := range members {
		if _, gone := v.(absent); gone {
			delete(body, k)
			continue
		}
		body[k] = v
	}
	out["body"] = body
	return out
}

func memberCases(t *testing.T) []memberCase {
	offer := fixtureRecord(t, "buyer-journal/05-offer.json")
	agreement := fixtureRecord(t, "seller-book/01-agreement.json")
	ruling := fixtureRecord(t, "case-book/01-ruling.json")
	perform := fixtureRecord(t, "seller-book/03-delivery.json")
	settle := fixtureRecord(t, "seller-book/02-payment-received.json")

	backup := maps.Clone(offer["body"].(map[string]any)["adjudicator"].(map[string]any))
	backup["key_id"] = "backup-key"
	statement := map[string]any{"operator": "Lamp Court Ltd", "ties": "none", "fee_payer": "the buyer", "record_url": "https://referee.example/record"}
	files := func(kind string) []any {
		return []any{map[string]any{"kind": kind, "commitment": strings.Repeat("a", 64)}}
	}
	refs := map[string]any{"backup_adjudicator": backup, "adjudicator_statement": statement, "backup_adjudicator_statement": statement}
	ties := map[string]any{"adjudicator": "none", "backup_adjudicator": "none"}
	named := with(offer, refs)
	// agreed is the agreement to o, citing it, with members set.
	agreed := func(o map[string]any, members map[string]any) map[string]any {
		digest, err := xdealv1.Digest(o)
		require.NoError(t, err)
		set := map[string]any{"offer": xdealv1.RefTo(digest)}
		maps.Copy(set, members)
		return with(agreement, set)
	}
	both := maps.Clone(refs)
	both["own_ties"] = ties
	soleRefs := map[string]any{"adjudicator_statement": statement, "backup_adjudicator": nil}
	other := maps.Clone(statement)
	other["fee_payer"] = "the seller"

	offerCase := func(name, want string, members map[string]any) memberCase {
		return memberCase{Name: name, Record: with(offer, members), Want: want}
	}
	set := func(base map[string]any, k string, v any) map[string]any {
		out := maps.Clone(base)
		if _, gone := v.(absent); gone {
			delete(out, k)
		} else {
			out[k] = v
		}
		return out
	}
	long := set(statement, "ties", strings.Repeat("x", 501))
	sameKey := set(backup, "key_id", offer["body"].(map[string]any)["adjudicator"].(map[string]any)["key_id"])
	return []memberCase{
		offerCase("an offer with a referee, a backup and both statements", "ok", refs),
		offerCase("an offer with one referee and its statement", "ok", soleRefs),
		offerCase("a backup without its statement", "record", set(refs, "backup_adjudicator_statement", absent{})),
		offerCase("a backup under the referee's key", "record", set(refs, "backup_adjudicator", sameKey)),
		offerCase("a backup statement with no backup", "record", set(refs, "backup_adjudicator", nil)),
		offerCase("a null backup with no statement", "record", map[string]any{"backup_adjudicator": nil}),
		offerCase("a statement and no referee", "record", map[string]any{"adjudicator": nil, "forums": []any{}, "adjudicator_statement": statement}),
		offerCase("a backup and no referee", "record", set(set(refs, "adjudicator", nil), "forums", []any{})),
		offerCase("ties of 501 characters", "schema", set(refs, "adjudicator_statement", long)),
		offerCase("an empty operator", "schema", set(refs, "adjudicator_statement", set(statement, "operator", ""))),
		offerCase("a statement with another member", "schema", set(refs, "adjudicator_statement", set(statement, "note", "x"))),
		offerCase("a return policy file", "ok", map[string]any{"files": files("return_policy")}),
		{Name: "the agreement to it", Record: agreed(named, both), With: named, Want: "ok"},
		{Name: "an agreement with no own_ties", Record: agreed(named, refs), With: named, Want: "record"},
		{Name: "own_ties naming a backup the deal has not", Record: agreed(with(offer, soleRefs), set(soleRefs, "own_ties", ties)), With: with(offer, soleRefs), Want: "record"},
		{Name: "a null backup tie with a backup named", Record: agreed(named, set(both, "own_ties", set(ties, "backup_adjudicator", nil))), With: named, Want: "record"},
		{Name: "another statement than the offer's", Record: agreed(named, set(both, "adjudicator_statement", other)), With: named, Want: "agreement"},
		{Name: "an agreement that drops the offer's referees", Record: agreed(named, nil), With: named, Want: "agreement"},
		{Name: "an absent backup for a null one", Record: agreed(with(offer, soleRefs), map[string]any{"adjudicator_statement": statement, "own_ties": set(ties, "backup_adjudicator", nil)}), With: with(offer, soleRefs), Want: "ok"},
		{Name: "a ruling with its dispute, stepped in", Record: with(ruling, map[string]any{"dispute": xdealv1.RefTo(strings.Repeat("b", 64)), "stepped_in": "refusal"}), Want: "ok"},
		{Name: "a stepped-in ruling on a deal with no backup", Record: with(ruling, map[string]any{"stepped_in": "refusal"}), With: agreement, Want: "agreement"},
		{Name: "a stepped-in ruling on a deal with a backup", Record: with(ruling, map[string]any{"stepped_in": "refusal"}), With: agreed(named, both), Want: "ok"},
		{Name: "a ruling stepped in for another reason", Record: with(ruling, map[string]any{"stepped_in": "holiday"}), Want: "schema"},
		{Name: "a delivery with a file of a kind nobody knows", Record: with(perform, map[string]any{"files": files("weather_report")}), Want: "ok"},
		{Name: "a payment with its authentication file", Record: with(settle, map[string]any{"files": files("payment_authentication")}), Want: "ok"},
		{Name: "an empty file list", Record: with(perform, map[string]any{"files": []any{}}), Want: "schema"},
		{Name: "a file that carries more than its kind and commitment", Record: with(perform, map[string]any{"files": []any{map[string]any{"kind": "receipt_proof", "commitment": strings.Repeat("a", 64), "name": "scan.jpg"}}}), Want: "schema"},
	}
}

func TestReadersTakeTheRefereeMembersAndFiles(t *testing.T) {
	if os.Getenv("EB_WRITE_MEMBER_VECTORS") != "" {
		out, err := json.MarshalIndent(map[string]any{"cases": memberCases(t)}, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(memberVectors, append(out, '\n'), 0o644))
	}
	raw, err := os.ReadFile(memberVectors)
	require.NoError(t, err)
	var set struct{ Cases []memberCase }
	require.NoError(t, json.Unmarshal(raw, &set))
	require.Len(t, set.Cases, len(memberCases(t)), "rewrite the vectors")
	for _, c := range set.Cases {
		record, err := json.Marshal(c.Record)
		require.NoError(t, err)
		if c.With == nil {
			err = xdealv1.Check(record)
		} else {
			agreement, decodeErr := xdealv1.Decode(record)
			require.NoError(t, decodeErr, c.Name)
			offer, decodeErr2 := json.Marshal(c.With)
			require.NoError(t, decodeErr2)
			decoded, decodeErr3 := xdealv1.Decode(offer)
			require.NoError(t, decodeErr3, c.Name)
			if agreement.Block.RecordType == xdealv1.TypeRuling {
				err = xdealv1.CheckRuling(agreement, decoded)
			} else {
				err = xdealv1.CheckAgreement(agreement, decoded, "")
			}
		}
		got := "ok"
		var stage *dealprofile.StageError
		if errors.As(err, &stage) {
			got = stage.Stage
		}
		assert.Equal(t, c.Want, got, "%s: %v", c.Name, err)
	}
}
