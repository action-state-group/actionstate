// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// Countersigning an x-deal-v1 deal (evidencebook#865). A countersigner is
// shown the withheld form of the deal book's bundle (`deal report --bundle
// FILE --withheld`): the book's Capsules up to the report's checkpoint, with
// the checkpoint and the proofs that tie them, the producer key, and no
// payload, disclosure or other extension. capsule-cli's `countersign request`
// submits only such a bundle. `deal countersign` then checks the bundle is
// this deal's (its log is the deal's own book, its checkpoint one that book
// holds, its root a record of it) and keeps every countersignature that
// verifies with it, as for an x-deal-v0 deal (storeCountersigned); `deal
// report` states the stored ones (v1StoredCountersign).

// withheldBundleMembers are the members the withheld form keeps: the
// Evidence Bundle v2 core a reader verifies.
var withheldBundleMembers = []string{"bundle_version", "bundle_kind", "root", "records", "checkpoint", "completeness", "completeness_certificate", "verification"}

// withheldCapsuleMembers are the only top-level members a record Capsule in
// the withheld form may carry, as Book.seal writes a deal-book record's
// Capsule: what a countersigner sees of each record. withheldForm refuses a
// bundle whose Capsules carry any other (an inline record header, or an
// entry's members as extensions), so the docs' list stays the exact set.
// settlement is a settle record's payment leg (deal/payer.go, deal/settle.go):
// it is inside the Capsule's identity and signature, so the form cannot seal
// it, and the countersigner sees it (evidencebook#998). evidence_time_marker
// is the time marker (evidencebook#1335, timemarker.go): "rule":1, plus
// placement, placed_records or reproduction where the header states one. A
// record the book's sealer did not mark (sealed before the marker existed, or
// by the caller) has none, and its absence says nothing about the record's time,
// so the form requires no presence, only that a member present is listed. It is inside the identity and
// signature too, so the form cannot drop it, and it shows no header content.
var withheldCapsuleMembers = []string{
	"action_id", "action_type", "assurance", "canonicalization_id", "capsule_id", "developer",
	"evidence_time_marker", "format_version", "key_id", "model_attestation", "operator",
	"references", "settlement", "signature", "spec_version", "timestamp",
}

// withheldLegs are the settlement legs a deal book's settle record carries:
// the holder's own observation of a payment, as payer or payee.
var withheldLegs = []string{"payer_observed", "payee_observed"}

// producerKeyExtension is agent-action-capsule's extension that declares a
// bundle's producer key. The withheld form keeps it: capsule-cli counts a
// countersignature by that key as the producer's own (not independent).
const producerKeyExtension = "producer-key/v1"

// v1WithheldBundle is the deal book's bundle at checkpoint at in its
// withheld form: built as the report bundle's book is, declaring the
// profile's signing key as its producer key, then reduced to
// withheldBundleMembers and the producer-key/v1 extension. No payload,
// disclosure, report or other side's record is in it. Its completeness
// states payloads_mode selected, as capsule-cli's digests-only bundle does
// (the draft has no "none" mode; cli/bundle.go), and it is checked as a
// reader checks it before it is returned.
func (s *dealSession) v1WithheldBundle(ctx context.Context, p cli.Profile, logID string, at dealprofile.Checkpoint) ([]byte, error) {
	key, err := cli.PrivateKey(p.Signing)
	if err != nil || key == nil {
		return nil, cli.InputError("--withheld declares your profile's signing key as the bundle's producer key, so a countersignature by it is shown as your own, and this profile has none")
	}
	raw, err := s.v1BookBundle(ctx, logID, at, nil, key.Public().(ed25519.PublicKey))
	if err != nil {
		return nil, err
	}
	return withheldForm(raw, s.coseKeys...)
}

// checkWithheldMember checks that b, a decoded Evidence Bundle, is in the
// withheld form and holds nothing else: its members are withheldBundleMembers
// and extensions, its only extension producer-key/v1, its checkpoint carries
// no witness receipt (no v1 copy carries witness evidence, deal_v1_witnessed.go),
// its completeness states payloads_mode selected, and each record Capsule
// carries only withheldCapsuleMembers, a model_attestation holding only the
// header's digest, and a settlement only as a payer or payee leg. The
// producer runs it on what it writes (withheldForm) and the History check on
// each x-deal-v1 member it reads (deal_verify_history.go), so a member sealed
// by other means cannot show an effect, a witness or any other member
// (docs/design/2568-v1-history.md section 3.2).
func checkWithheldMember(b map[string]interface{}) error {
	for member := range b {
		if member != "extensions" && !slices.Contains(withheldBundleMembers, member) {
			return fmt.Errorf("the bundle carries %q, which the withheld form does not show", member)
		}
	}
	for _, member := range withheldBundleMembers {
		if _, ok := b[member]; !ok {
			return fmt.Errorf("the bundle lacks %q, which the withheld form shows", member)
		}
	}
	exts, _ := b["extensions"].(map[string]interface{})
	if _, ok := exts[producerKeyExtension]; !ok || len(exts) != 1 {
		return errors.New("the bundle's extensions are not its producer key alone, which the withheld form requires")
	}
	cp, _ := b["checkpoint"].(map[string]interface{})
	if _, ok := cp["witnesses"]; ok {
		return errors.New("the bundle's checkpoint carries witness receipts, which the withheld form does not show")
	}
	completeness, _ := b["completeness"].(map[string]interface{})
	if mode, _ := completeness["payloads_mode"].(string); mode != string(evidencebook.PayloadsSelected) {
		return errors.New("the bundle's completeness does not state payloads_mode selected, which the withheld form requires")
	}
	records, _ := b["records"].([]interface{})
	for _, r := range records {
		capsule, _ := r.(map[string]interface{})
		for member := range capsule {
			if !slices.Contains(withheldCapsuleMembers, member) {
				return fmt.Errorf("a record Capsule carries %q, which the withheld form does not show", member)
			}
		}
		// settlement, where present, is a payment leg the holder observed,
		// not some other value under that name.
		if raw, ok := capsule["settlement"]; ok {
			leg, _ := raw.(map[string]interface{})
			name, _ := leg["leg"].(string)
			if !slices.Contains(withheldLegs, name) {
				return errors.New("a record Capsule carries a settlement member that is not a payer or payee leg, which the withheld form does not show")
			}
		}
		// model_attestation holds only the header's digest.
		ma, _ := capsule["model_attestation"].(map[string]interface{})
		ca, _ := ma["compute_attestation"].(map[string]interface{})
		if _, ok := ca["agent_input_digest"]; !ok || len(ma) != 1 || len(ca) != 1 {
			return errors.New("a record Capsule carries a model_attestation other than the header's digest, which the withheld form does not show")
		}
	}
	return nil
}

// withheldForm reduces a verified Evidence Bundle to withheldBundleMembers
// and its producer-key/v1 extension, states payloads_mode selected, and
// checks the result as a reader checks it.
func withheldForm(raw []byte, keys ...cosekey.Key) ([]byte, error) {
	full, err := cli.DecodeBundleJSON(raw)
	if err != nil {
		return nil, err
	}
	withheld := make(map[string]interface{}, len(withheldBundleMembers)+1)
	for _, m := range withheldBundleMembers {
		if v, ok := full[m]; ok {
			withheld[m] = v
		}
	}
	exts, _ := full["extensions"].(map[string]interface{})
	pk, ok := exts[producerKeyExtension]
	if !ok {
		return nil, errors.New("the deal book's bundle does not declare its producer key")
	}
	withheld["extensions"] = map[string]interface{}{producerKeyExtension: pk}
	completeness, _ := withheld["completeness"].(map[string]interface{})
	if completeness == nil {
		return nil, errors.New("the deal book's bundle carries no completeness member")
	}
	completeness["payloads_mode"] = string(evidencebook.PayloadsSelected)
	if err := checkWithheldMember(withheld); err != nil {
		return nil, fmt.Errorf("%w: refusing to write it", err)
	}
	out, err := json.Marshal(withheld)
	if err != nil {
		return nil, err
	}
	decoded, err := cli.DecodeBundleJSON(out)
	if err != nil {
		return nil, err
	}
	if err := verifyProducedWith(decoded, true, keys); err != nil {
		return nil, err
	}
	return out, nil
}

// writeV1Withheld is `deal report --bundle FILE --withheld`: the withheld
// bundle at the report's checkpoint, which leaves this device for a
// countersigner, so it passes the share gate as a copy for another party
// does before it is written. It seals no report: the file carries none.
func (s *dealSession) writeV1Withheld(c *cobra.Command, dealID string, d *v1Deal, snap xdealv1.ReportSnapshot, out string, result map[string]any) error {
	ctx := c.Context()
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	file, err := s.v1WithheldBundle(ctx, p, d.OwnLogID, snap.Report.DealCheckpoint)
	if err != nil {
		return err
	}
	own, err := s.orderChecksOf(ctx, dealID)
	if err != nil {
		return err
	}
	if own != nil {
		w, _ := cli.ActiveWording(p)
		if file, err = withOrderChecksWithheld(file, w.Line("report.order_checks_withheld", nil)); err != nil {
			return err
		}
	}
	file = append(file, '\n')
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return err
	}
	if err := v1GateScrubbed(file, events, dealprofile.AudienceCounterparty, v1OwnIDs(dealID, snap.Book)...); err != nil {
		return err
	}
	if err := writeNewFile(out, file); err != nil {
		return err
	}
	result["bundle"], result["file"], result["withheld"] = out, out, true
	return cli.Output(c, result)
}

// v1BundleCheck reads a bundle's bytes as this deal's: it verifies, its log
// is the deal's own book, its checkpoint is one that book holds (the same
// root, signed by the same key), and its root is a record of the book under
// that checkpoint. It returns the bundle and the root's place in the book
// (step 1 to the book's size). The bundle may be the withheld form or the
// full report bundle: a countersignature covers whichever was signed.
func (s *dealSession) v1BundleCheck(ctx context.Context, raw []byte, d *v1Deal, notThis func(why string) error) (map[string]interface{}, int, error) {
	b, err := cli.DecodeBundleJSON(raw)
	if err != nil {
		return nil, 0, notThis("it is not an Evidence Bundle")
	}
	if err = s.verifyProducedBundle(b, true); err != nil {
		return nil, 0, notThis("it does not verify")
	}
	cert, _ := b["completeness_certificate"].(map[string]interface{})
	if fmt.Sprint(cert["log_id"]) != d.OwnLogID {
		return nil, 0, notThis("its log is not this deal's book")
	}
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return nil, 0, err
	}
	cp, _ := b["checkpoint"].(map[string]interface{})
	statement, err := base64.RawURLEncoding.DecodeString(fmt.Sprint(cp["cose"]))
	if err != nil || len(statement) == 0 {
		return nil, 0, notThis("its checkpoint is unreadable")
	}
	cps, err := book.Checkpoints(ctx)
	if err != nil {
		return nil, 0, err
	}
	// The bundle's checkpoint is one the book holds when it is the same
	// signed statement; VerifyProducedBundle tied the bundle's records to it.
	var anchor *evidencebook.Checkpoint
	for i := range cps {
		if cps[i].LogID == d.OwnLogID && bytes.Equal(cps[i].Statement, statement) {
			anchor = &cps[i]
		}
	}
	if anchor == nil {
		return nil, 0, notThis("its checkpoint is not one this deal's book holds")
	}
	records, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: anchor.Entries})
	if err != nil {
		return nil, 0, err
	}
	// The root's place in the book. A bundle that verifies under a
	// checkpoint the book holds has its root among the book's records, so
	// the refusal below is a guard, not a reachable answer.
	root := fmt.Sprint(b["root"])
	for _, r := range records {
		if r.RecordID == root {
			return b, int(r.Seq), nil
		}
	}
	return nil, 0, notThis("its root is not a record of this deal's book")
}

// v1BookSize is how many records the deal's own book holds now.
func (s *dealSession) v1BookSize(ctx context.Context, d *v1Deal) (int, error) {
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return 0, err
	}
	records, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1})
	if err != nil {
		return 0, err
	}
	return len(records), nil
}

// v1StoredCountersign is the countersign stamp of an x-deal-v1 deal from its
// stored countersignatures (storedCountersignOf): countersigned only when one
// resolves against the profile's countersigner directory, in part when the
// book has records after that bundle's root.
func (s *dealSession) v1StoredCountersign(ctx context.Context, d *v1Deal) (dealGradeCountersign, error) {
	total, err := s.v1BookSize(ctx, d)
	if err != nil {
		return dealGradeCountersign{}, err
	}
	out, err := s.storedCountersignOf(ctx, d.DealID, total, func(raw []byte) (map[string]interface{}, int, error) {
		return s.v1BundleCheck(ctx, raw, d, func(why string) error {
			return fmt.Errorf("%w: a stored countersigned bundle is not this deal's: %s", cli.ErrConflict, why)
		})
	})
	if err == nil && out.Rung != "" {
		out.Covers = fmt.Sprintf("The countersignature covers your deal book through record %d of %d, as the records' digests: not this report, and not the other side's records.", out.ThroughStep, out.Steps)
	}
	return out, err
}

// runV1Countersign is `deal countersign` on an x-deal-v1 deal.
func runV1Countersign(c *cobra.Command, bundlePath, entryPath, directory string) (err error) {
	dealID, _ := c.Flags().GetString("deal")
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	s, err := openDealSession(ctx, p)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return err
	}
	if d == nil {
		return cli.InputError("unknown deal: " + dealID)
	}
	if directory == "" {
		directory = profileCountersignDirectory(s.p)
	}
	if directory == "" {
		return errNoCountersignDirectory
	}
	raw, err := cli.ReadInput(bundlePath)
	if err != nil {
		return err
	}
	b, _, err := s.v1BundleCheck(ctx, raw, d, func(why string) error {
		return cli.InputError("--bundle " + bundlePath + " is not this deal's bundle: " + why + " (write one with `deal report --deal " + dealID + " --bundle FILE --withheld`)")
	})
	if err != nil {
		return err
	}
	return s.countersignBundle(c, dealID, b, bundlePath, entryPath, directory)
}
