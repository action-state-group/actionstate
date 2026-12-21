package deal

import (
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// The holder's side of "ask me" (F4.10, #178): `deal held` lists the requests
// `deal respond` held, `deal decline` answers one with a signed
// policy_declined refusal. The reply is evidencebook's own Refusal, so
// nothing on the wire changes. A held item keeps no request octets and no held
// derivation is servable, so there is nothing to serve yet.

// heldItem is a held request that no decision followed.
type heldItem struct {
	RequestDigest string `json:"request_digest"`
	Requester     string `json:"requester"`
	Derivation    string `json:"derivation"`
	SubjectKind   string `json:"subject_kind,omitempty"`
	ReceiptID     string `json:"receipt_id,omitempty"`
	HeldAt        string `json:"held_at"`
	State         string `json:"state"`
}

// holdKey is what one held request is: the requester who sent these bytes, on
// the deal log it was held on. The same bytes from another requester is
// another request (Evidence Request -04, "Requester Authentication" and
// "Retries and Replay"), and an answer on another log, such as
// no_such_subject before the deal was opened, completes nothing.
type holdKey struct{ dealID, requester, digest string }

func keyOf(r dealExchangeRow) holdKey {
	requester, _ := r.record["requester"].(string)
	digest, _ := r.record["request_digest"].(string)
	return holdKey{r.dealID, requester, digest}
}

// heldRows is every held row, with the answer that completed each one that
// has been decided.
func (s *dealSession) heldRows(c *cobra.Command) (held []dealExchangeRow, decided map[holdKey]dealExchangeRow, err error) {
	ctx := c.Context()
	if held, err = s.exchangeRows(ctx, `kind=?`, dealExchangeHeld); err != nil {
		return nil, nil, err
	}
	answered, err := s.exchangeRows(ctx, `kind=?`, dealExchangeAnswered)
	if err != nil {
		return nil, nil, err
	}
	decided = map[holdKey]dealExchangeRow{}
	for _, a := range answered {
		if _, seen := decided[keyOf(a)]; !seen {
			decided[keyOf(a)] = a
		}
	}
	return held, decided, nil
}

// decidedHold is the answer that completed requester's held request of these
// bytes, or nil when they hold none or it is still pending. Every `deal
// respond` asks, so the answers are read only once a hold is found.
func (s *dealSession) decidedHold(c *cobra.Command, requester, digest string) (*dealExchangeRow, error) {
	ctx := c.Context()
	held, err := s.exchangeRows(ctx, `kind=?`, dealExchangeHeld)
	if err != nil {
		return nil, err
	}
	for _, r := range held {
		k := keyOf(r)
		if k.requester != requester || k.digest != digest {
			continue
		}
		answered, err := s.exchangeRows(ctx, `kind=? AND deal_id=?`, dealExchangeAnswered, r.dealID)
		if err != nil {
			return nil, err
		}
		for _, a := range answered {
			if keyOf(a) == k {
				return &a, nil
			}
		}
	}
	return nil, nil
}

func dealHeldCommand() *cobra.Command {
	return &cobra.Command{Use: "held", Short: "List the requests above the standard card that `deal respond` held for you and that you have not declined", Long: "List the requests above the standard card that `deal respond` held for you and that you have not declined. Each is held, can be declined with `deal decline`.\n\nServing a held request is not built yet: it comes with the first servable held derivation.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		s, err := openDealSession(c.Context(), p)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		rows, decided, err := s.heldRows(c)
		if err != nil {
			return err
		}
		items := []heldItem{}
		for _, r := range rows {
			if _, done := decided[keyOf(r)]; done {
				continue
			}
			digest, _ := r.record["request_digest"].(string)
			item := heldItem{RequestDigest: digest, ReceiptID: r.dealID, State: "held, can be declined"}
			item.Requester, _ = r.record["requester"].(string)
			item.Derivation, _ = r.record["derivation"].(string)
			item.SubjectKind, _ = r.record["subject_kind"].(string)
			item.HeldAt, _ = r.record["at"].(string)
			items = append(items, item)
		}
		return cli.Output(c, map[string]any{"held": items})
	}}
}

func dealDeclineCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "decline", Short: "Decline a held request: write a signed policy_declined refusal for the requester and record it", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		digest, _ := c.Flags().GetString("request-digest")
		out, _ := c.Flags().GetString("output")
		requester, _ := c.Flags().GetString("requester")
		if digest == "" || out == "" {
			return cli.InputError("--request-digest (from `deal held`) and --output are required")
		}
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		s, err := openDealSession(c.Context(), p)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		return s.declineHeld(c, digest, requester, out)
	}}
	cmd.Flags().String("request-digest", "", "The held request's digest, as deal held lists it")
	cmd.Flags().String("requester", "", "The requester `KEY` whose held request to decline, as deal held lists it; needed only when more than one requester has held these bytes")
	cmd.Flags().String("output", "", "Where to write the signed refusal, to send to the requester")
	return cmd
}

// declineHeld signs and writes the refusal for one requester's held request,
// and records it once: declining a refused request writes its refusal again
// and records nothing more, and one answered any other way is an error.
func (s *dealSession) declineHeld(c *cobra.Command, digest, requester, path string) error {
	held, decided, err := s.heldRows(c)
	if err != nil {
		return err
	}
	// Decided holds count too: without --requester, a repeated decline must
	// never land on another requester's request.
	holders := map[string]dealExchangeRow{}
	for _, r := range held {
		if k := keyOf(r); k.digest == digest {
			holders[k.requester] = r
		}
	}
	names := slices.Sorted(maps.Keys(holders))
	if requester == "" {
		switch len(names) {
		case 0:
			return cli.InputError("no held request has digest " + digest + ": `deal held` lists them")
		case 1:
			requester = names[0]
		default:
			return cli.InputError("more than one requester has held digest " + digest + ": " + strings.Join(names, ", ") +
				". Retry with `deal decline --request-digest " + digest + " --requester KEY --output FILE`, KEY being one of them")
		}
	}
	row, ok := holders[requester]
	if !ok {
		return cli.InputError("no held request from requester " + requester + " has digest " + digest + ": `deal held` lists them")
	}
	if answer, done := decided[keyOf(row)]; done {
		return s.writeRecordedRefusal(c, answer, path)
	}
	encoded, err := s.signRefusal(c.Context(), row.dealID, digest, evidencebook.ReasonPolicyDeclined)
	if err != nil {
		return err
	}
	answered := map[string]interface{}{"request_digest": digest, "requester": requester, "outcome": evidencebook.OutcomeRefusal, "reason": evidencebook.ReasonPolicyDeclined}
	if k, ok := row.record["subject_kind"]; ok {
		answered["subject_kind"] = k
	}
	return s.writeAnswerBytes(c, row.dealID, answered, encoded, path)
}

// signRefusal is the signed reply that refuses a held request. One held with
// no deal is in evidence-interop's request shape and is answered in its
// reply, whose issued_at is the profile's whole-second form (as
// answerStandardHistory writes it).
func (s *dealSession) signRefusal(ctx context.Context, dealID, digest, reason string) ([]byte, error) {
	signer, err := evidencebook.NewEd25519Signer(s.key)
	if err != nil {
		return nil, err
	}
	now := cli.Clock().UTC()
	refusal := evidencebook.Refusal{RequestDigest: digest, Reason: reason, KeyID: evidencebook.KeyID(signer)}
	if dealID == "" {
		refusal.IssuedAt = evidencerequest.ProfileTime(now)
		if refusal, err = refusal.Sign(ctx, signer); err != nil {
			return nil, err
		}
		reply, err := evidencerequest.EncodeReply(evidencerequest.MediaTypeJSON, nil, &refusal)
		if err != nil {
			return nil, err
		}
		return reply.Octets, nil
	}
	refusal.IssuedAt = now.Format(time.RFC3339Nano)
	body, err := refusal.SigningBody()
	if err != nil {
		return nil, err
	}
	sig, err := signer.Sign(ctx, body)
	if err != nil {
		return nil, err
	}
	refusal.Sig = hex.EncodeToString(sig)
	return marshalDealRefusal(refusal)
}

// writeRecordedRefusal writes the refusal of a request already decided, a
// retry: the octets the decision recorded, byte for byte, and nothing more on
// record. A decision recorded before the octets were kept is signed again. An
// answer that was not a refusal is never turned into one.
func (s *dealSession) writeRecordedRefusal(c *cobra.Command, answer dealExchangeRow, path string) error {
	digest, _ := answer.record["request_digest"].(string)
	if answer.record["outcome"] != evidencebook.OutcomeRefusal {
		requester, _ := answer.record["requester"].(string)
		return cli.InputError("the held request " + digest + " from requester " + requester + " was answered, not declined")
	}
	reason, _ := answer.record["reason"].(string)
	note, _ := answer.record["note"].(string)
	reply, kept := answer.record["reply"].(string)
	encoded := []byte(reply)
	if !kept {
		var err error
		if encoded, err = s.signRefusal(c.Context(), answer.dealID, digest, reason); err != nil {
			return err
		}
	}
	result := cli.EvidenceRespondResult{RequestDigest: digest, Outcome: evidencebook.OutcomeRefusal, Reason: reason, Relationship: evidencebook.RelationshipIdentified, Output: path}
	return writeReply(c, result, note, encoded, path)
}
