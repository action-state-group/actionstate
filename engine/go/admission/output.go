// SPDX-License-Identifier: BSD-3-Clause

package admission

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

// InternalError is a failure of the evaluator's own step, as against a pack,
// input or admit file it refuses. Its message is the wrapped error's.
type InternalError struct{ Err error }

func (e InternalError) Error() string { return e.Err.Error() }

// Unwrap returns the failure.
func (e InternalError) Unwrap() error { return e.Err }

func internal(err error) error {
	if err == nil {
		return nil
	}
	return InternalError{err}
}

// EvaluateJSON is `capsule-engine admission evaluate` over packs: it decodes
// input, reads the admit file through admit (nil for none), composes the
// decision and returns it with the bytes the command prints.
func EvaluateJSON(packs []*Pack, input []byte, admit func() ([]byte, error)) ([]byte, Decision, error) {
	in, err := DecodeInputs(input)
	if err != nil {
		return nil, Decision{}, err
	}
	var refs *AdmitRefs
	if admit != nil {
		raw, err := admit()
		if err != nil {
			return nil, Decision{}, err
		}
		if refs, err = ParseAdmitRefs(raw); err != nil {
			return nil, Decision{}, err
		}
	}
	d, err := Compose(packs, in)
	if err != nil {
		return nil, Decision{}, err
	}
	out, err := Output(d, refs)
	if err != nil {
		return nil, Decision{}, err
	}
	return out, d, nil
}

// outputDoc is the decision as printed: the decision's own members, the pack it
// cites, and the admission_decision block (as JCS text) with its SHA-256,
// which is what the shared vectors compare.
type outputDoc struct {
	Verdict string      `json:"verdict"`
	Source  string      `json:"source"`
	Tier    *string     `json:"tier"`
	Band    *outputBand `json:"band"`
	Rows    []outputRow `json:"rows"`
	Asks    []outputAsk `json:"asks"`
	Pack    outputPack  `json:"pack"`
	// Packs, ComposedPackDigest and TierPack are set only on a decision of
	// two composed packs.
	Packs              []outputPack `json:"packs,omitempty"`
	ComposedPackDigest string       `json:"composed_pack_digest,omitempty"`
	TierPack           string       `json:"tier_pack,omitempty"`
	Block              string       `json:"block"`
	BlockSHA256        string       `json:"block_sha256"`
	// Admit is the x-deal-v1 admit body, present only with --admit: null
	// for a decision without a tier. AdmitsDeal, also only with --admit,
	// says whether an agreement may cite it: GO, or LIMIT at a tier that
	// holds the deal.
	Admit      json.RawMessage `json:"admit,omitempty"`
	AdmitsDeal *bool           `json:"admits_deal,omitempty"`
	// CardReceived is the decision's card_received: whether a card was
	// received, set only under a pack with an on_unread no_card row
	// (evidencebook#1715).
	CardReceived *bool `json:"card_received,omitempty"`
}

type outputBand struct {
	Currency string `json:"currency"`
	Decade   int    `json:"decade"`
}

type outputRow struct {
	Row         string `json:"row"`
	Result      string `json:"result"`
	Effect      string `json:"effect"`
	Count       *int64 `json:"count,omitempty"`
	Denominator *int64 `json:"denominator,omitempty"`
	// Reason is the block row's reason, such as no_dispute_tally on a
	// card.disputes_against row whose verified card carries no tally.
	Reason string `json:"reason,omitempty"`
	// Pack is the pack the row result came from, on a composed decision.
	Pack string `json:"pack,omitempty"`
}

type outputAsk struct {
	Row        string `json:"row"`
	Derivation string `json:"derivation"`
	DeadlineS  int64  `json:"deadline_s"`
}

type outputPack struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

// Output is d as `capsule-engine admission evaluate` prints it, one JSON line;
// with refs, the x-deal-v1 admit body too. A failure of its own step, not of
// the refs, is an [InternalError].
func Output(d Decision, refs *AdmitRefs) ([]byte, error) {
	jcs, err := canon.JCS(d.Block())
	if err != nil {
		return nil, internal(err)
	}
	sum := sha256.Sum256([]byte(jcs))
	o := outputDoc{Verdict: d.Verdict, Source: d.Source, Rows: []outputRow{}, Asks: []outputAsk{},
		Pack: outputPack{ID: d.Pack.ID, Digest: d.Pack.Digest}, Block: jcs, BlockSHA256: hex.EncodeToString(sum[:])}
	if d.Tier != "" {
		o.Tier = &d.Tier
	}
	o.CardReceived = d.CardReceived
	if d.Band != nil {
		o.Band = &outputBand{Currency: d.Band.Currency, Decade: d.Band.Decade}
	}
	for i, r := range d.Rows {
		o.Rows = append(o.Rows, outputRow{Row: r.Row, Result: r.Result, Effect: r.Effect, Count: r.Count, Denominator: r.Denominator, Reason: r.Reason})
		if d.Composed != nil {
			o.Rows[i].Pack = d.Composed.RowPacks[i]
		}
	}
	if c := d.Composed; c != nil {
		for _, p := range c.Packs {
			o.Packs = append(o.Packs, outputPack{ID: p.ID, Digest: p.Digest})
		}
		o.ComposedPackDigest, o.TierPack = c.Digest, c.TierPack
	}
	for _, a := range d.Asks {
		o.Asks = append(o.Asks, outputAsk{Row: a.Row, Derivation: a.Derivation, DeadlineS: a.DeadlineS})
	}
	if refs != nil {
		o.AdmitsDeal = &d.AdmitsDeal
		body, err := d.Admit(*refs)
		switch {
		case errors.Is(err, ErrNoTier):
			o.Admit = json.RawMessage("null")
		case err != nil:
			return nil, err
		default:
			s, err := canon.JCS(body)
			if err != nil {
				return nil, internal(err)
			}
			o.Admit = json.RawMessage(s)
		}
	}
	b, err := json.Marshal(o)
	return append(b, '\n'), internal(err)
}

// admitFile is the --admit file: the members of the admit body only the
// caller holds.
type admitFile struct {
	Asks    []string `json:"asks"`
	Answers []string `json:"answers"`
	// CardDigest is kept raw so a null (no card received) is told from an
	// absent member, which is refused.
	CardDigest json.RawMessage `json:"card_digest"`
}

// ParseAdmitRefs reads the bytes of an --admit file, refusing unknown members
// and a missing one, and draws a fresh nonce for the body.
func ParseAdmitRefs(raw []byte) (*AdmitRefs, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f admitFile
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("--admit: %w", err)
	}
	// Anything after the one object, even a stray ] or }, is refused:
	// Decoder.More reports only whether an array or object continues.
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("--admit: more than one JSON value")
	}
	if f.Asks == nil || f.Answers == nil || f.CardDigest == nil {
		return nil, errors.New("--admit: asks, answers and card_digest are required")
	}
	refs := AdmitRefs{Asks: f.Asks, Answers: f.Answers}
	if bytes.Equal(f.CardDigest, []byte("null")) {
		refs.NoCard = true
	} else if err := json.Unmarshal(f.CardDigest, &refs.CardDigest); err != nil || refs.CardDigest == "" {
		return nil, errors.New("--admit: card_digest is a digest, or null when no card was received")
	}
	var n [32]byte
	if _, err := rand.Read(n[:]); err != nil {
		return nil, internal(err)
	}
	refs.Nonce = hex.EncodeToString(n[:])
	return &refs, nil
}
