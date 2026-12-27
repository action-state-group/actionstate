// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"encoding/json"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/require"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"

	xdealv1files "github.com/action-state-group/actionstate/deal/go/dealprofile/x-deal-v1"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// disputeDef compiles one shape of x-deal-v1-dispute-copy.schema.json.
func disputeDef(t *testing.T, name string) func([]byte) error {
	t.Helper()
	const id = "https://agentactioncapsule.org/profiles/x-deal-v1/dispute-copy.schema.json"
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(xdealv1files.DisputeCopySchema))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource(id, doc))
	s, err := c.Compile(id + "#/$defs/" + name)
	require.NoError(t, err)
	return func(raw []byte) error {
		v, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		require.NoError(t, err)
		return s.Validate(v)
	}
}

// The closed shapes of a dispute copy read what the writers write: every
// record a deal's writers seal, under each record signature.
func TestDisputeCopyShapesReadWhatTheWritersSeal(t *testing.T) {
	m65, m87 := mldsa.MLDSA65(), mldsa.MLDSA87()
	for name, params := range map[string]*mldsa.Parameters{"ed25519": nil, "ml-dsa-65": &m65, "ml-dsa-87": &m87} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			buyer, seller := newSideSigned(t, "buyer", nil, params), newSideSigned(t, "seller", nil, params)
			offer, err := buyer.store.Offer(ctx, fullOffer(t, seller.keyID()), "offer-1")
			require.NoError(t, err)
			require.NoError(t, buyer.store.MarkWritten(ctx, offer))
			seller.receiveSent(offer.Pair, nil)
			seller.admit(offer.DealID)
			sa, err := seller.store.Agree(ctx, seller.cadence, offer.Digest, AgreeOptions{})
			require.NoError(t, err)
			buyer.receiveAgreement(sa)
			buyer.admit(offer.DealID)
			ba, err := buyer.store.Agree(ctx, buyer.cadence, offer.Digest, AgreeOptions{})
			require.NoError(t, err)
			seller.receiveAgreement(ba)
			seller.tick()
			again, err := seller.store.Agree(ctx, seller.cadence, offer.Digest, AgreeOptions{})
			require.NoError(t, err)
			proof := again.StampProof
			_, err = buyer.shelf.Receive(ctx, again.Pair, &proof)
			require.NoError(t, err)
			check := paidCheck(t, buyer, offer.DealID, "pay")
			_, err = buyer.store.SendPayment(ctx, offer.DealID, SendIn{Check: check, PaymentRef: lnRef,
				Step: func(StepFacts, *xdealv1.ActAuthorization, int64, string) (json.RawMessage, string, error) {
					return json.RawMessage(`{"kind":"act","amount":6000}`), "", nil
				}})
			require.NoError(t, err)
			buyer.tick()
			fee := int64(3)
			_, err = buyer.store.Settle(ctx, offer.DealID, SettleIn{Check: check, Status: LegSettled, PaymentRef: lnRef, RoutingFee: &fee})
			require.NoError(t, err)

			// And the seller's payee leg, with a receive fee.
			seller.tick()
			_, hash := syntheticPayment("shape")
			in := lnPayeeIn(hash, nil)
			in.ReceiveFee = 1
			_, err = seller.store.Settle(ctx, offer.DealID, in)
			require.NoError(t, err)

			require.NoError(t, disputeDef(t, "sent_pair")(offer.Pair))
			pair, legs := disputeDef(t, "book_pair"), map[string]int{}
			for _, p := range []*side{buyer, seller} {
				logs, err := p.shelf.Books(ctx)
				require.NoError(t, err)
				for _, log := range logs {
					book, err := p.shelf.Open(ctx, log)
					require.NoError(t, err)
					records, err := book.Query(ctx, evidencebook.Filter{})
					require.NoError(t, err)
					for _, r := range records {
						if r.Header.RecordType != "deal_step" || len(r.Header.PayloadCommitments) != 1 {
							continue
						}
						sealed, err := book.Sealed(ctx, r.RecordID)
						require.NoError(t, err)
						payload, err := book.ResolvePayload(ctx, r.RecordID, r.Header.PayloadCommitments[0])
						require.NoError(t, err)
						made, err := xdealv1.BookPair(sealed, payload, p.store.signerKeys()...)
						if err != nil {
							continue // the other side's record, held here
						}
						require.NoError(t, pair(made), "%s", made)
						for _, leg := range []string{"payer_observed", "payee_observed"} {
							if bytes.Contains(made, []byte(`"`+leg+`"`)) {
								legs[leg]++
							}
						}
					}
				}
			}
			require.Equal(t, map[string]int{"payer_observed": 1, "payee_observed": 1}, legs, "both payment legs are among them")

			journal, err := buyer.shelf.Journal(ctx)
			require.NoError(t, err)
			records, err := journal.Query(ctx, evidencebook.Filter{})
			require.NoError(t, err)
			require.NotEmpty(t, records)
			header, capsule := disputeDef(t, "journal_header"), disputeDef(t, "journal_capsule")
			for _, r := range records {
				sealed, err := journal.Sealed(ctx, r.RecordID)
				require.NoError(t, err)
				if r.Header.RecordType != "deal_step" {
					continue
				}
				require.NoError(t, header(sealed.Header), "%s", sealed.Header)
				require.NoError(t, capsule(sealed.Capsule), "%s", sealed.Capsule)
			}
		})
	}
}
