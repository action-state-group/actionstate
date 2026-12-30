// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"strconv"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// useV1Held loads a v1 deal's local steps to check the objects they hold
// (actionstate#4273). It writes nothing.
func (s *dealSession) useV1Held(ctx context.Context, dealID string) ([]sealedEvent, error) {
	if _, err := s.requireMigrated(ctx); err != nil {
		return nil, err
	}
	s.dkey = dealprofile.DealKey(s.secret, dealID)
	s.v1 = true
	return s.v1StoredEvents(ctx, dealID)
}

// v1SealedHolds reports whether the journal record a v1 step was sealed as,
// an evidence record of that deal, states the held object the local step
// holds: its type, its digest, the rule the digest is over, whether the
// bytes were held, and the carrier headers' commitment. The local step is
// only a copy; the journal record is what was sealed.
func (s *dealSession) v1SealedHolds(ctx context.Context, dealID string, se sealedEvent) (bool, error) {
	j, records, err := s.journalRecords(ctx)
	if err != nil {
		return false, err
	}
	w := se.Event.Evidence.Wrapped
	for _, r := range records {
		for _, c := range r.Header.PayloadCommitments {
			if c != se.Digest {
				continue
			}
			payload, err := j.ResolvePayload(ctx, r.RecordID, c)
			if err != nil {
				return false, err
			}
			rec, err := xdealv1.Decode(payload)
			if err != nil {
				return false, nil
			}
			body, ok := rec.Body.(*dealprofile.EvidenceBody)
			if !ok || rec.Block.DealID != dealID {
				return false, nil
			}
			headers := ""
			if w.Headers != nil {
				if headers, err = dealprofile.CommitText(se.Event.Nonces["carrier_headers"], dealTexts(se.Event)["carrier_headers"]); err != nil {
					return false, err
				}
			}
			return len(body.Wrapped) == 1 && body.Wrapped[0].Type == w.Type && body.Wrapped[0].Digest == w.Digest &&
				body.WrappedOctets == w.Octets && body.WrappedHeld == w.held() && body.CarrierHeadersCommitment == headers, nil
		}
	}
	return false, nil
}

// keptSound reports whether the kept bytes are the ones the digest is over.
func keptSound(w *dealWrapped) bool {
	got, err := wrappedDigest(w.Object, w.Octets)
	return err == nil && got == w.Digest
}

// differsNote is the words for a file that differs from a held object that is
// itself sound: the difference is in the file given, not in the record.
func differsNote(se sealedEvent, w *dealWrapped, object []byte, differs bool) string {
	if object == nil || w.Object == nil || !differs || !keptSound(w) {
		return ""
	}
	return "The file you gave differs from the one kept at step " + strconv.FormatInt(se.Event.N, 10) + ". The kept copy still matches its sealed record."
}
