// Command capsule-engine runs capsule-engine's Go evaluators for callers that
// are not Go. It has these commands:
//
//	capsule-engine admission evaluate --pack FILE [--pack FILE] [--pack-id ID --digest SHA256] [--input FILE] [--admit FILE]
//	capsule-engine admission validate --pack FILE [--pack-id ID --digest SHA256]
//	capsule-engine admission pack --from FILE --id OWNER/NAME/VERSION [--witness NAME] [--controller NAME] [--judge NAME] --out FILE
//	capsule-engine guard check [--pack ID] [--limits PROFILE.json] [--unchecked-caps PERIODS] < external-check-input.json
//	capsule-engine outcomes check < request.json
//	capsule-engine pack validate SOURCE
//	capsule-engine pack compile SOURCE --out DIR
//	capsule-engine negotiation validate --pack FILE [--pack-id ID --digest SHA256]
//	capsule-engine negotiation evaluate --pack FILE [--pack-id ID --digest SHA256] [--input FILE]
//
// (The Python package's console script is also named capsule-engine; its
// live-pack verbs, such as `packs validate`, are there, because the live
// pack loader is Python's.)
//
// It loads an admission pack (pack-definition.json), reads Inputs as JSON
// (the "input" of a conformance vector: vectors/engine/admission/v0)
// from --input or stdin, and prints the decision as one JSON object.
//
// A second --pack composes two packs on one node, the baseline first
// (admission.Compose, evidencebook#1727 part B): the output then also holds
// "packs" (each pack's id and digest, baseline first), "composed_pack_digest",
// "tier_pack" (the pack the tier belongs to) and each row's "pack". A
// third pack, or two that cannot be composed, is refused; --pack-id and
// --digest pin one pack, and --admit seals one pack's decision, so neither
// is taken with two packs.
//
// With --admit, the output also holds "admit": the decision as the body of
// an x-deal-v1 admit record, for the caller to seal in its own journal
// (capsule-engine#303). The file holds what only the caller has, as JSON:
// {"asks": [hex], "answers": [hex], "card_digest": hex}, the SHA-256 digests
// of its own ask and answer deal records of this admission and of the JCS
// bytes of the card document it read; "card_digest" is null when no card was
// received, which only a decision that records no card received takes
// (evidencebook#1715). The output's "card_received" is that record, present
// only under a pack with an on_unread no_card row. The command draws the body's nonce
// from crypto/rand. "admit" is null for a decision without a tier (a NO),
// which is not sealed as an admit. "admits_deal" says whether an x-deal-v1
// agreement may cite the admit: true for GO, and for LIMIT at a tier that
// holds the deal's band; false for ASK, NO and any other LIMIT.
//
// Exit status: 0 when a decision was made, whatever its verdict (the
// verdict is in the output); 2 when it could not be: a usage error, an
// unreadable or refused pack, a pin that does not match, or unusable input.
// The reason is one line on stderr, and stdout holds one capsule-cli-result/v1
// failure object (failure.go): invalid_input for what the command was given,
// operation_failed for a step of its own. Every command that exits 2 does so.
//
// admission validate loads the pack exactly as admission evaluate does
// (admission.Load, or admission.LoadPinned with --pack-id and --digest) and
// decides nothing: exit 0 prints one JSON line {"kind":"admission",
// "pack_id":..., "definition_digest":...}, the SHA-256 of the pack's bytes;
// exit 2 prints the failure object on stdout and the loader's refusal as one
// line on stderr. It reads only a compiled pack-definition.json: compiling a pack
// source, and the checks a source alone allows, are evidencebook-skills'
// pack_compile.py.
//
// admission pack writes the caller's own copy of a compiled pack with the
// trust roots named (ownPack, admission_pack.go).
//
// pack validate and pack compile are compiler/pack_compile.py's verbs for an
// after_the_fact pack source (package pack, which says what it supports), with
// its JSON on stdout: exit 0, or 1 when the source is refused. They write the
// same bytes as the Python compiler. --out is inside the repository root,
// which is the current directory.
//
// Every refusal on stderr is one line: a line break in an error (the loader
// joins several refusals with one) reads "; ", and any other control
// character is escaped (oneLine).
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/actionstate/engine/go/canon"
)

const exitUnusable = 2

const usage = "usage: capsule-engine --version | capsule-engine admission evaluate --pack FILE [--pack FILE] [--pack-id ID --digest SHA256] [--input FILE] [--admit FILE]" +
	" | capsule-engine admission validate --pack FILE [--pack-id ID --digest SHA256]" +
	" | capsule-engine admission pack --from FILE --id OWNER/NAME/VERSION [--witness NAME] [--controller NAME] [--judge NAME] --out FILE" +
	" | capsule-engine guard check [--pack ID] [--limits PROFILE.json] [--unchecked-caps per_action,window] [--matched-capsule-id]" +
	" | capsule-engine outcomes check" +
	" | capsule-engine pack validate SOURCE | capsule-engine pack compile SOURCE --out DIR" +
	" | capsule-engine negotiation validate|evaluate --pack FILE [--pack-id ID --digest SHA256] [--input FILE]"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	printed := &counted{w: stdout}
	err := dispatch(args, stdin, printed, stderr)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errRefused):
		return 1
	case errors.Is(err, errUsage):
		// The usage line is printed as it is, with no "capsule-engine:".
		fmt.Fprintln(stderr, usage)
	default:
		fmt.Fprintln(stderr, "capsule-engine: "+oneLine(err.Error()))
	}
	// Output already begun (a write that failed part way) takes no second object: it would not parse.
	if printed.n == 0 {
		writeFailure(stdout, err)
	}
	return exitUnusable
}

// printVersion writes the version of the engine module this command was built
// from, "(devel)" for a build from a checkout.
func printVersion(stdout io.Writer) error {
	version := "(devel)"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		version = info.Main.Version
	}
	_, err := fmt.Fprintln(stdout, "capsule-engine "+version)
	return err
}

// errUsage is a command line that names no command.
var errUsage = errors.New("usage")

func dispatch(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "--version":
		return printVersion(stdout)
	case len(args) >= 2 && args[0] == "guard" && args[1] == "check":
		return guardCheck(args[2:], stdin, stdout)
	case len(args) >= 2 && args[0] == "outcomes" && args[1] == "check":
		return outcomesCheck(args[2:], stdin, stdout)
	case len(args) >= 2 && args[0] == "negotiation" && (args[1] == "validate" || args[1] == "evaluate"):
		return negotiationCommand(args[1], args[2:], stdin, stdout)
	case len(args) >= 2 && args[0] == "admission" && args[1] == "pack":
		return ownPack(args[2:], stdout, stderr)
	case len(args) >= 2 && args[0] == "pack" && (args[1] == "validate" || args[1] == "compile"):
		return packCommand(args[1], args[2:], stdout)
	case len(args) >= 2 && args[0] == "admission" && (args[1] == "evaluate" || args[1] == "validate"):
	default:
		return errUsage
	}
	fs := flag.NewFlagSet("admission "+args[1], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var packPaths packList
	fs.Var(&packPaths, "pack", "admission pack-definition.json; twice composes two packs, baseline first")
	packID := fs.String("pack-id", "", "the pack_id the pack must have (with --digest)")
	digest := fs.String("digest", "", "the definition_digest the pack must have (with --pack-id)")
	var inputPath, admitPath *string
	if args[1] == "evaluate" {
		inputPath = fs.String("input", "", "inputs as JSON; stdin when empty or -")
		admitPath = fs.String("admit", "", "the caller's x-deal-v1 admit refs as JSON; prints the admit body")
	}
	if err := fs.Parse(args[2:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %s", fs.Arg(0))
	}
	// A pin flag given with an empty value is refused, not read as no pin:
	// a caller whose pin expands to "" must not see an unpinned load pass.
	var emptyPin error
	fs.Visit(func(f *flag.Flag) {
		if (f.Name == "pack-id" || f.Name == "digest") && f.Value.String() == "" && emptyPin == nil {
			emptyPin = fmt.Errorf("--%s is empty", f.Name)
		}
	})
	if emptyPin != nil {
		return emptyPin
	}
	if len(packPaths) > 1 {
		switch {
		case args[1] == "validate":
			return errors.New("validate takes one --pack")
		case *packID != "" || *digest != "":
			return errors.New("--pack-id and --digest pin one pack; give one --pack")
		case *admitPath != "":
			return errors.New("--admit seals one pack's decision; give one --pack")
		}
	}
	if len(packPaths) == 0 {
		packPaths = packList{""}
	}
	var packs []*admission.Pack
	for _, path := range packPaths {
		p, err := loadPack(path, *packID, *digest)
		if err != nil {
			return err
		}
		packs = append(packs, p)
	}
	if args[1] == "validate" {
		return validated(packs[0], stdout)
	}
	// A pair that cannot be composed is refused before the deal is read.
	if err := admission.Composable(packs); err != nil {
		return err
	}
	return evaluate(packs, *inputPath, *admitPath, stdin, stdout)
}

// packList is the repeatable --pack flag.
type packList []string

func (l *packList) String() string     { return strings.Join(*l, ",") }
func (l *packList) Set(v string) error { *l = append(*l, v); return nil }

// loadPack reads the admission pack at path, pinned when packID and digest
// are given.
func loadPack(path, packID, digest string) (*admission.Pack, error) {
	if path == "" {
		return nil, errors.New("--pack is required")
	}
	if (packID == "") != (digest == "") {
		return nil, errors.New("--pack-id and --digest go together")
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if packID != "" {
		return admission.LoadPinned(src, packID, digest)
	}
	return admission.Load(src)
}

// validated prints the pack the loader accepted, as admission validate's one
// JSON line.
func validated(p *admission.Pack, stdout io.Writer) error {
	out, err := json.Marshal(struct {
		Kind             string `json:"kind"`
		PackID           string `json:"pack_id"`
		DefinitionDigest string `json:"definition_digest"`
	}{"admission", p.ID, p.Digest})
	if err != nil {
		return failed(err)
	}
	_, err = fmt.Fprintln(stdout, string(out))
	return failed(err)
}

// oneLine is msg as one line of text: a line break (with a carriage return
// before it, if any) reads "; ", and any other control character, C0, DEL,
// C1 or a Unicode line or paragraph separator, is escaped as \uXXXX. A
// refusal can carry text from the caller's file (a row id), and a pack the
// loader refuses for several reasons joins them with line breaks.
func oneLine(msg string) string {
	msg = strings.ReplaceAll(msg, "\r\n", "\n")
	var b strings.Builder
	for _, r := range msg {
		switch {
		case r == '\n':
			b.WriteString("; ")
		case r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == '\u2028' || r == '\u2029':
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func evaluate(packs []*admission.Pack, inputPath, admitPath string, stdin io.Reader, stdout io.Writer) error {
	var (
		raw []byte
		err error
	)
	if inputPath == "" || inputPath == "-" {
		raw, err = io.ReadAll(stdin)
		err = failed(err)
	} else {
		raw, err = os.ReadFile(inputPath)
	}
	if err != nil {
		return err
	}
	in, err := admission.DecodeInputs(raw)
	if err != nil {
		return err
	}
	var refs *admission.AdmitRefs
	if admitPath != "" {
		if refs, err = readAdmitRefs(admitPath); err != nil {
			return err
		}
	}
	d, err := admission.Compose(packs, in)
	if err != nil {
		return err
	}
	out, err := encode(d, refs)
	if err != nil {
		return err
	}
	warnPlaceholders(os.Stderr, packs, d)
	_, err = stdout.Write(out)
	return failed(err)
}

// output is the decision as printed: the decision's own members, the pack it
// cites, and the admission_decision block (as JCS text) with its SHA-256,
// which is what the shared vectors compare.
type output struct {
	Verdict string  `json:"verdict"`
	Source  string  `json:"source"`
	Tier    *string `json:"tier"`
	Band    *band   `json:"band"`
	Rows    []row   `json:"rows"`
	Asks    []ask   `json:"asks"`
	Pack    packRef `json:"pack"`
	// Packs, ComposedPackDigest and TierPack are set only on a decision of
	// two composed packs.
	Packs              []packRef `json:"packs,omitempty"`
	ComposedPackDigest string    `json:"composed_pack_digest,omitempty"`
	TierPack           string    `json:"tier_pack,omitempty"`
	Block              string    `json:"block"`
	BlockSHA256        string    `json:"block_sha256"`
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

type band struct {
	Currency string `json:"currency"`
	Decade   int    `json:"decade"`
}

type row struct {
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

type ask struct {
	Row        string `json:"row"`
	Derivation string `json:"derivation"`
	DeadlineS  int64  `json:"deadline_s"`
}

type packRef struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

func encode(d admission.Decision, refs *admission.AdmitRefs) ([]byte, error) {
	jcs, err := canon.JCS(d.Block())
	if err != nil {
		return nil, failed(err)
	}
	sum := sha256.Sum256([]byte(jcs))
	o := output{Verdict: d.Verdict, Source: d.Source, Rows: []row{}, Asks: []ask{},
		Pack: packRef{ID: d.Pack.ID, Digest: d.Pack.Digest}, Block: jcs, BlockSHA256: hex.EncodeToString(sum[:])}
	if d.Tier != "" {
		o.Tier = &d.Tier
	}
	o.CardReceived = d.CardReceived
	if d.Band != nil {
		o.Band = &band{Currency: d.Band.Currency, Decade: d.Band.Decade}
	}
	for i, r := range d.Rows {
		o.Rows = append(o.Rows, row{Row: r.Row, Result: r.Result, Effect: r.Effect, Count: r.Count, Denominator: r.Denominator, Reason: r.Reason})
		if d.Composed != nil {
			o.Rows[i].Pack = d.Composed.RowPacks[i]
		}
	}
	if c := d.Composed; c != nil {
		for _, p := range c.Packs {
			o.Packs = append(o.Packs, packRef{ID: p.ID, Digest: p.Digest})
		}
		o.ComposedPackDigest, o.TierPack = c.Digest, c.TierPack
	}
	for _, a := range d.Asks {
		o.Asks = append(o.Asks, ask{Row: a.Row, Derivation: a.Derivation, DeadlineS: a.DeadlineS})
	}
	if refs != nil {
		o.AdmitsDeal = &d.AdmitsDeal
		body, err := d.Admit(*refs)
		switch {
		case errors.Is(err, admission.ErrNoTier):
			o.Admit = json.RawMessage("null")
		case err != nil:
			return nil, err
		default:
			s, err := canon.JCS(body)
			if err != nil {
				return nil, failed(err)
			}
			o.Admit = json.RawMessage(s)
		}
	}
	b, err := json.Marshal(o)
	return append(b, '\n'), failed(err)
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

// readAdmitRefs reads the --admit file, refusing unknown members and a
// missing one, and draws a fresh nonce for the body.
func readAdmitRefs(path string) (*admission.AdmitRefs, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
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
	refs := admission.AdmitRefs{Asks: f.Asks, Answers: f.Answers}
	if bytes.Equal(f.CardDigest, []byte("null")) {
		refs.NoCard = true
	} else if err := json.Unmarshal(f.CardDigest, &refs.CardDigest); err != nil || refs.CardDigest == "" {
		return nil, errors.New("--admit: card_digest is a digest, or null when no card was received")
	}
	var n [32]byte
	if _, err := rand.Read(n[:]); err != nil {
		return nil, failed(err)
	}
	refs.Nonce = hex.EncodeToString(n[:])
	return &refs, nil
}
