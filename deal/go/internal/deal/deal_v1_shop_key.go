package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The shop's key file as the buyer read it when agreeing (actionstate#3590):
// one journal evidence record per attempt to agree. It is the holder's own
// observation, never sent. It does not say the order was agreed: the attempt
// may fail after it, so its committed detail names the offer it was read for.

const (
	// shopKeyFileType labels the held file: the sealer's own label, not a
	// registered wrapped type.
	shopKeyFileType = "ucp.business-profile"
	// shopKeyNotReadSource is the source of a record that holds no file.
	shopKeyNotReadSource = "shop_key_file"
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
	s.dkey = dealprofile.DealKey(s.secret, dealID)
	s.v1 = true
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return err
	}
	// With no opening there is no website to ask, and a first evidence step
	// would hide that there is none: nothing is sealed.
	if len(events) == 0 || events[0].Event.Open == nil {
		return nil
	}
	read := shopKeyRead{Offer: offerDigest}
	var file []byte
	switch domain := strings.TrimSpace(events[0].Event.Open.Who.Domain); {
	case domain == "":
		read.NotRead = "the deal's opening names no website of the shop's own"
	default:
		if normal, err := dealprofile.Normalize("domain", domain); err != nil {
			read.Domain, read.NotRead = domain, "the deal's opening names no website that can be asked"
		} else {
			read.Domain, read.URL = normal, "https://"+normal+shopProfilePath
			switch file, err = shopProfileBytes(ctx, normal); {
			case err != nil:
				read.NotRead = err.Error()
			case len(file) == 0:
				read.NotRead = "the file at " + read.URL + " is empty"
			}
		}
	}
	read.ReadAt = cli.Clock().UTC().Format("2006-01-02T15:04:05Z")
	detail, err := json.Marshal(read)
	if err != nil {
		return err
	}
	evidence := &dealEvidence{About: "the shop's key file", Source: shopKeyNotReadSource, Detail: string(detail)}
	if read.NotRead == "" {
		digest, err := wrappedDigest(file, wrappedAsTransmitted)
		if err != nil {
			return err
		}
		evidence.Source = wrappedSource
		evidence.Wrapped = &dealWrapped{Type: shopKeyFileType, Octets: wrappedAsTransmitted, Digest: digest, Object: file}
	}
	_, err = s.sealV1Step(ctx, dealID, events, dealEvent{Kind: "evidence", Evidence: evidence})
	return err
}
