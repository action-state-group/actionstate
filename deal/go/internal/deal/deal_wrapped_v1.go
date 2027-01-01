// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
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
	j, err := s.readJournal(ctx)
	if err != nil {
		return false, err
	}
	return j.holds(ctx, dealID, se)
}

// journalRecordsOnce is the journal and its records, read once for every step a
// caller checks against them.
type journalRecordsOnce struct {
	reader  evidencebook.JournalReader
	records []evidencebook.Record
}

func (s *dealSession) readJournal(ctx context.Context) (journalRecordsOnce, error) {
	j, records, err := s.journalRecords(ctx)
	return journalRecordsOnce{j, records}, err
}

// holds is v1SealedHolds over the journal j holds.
func (j journalRecordsOnce) holds(ctx context.Context, dealID string, se sealedEvent) (bool, error) {
	body, err := j.evidence(ctx, dealID, se)
	if err != nil || body == nil {
		return false, err
	}
	w := se.Event.Evidence.Wrapped
	headers := ""
	if w.Headers != nil {
		if headers, err = dealprofile.CommitText(se.Event.Nonces["carrier_headers"], dealTexts(se.Event)["carrier_headers"]); err != nil {
			return false, err
		}
	}
	return len(body.Wrapped) == 1 && body.Wrapped[0].Type == w.Type && body.Wrapped[0].Digest == w.Digest &&
		body.WrappedOctets == w.Octets && body.WrappedHeld == w.held() && body.CarrierHeadersCommitment == headers, nil
}

// v1SealedEvidence is the evidence body of the journal record a v1 step was
// sealed as, nil when the journal holds no such record of that deal.
func (s *dealSession) v1SealedEvidence(ctx context.Context, dealID string, se sealedEvent) (*dealprofile.EvidenceBody, error) {
	j, err := s.readJournal(ctx)
	if err != nil {
		return nil, err
	}
	return j.evidence(ctx, dealID, se)
}

// evidence is v1SealedEvidence over the journal j holds.
func (j journalRecordsOnce) evidence(ctx context.Context, dealID string, se sealedEvent) (*dealprofile.EvidenceBody, error) {
	for _, r := range j.records {
		for _, c := range r.Header.PayloadCommitments {
			if c != se.Digest {
				continue
			}
			payload, err := j.reader.ResolvePayload(ctx, r.RecordID, c)
			if err != nil {
				return nil, err
			}
			rec, err := xdealv1.Decode(payload)
			if err != nil {
				return nil, nil
			}
			body, ok := rec.Body.(*dealprofile.EvidenceBody)
			if !ok || rec.Block.DealID != dealID {
				return nil, nil
			}
			return body, nil
		}
	}
	return nil, nil
}

// v1KeptDocumentsExtension is the holder's own bundle's member listing the
// documents the holder kept on the deal (actionstate#4573, #4599): each held
// object a `deal note --object` step sealed, read from the holder's journal.
// It is not signed: a reader of the holder's own copy reads it as the
// holder's software's words. No copy made for someone else carries it, nor
// the digests in it: a wrapped digest is the bare SHA-256 of the document, so
// it stays with the holder.
const v1KeptDocumentsExtension = "x-deal-kept-documents/v0"

// maxKeptDocumentBytes is the most document bytes one own bundle carries,
// all documents together: 32 MiB, about 43 MiB in base64, so the file stays
// under the page's packed-bundle limit (64 MiB) as well as what a reader
// takes (MaxBundleInput, 256 MiB). A document past it is listed with its
// size and fingerprint, and no bytes. A variable, so a test can set a small
// one.
var maxKeptDocumentBytes = 32 << 20

// keptBytesText is n bytes as the file's words say it: whole MiB where it is
// one, else bytes.
func keptBytesText(n int) string {
	if n >= 1<<20 && n%(1<<20) == 0 {
		return strconv.Itoa(n>>20) + " MiB"
	}
	return strconv.Itoa(n) + " bytes"
}

// keptOverTotal is said of a document left out because, with it, the file
// would be over maxKeptDocumentBytes of them. The command it names is the one
// that writes the document out: --step and --out go with --deal.
func keptOverTotal(dealID string, step int64) string {
	return "Not in this file: with it, the file would be over " + keptBytesText(maxKeptDocumentBytes) + " of the documents you kept. Its fingerprint is on record, and `deal verify-object --deal " + dealID + " --step " + strconv.FormatInt(step, 10) + " --out DIR` writes it out."
}

// keptDocumentGone is said of a document whose step sealed that its bytes
// were kept when the store no longer holds them (actionstate#4573).
const keptDocumentGone = "This document is no longer kept here. Its fingerprint is still on record, so a copy found elsewhere can be checked against it."

// v1KeptDocument is one document the holder kept: the step that sealed it,
// its type and the digest that step's record states, its size, capsulectl's
// own check of the kept bytes when this copy was made, and the bytes.
type v1KeptDocument struct {
	Step           int64  `json:"step"`
	At             string `json:"at"`
	Type           string `json:"type"`
	TypeRegistered bool   `json:"type_registered"`
	Octets         string `json:"wrapped_octets"`
	Digest         string `json:"digest"`
	// Size is the kept bytes' length, absent when the store no longer holds
	// them.
	Size *int `json:"size,omitempty"`
	// Checked is verifyWrapped's and v1SealedHolds' result, stamped with the
	// program and the time, as stampOwnChecks stamps the page's checks.
	Checked v1KeptCheck `json:"checked"`
	// Content is the bytes, standard base64. It is absent, and LeftOut says
	// why, when the store no longer holds them or the account gate refuses
	// them, as verify-object --out refuses to write them (actionstate#3954).
	Content string `json:"content,omitempty"`
	LeftOut string `json:"left_out,omitempty"`
	// overTotal is whether the bytes were left out for the total bound.
	overTotal bool
}

// v1KeptCheck is capsulectl's check of one kept document: the bytes against
// the sealed digest, and the local step against the record it was sealed as.
type v1KeptCheck struct {
	ObjectDigest string `json:"object_digest"`
	SealedRecord string `json:"sealed_record"`
	By           string `json:"by"`
	At           string `json:"at"`
}

// v1KeptDocuments is one v1KeptDocument for each step whose record seals
// that the object's bytes were kept, in step order. A step that held only a
// digest kept no document, so it has none.
func (s *dealSession) v1KeptDocuments(ctx context.Context, dealID string, events []sealedEvent, ranAt time.Time) ([]v1KeptDocument, error) {
	var kept []v1KeptDocument
	var journal *journalRecordsOnce // read once, at the first held object
	total := 0
	for _, se := range events {
		e := se.Event.Evidence
		if e == nil || e.Wrapped == nil {
			continue
		}
		if journal == nil {
			j, err := s.readJournal(ctx)
			if err != nil {
				return nil, err
			}
			journal = &j
		}
		w := e.Wrapped
		if w.Object == nil {
			body, err := journal.evidence(ctx, dealID, se)
			if err != nil {
				return nil, err
			}
			if body == nil || body.WrappedHeld != wrappedHeldOctets {
				continue
			}
		}
		checked, _, err := verifyWrapped(se, w, nil, nil)
		if err != nil {
			return nil, err
		}
		sealed, err := journal.holds(ctx, dealID, se)
		if err != nil {
			return nil, err
		}
		digestCheck, _ := checked["object_digest"].(string)
		doc := v1KeptDocument{
			Step: se.Event.N, At: se.Event.At, Type: w.Type, TypeRegistered: wrappedTypeRegistered(w.Type),
			Octets: w.Octets, Digest: w.Digest,
			Checked: v1KeptCheck{ObjectDigest: digestCheck, SealedRecord: verifyFail,
				By: ownCheckProgram, At: ranAt.UTC().Format("2006-01-02T15:04:05Z")},
		}
		if sealed {
			doc.Checked.SealedRecord = verifyPass
		}
		switch {
		case w.Object == nil:
			doc.LeftOut = keptDocumentGone
		default:
			size := len(w.Object)
			doc.Size = &size
			// Only the gate's refusal is said on the line; a store that
			// cannot be read is an error, never a reason on the page.
			switch err := s.refuseAccounts(ctx, []string{dealID}, w.Object); {
			case errors.Is(err, cli.ErrInput):
				doc.LeftOut = err.Error()
			case err != nil:
				return nil, err
			case total+size > maxKeptDocumentBytes:
				doc.LeftOut, doc.overTotal = keptOverTotal(dealID, se.Event.N), true
			default:
				// The bytes are carried even when a check above is FAIL, by
				// intent: the holder's own copy shows what their store holds,
				// and the check line says it does not match.
				doc.Content = base64.StdEncoding.EncodeToString(w.Object)
				total += size
			}
		}
		kept = append(kept, doc)
	}
	return kept, nil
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
