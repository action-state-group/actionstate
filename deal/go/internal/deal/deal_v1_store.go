// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"os"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/internal/offercopy"
	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
	"github.com/action-state-group/actionstate/deal/go/internal/v1body"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// The x-deal-v1 deal store is evidencebook's package deal (evidencebook#899):
// it owns the deal tables (deal_versions, deal_sent, deal_v1, deal_v1_offers,
// deal_v1_admits), the journal send writer and the deal-book writer, and
// seals the deal.open records (offer, cancellation, decline, admit,
// agreement), the deal-book records of perform, statement, dispute and both
// legs of settle, a payment's send, and every journal record of a deal with
// its local step list (deal_v1_events, deal_v1_sends). The plugin keeps
// those verbs' flags, files and output, and the steps' local form (v0's
// dealEvent, which its card folds). This file opens the store over the
// session's shelf and maps its errors to the CLI's.

type (
	v1Deal       = dealapi.Deal
	bookSealed   = dealapi.Sealed
	bookRecordIn = dealapi.BookRecord
	offerHeld    = dealapi.HeldOffer
)

// dealStore opens the session's deal store once, on its shelf and its store
// file. Only x-deal-v1 code calls it (a verb's ensureV1Tables, a reader of a
// v1 deal, the status provider of a v1 book), so a store that never holds an
// x-deal-v1 deal never gains its tables. A read session (openDealStoreRead)
// writes nothing for it: it takes the profile's log id as it is, never saving
// a new one, since only Agree, a writer's verb, names it.
func (s *dealSession) dealStore(ctx context.Context) (*dealapi.Store, error) {
	if s.store != nil {
		return s.store, nil
	}
	checkpoint, err := s.checkpointKey()
	if err != nil {
		return nil, err
	}
	logID := s.p.LogID
	if !s.shared {
		p, err := s.cadenceProfile()
		if err != nil {
			return nil, err
		}
		logID = p.LogID
	} else if logID == "" {
		logID = readSessionShelfLog
	}
	s.store, err = dealapi.Open(ctx, dealapi.Config{
		ScheduleRunning: func() bool { return s.scheduleRunning(ctx, cli.Clock()) },
		Shelf:           s.shelf, DB: s.db,
		SigningKey:    s.key.Public().(ed25519.PublicKey),
		CheckpointKey: checkpoint.Public().(ed25519.PublicKey),
		ShelfLogID:    logID,
		// The deal clock, read each time, as every v1 record's time was.
		Now: func() time.Time { return cli.Clock() },
		// The first-act gate's profile: set when the shelf was opened for
		// x-deal-v1 records (v1ReceiveContext), which every act verb does.
		ReceiveProfile: s.v1Profile,
		ReadOnly:       s.askOnly,
	})
	return s.store, err
}

// readSessionShelfLog stands in for the cadence log id of a read session on a
// profile that has none yet: the store needs one, and a read session seals no
// agreement, which is the only record that names it.
const readSessionShelfLog = "deal-cadence/unset"

// ensureV1Tables opens the deal store, which creates its tables (the deal
// tables, the local step list and the payment sends).
func (s *dealSession) ensureV1Tables(ctx context.Context) error {
	_, err := s.dealStore(ctx)
	return err
}

// printedCodes are the refusals a caller tells apart by a code in the result, not by the text (actionstate#2693).
var printedCodes = map[dealapi.Code]string{
	dealapi.CodeSendInFlight: "send_in_flight",
	dealapi.CodeCheckUsed:    "check_used",
}

// codedRefusal is a refusal whose result object states its code (sayCodedRefusal).
type codedRefusal struct {
	error
	code string
}

func (r *codedRefusal) Unwrap() error { return r.error }

// sayCodedRefusal prints the result object of a coded refusal, which printed none: the core adds its own fields
// to it. Any other error is returned as it is.
func sayCodedRefusal(c *cobra.Command, err error) error {
	var r *codedRefusal
	if !errors.As(err, &r) {
		return err
	}
	if oerr := cli.Output(c, map[string]any{"error": cli.SafeError(err), "code": r.code}); oerr != nil {
		return errors.Join(err, oerr)
	}
	return err
}

// libErr is a deal-store error as the CLI reports it: a refusal of the input
// is an input error (its argument named by its flag), stored state that
// disagrees is a conflict, and anything else passes as it is. A coded
// refusal is worded in the CLI's terms (cliRefusals); the Codes of
// printedCodes are printed.
func libErr(err error) error {
	var in *dealapi.InputError
	if errors.As(err, &in) {
		reason := cliReason(in.Code, in.Args, in.Reason)
		if in.Field != "" {
			reason = "--" + in.Field + reason
		}
		if code, ok := printedCodes[in.Code]; ok {
			return &codedRefusal{error: cli.InputError(reason), code: code}
		}
		return cli.InputError(reason)
	}
	var conflict *dealapi.ConflictError
	if errors.As(err, &conflict) {
		return fmt.Errorf("%w: %s", cli.ErrConflict, cliReason(conflict.Code, conflict.Args, conflict.Reason))
	}
	return err
}

// v1DealOf reads a deal's rows; nil when the deal is not a v1 deal here.
func (s *dealSession) v1DealOf(ctx context.Context, dealID string) (*v1Deal, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	return st.Deal(ctx, dealID)
}

// offerByDigest finds an offer by its record digest among the offers this
// profile sent and the ones it received.
func (s *dealSession) offerByDigest(ctx context.Context, digest string) (*offerHeld, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	return st.HeldOffer(ctx, digest)
}

// acceptedCounter are the terms of the counter the holder's side accepted, and which side made it
// ("seller" or "buyer"): the offer the holder's own
// agreement cites (a deal id can hold two offers, so the deal's row does not decide), when the other
// side signed it and it answers an earlier offer. Nil otherwise, before the holder agrees, on a v0
// deal and when the offer is not held (actionstate#3660).
func (s *dealSession) acceptedCounter(ctx context.Context, dealID string) (*dealTerms, string) {
	if !s.v1 {
		return nil, ""
	}
	ag, _, held, p := s.offerAgreedTo(ctx, dealID)
	if ag == nil || held.Own || p.CounterTo == nil {
		return nil, ""
	}
	from := "seller"
	if ag.Role == xdealv1.RoleSeller {
		from = "buyer"
	}
	out := offerDealTerms(p)
	return out, from
}

// offerDealTerms are an offer's terms as a deal's.
func offerDealTerms(p *xdealv1.ProposeBody) *dealTerms {
	t := p.Terms
	out := &dealTerms{Item: t.Item, PriceMinor: t.PriceMinor, DepositMinor: t.DepositMinor, Currency: t.Currency, When: t.When, Place: t.Place, Conditions: t.Conditions}
	if t.Quantity != nil {
		out.Quantity = *t.Quantity
	}
	return out
}

// offerAgreedTo is the holder's own agreement, its time and the offer it cites. All nil
// before the holder agrees, on a v0 deal and when the offer is not held.
func (s *dealSession) offerAgreedTo(ctx context.Context, dealID string) (ag *xdealv1.AgreeBody, at string, held *offerHeld, offer *xdealv1.ProposeBody) {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OwnAgreementID == "" {
		return nil, "", nil, nil
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, "", nil, nil
	}
	for _, r := range book {
		ag, ok := agreeOf(r)
		if !ok || ag.Kind != xdealv1.KindAgreement {
			continue
		}
		held, err := s.offerByDigest(ctx, ag.Offer.Digest)
		if err != nil || held == nil {
			return nil, "", nil, nil
		}
		if p, ok := proposeOf(held.Record); ok {
			return ag, r.Block.At, held, p
		}
		return nil, "", nil, nil
	}
	return nil, "", nil, nil
}

// ownBookV1 is the holder's deal book of the deal as records, in order.
func (s *dealSession) ownBookV1(ctx context.Context, d *v1Deal) ([]xdealv1.Record, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	book, err := st.OwnBook(ctx, d)
	return book, libErr(err)
}

// v1NoLayer reports whether a deal is with a counterparty that runs no layer.
func (s *dealSession) v1NoLayer(ctx context.Context, d *v1Deal) (bool, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return false, err
	}
	return st.NoLayer(ctx, d)
}

// sealBookV1 appends one record to the holder's deal book through the deal
// store's one writer.
func (s *dealSession) sealBookV1(ctx context.Context, dealID string, in bookRecordIn) (bookSealed, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return bookSealed{}, err
	}
	sealed, err := st.SealInBook(ctx, dealID, in)
	return sealed, libErr(err)
}

// sentOfferPair is the pair of the offer whose record digest is given, for
// the status provider's payment check (Store.OfferPair).
func (s *dealSession) sentOfferPair(ctx context.Context, offerDigest string) ([]byte, error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	return st.OfferPair(ctx, offerDigest)
}

// statusProvider reads the profile's x-deal-v1 books: what a report, a status
// and a checkpoint's facts are computed with.
func (s *dealSession) statusProvider() *xdealv1.StatusProvider {
	p := &xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: func(ctx context.Context, offerDigest string) ([]byte, error) {
		if err := s.offerAsKept(ctx, offerDigest); err != nil {
			return nil, err
		}
		return s.sentOfferPair(ctx, offerDigest)
	}}
	unmatched.NamedWereHeld(p)
	unmatched.SignersTrusted(p, s.trustsSigner)
	return p
}

// offerAsKept refuses (unmatched.Error) a received offer whose kept copy
// is another than the one received.
func (s *dealSession) offerAsKept(ctx context.Context, offerDigest string) error {
	if _, err := s.dealStore(ctx); err != nil { // it creates the table
		return err
	}
	return offercopy.AsKept(ctx, s.db, offerDigest)
}

// writeSent writes a sent record's pair to path, or to the command's output
// with no path, and records it delivered. A file already at path holding the
// same pair is the earlier run's: it counts as written.
func (s *dealSession) writeSent(ctx context.Context, c *cobra.Command, path string, sent dealapi.Sent) error {
	data := append(bytes.Clone(sent.Pair), '\n')
	if path == "" {
		if _, err := c.OutOrStdout().Write(data); err != nil {
			return err
		}
	} else if err := cli.AtomicFile(path, data, false); err != nil {
		prev, rerr := os.ReadFile(path)
		if rerr != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if rerr != nil {
			return cli.InputError("--out " + path + " already exists and cannot be read to compare it with what is to be written; ask again with a new file name")
		}
		if !bytes.Equal(prev, data) {
			// A different file is there: say so by name. The record is already
			// sealed, and asking again with another name writes the same pair.
			return cli.InputError("--out " + path + " already exists with other contents; the record is sealed, so ask again with a new file name")
		}
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return err
	}
	return st.MarkWritten(ctx, sent)
}

func proposeOf(r xdealv1.Record) (*xdealv1.ProposeBody, bool) {
	return v1body.As[xdealv1.ProposeBody](r)
}

func agreeOf(r xdealv1.Record) (*xdealv1.AgreeBody, bool) { return v1body.As[xdealv1.AgreeBody](r) }

// offerConditions are the conditions of the x-deal-v1 offer the deal rests on, from the offer this
// device holds; nil on a v0 deal or when the offer is not held. The card reads the shop's refund link
// and delivery words from here at display time: the check input carries none of them, and a link
// naming the shop's own domain would meet the record scan (a counterparty identifier).
func (s *dealSession) offerConditions(ctx context.Context, dealID string) map[string]string {
	if !s.v1 {
		return nil
	}
	if _, offer := s.agreedOfferOf(ctx, dealID); offer != nil {
		return offer.Terms.Conditions
	}
	return nil
}

// agreedOfferOf is an x-deal-v1 deal and the offer it rests on, as this device
// holds them; nil where it holds none.
func (s *dealSession) agreedOfferOf(ctx context.Context, dealID string) (*dealapi.Deal, *xdealv1.ProposeBody) {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OfferDigest == "" {
		return nil, nil
	}
	held, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil || held == nil {
		return nil, nil
	}
	p, ok := proposeOf(held.Record)
	if !ok {
		return nil, nil
	}
	return d, p
}
