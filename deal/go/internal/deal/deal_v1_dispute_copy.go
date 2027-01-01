package deal

// The dispute copy's writer (PROFILE §10, actionstate#4114): a copy of one
// deal for one named decider, made in two steps. The first builds the whole
// copy and keeps it in the holder's store; nothing is sealed. The second,
// after the person's yes to that proposal, seals disclosure_yes in the
// journal and writes exactly the kept copy, with the yes, to the file.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/internal/v1body"
	"github.com/action-state-group/actionstate/deal/go/readiness"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// disputeRequest is what the person asked a copy for.
type disputeRequest struct {
	DealID string
	Reader xdealv1.DisputeReader
	Reason string
	// Out is the file the copy is to be written to (rule 7's destination).
	Out string
	// Tracking is the person's yes to a copy that holds a tracking number.
	Tracking bool
	// mayCheckpoint is whether a book past its checkpoint may still get one
	// here (overOwnCheckpoint).
	mayCheckpoint bool
}

// disputeProposal is the copy as the person is asked about it. ID binds the
// copy, the file, the reader, the reason and the side, so a yes to it is a yes
// to nothing else (rule 8).
type disputeProposal struct {
	ID      string                    `json:"id"`
	DealID  string                    `json:"deal_id"`
	Out     string                    `json:"out"`
	Reader  xdealv1.DisputeReader     `json:"reader"`
	Reason  string                    `json:"reason"`
	Side    string                    `json:"side"`
	Edition string                    `json:"rulebook_edition"`
	Rows    []xdealv1.ReadinessRow    `json:"rows"`
	Yes     xdealv1.DisclosureYesBody `json:"yes"`
	// Held is how many records the deal book had when the copy was built.
	// Sealed is the copy with the recorded yes, kept until the file is
	// written, so a failed write records no second yes.
	Sealed []byte `json:"sealed,omitempty"`
	// Report is the holder's whole report as it then stood, without the
	// nonce and the time that differ on every build.
	Report json.RawMessage `json:"report"`
	// OtherSide is the other side's name as your opening holds it, if any.
	OtherSide string `json:"other_side,omitempty"`
	// Statements are the pack's words for each point, by row id.
	Statements map[string]string `json:"statements"`
	// Book is what the copy carries, for the share gate's own identifiers.
	Book xdealv1.ReportBook `json:"book"`
	// Copy is the whole proposed Evidence Bundle, without the yes.
	Copy json.RawMessage `json:"copy"`
}

// errDisputeChanged refuses a yes to a proposal that is no longer what would
// be written.
var errDisputeChanged = errors.New("what would be written is not what was shown, so nothing was made: ask for the proposal again and show it")

var disputeKeyForm = regexp.MustCompile(`^[0-9a-f]{64}$`)

// disputeDestination is the file the copy would be written to, with its
// directory read through any link: a link that later points elsewhere is
// another destination.
func disputeDestination(path string) (string, error) {
	bad := cli.InputError("say which new file the copy is written to, in a directory that exists")
	if path == "" {
		return "", bad
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", bad
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", bad
	}
	return filepath.Join(dir, filepath.Base(abs)), nil
}

// sameDirectory is whether a and b are one directory on disk, however each is
// spelled.
func sameDirectory(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

// disputeFileName is the kept proposal of one deal. A deal has one at a time:
// a new proposal replaces the one shown before.
func disputeFileName(p cli.Profile, dealID string) (string, error) {
	dir, err := profileDir(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dispute-proposals", dealID+".json"), nil
}

// buildDisputeCopy is the copy of req as it would be made now.
func (s *dealSession) buildDisputeCopy(ctx context.Context, req disputeRequest, wantSide string) (disputeProposal, error) {
	var none disputeProposal
	req.Reader.Name = strings.TrimSpace(req.Reader.Name)
	if req.Reader.Name == "" && req.Reader.Key == "" {
		return none, cli.InputError("say who the copy is for: a dispute copy has one named reader")
	}
	if utf8.RuneCountInString(req.Reader.Name) > 256 || (req.Reader.Key != "" && !disputeKeyForm.MatchString(req.Reader.Key)) {
		return none, cli.InputError("the reader is named by at most 256 characters, and --reader-key is 64 hex characters")
	}
	out, err := disputeDestination(req.Out)
	if err != nil {
		return none, err
	}
	kept, err := disputeFileName(s.p, req.DealID)
	if err != nil {
		return none, err
	}
	// The proposal is kept before the yes: never at the file the yes writes.
	if sameDirectory(filepath.Dir(out), filepath.Dir(kept)) {
		return none, cli.InputError("the copy is not written among the kept proposals: name another --bundle file")
	}
	d, err := s.v1DealOf(ctx, req.DealID)
	if err != nil {
		return none, err
	}
	if d == nil {
		return none, cli.InputError("unknown deal: " + req.DealID)
	}
	if d.OwnAgreementID == "" {
		return none, cli.InputError("deal " + req.DealID + " has no agreement of yours recorded yet, so there is nothing to copy")
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return none, err
	}
	at := cli.Clock().UTC().Truncate(time.Second)
	prov := &xdealv1.StatusProvider{Shelf: s.shelf, OfferPair: s.sentOfferPair}
	snap, err := prov.ReportSnapshot(ctx, d.OwnLogID, xdealv1.ReportCopy{Audience: dealprofile.AudienceKeep,
		Nonce: hex.EncodeToString(nonce), AsOf: at.Format("2006-01-02T15:04:05Z")})
	if err != nil {
		if req.mayCheckpoint && notCheckpointed(err) {
			if need := s.ownCheckpointFor(d.OwnLogID); need != nil {
				return none, need
			}
		}
		return none, v1ReportError(req.DealID, s.p, err)
	}
	// What the rules ask is read from every record you hold, as
	// --dispute-readiness reads it; the copy then carries only those a met
	// point needs.
	full, err := prov.ReportSnapshot(ctx, d.OwnLogID, xdealv1.ReportCopy{Audience: dealprofile.AudienceAdjudicator, Full: true,
		Referee: "dispute", Nonce: hex.EncodeToString(nonce), AsOf: at.Format("2006-01-02T15:04:05Z")})
	if err != nil {
		return none, v1ReportError(req.DealID, s.p, err)
	}
	if full.Report.DealCheckpoint != snap.Report.DealCheckpoint {
		return none, errDisputeChanged
	}
	book := snap.Book
	if book.Offer, err = s.sentOfferPair(ctx, d.OfferDigest); err != nil {
		return none, err
	}
	held := full.Book
	held.Offer = book.Offer
	agreement, err := xdealv1.VerifyBook(book.Agreement)
	if err != nil {
		return none, err
	}
	offer, err := xdealv1.VerifySent(book.Offer, nil)
	if err != nil {
		return none, err
	}
	ag, ok := agreeOf(agreement.Record)
	if !ok {
		return none, cli.InputError("the first record of your deal book is not your agreement")
	}
	events, err := s.v1Events(ctx, req.DealID)
	if err != nil {
		return none, err
	}
	other, err := s.v1CounterpartyName(ctx, req.DealID)
	if err != nil {
		return none, err
	}
	names, keys, err := s.disputeOtherSide(ctx, ag, other)
	if err != nil {
		return none, err
	}
	if err := checkDisputeReader(req.Reader, ag, names, keys, events); err != nil {
		return none, err
	}
	pack, err := readinessPack()
	if err != nil {
		return none, err
	}
	side := "cardholder"
	if agreementRole(book.Agreement) == xdealv1.RoleSeller {
		side = "merchant"
	}
	if wantSide != "" && wantSide != side {
		return none, cli.InputError("--side " + wantSide + " is not your side of this deal: your agreement makes you " + side)
	}
	rows, named, statements, err := disputeRows(pack, req.Reason, side, held, book, agreement.Digest, offer.Digest)
	if err != nil {
		return none, err
	}

	// The report of this copy: the audience, the rows that rely on a record the
	// copy carries, and the readiness member.
	report := snap.Report
	report.Audience = dealprofile.AudienceDispute
	include := []string{agreement.RecordID}
	carried := xdealv1.ReportBook{Agreement: book.Agreement, ReliedOn: map[string]json.RawMessage{}}
	for id, pair := range snap.Book.ReliedOn {
		r, err := xdealv1.VerifyBook(pair)
		if err != nil {
			return none, err
		}
		if named[r.Digest] && r.Digest != agreement.Digest {
			carried.ReliedOn[id] = pair
			// The other side's records travel in book.relied_on alone: they
			// are not entries of this book.
			if _, own := held.Records[id]; own {
				include = append(include, r.RecordID)
			}
		}
	}
	if named[offer.Digest] {
		carried.Offer = book.Offer
	}
	for i := range report.Rows {
		report.Rows[i].ReliedOn = slices.DeleteFunc(slices.Clone(report.Rows[i].ReliedOn), func(src xdealv1.ReportSource) bool {
			_, ok := carried.ReliedOn[src.Record]
			return !ok
		})
	}
	ref := xdealv1.DisputePack{DefinitionDigest: pack.Digest}
	ref.ID, ref.Version, _ = strings.Cut(pack.ContractID, "@")
	report.Readiness = &xdealv1.ReportReadiness{Pack: ref, Edition: pack.Edition, Reason: req.Reason, Side: side, Rows: rows}

	proposed, err := s.disputeBundle(ctx, d.OwnLogID, report, carried, include, at)
	if err != nil {
		return none, err
	}
	// A copy the share gate would refuse is not proposed: no yes is asked for
	// what cannot be written.
	if err := v1GateScrubbed(proposed, events, dealprofile.AudienceAdjudicator, v1OwnIDs(req.DealID, carried)...); err != nil {
		return none, err
	}
	// A tracking number can identify a person: the reader gets one only after
	// the person agreed to it (--include-tracking-numbers), as on every copy
	// for someone who is not the other side.
	if !req.Tracking {
		var v any
		if err := json.Unmarshal(proposed, &v); err != nil {
			return none, err
		}
		if holdsTracking(v) {
			return none, cli.InputError(trackingNotShared)
		}
	}
	manifest := []xdealv1.ManifestEntry{{Digest: agreement.Digest}}
	for _, digest := range slices.Sorted(maps.Keys(named)) {
		if digest != agreement.Digest {
			manifest = append(manifest, xdealv1.ManifestEntry{Digest: digest})
		}
	}
	copyDigest := sha256.Sum256(proposed)
	p := disputeProposal{DealID: req.DealID, Out: out, Reader: req.Reader, Reason: req.Reason, Side: side, Edition: pack.Edition,
		Rows: rows, Statements: statements, Copy: proposed, Book: carried, Yes: xdealv1.DisclosureYesBody{
			Agreement: xdealv1.Ref{Type: xdealv1.RecordRef, DigestAlg: xdealv1.DigestAlg, Digest: agreement.Digest},
			Reader:    req.Reader, NotOtherParty: true, Reason: req.Reason, Side: side, Pack: ref, Edition: pack.Edition,
			Checkpoints: []xdealv1.DisclosedCheckpoint{{LogID: report.DealCheckpoint.LogID, MMRSize: report.DealCheckpoint.MMRSize, Root: report.DealCheckpoint.Root}},
			Manifest:    manifest, CopyDigest: hex.EncodeToString(copyDigest[:]),
		}}
	p.OtherSide = other
	if p.Report, err = disputeReportState(snap.Report); err != nil {
		return none, err
	}
	if p.ID, err = p.id(); err != nil {
		return none, err
	}
	return p, nil
}

// proposeDisputeCopy builds the copy for req and keeps it. It seals nothing
// and writes nothing at req.Out.
func (s *dealSession) proposeDisputeCopy(ctx context.Context, req disputeRequest, wantSide string) (disputeProposal, error) {
	p, err := s.buildDisputeCopy(ctx, req, wantSide)
	if err != nil {
		return disputeProposal{}, err
	}
	return p, s.keepDisputeCopy(p)
}

// keepDisputeCopy keeps the deal's one proposal.
func (s *dealSession) keepDisputeCopy(p disputeProposal) error {
	name, err := disputeFileName(s.p, p.DealID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = os.Lstat(name)
	return cli.AtomicFile(name, raw, err == nil)
}

// disputeReportState is a report without what differs on every build.
func disputeReportState(r xdealv1.Report) (json.RawMessage, error) {
	r.Nonce, r.AsOf = "", ""
	return json.Marshal(r)
}

// states reports that two builds of a copy would tell its reader the same:
// the deal book's checkpoint, the records carried and every point.
func (p disputeProposal) states(other disputeProposal) bool {
	a, errA := json.Marshal([]any{p.Report, p.Yes.Checkpoints, p.Yes.Manifest, p.Rows, p.Yes.Pack, p.Yes.Side})
	b, errB := json.Marshal([]any{other.Report, other.Yes.Checkpoints, other.Yes.Manifest, other.Rows, other.Yes.Pack, other.Yes.Side})
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

// dropDisputeCopy removes the kept proposal of a copy that was written.
func (s *dealSession) dropDisputeCopy(dealID string) error {
	name, err := disputeFileName(s.p, dealID)
	if err != nil {
		return err
	}
	return os.Remove(name)
}

// id is what the person's yes names: the copy, the file, the reader, the
// reason and the side.
func (p disputeProposal) id() (string, error) {
	kept, err := disputeObject(p.Copy)
	if err != nil {
		return "", err
	}
	bytesOfCopy, err := canonical.JCS(kept)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(bytesOfCopy)
	raw, err := json.Marshal(map[string]any{"copy_digest": hex.EncodeToString(sum[:]), "out": p.Out, "reader": p.Reader,
		"reason": p.Reason, "side": p.Side, "yes": p.Yes})
	if err != nil {
		return "", err
	}
	object, err := disputeObject(raw)
	if err != nil {
		return "", err
	}
	canon, err := canonical.JCS(object)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(canon)
	return hex.EncodeToString(digest[:]), nil
}

// confirmDisputeCopy records the person's yes to the proposal id and gives
// the copy to write (Sealed, to Out). The request is given again and must be the one that was shown.
func (s *dealSession) confirmDisputeCopy(ctx context.Context, req disputeRequest, side, id string) (disputeProposal, error) {
	var none disputeProposal
	name, err := disputeFileName(s.p, req.DealID)
	if err != nil {
		return none, err
	}
	raw, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return none, cli.InputError("no dispute copy of deal " + req.DealID + " is waiting for a yes: ask for the proposal first")
	}
	if err != nil {
		return none, err
	}
	var p disputeProposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return none, err
	}
	out, err := disputeDestination(req.Out)
	if err != nil {
		return none, err
	}
	got, err := p.id()
	if err != nil {
		return none, err
	}
	if id != p.ID || got != p.ID || out != p.Out || strings.TrimSpace(req.Reader.Name) != p.Reader.Name ||
		req.Reader.Key != p.Reader.Key || req.Reason != p.Reason || req.DealID != p.DealID || (side != "" && side != p.Side) {
		return none, errDisputeChanged
	}
	if _, err := os.Lstat(p.Out); !errors.Is(err, os.ErrNotExist) {
		return none, cli.InputError("the file " + p.Out + " is already there: the copy is written to a new file")
	}
	// What the copy states, and who may read it, are asked again at every
	// yes, a retry of a failed write included: a record sealed since the
	// proposal, yours or the other side's, changes what a new copy would say.
	now, err := s.buildDisputeCopy(ctx, req, side)
	if err != nil {
		return none, err
	}
	if !now.states(p) {
		return none, errDisputeChanged
	}
	file := p.Sealed
	if file == nil {
		// Nothing is recorded for a file that cannot be written.
		probe, err := os.CreateTemp(filepath.Dir(p.Out), ".dispute-*")
		if err != nil {
			return none, cli.InputError("the directory of " + p.Out + " cannot be written to")
		}
		if err := errors.Join(probe.Close(), os.Remove(probe.Name())); err != nil {
			return none, err
		}
		if file, err = s.sealDisputeYes(ctx, p); err != nil {
			return none, err
		}
	}
	if err := s.checkDisputeFile(ctx, p, file); err != nil {
		return none, err
	}
	// Kept before it is put on record: a retry seals no second yes.
	if p.Sealed == nil {
		p.Sealed = file
		if err := s.keepDisputeCopy(p); err != nil {
			return none, err
		}
	}
	if err := s.recordDisputeShare(ctx, p, append(slices.Clone(file), '\n')); err != nil {
		return none, err
	}
	return p, nil
}

// recordDisputeShare puts the file on record with the other copies made of the
// deal, before it is written (`deal disclosures`), once: a retry finds it.
func (s *dealSession) recordDisputeShare(ctx context.Context, p disputeProposal, file []byte) error {
	listed, err := s.disclosures(ctx, p.DealID, "")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(file)
	all, err := json.Marshal(listed["disclosures"])
	if err != nil {
		return err
	}
	var records []struct {
		Record struct {
			Audience string `json:"audience"`
			Receipt  string `json:"receipt_sha256"`
		} `json:"record"`
	}
	if err := json.Unmarshal(all, &records); err != nil {
		return err
	}
	for _, r := range records {
		if r.Record.Audience == dealprofile.AudienceDispute && r.Record.Receipt == hex.EncodeToString(sum[:]) {
			// Listed; a failure may have come before its checkpoint, and
			// no file goes out until one covers it. An account learnt since
			// it was listed still keeps it in.
			if err := s.refuseAccounts(ctx, []string{p.DealID}, file); err != nil {
				return err
			}
			return s.checkpointDisclosures(ctx, p.DealID)
		}
	}
	recipient := p.Reader.Name
	if recipient == "" {
		recipient = p.Reader.Key
	}
	_, err = s.recordV1Share(ctx, s.p, p.DealID, "bundle", dealprofile.AudienceDispute, recipient, "", file, p.Book)
	return err
}

// checkpointDisclosures cuts the checkpoint over the deal's disclosure log, as
// persistShare does after it appends.
func (s *dealSession) checkpointDisclosures(ctx context.Context, dealID string) error {
	lp := s.p
	lp.LogID, lp.Namespace = dealDisclosureLogID(dealID), ""
	t, err := openOwnedTarget(ctx, lp, cli.UseInitialization, s)
	if err != nil {
		return err
	}
	defer func() { _ = t.Close() }()
	_, err = cutCheckpoint(ctx, localOnly(lp), t.Log)
	return err
}

// disputeOtherSide is every name and key held for the other side: the opening's
// name, and the name and keys of each seller this profile keeps under the
// agreement's counterparty key, or as this deal's seller. A buyer of yours may
// be a seller you buy from, so this is asked on either side.
func (s *dealSession) disputeOtherSide(ctx context.Context, agreement *xdealv1.AgreeBody, opened string) (names, keys []string, err error) {
	names = []string{opened, s.label}
	stores, err := s.root().profileStores(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, st := range stores[1:] {
		held, err := st.sellerKeys()
		if err != nil {
			return nil, nil, err
		}
		if key := agreement.CounterpartyKey.V; st.label == s.label || (key != nil && slices.Contains(held, *key)) {
			names, keys = append(names, st.label), append(keys, held...)
		}
	}
	return names, keys, nil
}

// checkDisputeFile checks the file about to be written, new or kept: it is
// the copy that was shown with the yes to it, it holds no private value, and a
// reader reads it.
func (s *dealSession) checkDisputeFile(ctx context.Context, p disputeProposal, file []byte) error {
	top, err := disputeObject(file)
	if err != nil {
		return errDisputeChanged
	}
	exts, _ := top["extensions"].(map[string]any)
	section, _ := exts[xdealv1.Profile].(map[string]any)
	book, _ := section["book"].(map[string]any)
	delete(book, "disclosure")
	shown, err := disputeObject(p.Copy)
	if err != nil {
		return err
	}
	a, errA := canonical.JCS(top)
	b, errB := canonical.JCS(shown)
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		return errDisputeChanged
	}
	events, err := s.v1Events(ctx, p.DealID)
	if err != nil {
		return err
	}
	if err := v1GateScrubbed(file, events, dealprofile.AudienceAdjudicator, v1OwnIDs(p.DealID, p.Book)...); err != nil {
		return err
	}
	// A copy a reader would refuse is never written.
	read, err := xdealv1.VerifyDisputeCopy(file, nil)
	if err != nil {
		return fmt.Errorf("the copy made does not read back, so it was not written: %w", err)
	}
	if read.Yes.Reader != p.Reader || read.Yes.CopyDigest != p.Yes.CopyDigest {
		return errDisputeChanged
	}
	return nil
}

// checkDisputeReader refuses the other party of the deal as the reader, by
// key or by the name the holder has for them (rule 11).
func checkDisputeReader(reader xdealv1.DisputeReader, agreement *xdealv1.AgreeBody, names, keys []string, events []sealedEvent) error {
	refused := cli.InputError("a dispute copy is for whoever decides, not for the other party of the deal")
	if key := agreement.CounterpartyKey.V; key != nil && reader.Key == *key {
		return refused
	}
	if reader.Key != "" && slices.Contains(keys, reader.Key) {
		return refused
	}
	held := slices.Clone(names)
	for _, sealed := range events {
		if ev := sealed.Event; agreement.Role == xdealv1.RoleBuyer && ev.Seller != nil {
			held = append(held, ev.Seller.Name, ev.Seller.Domain)
		}
	}
	if reader.Name != "" && slices.ContainsFunc(held, func(n string) bool {
		return n != "" && strings.EqualFold(strings.TrimSpace(n), reader.Name)
	}) {
		return refused
	}
	return nil
}

// disputeRows are the pack's rows for reason and side with the holder's
// verdicts, read from held (every record the holder has), and the records of
// carry that show the met ones. A row's records are the fewest of carry's
// relied-on records and offer under which it still reads met, so the copy
// holds nothing no point uses (rule 11). A copy may carry a record only if a
// row of its report relies on it, so a point met by another record is stated
// with no record. named holds the digests of the records to carry.
func disputeRows(pack readiness.Pack, reason, side string, held, book xdealv1.ReportBook, agreement, offer string) ([]xdealv1.ReadinessRow, map[string]bool, map[string]string, error) {
	digests := map[string]string{}
	var ids []string
	for id, pair := range book.ReliedOn {
		r, err := xdealv1.VerifyBook(pair)
		if err != nil {
			return nil, nil, nil, err
		}
		digests[id] = r.Digest
		ids = append(ids, id)
	}
	slices.Sort(ids)
	// verdicts reads the book cut down to the kept records.
	verdicts := func(kept []string, withOffer bool) (map[string]string, error) {
		cut := book
		cut.ReliedOn = map[string]json.RawMessage{}
		for _, id := range kept {
			cut.ReliedOn[id] = book.ReliedOn[id]
		}
		if !withOffer {
			cut.Offer = nil
		}
		facts, err := readiness.FromBook(cut)
		if err != nil {
			return nil, err
		}
		answer := readiness.Evaluate(pack, facts, reason, side)
		got := map[string]string{}
		for _, r := range answer.Rows {
			got[r.ID] = r.Verdict
		}
		return got, nil
	}
	facts, err := readiness.FromBook(held)
	if err != nil {
		return nil, nil, nil, err
	}
	answer := readiness.Evaluate(pack, facts, reason, side)
	if len(answer.Rows) == 0 {
		why := answer.Say
		if why == "" {
			why = "the rules have no point for this reason and your side"
		}
		return nil, nil, nil, cli.InputError("there is nothing to copy for " + reason + ": " + why)
	}
	named, statements := map[string]bool{}, map[string]string{}
	// The evaluator leaves out a point that does not arise; the copy states
	// every point of the pack's rows for the reason and side, once, in order.
	got := map[string]readiness.RowAnswer{}
	for _, a := range answer.Rows {
		got[a.ID] = a
	}
	var all []readiness.RowAnswer
	for _, r := range pack.Rows {
		if r.Reason != reason || r.Side != side {
			continue
		}
		a, ok := got[r.ID]
		if !ok {
			a = readiness.RowAnswer{ID: r.ID, Statement: r.Statement, Verdict: readiness.DoesNotApply}
		}
		all = append(all, a)
	}
	var rows []xdealv1.ReadinessRow
	for _, a := range all {
		statements[a.ID] = a.Statement
		row := xdealv1.ReadinessRow{ID: a.ID, Verdict: a.Verdict}
		kept, withOffer := slices.Clone(ids), book.Offer != nil
		holds := func(k []string, o bool) bool {
			got, err := verdicts(k, o)
			return err == nil && got[a.ID] == readiness.Met
		}
		if a.Verdict == readiness.Met && holds(kept, withOffer) {
			for _, id := range ids {
				if without := slices.DeleteFunc(slices.Clone(kept), func(k string) bool { return k == id }); holds(without, withOffer) {
					kept = without
				}
			}
			if withOffer && holds(kept, false) {
				withOffer = false
			}
			// A refund is read only beside the payment it reverses, so that one
			// goes with it.
			for i := 0; i < len(kept); i++ {
				r, err := xdealv1.VerifyBook(book.ReliedOn[kept[i]])
				if err != nil {
					return nil, nil, nil, err
				}
				leg, ok := v1body.As[xdealv1.SettleBody](r.Record)
				if !ok || leg.Reverses == nil {
					continue
				}
				j := slices.IndexFunc(ids, func(id string) bool { return digests[id] == leg.Reverses.Digest })
				if j >= 0 && !slices.Contains(kept, ids[j]) {
					kept = append(kept, ids[j])
				}
			}
			for _, id := range kept {
				row.Records = append(row.Records, digests[id])
			}
			if withOffer {
				row.Records = append(row.Records, offer)
			}
			if len(row.Records) == 0 {
				row.Records = []string{agreement}
			}
			row.Disclosed = true
			for _, digest := range row.Records {
				named[digest] = true
			}
		}
		rows = append(rows, row)
	}
	return rows, named, statements, nil
}

// disputeBundle is the proposed copy: the report sealed over the carried
// records, at the report's checkpoint, without the yes. Capsules of records
// it does not disclose are left out, and so is the interval certificate.
func (s *dealSession) disputeBundle(ctx context.Context, logID string, report xdealv1.Report, carried xdealv1.ReportBook, include []string, at time.Time) ([]byte, error) {
	pair, sealed, err := s.sealV1Report(s.p, report, at)
	if err != nil {
		return nil, err
	}
	var p map[string]json.RawMessage
	if err := json.Unmarshal(pair, &p); err != nil {
		return nil, err
	}
	section := map[string]json.RawMessage{"record": p["record"], "agent_input": p["agent_input"]}
	if key, ok := p["public_key"]; ok {
		section["public_key"] = key
	}
	reportExt, err := json.Marshal(section)
	if err != nil {
		return nil, err
	}
	ext, err := json.Marshal(xdealv1.ReportBundle{SealedReport: sealed, Book: carried})
	if err != nil {
		return nil, err
	}
	log, err := s.shelf.Open(ctx, logID)
	if err != nil {
		return nil, err
	}
	cps, err := log.Checkpoints(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(cps, func(c evidencebook.Checkpoint) bool { return c.Root == report.DealCheckpoint.Root })
	if i < 0 {
		return nil, cli.Hint(cli.ErrConflict, "the checkpoint the report rests on is not one of the deal book's. The person decides what to do.")
	}
	// The root is your agreement, include's first: a bundle also carries what
	// its root links to, and any other root would differ from run to run and
	// could bring a record the yes does not name.
	b, err := log.Bundle(ctx, evidencebook.BundleRequest{Root: include[0], Include: include, At: &cps[i],
		DisclosureRecordedElsewhere: true, Extensions: map[string]json.RawMessage{xdealv1.Profile: ext, dealprofile.ReportExtension: reportExt}})
	if err != nil {
		return nil, err
	}
	top, err := disputeObject(b.JSON)
	if err != nil {
		return nil, err
	}
	disclosed, _ := top["disclosures"].(map[string]any)
	all, _ := top["records"].([]any)
	records := []any{}
	for _, one := range all {
		m, _ := one.(map[string]any)
		id, _ := m["capsule_id"].(string)
		if _, ok := disclosed[id]; ok {
			records = append(records, one)
		}
	}
	top["records"] = records
	delete(top, "completeness_certificate")
	return canonical.JCS(top)
}

// disputeObject reads a bundle keeping every number as written.
func disputeObject(raw []byte) (map[string]any, error) { //nolint:antislop // the whole bundle, member for member: a struct would drop what it does not name
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var top map[string]any
	if err := dec.Decode(&top); err != nil {
		return nil, err
	}
	return top, nil
}

// sealDisputeYes seals the yes in the journal and gives the copy with it.
func (s *dealSession) sealDisputeYes(ctx context.Context, p disputeProposal) ([]byte, error) {
	rec := xdealv1.Record{
		Block: xdealv1.Block{Profile: xdealv1.Profile, Canonicalization: xdealv1.Canonicalization, DealID: p.DealID, RecordType: xdealv1.TypeDisclosureYes, At: v1Now()},
		Body:  &p.Yes,
	}
	payload, digest, err := xdealv1.Encode(rec)
	if err != nil {
		return nil, err
	}
	j, err := s.shelf.Journal(ctx)
	if err != nil {
		return nil, err
	}
	stored, err := j.Append(ctx, evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}})
	if err != nil {
		return nil, err
	}
	cp, err := j.Checkpoint(ctx)
	if err != nil {
		return nil, err
	}
	b, err := j.Bundle(ctx, evidencebook.BundleRequest{Root: stored.RecordID, Include: []string{stored.RecordID}, At: &cp, DisclosureRecordedElsewhere: true})
	if err != nil {
		return nil, err
	}
	var doc struct {
		Records     []map[string]json.RawMessage `json:"records"`
		Disclosures map[string]struct {
			Header json.RawMessage `json:"agent_input"`
		} `json:"disclosures"`
		Certificate struct {
			Leaf        string `json:"leaf"`
			Memberships map[string]struct {
				Proof xdealv1.WordsInclusion `json:"inclusion_proof"`
			} `json:"memberships"`
		} `json:"completeness_certificate"`
	}
	if err := json.Unmarshal(b.JSON, &doc); err != nil {
		return nil, err
	}
	checkpoint, err := json.Marshal(cp)
	if err != nil {
		return nil, err
	}
	line := xdealv1.ReportDisclosure{Checkpoint: checkpoint, RecordID: digest, Record: payload,
		Header: doc.Disclosures[stored.RecordID].Header, Inclusion: doc.Certificate.Memberships[stored.RecordID].Proof}
	// The certificate names the log's leaf once; a copy names it on the proof.
	line.Inclusion.Leaf = doc.Certificate.Leaf
	for _, capsule := range doc.Records {
		var id string
		if err := json.Unmarshal(capsule["capsule_id"], &id); err != nil || id != stored.RecordID {
			continue
		}
		for name := range canonical.LocalOnlyFields {
			delete(capsule, name)
		}
		if line.Capsule, err = json.Marshal(capsule); err != nil {
			return nil, err
		}
	}
	top, err := disputeObject(p.Copy)
	if err != nil {
		return nil, err
	}
	exts, _ := top["extensions"].(map[string]any)
	section, _ := exts[xdealv1.Profile].(map[string]any)
	book, _ := section["book"].(map[string]any)
	if book == nil {
		return nil, errDisputeChanged
	}
	book["disclosure"] = line
	return json.Marshal(top)
}

// disputeRefused are the report flags a dispute copy does not take.
var disputeRefused = []string{"out", "html", "email", "withheld", "read-only", "judged", "judged-pack", "from-bundle", "directory",
	includeAgentClaimsFlag, includeUnauthorizedFlag, shopAddressToldFlag, "terms-pack", "ruling", "binding", "revocation", "guest-run", "witness-directory"}

func addDisputeFlags(cmd *cobra.Command) {
	cmd.Flags().String("reason", "", "With --share dispute: the reason of the dispute, a code or a word as --dispute-readiness takes it")
	cmd.Flags().String("side", "", "With --share dispute: cardholder (you bought) or merchant (you sold); read from your agreement when not given")
	cmd.Flags().String("reader-key", "", "With --share dispute: the reader's Ed25519 public key, 64 hex characters, when the person has one")
	cmd.Flags().String("confirm", "", "With --share dispute, after the person said yes to the proposal: its id. It records that yes and writes the file")
	cmd.PreRunE = func(c *cobra.Command, _ []string) error {
		if share, _ := c.Flags().GetString("share"); share == dealprofile.AudienceDispute && !c.Flags().Changed(readinessFlag) {
			return nil
		}
		if i := slices.IndexFunc([]string{"reason", "side", "reader-key", "confirm"}, c.Flags().Changed); i >= 0 {
			return cli.InputError("--" + []string{"reason", "side", "reader-key", "confirm"}[i] + " goes with --share dispute")
		}
		return nil
	}
}

// runDisputeCopy is `deal report --share dispute`: without --confirm it shows
// the proposed copy and writes nothing at --bundle; with --confirm ID, after
// the person's yes, it records the yes and writes the copy.
func runDisputeCopy(c *cobra.Command, cp checkpointing) (err error) {
	if i := slices.IndexFunc(disputeRefused, c.Flags().Changed); i >= 0 {
		return cli.InputError("--share dispute does not take --" + disputeRefused[i])
	}
	flag := func(name string) string { v, _ := c.Flags().GetString(name); return strings.TrimSpace(v) }
	if flag("bundle") == "" || flag("reason") == "" || flag("to")+flag("reader-key") == "" {
		return cli.InputError("--share dispute needs --to NAME (or --reader-key HEX), --reason CODE and --bundle FILE (a new file)")
	}
	code, words, err := readinessReason(flag("reason"))
	if err != nil {
		return err
	}
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	dealID := flag("deal")
	s, err := openDealFor(ctx, p, dealID)
	if err != nil {
		return err
	}
	p = s.p
	defer func() { err = errors.Join(err, s.close()) }()
	// As any report of a held deal (writeV1Report): a dispute copy is shared.
	if line := s.sentMismatch(ctx, dealID); line != "" {
		fmt.Fprintln(c.ErrOrStderr(), line+copyIsSilent)
	}
	req := disputeRequest{DealID: dealID, Reader: xdealv1.DisputeReader{Name: flag("to"), Key: strings.ToLower(flag("reader-key"))},
		Reason: code, Out: flag("bundle"), mayCheckpoint: cp == mayCheckpoint}
	req.Tracking, _ = c.Flags().GetBool(includeTrackingFlag)
	side := flag("side")
	if id := flag("confirm"); id != "" {
		made, err := s.confirmDisputeCopy(ctx, req, side, id)
		if err != nil {
			return err
		}
		if err := cli.AtomicFile(made.Out, append(slices.Clone(made.Sealed), '\n'), false); err != nil {
			return err
		}
		if err := s.dropDisputeCopy(dealID); err != nil {
			return err
		}
		return s.sayDisputeCopy(c, disputeSaid{DealID: dealID, Bundle: made.Out}, made, cp, func(w cli.Wording) string {
			return w.Line("say.dispute.written", cli.V{"file": made.Out})
		})
	}
	proposal, err := s.proposeDisputeCopy(ctx, req, side)
	if err != nil {
		return err
	}
	return s.sayDisputeCopy(c, disputeSaid{DealID: dealID, ProposalID: proposal.ID, Rows: proposal.Rows}, proposal, cp, func(w cli.Wording) string {
		return disputeProposalLines(w, proposal, words)
	})
}

// disputeSaid is what a step of the dispute copy says: a proposal's ID and
// rows, or the file written.
type disputeSaid struct {
	DealID, ProposalID, Bundle string
	Rows                       []xdealv1.ReadinessRow
}

// sayDisputeCopy prints a step of the dispute copy with what every report says
// of its book (writeV1Report): whether it is witnessed, and whether this
// command made the checkpoint. The copy is already kept or written here, so
// a lookup that fails is said as unknown, never as a failed step.
func (s *dealSession) sayDisputeCopy(c *cobra.Command, out disputeSaid, copied disputeProposal, cp checkpointing, line func(cli.Wording) string) error {
	witnessed, made := witnessedReadError(nil), cp == checkpointMade
	var report xdealv1.Report
	if json.Unmarshal(copied.Report, &report) == nil {
		if d, err := s.v1DealOf(c.Context(), copied.DealID); err == nil && d != nil {
			witnessed = s.v1BookWitnessed(c.Context(), d, report.DealCheckpoint, nil)
		}
	}
	result := map[string]any{"deal_id": out.DealID, "witnessed": witnessed}
	if out.Bundle == "" {
		result["proposal_id"], result["rows"] = out.ProposalID, out.Rows
	} else {
		result["bundle"], result["share"] = out.Bundle, dealprofile.AudienceDispute
	}
	if made {
		result["checkpoint_made"] = true
	}
	return cli.Output(c, cli.Speak(result, s.p, func(w cli.Wording) cli.Narration {
		say := line(w)
		if witnessed.Status != "verified" {
			say = witnessed.said(made)(w).Say + " " + say
		}
		return cli.Narration{Voice: cli.VoiceReport, Say: say}
	}))
}

// disputeProposalLines is what the person reads before the yes (Sherlock's
// words).
func disputeProposalLines(w cli.Wording, p disputeProposal, reason string) string {
	reader := p.Reader.Name
	switch {
	case reader == "":
		reader = w.Line("report.dispute.reader_by_key", cli.V{"key": p.Reader.Key})
	case p.Reader.Key != "":
		reader = w.Line("report.dispute.reader_with_key", cli.V{"name": reader, "key": p.Reader.Key})
	}
	records := []string{w.Line("report.dispute.record.agreement", nil)}
	if p.Book.Offer != nil {
		records = append(records, w.Line("report.dispute.record.offer", nil))
	}
	var others []string
	for _, pair := range p.Book.ReliedOn {
		r, err := xdealv1.VerifyBook(pair)
		if err != nil {
			continue
		}
		// A kind with no plain name is not named by its code.
		kind := "other"
		switch r.Record.Block.RecordType {
		case xdealv1.TypePerform:
			kind = "perform"
		case xdealv1.TypeSettle:
			kind = "settle"
		case xdealv1.TypeStatement:
			kind = "statement"
		}
		others = append(others, w.Line("report.dispute.record."+kind, nil))
	}
	slices.Sort(others)
	records = append(records, others...)
	var points []string
	for _, row := range p.Rows {
		state := row.Verdict
		if state == readiness.Met && !row.Disclosed {
			state = "met_no_record"
		}
		points = append(points, w.Line("report.dispute.point", cli.V{"point": p.Statements[row.ID], "state": w.Line("report.dispute.state."+state, cli.V{"reader": reader})}))
	}
	tied := ""
	if p.Reader.Key == "" {
		tied = " " + w.Line("say.dispute.name_only", cli.V{"reader": reader})
	}
	shop := p.OtherSide
	if shop == "" {
		shop = w.Line("report.dispute.other_side_buyer", nil)
	}
	return w.Line("say.dispute.propose", cli.V{"shop": shop, "reader": reader, "reason": reason, "edition": p.Edition,
		"records": strings.Join(records, ", "), "points": strings.Join(points, "; "), "tied": tied, "file": p.Out})
}
