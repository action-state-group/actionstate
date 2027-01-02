// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/veraison/go-cose"
)

// The deal formats' reader (evidencebook#735). capsule-cli#609 removed the
// core's deal-format checks, and the core reads only neutral formats; the
// plugin reads its own through the core's seam (cli.ExtensionReader), with
// the code rc47's core ran (deal_verify_*.go, copied and credited):
//
//   - Witnesses: the cadence chain (parent-log-witness/v1) and its receipts.
//     rc47 let that claim replace the bundle's direct witness claim; the seam
//     reports it beside the core's (reader_witnesses), so a failing direct
//     receipt stays visible. That is the one difference from rc47, by the
//     seam's design (a reader adds and never weakens).
//   - Read: the deal section (x-deal-v0 or x-deal-v1, once, the first kind
//     listed), with a v0 standalone report's as_of; a sale's threads
//     (x-deal-sale/v0); a History selection (x-history-selection/v0). Nested
//     bundles go back through cli.AssessBundle with this reader.
//   - Finish: a copy that discloses a sealed report but lost its deal section
//     (the stripped copy).
//
// The core calls a reader only inside the plugin's own verbs and gates (it
// passes none itself), so every check of a deal copy goes through
// dealBundleVerdict, nestedBundleVerdict, dealCopyPageGate,
// dealDisclosureRecord, CheckDealStandaloneReport or the `verify` verb
// (all of which assess the copy with a dealReader).

// dealReaderName is the reader's name, reported as read_by.
const dealReaderName = "capsulectl-deal"

// dealReader is one bundle's reader: the core builds one per bundle and per
// composed member, so its state is that bundle's.
type dealReader struct {
	// twice is a key the file read gives twice, nil when none.
	twice *string
	// cardSay takes what say adds about a History card's block, when set.
	cardSay *string
	// keys are the verifier's own ML-DSA keys, for nested bundles.
	keys []cosekey.Key
	// anchored and cadence are the Witnesses result: the cadence claim is the
	// witness claim a v0 standalone report's as_of reads, as in rc47.
	anchored       bool
	registeredOnly bool
	cadence        aacbundle.ClaimResult
	dealSeen       bool
	// proof is verify's --stamp-proof, for an x-deal-v1 copy's witnessed
	// member (deal_v1_witnessed.go); nil when none was given.
	proof *entryProof
	// v0Chain is verify's --stamp-proof for an x-deal-v0 copy: the holder's
	// cadence chain for its checkpoint (deal_v0_witnessed.go); nil when none
	// was given.
	v0Chain *v0ChainProof
	// witnessRows is verify's --witness-directory as decoded, for the row the
	// witnessed member names (deal_witnessed_row.go); nil without one.
	witnessRows witnessRows
	// countersign is verify's --countersign-directory and --producer-key,
	// for an x-deal-v0 copy's countersign member
	// (deal_v0_countersign_report.go); nil when no directory was given.
	countersign *countersignInput
	// tells has each entry say what its check read (checked_parts,
	// unchecked_parts). `deal verify` sets it when `verify --bundle` handed it
	// the file, which reads them; anyone else, a page among them, gets the
	// report without them.
	tells bool
}

// handedByCoreEnv is set by `capsulectl verify --bundle` for the plugin it
// hands a file to (actionstate#4118).
const handedByCoreEnv = "CAPSULECTL_VERIFY_FORWARDED"

// countersignInput is what the countersign member is computed with.
type countersignInput struct {
	ctx          context.Context
	directory    string
	producerKeys []ed25519.PublicKey
}

// newDealReader is the factory the plugin passes the core.
func newDealReader() cli.ExtensionReader { return &dealReader{} }

// dealReaderWith is newDealReader for a verifier that holds ML-DSA keys: the
// bundles nested in the one it reads are verified with them too.
func dealReaderWith(keys []cosekey.Key) cli.ExtensionReaderFactory {
	return func() cli.ExtensionReader { return &dealReader{keys: keys} }
}

func (r *dealReader) Name() string { return dealReaderName }

func (r *dealReader) Witnesses(ctx *cli.ExtensionContext) (aacbundle.ClaimResult, []map[string]any, bool) {
	claim, receipts, anchored := cadenceClaim(ctx.Value, ctx.Statement, ctx.Directory)
	// anchored and cadence stay the cadence chain's: a v0 report's as_of never
	// reads a card's anchor witness.
	r.anchored, r.cadence = anchored, claim
	// Beside the verdict, which it does not change: whether the chain's
	// receipts assert continuity (#2894).
	r.registeredOnly = anchored && claim.Status == witness.StatusPass && ctx.Directory != nil &&
		!chainAssertsContinuity(CadenceChainOf(ctx.Value), *ctx.Directory)
	// A History card's anchor receipt (evidencebook#891). Beside a cadence
	// chain or a deal section it fails, and that failure is the claim.
	if card, cardReceipts, present := cardAnchorWitnessClaim(ctx.Value, ctx.Result, ctx.SignatureStates, ctx.Statement, ctx.Directory); present {
		return card, cardReceipts, true
	}
	return claim, receipts, anchored
}

// Read is the plugin's entry for one extension, saying what else of the bundle
// its check read (checked_parts, actionstate#4118), so that `verify --bundle`
// can tell a part that was checked from one no one looked at.
func (r *dealReader) Read(ctx *cli.ExtensionContext, kind string) (map[string]any, []aacbundle.ClaimResult, bool) { //nolint:antislop // the signature cli.ExtensionReader requires
	entry, claims, ok := r.read(ctx, kind)
	if ok && r.tells {
		entry[checkedPartsMember] = r.checkedParts(ctx.Value, entry)
		if kind == DealSaleExtension || kind == HistorySelectionExtension {
			entry[uncheckedPartsMember] = nestedUnchecked(ctx.Value, kind, ctx.Directory, r.keys...)
		}
	}
	return entry, claims, ok
}

// checkedParts are the kinds of other parts of the bundle a passing entry's
// check verified against something signed; empty for none.
func (r *dealReader) checkedParts(value map[string]interface{}, entry map[string]any) []string { //nolint:antislop // the decoded bundle and the entry as the reader returns it
	parts := []string{}
	if entry["status"] != "pass" {
		return parts
	}
	switch entry["kind"] {
	case DealProfile, DealProfileV1:
		if entry["counterparty_half"] != nil {
			parts = append(parts, xdealv1.CounterpartyHalfExtension)
		}
	case DealSaleExtension:
		// The sale's threads in the deal section are matched with its records.
		parts = append(parts, DealProfile)
	default:
		return parts
	}
	// A seller's mark is an empty object: it holds nothing to verify.
	exts, _ := value["extensions"].(map[string]interface{})
	if mark, ok := exts[dealSellerExtension].(map[string]interface{}); ok && len(mark) == 0 {
		parts = append(parts, dealSellerExtension)
	}
	// A cadence chain not yet witnessed asserts nothing to verify. A witnessed
	// one has its structure verified against the deal checkpoint unless its
	// claim failed or had no checkpoint; receipts no directory checks stay the
	// witness claim's to say, as for the core's own witness.
	if kind := cadenceChainKind(value); kind != "" && r.cadenceAccountedFor(CadenceChainOf(value)) {
		parts = append(parts, kind)
	}
	return parts
}

// cadenceAccountedFor says whether a cadence chain leaves nothing unverified:
// one of the states written before a witness holds anything, carrying only the
// members written for that state, or a witnessed chain whose structure was
// verified. Any other state, "unverified" (a check that failed) among them, or
// none, does not.
func (r *dealReader) cadenceAccountedFor(chain map[string]interface{}) bool { //nolint:antislop // the chain as the bundle carries it
	if chain["state"] == "witnessed" {
		return r.cadence.Status == witness.StatusPass ||
			r.cadence.Status == "withheld" && !slices.Contains(r.cadence.Findings, "checkpoint_unverified")
	}
	return onlyUnwitnessed(chain)
}

// onlyUnwitnessed says whether chain is a state that claims no witnessing and
// holds nothing but its members, each of the type written there.
func onlyUnwitnessed(chain map[string]interface{}) bool { //nolint:antislop // the chain as the bundle carries it
	var texts []string
	var number string
	switch chain["state"] {
	case "not_configured", "not_carried":
	case "scheduled":
		texts = []string{"cadence", "due"}
	case "pending":
		texts, number = []string{"cadence", "reason", "text"}, "tick"
	default:
		return false
	}
	for member, value := range chain {
		switch {
		case member == "state":
		case number != "" && member == number:
			if _, ok := value.(json.Number); !ok {
				return false
			}
		case slices.Contains(texts, member):
			if _, ok := value.(string); !ok {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (r *dealReader) read(ctx *cli.ExtensionContext, kind string) (map[string]any, []aacbundle.ClaimResult, bool) { //nolint:antislop // the signature cli.ExtensionReader requires
	switch kind {
	case evidencebook.ExtensionPayloads:
		entry, claims := payloadsEntry(ctx.Value)
		return entry, claims, true
	case DealProfile, DealProfileV1:
		// One verdict for the deal section: with both extensions the first
		// names it and the other stays the core's uninterpreted entry, so the
		// failing claim is not counted twice.
		if r.dealSeen {
			return nil, nil, false
		}
		r.dealSeen = true
		entry := DealReportEntry(ctx.Value, ctx.Result)
		if kind == DealProfileV1 && entry["status"] == "pass" && reportSaysNoRules(ctx.Value) {
			entry["selling_rules"], entry["selling_rules_note"] = noRulesRun, noRulesSaid
		}
		// The witness time of the copy's own book, from a proof beside it:
		// reported only, never a claim, so the verdict is unchanged.
		if r.proof != nil && kind == DealProfileV1 && entry["report"] == "standalone" {
			entry["witnessed"] = v1Witnessed(ctx.Value, r.proof, ctx.Directory, r.witnessRows)
		}
		// The witness time of an x-deal-v0 copy's own book, from the chain
		// beside it, in any report form: reported only, never a claim.
		if r.v0Chain != nil && kind == DealProfile {
			entry["witnessed"] = v0Witnessed(ctx.Value, r.v0Chain, ctx.Statement, ctx.Directory, r.witnessRows)
		}
		// capsulectl's check of an x-deal-v0 copy's countersignatures:
		// reported only, never a claim.
		if in := r.countersign; in != nil && kind == DealProfile {
			if member := v0CountersignMember(in.ctx, ctx.Value, in.directory, in.producerKeys); member != nil {
				entry["countersign"] = member
			}
		}
		// A v1 report words its own as_of: its time is the holder's
		// computation time, not the checkpoint's.
		if entry["report"] == "standalone" && kind == DealProfile {
			witnesses := ctx.Witnesses
			if r.anchored {
				witnesses = r.cadence
			}
			entry["as_of"] = dealReportAsOf(ctx.Value, witnesses, r.anchored, r.registeredOnly)
		}
		var claims []aacbundle.ClaimResult
		if findings, ok := entry["findings"].([]string); ok && entry["status"] == "incomplete" {
			// A report this version cannot check is not shown: INCOMPLETE.
			claims = append(claims, aacbundle.ClaimResult{Status: "not_shown", Findings: findings})
		} else if ok && (entry["status"] == "fail" || entry["status"] == "pass") {
			// A pass that names an unchecked finding keeps the verdict from
			// reading VALID (INCOMPLETE).
			claims = append(claims, aacbundle.ClaimResult{Status: entry["status"].(string), Findings: findings})
		}
		return entry, claims, true
	case DealReportExtension:
		// The deal section reads this report, so the kind says how that went
		// (#4131). Its claim is the deal entry's; none here, or it would count
		// twice. What "pass" says of it is in standaloneReportHelp.
		entry := DealReportEntry(ctx.Value, ctx.Result)
		switch entry["status"] {
		case "pass", "fail":
			return map[string]any{"kind": kind, "status": entry["status"], "report": "standalone"}, nil, true
		case "incomplete":
			// Read, and not by another tool either (actionstate#4629).
			return map[string]any{"kind": kind, "status": "incomplete", "report": "standalone", "note": entry["note"]}, nil, true
		}
	case xdealv1.CounterpartyHalfExtension:
		// The deal section's check verified it, so it is no part for another
		// tool (actionstate#4638, #4629). In a copy that failed it has no entry.
		entry := DealReportEntry(ctx.Value, ctx.Result)
		if half, _ := entry["counterparty_half"].(map[string]any); entry["status"] != "fail" && half["status"] == "verified" {
			return map[string]any{"kind": kind, "status": "pass"}, nil, true
		}
	case DealSaleExtension:
		entry, claim := saleBundleEntry(ctx.Value, ctx.Result, ctx.Directory, r.keys...)
		return entry, []aacbundle.ClaimResult{claim}, true
	case shExtension:
		entry, claims, say := cardBlockEntry(ctx.Value, ctx.Result, ctx.Statement)
		if r.cardSay != nil {
			*r.cardSay = say
		}
		return entry, claims, true
	case HistorySelectionExtension:
		entry, claim := historyEntry(ctx.Value, ctx.Result, ctx.SignatureStates, ctx.Directory, r.keys...)
		return entry, []aacbundle.ClaimResult{claim}, true
	}
	return nil, nil, false
}

func (r *dealReader) Finish(ctx *cli.ExtensionContext) (entries []map[string]any, claims []aacbundle.ClaimResult) {
	if r.twice != nil {
		entry, claim := listedTwiceEntry(*r.twice)
		entries, claims = []map[string]any{entry}, []aacbundle.ClaimResult{claim}
	}
	// A deal bundle that discloses a sealed report but carries no deal
	// section at all had it removed. A copy whose report is standalone and
	// that has lost both sections is its steps only: it shows no report text,
	// and nothing here can tell it from a book's own bundle, so it is judged
	// as one (a stated limit).
	if r.tells {
		for _, entry := range entries {
			entry[checkedPartsMember] = []string{}
		}
	}
	if r.dealSeen {
		return entries, claims
	}
	if entry := DealReportEntry(ctx.Value, ctx.Result); entry["status"] == "fail" {
		if r.tells {
			entry[checkedPartsMember] = []string{}
		}
		entries, claims = append(entries, entry), append(claims, aacbundle.ClaimResult{Status: "fail", Findings: entry["findings"].([]string)})
	}
	return entries, claims
}

// dealBundleVerdict is rc47's cli.BundleVerdict for a deal copy: the verdict
// and report with the plugin's reader. A reader bug reads INVALID.
func dealBundleVerdict(value map[string]interface{}, keys ...cosekey.Key) (string, map[string]any) {
	return nestedBundleVerdict(value, nil, keys...)
}

// dealCopyPageGate is rc47's cli.PageGate for a deal page: the core's gate with
// the plugin's reader.
func dealCopyPageGate(value map[string]interface{}) error {
	return cli.PageGateWith(value, newDealReader)
}

// hasMLDSARecord reports whether a record of the bundle names an ML-DSA
// signature.
func hasMLDSARecord(value map[string]interface{}) bool {
	records, _ := value["records"].([]interface{})
	for _, raw := range records {
		record, _ := raw.(map[string]interface{})
		sig, _ := record["signature"].(string)
		data, err := hex.DecodeString(sig)
		if err != nil || len(data) == 0 {
			continue
		}
		var message cose.Sign1Message
		if message.UnmarshalCBOR(data) != nil {
			continue
		}
		if alg, err := message.Headers.Protected.Algorithm(); err == nil && alg != cose.AlgorithmEdDSA {
			return true
		}
	}
	return false
}

// cardAnchorVerifyHelp is what verify adds to its help for a History card.
const cardAnchorVerifyHelp = "On a History card bundle (deal standard-history card), reader_witnesses with receipts via card_anchor is the check of the card's anchor witness receipt (x-standard-history-anchor-witness/v0) against the card's signed anchor, under --witness-directory; the witnesses row beside it is about the card's own log, which no witness sees."

// errSentFileInvalid is the class of a sent file that does not verify: exit 1,
// the verdict, as verify --bundle gives, not exit 2, which is for input that
// cannot be read.
var errSentFileInvalid = errors.New("sent file verification failed")

// standaloneReportHelp is what verify adds to its help for a copy's report.
const standaloneReportHelp = "A deal copy's report reads \"report\": \"standalone\": the party signed it, but it is not fixed in the deal's log, so the same key could sign a different report for the same deal. \"pass\" says this report is whole and theirs, not that it is the only one."

// sentVerifyHelp is what verify adds to its help for a sent record.
const sentVerifyHelp = "With --capsule, verify also reads the file that `deal offer`, `deal offer decline` or `deal offer cancel` writes, and checks it offline, as `deal receive` does before keeping it: the signature, and that the record in the file is the one that was signed. With no input on a deal profile, verify says what to run: a deal profile keeps a separate log for each deal, so there is nothing to check as a whole."

// WithDealVerify makes the tree's `verify --bundle` the plugin's reader verb
// (evidencebook#735): `capsulectl deal verify --bundle FILE
// [--witness-directory FILE]` reaches the plugin's tree, where it is the
// core's verify with the deal reader (cli.VerifyBundleFileWith), so a deal
// copy's report, cadence chain, sale threads and History are read as rc47's
// core read them. Every other use of verify (--capsule, --history, the store,
// and any input error) is the core's own. It returns root.
func WithDealVerify(root *cobra.Command) *cobra.Command {
	for _, c := range root.Commands() {
		if c.Name() != "verify" || c.RunE == nil {
			continue
		}
		core := c.RunE
		c.Long = strings.TrimSpace(c.Long + "\n\n" + cardAnchorVerifyHelp + "\n\n" + standaloneReportHelp + "\n\n" + sentVerifyHelp)
		c.Example = strings.TrimRight(c.Example, "\n") + "\n  capsulectl deal verify --capsule offer.sent.json"
		c.Flags().String(countersignDirectoryFlag, "", "With --bundle on an x-deal-v0 copy that carries countersignatures: the countersigner directory (HTTPS URL or file) that resolves who countersigned; the copy's x-deal-v0 entry reports countersign (each countersignature's state, as capsulectl countersign verify reports it), which never changes the verdict")
		c.Flags().StringArray(producerKeyFlag, nil, "With --"+countersignDirectoryFlag+": a key of the copy's producer, as 64 lowercase hex characters (repeat for each); a countersignature by it is reported not independent")
		c.Flags().String(stampProofFlag, "", "With --bundle on your own copy: the proof file deal checkpoint proof wrote for it; the copy's x-deal-v1 or x-deal-v0 entry reports witnessed (verified, failed, or withheld when no --witness-directory is given), which never changes the verdict")
		c.RunE = func(c *cobra.Command, args []string) error {
			bundle, _ := c.Flags().GetString("bundle")
			// With a second input the core says to give one; that comes first.
			if !otherVerifyInput(c) {
				if err := missingBundle(bundle); err != nil {
					return err
				}
			}
			proofPath, _ := c.Flags().GetString(stampProofFlag)
			csDir, _ := c.Flags().GetString(countersignDirectoryFlag)
			producerKeys, _ := c.Flags().GetStringArray(producerKeyFlag)
			if bundle == "" || otherVerifyInput(c) {
				switch {
				case proofPath != "":
					return cli.InputError("--" + stampProofFlag + " goes with --bundle")
				case csDir != "" || len(producerKeys) > 0:
					return cli.InputError("--" + countersignDirectoryFlag + " and --" + producerKeyFlag + " go with --bundle")
				}
				if bundle == "" {
					if handled, err := dealVerifyOwnInput(c); handled {
						return err
					}
				}
				return core(c, args)
			}
			if len(producerKeys) > 0 && csDir == "" {
				return cli.InputError("--" + producerKeyFlag + " goes with --" + countersignDirectoryFlag)
			}
			var proof *entryProof
			var v0Chain *v0ChainProof
			var rows witnessRows
			if proofPath != "" {
				var err error
				if proof, v0Chain, err = readVerifyProof(proofPath); err != nil {
					return err
				}
				var cleanup func()
				if rows, cleanup, err = snapshotWitnessDirectory(c); err != nil {
					return err
				}
				defer cleanup()
			}
			var cs *countersignInput
			if csDir != "" {
				keys, err := cli.ParseKeys(producerKeys)
				if err != nil {
					return cli.InputError("--" + producerKeyFlag + ": " + err.Error())
				}
				ctx := c.Context()
				if ctx == nil {
					ctx = context.Background()
				}
				cs = &countersignInput{ctx: ctx, directory: csDir, producerKeys: keys}
			}
			keys, err := verifyCOSEKeys(c)
			if err != nil {
				return err
			}
			var twice *string
			if key, found := listedTwice(bundle); found {
				twice = &key
			}
			var cardSay string
			reader := func() cli.ExtensionReader {
				return &dealReader{proof: proof, v0Chain: v0Chain, witnessRows: rows, countersign: cs, keys: keys, twice: twice, cardSay: &cardSay, tells: os.Getenv(handedByCoreEnv) != ""}
			}
			// The core's sentence for the outcome, as `verify --bundle` ends with.
			// This RunE replaces the core's, so its narration is added here.
			said := cli.NarrateByOutcome(&cobra.Command{RunE: func(c *cobra.Command, _ []string) error {
				return cli.VerifyBundleFileWith(c, bundle, reader)
			}}, func(c *cobra.Command, result map[string]any, err error) cli.Narration { //nolint:antislop // the signature cli.NarrateByOutcome takes
				return narrateCard(c, result, err, cardSay)
			})
			return said.RunE(c, args)
		}
	}
	return root
}

// narrateCard is dealVerifyNarration with a History card's sentence: the core
// would call a block checked in part unread as a whole, so that sentence
// names what was left instead.
func narrateCard(c *cobra.Command, result map[string]any, err error, cardSay string) cli.Narration { //nolint:antislop // the signature cli.NarrateByOutcome takes
	if cardSay != "" {
		entries, _ := result["extensions"].([]any)
		result = maps.Clone(result)
		result["extensions"] = slices.DeleteFunc(slices.Clone(entries), func(raw any) bool {
			e, _ := raw.(map[string]any)
			return e["kind"] == shExtension
		})
	}
	n := dealVerifyNarration(c, result, err)
	if cardSay != "" && err == nil && n.Say != "" {
		n.Say += " " + cardSay
	}
	return n
}

// dealVerifyNarration is the core's verify sentence, with what a changed file
// needs said after it.
func dealVerifyNarration(c *cobra.Command, result map[string]any, err error) cli.Narration { //nolint:antislop // the signature cli.NarrateByOutcome takes
	n := cli.VerifyNarration(c, result, err)
	entries, _ := result["extensions"].([]any)
	if n.Say != "" {
		for _, note := range unknownReportNotes(result) {
			n.Say += " " + note
		}
	}
	if n.Say != "" && slices.ContainsFunc(entries, func(raw any) bool {
		e, _ := raw.(map[string]any)
		return e["selling_rules"] == noRulesRun
	}) {
		n.Say += " " + noRulesSaid
	}
	// A newcomer reads say or reason, not the findings (#4130).
	if err != nil && result["verdict"] == "INVALID" {
		const warn = " Do not rely on this file."
		// The core leaves a line its pinned pack cannot fill out; the warning is still said.
		n.Say = strings.TrimSpace(n.Say + warn)
		if n.Reason != "" {
			n.Reason += warn
		}
	}
	return n
}

// unknownReportNotes is what the deal entries of a verify report say of a
// deal's report this version can't check, each once: the file's own first, then
// those of the members of a composed bundle, said of a member.
func unknownReportNotes(result map[string]any) []string { //nolint:antislop // the report as cli.NarrateByOutcome hands it over
	var notes []string
	var walk func(entries []any, of string)
	walk = func(entries []any, of string) {
		for _, raw := range entries {
			entry, _ := raw.(map[string]any)
			findings, _ := entry["findings"].([]any)
			if note, _ := entry["note"].(string); note != "" && slices.Contains(findings, any(DealReportFormUnknown)) {
				if of == "" {
					note = strings.ToUpper(note[:1]) + note[1:]
				}
				if note = of + note; !slices.Contains(notes, note) {
					notes = append(notes, note)
				}
			}
		}
		for _, raw := range entries {
			entry, _ := raw.(map[string]any)
			composed, _ := entry["composed"].(map[string]any)
			members, _ := composed["members"].([]any)
			for _, m := range members {
				member, _ := m.(map[string]any)
				bundle, _ := member["bundle"].(map[string]any)
				inner, _ := bundle["extensions"].([]any)
				walk(inner, "One of the copies in this file: ")
			}
		}
	}
	entries, _ := result["extensions"].([]any)
	walk(entries, "")
	return notes
}

// otherVerifyInput says whether verify was given another input or a flag of
// another input beside --bundle: the core's verb then answers (with its input
// error).
func otherVerifyInput(c *cobra.Command) bool {
	for _, name := range []string{"capsule", "history"} {
		if v, _ := c.Flags().GetString(name); v != "" {
			return true
		}
	}
	for _, name := range []string{"holder-key", "receipt", "anchor-witness-policy", "counterparty-key", "checkpoint-key", "also-served", "log-key", "witness-key", "peer-key", "outcome-policy"} {
		if f := c.Flags().Lookup(name); f != nil && f.Changed {
			return true
		}
	}
	return false
}

// missingBundle says that a bundle is not there, and leaves what to do to the person: a command to write it again
// read as an instruction to an agent whose step had just failed (actionstate#3151). How to write one is on the
// plugin's page for people. It is nil for every other input.
func missingBundle(bundle string) error {
	if bundle == "" || bundle == "-" {
		return nil
	}
	if _, err := os.Stat(bundle); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return cli.Hint(cli.ErrInput, "input file not found: "+bundle+". The file is not there, so nothing was verified. The person decides what to do.")
}

// dealVerifyOwnInput answers the two uses of verify the core cannot (evidencebook#1128).
// A sent pair ({record, agent_input}, what deal offer, decline and cancel
// write) given as --capsule is checked as deal receive checks it (VerifySent);
// the core reads only an artifact.Record or a bare Capsule, so it called the
// file "neither shape". And verify with no input on a deal profile has nothing
// for the core's store check to read: the profile's log is the cadence log,
// which holds no artifact records (each deal is its own log), so the core
// failed every entry. It says what checks a deal instead. Every other use is
// the core's (handled is false).
func dealVerifyOwnInput(c *cobra.Command) (handled bool, err error) {
	capsule, _ := c.Flags().GetString("capsule")
	history, _ := c.Flags().GetString("history")
	if capsule != "" && history == "" {
		raw, err := cli.ReadInput(capsule)
		if err != nil {
			return false, nil
		}
		var members map[string]json.RawMessage
		if json.Unmarshal(raw, &members) != nil || members["agent_input"] == nil || members["record"] == nil {
			return false, nil
		}
		sent, err := xdealv1.VerifySent(raw, nil)
		if err != nil {
			return true, cli.Hint(errSentFileInvalid, err.Error())
		}
		// An agree record of kind decline or cancellation reads "agree" as its
		// record_type: sent names what the file is.
		kind := "offer"
		scope := map[string]any{"deal_id": sent.Record.Block.DealID}
		shape := "a file that `deal offer`, `deal offer decline` or `deal offer cancel` writes"
		if ag, ok := agreeOf(sent.Record); ok {
			kind = ag.Kind
		}
		if sent.Record.Block.RecordType == xdealv1.TypeApprovalNotice {
			kind, shape = "approval statement", "the buyer's statement about the person's approval of a payment"
		}
		// A message may come before any deal, and no command of this release
		// writes one (#3410).
		if m, ok := sent.Record.Body.(*xdealv1.SentMessageBody); ok {
			kind, shape = "message", "a message sent to the other side"
			scope["conversation"] = m.Conversation
			if sent.Record.Block.DealID == "" {
				delete(scope, "deal_id")
			}
		}
		out := map[string]any{
			"verified":    true,
			"sent":        kind,
			"shape":       shape,
			"note":        "the signature and the record match; this does not say the other side has seen or agreed to it",
			"record_type": sent.Record.Block.RecordType,
			"capsule_id":  sent.CapsuleID,
			"signer":      sent.KeyID,
			"digest":      sent.Digest,
		}
		maps.Copy(out, scope)
		return true, cli.Output(c, out)
	}
	if capsule == "" && history == "" {
		if p, err := cli.Selected(c); err == nil && p.LogOwner() == Name {
			return true, cli.InputError("to check a file that `deal offer`, `deal offer decline` or `deal offer cancel` wrote (yours or one you were sent): `capsulectl --profile " + p.Name + " deal verify --capsule FILE`. To check a whole deal, write its copy with `capsulectl --profile " + p.Name + " deal report --deal ID --bundle FILE`, then run `capsulectl --profile " + p.Name + " deal verify --bundle FILE`. A deal profile keeps a separate log for each deal, so there is nothing to check as a whole.")
		}
	}
	return false, nil
}

// verifyCOSEKeys are the ML-DSA keys `verify --bundle` is given, as the core
// reads them: --trusted-cose-key and the selected profile's
// trusted_cose_keys.
func verifyCOSEKeys(c *cobra.Command) ([]cosekey.Key, error) {
	var values []string
	if c.Flags().Lookup("trusted-cose-key") != nil {
		given, err := c.Flags().GetStringSlice("trusted-cose-key")
		if err != nil {
			return nil, err
		}
		values = given
	}
	// Only the profile's keys are read. Selected returns the profile it
	// loaded, named by the flag or inherited, even when it refuses it for an
	// undeclared log owner, which the core's verify does not ask for.
	p, _ := cli.Selected(c)
	return cli.ParseCOSEKeys(append(values, p.TrustedCOSEKeys...))
}
