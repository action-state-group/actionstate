package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The shop's key file as the buyer read it when agreeing (actionstate#3590):
// one journal evidence record per attempt to agree. It is the holder's own
// observation, never sent. It does not say the order was agreed: the attempt
// may fail after it, so its committed detail names the offer it was read for.
//
// A step names the record, as every journal record needs, but its local event
// holds nothing: the file and detail are kept in a table of their own. A
// step's texts are the deal's private values, which no page may carry, and
// every word of a shop's file would become one.

const (
	// shopKeyFileType labels the held file: the sealer's own label, not a
	// registered wrapped type.
	shopKeyFileType = "ucp.business-profile"
	// shopKeyNotReadSource is the source of a record that holds no file.
	shopKeyNotReadSource = "shop_key_file"
	// shopKeyStep is the kind of the local step that names a record.
	shopKeyStep = "shop_key_read"
)

// shopKeyRead is the detail a record commits to.
type shopKeyRead struct {
	Offer  string `json:"offer"`
	Domain string `json:"domain,omitempty"`
	URL    string `json:"url,omitempty"`
	ReadAt string `json:"read_at"`
	// NotRead says why no file was read, "" when one was.
	NotRead string `json:"not_read,omitempty"`
}

const shopKeyTable = `CREATE TABLE IF NOT EXISTS deal_v1_shop_key (seq INTEGER PRIMARY KEY, deal_id TEXT NOT NULL, detail TEXT NOT NULL, nonce TEXT NOT NULL, file BLOB)`

// sealShopKeyRead reads the key file of the shop the buyer is about to agree
// with and seals what it read, or why it read nothing. It never stops the
// agreement: what goes wrong is said on warn. An agreement already sealed
// reads nothing, so no later read is taken for one made before it.
func (s *dealSession) sealShopKeyRead(ctx context.Context, warn io.Writer, offerDigest string) {
	if err := s.trySealShopKeyRead(ctx, offerDigest); err != nil {
		_, _ = fmt.Fprintln(warn, "the read of the shop's key file may not be in your journal:", err)
	}
}

func (s *dealSession) trySealShopKeyRead(ctx context.Context, offerDigest string) error {
	offer, err := s.offerByDigest(ctx, offerDigest)
	if err != nil || offer == nil {
		return nil // Agree says what is wrong with the offer
	}
	prop, ok := offer.Record.Body.(*xdealv1.ProposeBody)
	// Only a buyer reads: the offer names its sender's role.
	if !ok || offer.Own != (prop.Role == dealRoleBuyer) {
		return nil
	}
	dealID := offer.Record.Block.DealID
	d, err := s.store.Repair(ctx, dealID)
	if err != nil || (d != nil && d.OwnAgreementID != "") {
		return libErr(err)
	}
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return err
	}
	// With no opening there is no website to ask: nothing is sealed.
	if len(events) == 0 || events[0].Event.Open == nil {
		return nil
	}
	read := shopKeyRead{Offer: offerDigest}
	var file []byte
	// The shop's own website, as the admission takes it: a marketplace's
	// domain names no one shop, and its file is not the shop's.
	open := events[0].Event.Open
	own := slices.ContainsFunc(counterpartyKeys(open.Who, open.Channel), func(k string) bool { return strings.HasPrefix(k, "domain:") })
	if normal, err := dealprofile.Normalize("domain", open.Who.Domain); !own || err != nil {
		read.NotRead = "the deal's opening names no website of the shop's own"
	} else {
		read.Domain, read.URL = normal, "https://"+normal+shopProfilePath
		switch file, err = shopProfileBytes(ctx, normal); {
		case err != nil:
			read.NotRead = err.Error()
		case len(file) == 0:
			read.NotRead = "the file at " + read.URL + " is empty"
		}
	}
	read.ReadAt = cli.Clock().UTC().Format("2006-01-02T15:04:05Z")
	return s.sealShopKey(ctx, dealID, events, read, file)
}

// sealShopKey seals read in the journal as an x-deal-v1 evidence record and
// keeps what it commits to, and the file.
func (s *dealSession) sealShopKey(ctx context.Context, dealID string, events []sealedEvent, read shopKeyRead, file []byte) error {
	detail, err := json.Marshal(read)
	if err != nil {
		return err
	}
	nonce, err := xdealv1.NewNonce()
	if err != nil {
		return err
	}
	commitment, err := dealprofile.CommitText(nonce, string(detail))
	if err != nil {
		return err
	}
	body := map[string]any{"source": shopKeyNotReadSource, "verified": false, "detail_commitment": commitment}
	if read.NotRead == "" {
		digest, err := wrappedDigest(file, wrappedAsTransmitted)
		if err != nil {
			return err
		}
		body["source"], body["wrapped_held"], body["wrapped_octets"] = wrappedSource, wrappedHeldOctets, wrappedAsTransmitted
		body["wrapped"] = []any{map[string]any{"type": shopKeyFileType, "digest_alg": "SHA-256", "digest": digest}}
	} else {
		file = nil
	}
	// Kept first: a record with nothing to open it would say nothing. A row a
	// stopped run left with no record is read by nothing: a reader starts from
	// the journal's records and opens each by the row its commitment matches.
	if _, err := s.db.ExecContext(ctx, shopKeyTable); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO deal_v1_shop_key (deal_id, detail, nonce, file) VALUES (?, ?, ?, ?)`, dealID, string(detail), nonce, file); err != nil {
		return err
	}
	_, err = s.storeV1(ctx, dealID, v1PendingStep{ev: &dealEvent{Kind: shopKeyStep}, step: dealapi.JournalStep{Kind: shopKeyStep, Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		e, err := s.fixStep(dealID, events, dealEvent{Kind: shopKeyStep})
		if err != nil {
			return dealapi.StepParts{}, err
		}
		if e.N != f.N || e.Prev != f.Prev {
			return dealapi.StepParts{}, &stepsMovedError{dealID: dealID}
		}
		e.At = f.At
		local, err := json.Marshal(e)
		if err != nil {
			return dealapi.StepParts{}, err
		}
		return dealapi.StepParts{Local: local, Record: &dealapi.JournalRecord{RecordType: xdealv1.TypeEvidence,
			Block: map[string]any{"producer": currentProducer(), "commit_alg": dealprofile.CommitAlg}, Body: body}}, nil
	}}})
	return err
}
