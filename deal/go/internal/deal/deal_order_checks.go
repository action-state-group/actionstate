// SPDX-License-Identifier: Apache-2.0

// `deal order-checks`: what the holder's own side checked on a UCP or ACP
// order, kept on a private book of the deal and drawn on the holder's page
// alone (actionstate#3185; x-deal-v1 PROFILE.md, the order checks file).

package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

const (
	orderChecksRecordType = "order_checks"
	// orderChecksWithheldExtension marks a copy that leaves the rows out; its
	// note is the sentence such a copy shows.
	orderChecksWithheldExtension = "x-deal-order-checks-withheld/v0"
	orderChecksMaxBytes          = 256 << 10
)

// orderChecks is the order checks file, and the record's payload. It has no
// overall result: a member it does not list is refused.
type orderChecks struct {
	Protocol     string                  `json:"protocol"`
	OrderID      string                  `json:"order_id"`
	OrderSHA256  string                  `json:"order_sha256"`
	Adapter      orderCheckAdapter       `json:"adapter"`
	Checks       []orderCheckRow         `json:"checks"`
	OwnChecks    []orderCheckRow         `json:"own_checks,omitempty"`
	Expectations []orderCheckExpectation `json:"expectations,omitempty"`
	Delegation   *orderCheckDelegation   `json:"delegation,omitempty"`
}

type orderCheckAdapter struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type orderCheckRow struct {
	Property string `json:"property"`
	Check    string `json:"check,omitempty"`
	Status   string `json:"status"`
	Method   string `json:"method"`
	Detail   string `json:"detail,omitempty"`
}

type orderCheckExpectation struct {
	Requirement string `json:"requirement"`
	Verdict     string `json:"verdict"`
	Reason      string `json:"reason,omitempty"`
	WouldSettle string `json:"would_settle,omitempty"`
}

// orderCheckDelegation is ACP's delegated payment, without the token or the card.
type orderCheckDelegation struct {
	PSP       string `json:"psp"`
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	MaxAmount *int64 `json:"max_amount"`
	Currency  string `json:"currency"`
	Reason    string `json:"reason"`
	ExpiresAt string `json:"expires_at"`
}

var (
	orderCheckStatuses = []string{"PASS", "FAIL", "NOT_PRESENT", "NOT_CHECKED", "INCONCLUSIVE"}
	orderCheckVerdicts = []string{"met", "not_met", "not_evaluable"}
	// orderCheckNoteSources are the evidence-note sources that record a held
	// order's digest, by protocol.
	orderCheckNoteSources = map[string]string{"ucp": "ucp_order", "acp": "acp_checkout"}
)

// dealOrderLogID names a deal's order checks book. It is private: no copy of
// the deal carries it and no verb shares it.
func dealOrderLogID(dealID string) string { return dealLogID(dealID) + "/order" }

func parseOrderChecks(raw []byte) (orderChecks, error) {
	var c orderChecks
	bad := func(format string, a ...any) (orderChecks, error) {
		return orderChecks{}, cli.InputError("--file: " + fmt.Sprintf(format, a...))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return bad("%v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return bad("it holds more than one JSON value")
	}
	if _, ok := orderCheckNoteSources[c.Protocol]; !ok {
		return bad("protocol must be ucp or acp")
	}
	if c.OrderID == "" || c.Adapter.Name == "" || c.Adapter.Version == "" {
		return bad("order_id, adapter.name and adapter.version are required")
	}
	if !isHex64(c.OrderSHA256) {
		return bad("order_sha256 must be the order's SHA-256 in lower-case hex")
	}
	if len(c.Checks) == 0 {
		return bad("checks holds no row")
	}
	for _, r := range slices.Concat(c.Checks, c.OwnChecks) {
		if r.Property == "" || r.Method == "" || !slices.Contains(orderCheckStatuses, r.Status) {
			return bad("a check needs a property, a method and a status of %s", strings.Join(orderCheckStatuses, ", "))
		}
	}
	for _, e := range c.Expectations {
		if e.Requirement == "" || !slices.Contains(orderCheckVerdicts, e.Verdict) {
			return bad("an expectation needs a requirement and a verdict of %s", strings.Join(orderCheckVerdicts, ", "))
		}
		if e.Verdict == "not_evaluable" && e.WouldSettle == "" {
			return bad("an expectation that is not_evaluable needs would_settle")
		}
	}
	if d := c.Delegation; d != nil {
		if c.Protocol != "acp" {
			return bad("delegation is ACP's")
		}
		if d.PSP == "" || d.URL == "" || !isHex64(d.SHA256) || d.MaxAmount == nil || d.Currency == "" || d.Reason == "" || d.ExpiresAt == "" {
			return bad("delegation needs psp, url, sha256, max_amount, currency, reason and expires_at")
		}
	}
	return c, nil
}

func isHex64(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}

// orderNoted is whether an evidence note of the deal recorded this order's digest.
func orderNoted(events []sealedEvent, c orderChecks) bool {
	// The whole token: a longer digest, or one under another label, is not it.
	want := orderDigestInText(c.OrderSHA256)
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		ev := se.Event.Evidence
		return se.Event.Kind == "evidence" && ev != nil && ev.Source == orderCheckNoteSources[c.Protocol] && want.MatchString(ev.Detail)
	})
}

// sealOrderChecks seals c on the deal's order checks book.
func (s *dealSession) sealOrderChecks(ctx context.Context, dealID string, c orderChecks) (evidencebook.Record, error) {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return evidencebook.Record{}, err
	}
	if d == nil {
		return evidencebook.Record{}, cli.InputError("unknown x-deal-v1 deal: " + dealID)
	}
	// The sentence other copies carry says these are the buyer's checks.
	if d.Role != dealRoleBuyer {
		return evidencebook.Record{}, cli.InputError("deal " + dealID + " is not one you buy in: order checks are the buyer's")
	}
	events, err := s.v1StoredEventsReadable(ctx, dealID)
	if err != nil {
		return evidencebook.Record{}, err
	}
	if !orderNoted(events, c) {
		return evidencebook.Record{}, cli.InputError("no evidence note of deal " + dealID + " with source " + orderCheckNoteSources[c.Protocol] +
			" records sha256:" + c.OrderSHA256 + ": record the order first (deal note --kind evidence)")
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return evidencebook.Record{}, err
	}
	book, err := s.shelf.Open(ctx, dealOrderLogID(dealID))
	if err != nil {
		return evidencebook.Record{}, err
	}
	if err := s.refuseAccounts(ctx, []string{dealID}, payload); err != nil {
		return evidencebook.Record{}, err
	}
	return book.Append(ctx, evidencebook.Entry{RecordType: orderChecksRecordType, EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}})
}

// orderOpening is what opens a sealed order commitment (actionstate#3185).
// The buyer hands it to the adjudicator with the order file; no copy carries
// it, so it is kept on the deal's private order book.
type orderOpening struct {
	Protocol string `json:"protocol"`
	SHA256   string `json:"sha256"`
	Nonce    string `json:"nonce"`
}

const orderOpeningRecordType = "order_opening"

// keepOrderOpening keeps o on the deal's order book, before its commitment is
// sealed anywhere a copy reads.
func (s *dealSession) keepOrderOpening(ctx context.Context, dealID string, o orderOpening) error {
	payload, err := json.Marshal(o)
	if err != nil {
		return err
	}
	book, err := s.shelf.Open(ctx, dealOrderLogID(dealID))
	if err != nil {
		return err
	}
	_, err = book.Append(ctx, evidencebook.Entry{RecordType: orderOpeningRecordType, EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}})
	return err
}

// orderOpeningsOf is every opening the deal keeps, oldest first: a second
// order note adds one and never replaces the first.
func (s *dealSession) orderOpeningsOf(ctx context.Context, dealID string) ([]orderOpening, error) {
	books, err := s.shelf.Books(ctx)
	if err != nil || !slices.Contains(books, dealOrderLogID(dealID)) {
		return nil, err
	}
	book, err := s.shelf.Open(ctx, dealOrderLogID(dealID))
	if err != nil {
		return nil, err
	}
	records, err := book.QueryCommitted(ctx, evidencebook.Filter{RecordType: orderOpeningRecordType})
	if err != nil {
		return nil, err
	}
	var out []orderOpening
	for _, r := range records {
		if len(r.Header.PayloadCommitments) != 1 {
			return nil, fmt.Errorf("%w: deal %s's order opening holds no payload", cli.ErrConflict, dealID)
		}
		payload, err := book.ResolvePayload(ctx, r.RecordID, r.Header.PayloadCommitments[0])
		if err != nil {
			return nil, err
		}
		var o orderOpening
		if err := json.Unmarshal(payload, &o); err != nil {
			return nil, fmt.Errorf("%w: deal %s's order opening is not readable: %v", cli.ErrConflict, dealID, err)
		}
		out = append(out, o)
	}
	return out, nil
}

// orderDigestInText matches an order's digest, given as a pattern of its hex, in an
// evidence note's detail.
func orderDigestInText(hex string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[\s,;(])sha256:(` + hex + `)($|[\s,;.)])`)
}

// commitOrder seals, for an order note on a deal that names an adjudicator,
// the commitment to the order the note records, and says so in out. A note on
// any other deal, or of anything else, adds nothing. What cannot be sealed is
// said, never an error: the note itself is kept (actionstate#3185).
func (s *dealSession) commitOrder(ctx context.Context, dealID string, ev *dealEvidence, path string, out map[string]any) {
	if ev == nil {
		return
	}
	protocol := ""
	for p, source := range orderCheckNoteSources {
		if ev.Source == source {
			protocol = p
		}
	}
	if protocol == "" {
		return
	}
	pair, err := s.sealOrderCommitment(ctx, dealID, protocol, ev.Detail)
	switch {
	case err != nil:
		out["order_hash"] = "The adjudicator's copy won't carry this order's hash yet: " + err.Error()
	case pair != nil:
		out["order_hash"] = "sealed"
		sendOrderStatement(pair, path, out)
	}
}

// sendOrderStatement gives the buyer the sealed statement to send: without it
// the seller holds a gap at its place in the buyer's book and counts none of
// the buyer's later records. It carries the commitment only.
func sendOrderStatement(pair []byte, path string, out map[string]any) {
	push := v1Push{Record: pair}
	out["send"] = "send the other side the file, for their deal receive: they count none of your later records without it"
	if path != "" {
		data, err := json.Marshal(push)
		if err == nil {
			err = cli.AtomicFile(path, append(data, '\n'), false)
		}
		if err == nil {
			out["file"] = path
			return
		}
		out["file_error"] = err.Error()
	}
	out["send"] = "save send_file alone as a file and send that to the other side, for their deal receive: they count none of your later records without it"
	out["send_file"] = push
}

func (s *dealSession) sealOrderCommitment(ctx context.Context, dealID, protocol, detail string) ([]byte, error) {
	st, err := s.v1Store(ctx)
	if err != nil {
		return nil, err
	}
	if names, err := st.NamesAdjudicator(ctx, dealID); err != nil || !names {
		return nil, err
	}
	// The commitment is the buyer's: a seller's order note seals nothing.
	if d, err := st.Deal(ctx, dealID); err != nil || d == nil || d.Role != xdealv1.RoleBuyer {
		return nil, err
	}
	found := orderDigestInText(`[0-9a-f]{64}`).FindStringSubmatch(detail)
	if found == nil {
		return nil, errors.New("the note records no sha256:<hex> of the order")
	}
	o := orderOpening{Protocol: protocol, SHA256: found[2]}
	kept, err := s.orderOpeningsOf(ctx, dealID)
	if err != nil {
		return nil, err
	}
	// The same order again keeps its nonce, so it seals nothing new.
	for _, k := range kept {
		if k.Protocol == o.Protocol && k.SHA256 == o.SHA256 {
			o.Nonce = k.Nonce
		}
	}
	if o.Nonce == "" {
		if o.Nonce, err = xdealv1.NewNonce(); err != nil {
			return nil, err
		}
		if err := s.keepOrderOpening(ctx, dealID, o); err != nil {
			return nil, err
		}
	}
	commitment, err := dealapi.OrderCommitment(o.Nonce, o.SHA256)
	if err != nil {
		return nil, err
	}
	res, sealed, err := st.OrderStatement(ctx, dealID, protocol, commitment)
	if err != nil || !sealed {
		return nil, err
	}
	return res.Pair, nil
}

// hasOrderChecks is whether the deal holds order checks, read without their
// payload, so a copy that leaves them out never depends on reading them.
func (s *dealSession) hasOrderChecks(ctx context.Context, dealID string) (bool, error) {
	books, err := s.shelf.Books(ctx)
	if err != nil || !slices.Contains(books, dealOrderLogID(dealID)) {
		return false, err
	}
	book, err := s.shelf.Open(ctx, dealOrderLogID(dealID))
	if err != nil {
		return false, err
	}
	records, err := book.QueryCommitted(ctx, evidencebook.Filter{RecordType: orderChecksRecordType})
	return len(records) > 0, err
}

// orderChecksOf is the newest order checks of the deal, nil when it has none.
func (s *dealSession) orderChecksOf(ctx context.Context, dealID string) (*orderChecks, error) {
	books, err := s.shelf.Books(ctx)
	if err != nil || !slices.Contains(books, dealOrderLogID(dealID)) {
		return nil, err
	}
	book, err := s.shelf.Open(ctx, dealOrderLogID(dealID))
	if err != nil {
		return nil, err
	}
	records, err := book.QueryCommitted(ctx, evidencebook.Filter{RecordType: orderChecksRecordType})
	if err != nil || len(records) == 0 {
		return nil, err
	}
	last := records[len(records)-1]
	if len(last.Header.PayloadCommitments) != 1 {
		return nil, fmt.Errorf("%w: deal %s's order checks record holds no payload", cli.ErrConflict, dealID)
	}
	payload, err := book.ResolvePayload(ctx, last.RecordID, last.Header.PayloadCommitments[0])
	if err != nil {
		return nil, err
	}
	var c orderChecks
	if err := json.Unmarshal(payload, &c); err != nil {
		return nil, fmt.Errorf("%w: deal %s's order checks record is not readable: %v", cli.ErrConflict, dealID, err)
	}
	return &c, nil
}

const dealOrderChecksLong = `Keep what you checked on a UCP or ACP order: one row per check, your own checks apart, and each of your expectations.

The record is sealed on the deal's private order book, which no copy of the deal carries. Your own report page shows
it; a report bundle for anyone else says only that your checks are not in it (the --withheld form and the plain
report file carry neither). There is no overall result.

The order's SHA-256 must be the one an evidence note of the deal recorded (source ucp_order or acp_checkout).

For x-deal-v1 deals you buy in only.`

func dealOrderChecksCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "order-checks", Short: "Keep your checks of a UCP or ACP order for your own report page", Long: dealOrderChecksLong, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		dealID, _ := c.Flags().GetString("deal")
		path, _ := c.Flags().GetString("file")
		if !dealIDPattern.MatchString(dealID) {
			return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
		}
		if path == "" {
			return cli.InputError("--file is required: the order checks file (x-deal-v1 PROFILE.md)")
		}
		f, err := os.Open(path)
		if err != nil {
			return cli.InputError("--file: " + err.Error())
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, orderChecksMaxBytes+1))
		if err != nil {
			return cli.InputError("--file: " + err.Error())
		}
		if len(raw) > orderChecksMaxBytes {
			return cli.InputError(fmt.Sprintf("--file is over %d bytes", orderChecksMaxBytes))
		}
		checks, err := parseOrderChecks(raw)
		if err != nil {
			return err
		}
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		return withDealSession(c.Context(), p, dealID, func(s *dealSession) error {
			record, err := s.sealOrderChecks(c.Context(), dealID, checks)
			if err != nil {
				return err
			}
			return cli.Output(c, map[string]any{"deal_id": dealID, "log_id": record.Header.BookID, "record_id": record.RecordID})
		})
	}}
	cmd.Flags().String("deal", "", "The deal id")
	cmd.Flags().String("file", "", "The order checks file (JSON)")
	return cmd
}

// sealedOrderOpenings are the openings whose commitment the deal book holds:
// one kept for a seal that failed opens nothing an adjudicator can check.
func (s *dealSession) sealedOrderOpenings(ctx context.Context, dealID string) ([]orderOpening, error) {
	kept, err := s.orderOpeningsOf(ctx, dealID)
	if err != nil || len(kept) == 0 {
		return nil, err
	}
	st, err := s.v1Store(ctx)
	if err != nil {
		return nil, err
	}
	sealed, err := st.OrderCommitments(ctx, dealID)
	if err != nil {
		return nil, err
	}
	var out []orderOpening
	for _, o := range kept {
		c, err := dealapi.OrderCommitment(o.Nonce, o.SHA256)
		if err != nil {
			return nil, err
		}
		if sealed[c] {
			out = append(out, o)
		}
	}
	return out, nil
}
