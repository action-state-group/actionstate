// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/sharing/vectors.json: what an ask is inside, which asks are
// replays, and the records that carry the term (PROFILE.md, actionstate#3416).
// Rust and Python read the same file. EB_WRITE_SHARING_VECTORS=1 rewrites it.
const sharingVectors = "../../../../testdata/deal-v1/sharing/vectors.json"

type sharingInput struct {
	DealID       string            `json:"deal_id"`
	Offer        json.RawMessage   `json:"offer"`
	Counterparty string            `json:"counterparty"`
	Adjudicator  string            `json:"adjudicator"`
	Holder       string            `json:"holder"`
	Ask          AskBody           `json:"ask"`
	At           string            `json:"at"`
	Request      string            `json:"request"`
	Named        map[string]string `json:"named"`
}

type sharingWant struct {
	Result        string   `json:"result"`
	Rows          []string `json:"rows"`
	UncheckedRows []string `json:"unchecked_rows"`
	Reason        string   `json:"reason"`
}

type sharingMatch struct {
	Name  string       `json:"name"`
	Input sharingInput `json:"input"`
	Want  sharingWant  `json:"want"`
}

type sharingDistinct struct {
	Name string    `json:"name"`
	Asks []AskBody `json:"asks"`
	At   []string  `json:"at"`
	Want []int     `json:"want"`
	// Match, when given, reads the standing ask (the first of Want): what it
	// is inside is Result.
	Match  *sharingInput `json:"match,omitempty"`
	Result string        `json:"result,omitempty"`
}

type sharingRecord struct {
	Name   string          `json:"name"`
	Record json.RawMessage `json:"record"`
	Valid  bool            `json:"valid"`
	Stage  string          `json:"stage,omitempty"`
}

type sharingFile struct {
	Match    []sharingMatch    `json:"match"`
	Distinct []sharingDistinct `json:"distinct"`
	Records  []sharingRecord   `json:"records"`
}

func sharingCases(t *testing.T) sharingFile {
	t.Helper()
	const dealID = "0e2b7c1a-0000-4000-8000-000000003416"
	seller, other, carrier := testKey(1), testKey(2), testKey(3)
	pub := func(k ed25519.PrivateKey) string { return hex.EncodeToString(k.Public().(ed25519.PublicKey)) }
	request := func(deal, derivation string) string {
		return `{"derivation":"` + derivation + `","subject":{"correlation":"` + deal + `"}}`
	}
	digest := func(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
	sign := func(k ed25519.PrivateKey, req string) string {
		return hex.EncodeToString(ed25519.Sign(k, AskSigningBytes(digest(req))))
	}
	row := func(id string) Row {
		return Row{ID: id, OwedBy: "buyer", Owed: json.RawMessage(`"share"`), Kind: RowKindSharing,
			Due: Date{At: "2027-01-01T00:00:00Z"}, WindowEnd: Date{At: "2027-02-01T00:00:00Z"}}
	}
	seconds := int64(86400)
	entries := []SharingEntry{
		{Row: "s1", Who: Party{Role: AskerCounterparty}, What: []string{ShareDealBook}, Until: Date{At: "2027-01-01T00:00:00Z"}},
		{Row: "s2", Who: Party{Role: "carrier"}, What: []string{ShareDealBook, ShareSignedMessages}, Until: Date{After: "delivery", Seconds: &seconds}},
		{Row: "s3", Who: Party{KeyID: pub(carrier)}, What: []string{ShareSignedInputs}, Until: Date{At: "2027-01-01T00:00:00Z"}},
		{Row: "s4", Who: Party{Role: AskerAdjudicator}, What: []string{ShareDealBook, ShareSignedInputs}, Until: Date{At: "2027-01-01T00:00:00Z"}},
	}
	// The other side shares too, on a row of its own.
	theirs := row("s5")
	theirs.OwedBy = "seller"
	entries = append(entries, SharingEntry{Row: "s5", Who: Party{Role: AskerCounterparty}, What: []string{ShareDealBook},
		Until: Date{At: "2027-01-01T00:00:00Z"}})
	offer, err := json.Marshal(map[string]any{"sharing": entries, "terms_rows": TermsRows{
		Rows:  []Row{row("s1"), row("s2"), row("s3"), row("s4"), theirs},
		Named: map[string]Named{"delivery": {Side: "seller", Latest: "2026-12-01T00:00:00Z"}},
	}})
	require.NoError(t, err)

	book := request(dealID, "deal_shared_book/1")
	messages := request(dealID, "deal_shared_messages/1")
	inputs := request(dealID, "deal_shared_inputs/1")
	match := func(name, req string, asker Party, signature, at string, want sharingWant, edit ...func(*sharingInput)) sharingMatch {
		in := sharingInput{DealID: dealID, Offer: offer, Counterparty: pub(seller), Adjudicator: pub(other), Holder: "buyer", At: at, Request: req,
			Named: map[string]string{}, Ask: AskBody{To: AskToHolder, Asker: &asker, Signature: signature,
				Request: Ref{Type: "deal-record", DigestAlg: "SHA-256", Digest: digest(req)}}}
		for _, f := range edit {
			f(&in)
		}
		if want.Rows == nil {
			want.Rows = []string{}
		}
		if want.UncheckedRows == nil {
			want.UncheckedRows = []string{}
		}
		return sharingMatch{Name: name, Input: in, Want: want}
	}
	const now = "2026-11-15T00:00:00Z"
	them := Party{Role: AskerCounterparty, KeyID: pub(seller)}
	carry := Party{Role: "carrier"}
	inside := func(rows ...string) sharingWant { return sharingWant{Result: AskInside, Rows: rows} }
	unchecked := func(rows ...string) sharingWant { return sharingWant{Result: AskUnchecked, UncheckedRows: rows} }
	outside := func(reason string) sharingWant { return sharingWant{Result: AskOutside, Reason: reason} }
	delivered := func(at string) func(*sharingInput) {
		return func(in *sharingInput) { in.Named["delivery"] = at }
	}

	// entryFor gives the counterparty's entries to the role instead.
	entryFor := func(role string) func(*sharingInput) {
		return func(in *sharingInput) {
			in.Offer = json.RawMessage(strings.ReplaceAll(string(in.Offer), `"role":"counterparty"`, `"role":"`+role+`"`))
		}
	}

	f := sharingFile{Match: []sharingMatch{
		match("the counterparty, signed", book, them, sign(seller, book), now, inside("s1")),
		match("no signature", book, them, "", now, outside(AskUnauthenticated)),
		match("signed by another key", book, them, sign(other, book), now, outside(AskUnauthenticated)),
		match("a signature over another deal's request", book, them, sign(seller, request("another", "deal_shared_book/1")), now,
			outside(AskUnauthenticated)),
		match("a request of another deal", request("another", "deal_shared_book/1"), them,
			sign(seller, request("another", "deal_shared_book/1")), now, outside(AskNoSuchSubject)),
		match("an ask that names another request", book, them, sign(seller, book), now, outside(AskRequestMismatch),
			func(in *sharingInput) { in.Request = messages }),
		match("a derivation that shares nothing", request(dealID, "deal_book/1"), them, "", now, outside(AskUnsupported)),
		match("a thing the entry does not give", messages, them, sign(seller, messages), now, outside(AskNotCovered)),
		match("after the fixed time", book, them, sign(seller, book), "2027-01-01T00:00:01Z", outside(AskEntryNoLongerHolds)),
		match("a citation of another row changes nothing", book, them, sign(seller, book), now, inside("s1"),
			func(in *sharingInput) { in.Ask.Term = &AskTerm{Row: "s3"} }),
		match("a counterparty with no key is unchecked", book, Party{Role: AskerCounterparty}, "", now, unchecked("s1"),
			func(in *sharingInput) { in.Counterparty = "" }),
		match("a role nothing checks", messages, carry, "", now, unchecked("s2")),
		match("the adjudicator, as before", book, Party{Role: AskerAdjudicator}, "", now, inside("s4")),
		match("a named key, signed", inputs, Party{KeyID: pub(carrier)}, sign(carrier, inputs), now, inside("s3")),
		match("a named key, not signed", inputs, Party{KeyID: pub(carrier)}, "", now, outside(AskUnauthenticated)),
		match("before the event, within its latest date", messages, carry, "", "2026-12-02T00:00:00Z", unchecked("s2")),
		match("an event that never happened closes the entry", messages, carry, "", "2026-12-02T00:00:01Z",
			outside(AskEntryNoLongerHolds)),
		match("counted from the event", messages, carry, "", "2026-11-03T00:00:00Z", outside(AskEntryNoLongerHolds),
			delivered("2026-11-01T00:00:00Z")),
		match("an event after its latest date counts as that date", messages, carry, "", "2026-12-02T00:00:01Z",
			outside(AskEntryNoLongerHolds), delivered("2026-12-20T00:00:00Z")),
		match("the other side's row is its own to answer", book, them, sign(seller, book), now, inside("s5"),
			func(in *sharingInput) { in.Holder = "seller" }),
		match("a signed key claiming the adjudicator's role", book, Party{Role: AskerAdjudicator, KeyID: pub(seller)}, sign(seller, book), now,
			outside(AskUnauthenticated)),
		match("a signed key claiming the holder's own side", book, Party{Role: "buyer", KeyID: pub(seller)}, sign(seller, book), now,
			outside(AskUnauthenticated), entryFor("buyer")),
		match("a named key is read as itself whatever role it claims", inputs, Party{Role: AskerAdjudicator, KeyID: pub(carrier)}, sign(carrier, inputs),
			now, inside("s3")),
		match("another key claiming the other side", book, Party{Role: "seller", KeyID: pub(other)}, sign(other, book), now,
			outside(AskUnauthenticated), entryFor("seller")),
		match("the other side by its name, signed", book, Party{Role: "seller", KeyID: pub(seller)}, sign(seller, book), now,
			inside("s1"), entryFor("seller")),
		match("a member spelled another way", `{"derivation":"deal_shared_book/1","subject":{"Correlation":"`+dealID+`"}}`, them, "", now,
			outside(AskNoSuchSubject)),
		match("a request that is not an object", `null`, them, "", now, outside(AskRequestMismatch)),
		match("an end past the year 9999", messages, carry, "", "9999-12-31T23:59:59Z", unchecked("s2"), func(in *sharingInput) {
			in.Offer = json.RawMessage(strings.ReplaceAll(string(in.Offer), "2026-12-01T00:00:00Z", "9999-12-31T23:59:59Z"))
		}),
	}}

	ask := func(k ed25519.PrivateKey, req string) AskBody {
		return AskBody{Asker: &Party{Role: AskerCounterparty, KeyID: pub(k)}, Request: Ref{Type: "deal-record", DigestAlg: "SHA-256", Digest: digest(req)}}
	}
	signedAsk := func(role, term string) AskBody {
		a := ask(seller, book)
		a.Asker.Role, a.Signature = role, sign(seller, book)
		if term != "" {
			a.Term = &AskTerm{Row: term}
		}
		return a
	}
	const later = "2026-11-16T00:00:00Z"
	two := []string{now, later}
	standing := f.Match[0].Input
	f.Distinct = []sharingDistinct{
		{Name: "the same request again is one ask", Asks: []AskBody{ask(seller, book), ask(seller, book)}, At: two, Want: []int{0}},
		{Name: "two keys, one request, two asks", Asks: []AskBody{ask(seller, book), ask(other, book)}, At: two, Want: []int{0, 1}},
		{Name: "another request is another ask", Asks: []AskBody{ask(seller, book), ask(seller, messages)}, At: two, Want: []int{0, 1}},
		{Name: "an unsigned record first does not stand for the signed one", Asks: []AskBody{ask(seller, book), signedAsk(AskerCounterparty, "")},
			At: two, Want: []int{1}, Match: &standing, Result: AskInside},
		{Name: "another key's signature first does not stand for the signed one", Asks: []AskBody{func() AskBody {
			a := signedAsk(AskerCounterparty, "")
			a.Signature = sign(other, book)
			return a
		}(), signedAsk(AskerCounterparty, "")}, At: two, Want: []int{1}, Match: &standing, Result: AskInside},
		{Name: "a wrong role claimed first is another ask", Asks: []AskBody{signedAsk("carrier", ""), signedAsk(AskerCounterparty, "")},
			At: two, Want: []int{0, 1}},
		{Name: "a record that differs only in its term: the earliest stands", Asks: []AskBody{signedAsk(AskerCounterparty, "s1"), signedAsk(AskerCounterparty, "s3")},
			At: []string{later, now}, Want: []int{1}, Match: &standing, Result: AskInside},
	}

	load := func(path string) map[string]any {
		raw, err := os.ReadFile("../x-deal-v1/fixtures/appendix-a/" + path)
		require.NoError(t, err)
		var v map[string]any
		require.NoError(t, json.Unmarshal(raw, &v))
		if inner, ok := v["record"].(map[string]any); ok {
			return inner
		}
		return v
	}
	base := load("buyer-journal/05-offer.json")
	body := base["body"].(map[string]any)
	tr := body["terms_rows"].(map[string]any)
	rows := tr["rows"].([]any)
	shared := map[string]any{}
	for k, v := range rows[0].(map[string]any) {
		shared[k] = v
	}
	shared["id"], shared["kind"] = "share_book", RowKindSharing
	delete(shared, "remedies")
	withSharing := func(name, stage string, withRow bool, entries ...any) sharingRecord {
		nb, ntr, rec := map[string]any{}, map[string]any{}, map[string]any{}
		for k, v := range body {
			nb[k] = v
		}
		for k, v := range tr {
			ntr[k] = v
		}
		for k, v := range base {
			rec[k] = v
		}
		if withRow {
			ntr["rows"] = append(append([]any{}, rows...), shared)
		}
		if len(entries) > 0 {
			nb["sharing"] = entries
		}
		nb["terms_rows"], rec["body"] = ntr, nb
		raw, err := json.Marshal(rec)
		require.NoError(t, err)
		return sharingRecord{Name: name, Record: raw, Valid: stage == "", Stage: stage}
	}
	entry := func(row string, who map[string]any, what, until any) map[string]any {
		return map[string]any{"row": row, "who": who, "what": what, "until": until}
	}
	who := map[string]any{"role": "carrier"}
	what := []any{ShareDealBook}
	until := map[string]any{"at": "2027-01-01T00:00:00Z"}
	askRecord := func(name, stage string, body map[string]any) sharingRecord {
		body["request"] = map[string]any{"type": "deal-record", "digest_alg": "SHA-256", "digest": strings.Repeat("a", 64)}
		block := map[string]any{}
		for k, v := range base["x-deal-v1"].(map[string]any) {
			block[k] = v
		}
		block["record_type"] = TypeAsk
		raw, err := json.Marshal(map[string]any{"x-deal-v1": block, "body": body})
		require.NoError(t, err)
		return sharingRecord{Name: name, Record: raw, Valid: stage == "", Stage: stage}
	}
	f.Records = []sharingRecord{
		withSharing("an offer with a sharing term", "", true, entry("share_book", who, what, until)),
		withSharing("a sharing row with no entry", StageRecord, true),
		withSharing("an entry with no sharing row", StageRecord, false, entry("share_book", who, what, until)),
		withSharing("two entries of one row", StageRecord, true, entry("share_book", who, what, until), entry("share_book", who, what, until)),
		withSharing("an entry naming a role and a key", StageRecord, true,
			entry("share_book", map[string]any{"role": "carrier", "key_id": pub(carrier)}, what, until)),
		withSharing("an entry until an event not named", StageRecord, true, entry("share_book", who, what, map[string]any{"after": "nothing"})),
		withSharing("private records asked for", StageSchema, true, entry("share_book", who, []any{"private"}, until)),
		askRecord("an ask received", "", map[string]any{"to": AskToHolder, "term": map[string]any{"row": "share_book"},
			"asker": map[string]any{"role": "counterparty", "key_id": pub(seller)}, "signature": strings.Repeat("a", 128)}),
		askRecord("an ask received with no asker", StageRecord, map[string]any{"to": AskToHolder}),
		askRecord("an ask sent with an asker", StageRecord, map[string]any{"to": "counterparty", "asker": who}),
		askRecord("a signature with no key", StageRecord, map[string]any{"to": AskToHolder, "asker": who, "signature": strings.Repeat("a", 128)}),
	}
	return f
}

func TestSharingVectors(t *testing.T) {
	if os.Getenv("EB_WRITE_SHARING_VECTORS") == "1" {
		raw, err := json.MarshalIndent(sharingCases(t), "", " ")
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll("../../../../testdata/deal-v1/sharing", 0o755))
		require.NoError(t, os.WriteFile(sharingVectors, append(raw, '\n'), 0o644))
	}
	raw, err := os.ReadFile(sharingVectors)
	require.NoError(t, err)
	var f sharingFile
	require.NoError(t, json.Unmarshal(raw, &f))
	want := sharingCases(t)
	require.Len(t, f.Match, len(want.Match))
	require.Len(t, f.Distinct, len(want.Distinct))
	require.Len(t, f.Records, len(want.Records))
	for _, c := range f.Match {
		t.Run(c.Name, func(t *testing.T) {
			var offer ProposeBody
			require.NoError(t, json.Unmarshal(c.Input.Offer, &offer))
			in := c.Input
			got := MatchAsk(SharedAsk{DealID: in.DealID, Offer: offer, Counterparty: in.Counterparty, Adjudicator: in.Adjudicator, Holder: in.Holder,
				Ask: in.Ask, At: in.At, Request: []byte(in.Request), Named: in.Named})
			assert.Equal(t, c.Want, sharingWant{Result: got.Result, Rows: append([]string{}, got.Rows...),
				UncheckedRows: append([]string{}, got.UncheckedRows...), Reason: got.Reason})
		})
	}
	for _, c := range f.Distinct {
		t.Run(c.Name, func(t *testing.T) {
			got := DistinctAsks(c.Asks, c.At)
			assert.Equal(t, c.Want, got)
			if c.Match == nil {
				return
			}
			var offer ProposeBody
			require.NoError(t, json.Unmarshal(c.Match.Offer, &offer))
			in := c.Match
			assert.Equal(t, c.Result, MatchAsk(SharedAsk{DealID: in.DealID, Offer: offer, Counterparty: in.Counterparty,
				Adjudicator: in.Adjudicator, Holder: in.Holder, Ask: c.Asks[got[0]], At: c.At[got[0]],
				Request: []byte(in.Request), Named: in.Named}).Result)
		})
	}
	for _, c := range f.Records {
		t.Run(c.Name, func(t *testing.T) {
			err := Check(c.Record)
			if c.Valid {
				require.NoError(t, err)
				return
			}
			var se *StageError
			require.True(t, errors.As(err, &se), "%v", err)
			assert.Equal(t, c.Stage, se.Stage, "%v", err)
		})
	}
}
