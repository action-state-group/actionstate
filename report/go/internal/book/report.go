package book

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// readPresentation reads --presentation: one presentation/v1 block, as
// report.DecodePresentation checks it.
func readPresentation(path string) (*report.Presentation, error) {
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	block, err := report.DecodePresentation(raw)
	if err != nil {
		return nil, refused(err)
	}
	return &block, nil
}

// refused gives a report package refusal the input class (exit 2), naming
// the flag its subject came from; any other error, or one that already has
// a class (a bundle that does not decode), is returned as it is.
func refused(err error) error {
	if !errors.Is(err, report.ErrRefused) || errors.Is(err, cli.ErrInput) {
		return err
	}
	message := err.Error()
	for _, flag := range [][2]string{{"presentation ", "--presentation "}, {"wording: wording pack carries keys ", "--wording: the pack carries keys "}, {"wording: ", "--wording "}, {"contract ", "--contract "}, {"card ", "--card "}, {"not a report page", "--page is not a report page"}, {"the page's ", "--page's "}} {
		if rest, ok := strings.CutPrefix(message, flag[0]); ok {
			message = flag[1] + rest
			break
		}
	}
	return cli.Hint(cli.ErrInput, message)
}

// readWording reads --wording, the aac.wording-pack/v0 pack, with the
// --wording-digest it is pinned to. report.Build checks the digest against the
// pack's bytes and the pack's shape; the two flags come together because a
// pack without its digest would be unpinned.
func readWording(path, digest string) (*report.Wording, error) {
	switch {
	case path == "" && digest == "":
		return nil, nil
	case path == "":
		return nil, cli.InputError("--wording-digest needs --wording")
	case digest == "":
		return nil, cli.InputError("--wording needs --wording-digest: the lowercase hex SHA-256 of the pack's bytes")
	}
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	return &report.Wording{Pack: string(raw), SHA256: digest}, nil
}

// quotedKeys is each key quoted, comma separated, as report.Build names them.
func quotedKeys(keys []string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = strconv.Quote(key)
	}
	return strings.Join(quoted, ", ")
}

type reportCheckWordingResult struct {
	WordingSHA256 string `json:"wording_sha256"`
	Entries       int    `json:"entries"`
	// CheckedBy names the viewer version whose rules the pack passed: a
	// newer viewer may refuse it.
	CheckedBy string `json:"checked_by"`
}

// wordingChecker names the viewer's checker and the viewer version this binary
// was built with, as the build records it. "capsule-viewer/go" is a fixed name,
// not a module path or a repository: scripts read it as a prefix, so it stays
// when the code moves (actionstate#2619). Only the version after it varies.
func wordingChecker() string {
	const module = "github.com/action-state-group/actionstate/report/viewer/go"
	version := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path != module {
				continue
			}
			if dep.Replace != nil {
				dep = dep.Replace
			}
			if dep.Version != "" {
				version = dep.Version
			}
		}
	}
	return "capsule-viewer/go " + version
}

// reportCheckWordingCommand is `report check-wording`: the viewer's own check
// of a wording pack, so a caller can refuse one before it writes anything. It
// reads the pack file only and selects no profile.
func reportCheckWordingCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "check-wording", Short: "Check a wording pack against its digest, shape and the report view keys, as `report build --wording` does; writes nothing", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		path, _ := c.Flags().GetString("wording")
		digest, _ := c.Flags().GetString("wording-digest")
		if path == "" && digest == "" {
			return cli.InputError("--wording and --wording-digest are required")
		}
		wording, err := readWording(path, digest)
		if err != nil {
			return err
		}
		entries, err := emitter.CheckWordingPack(emitter.Wording{Pack: wording.Pack, SHA256: wording.SHA256})
		if err != nil {
			return refuseWordingPack(c, cli.Hint(cli.ErrInput, "--wording "+err.Error()))
		}
		// The same refusal as report.Build: the page ignores such a key, with no sign it did.
		if unread := emitter.UnreadReportViewKeys(entries); len(unread) > 0 {
			return refuseUnreadWordingKeys(c, unread)
		}
		return cli.Output(c, reportCheckWordingResult{WordingSHA256: wording.SHA256, Entries: len(entries), CheckedBy: wordingChecker()})
	}}
	cmd.Flags().String("wording", "", "The aac.wording-pack/v0 wording pack file to check; needs --wording-digest")
	cmd.Flags().String("wording-digest", "", "Lowercase hex SHA-256 of the --wording file's bytes")
	return cmd
}

// refuseWordingPack is the refusal of a pack the viewer's own check rejects.
// Its message can quote the file's keys, so it stays on the error line and the
// stdout object says only that the viewer refused the pack.
func refuseWordingPack(c *cobra.Command, err error) error {
	safe := cli.Hint(cli.ErrInput, "--wording: the viewer's wording check refused the pack; the reason is on the error line")
	narration := cli.Narration{Voice: cli.VoiceError, Hold: true, Say: "The wording pack was refused by the viewer's check. The reason is on the error line."}
	if werr := cli.Output(c, cli.Narrate(map[string]any{"error": cli.SafeError(safe)}, narration)); werr != nil {
		return errors.Join(err, werr)
	}
	return err
}

// refuseUnreadWordingKeys is the refusal of a pack with keys the report views
// do not read. Its error line is report.Build's, as refused() words it, and
// names the keys so the author can fix the spelling. The core's own error
// object says only "Something in the request was not right.", so the command
// prints its own, which names the cause; the keys are the file's text, so
// stdout does not repeat them and says they are on the error line (R2 of
// capsule-evidence#1038, evidencebook#2447). The core, finding stdout
// written, adds none.
func refuseUnreadWordingKeys(c *cobra.Command, unread []string) error {
	err := cli.Hint(cli.ErrInput, "--wording: the pack carries keys the report views do not read (check the spelling): "+quotedKeys(unread))
	safe := cli.Hint(cli.ErrInput, "--wording: the pack carries keys the report views do not read (check the spelling); the keys are on the error line")
	narration := cli.NarrateWith(c, func(w cli.Wording) cli.Narration {
		return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: w.Line("say.report.check_wording.unread_keys", cli.V{"keys": "named on the error line"})}
	})
	if werr := cli.Output(c, cli.Narrate(map[string]any{"error": cli.SafeError(safe)}, narration)); werr != nil {
		return errors.Join(err, werr)
	}
	return err
}

// readContract reads --contract, a compiled Evidence Contract v0, with the
// --contract-digest it is pinned to, as readWording does for a wording pack.
// report.Build checks the digest against the contract's bytes, the contract's
// shape and that the Result cites it.
func readContract(path, digest string) (*report.Contract, error) {
	switch {
	case path == "" && digest == "":
		return nil, nil
	case path == "":
		return nil, cli.InputError("--contract-digest needs --contract")
	case digest == "":
		return nil, cli.InputError("--contract needs --contract-digest: the lowercase hex SHA-256 of the contract's bytes")
	}
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	return &report.Contract{Text: string(raw), SHA256: digest}, nil
}

type reportBuildResult struct {
	// ReaderNotice says which earlier releases call the written file invalid.
	ReaderNotice string `json:"reader_notice,omitempty"`
	// CasesNotSizeChecked are the cases left off a case-book page whose size
	// against one fetch reply no book at hand could check.
	CasesNotSizeChecked []string `json:"cases_left_off_not_size_checked,omitempty"`
	Root                string   `json:"root"`
	Form                string   `json:"form"`
	Member              string   `json:"member"`
	Card                string   `json:"card"`
	Claims              int      `json:"claims"`
	UnsupportedClaims   int      `json:"unsupported_claims"`
	ContractRefs        []string `json:"contract_refs"`
	// ContractRef and ContractSHA256 name the --contract the page read.
	ContractRef    string `json:"contract_ref,omitempty"`
	ContractSHA256 string `json:"contract_sha256,omitempty"`
	Report         string `json:"report"`
	Permalink      string `json:"permalink,omitempty"`
	BundleDigest   string `json:"bundle_digest"`
	Verification   string `json:"verification"`
	Draft          bool   `json:"draft"`
	// Verdict is `verify --bundle`'s own verdict on the bundle (VALID,
	// INCOMPLETE or INVALID), and UnmetClaims the claims that kept it from
	// VALID. Page says whether the page was written: "written" for a VALID
	// bundle (pageGate), "diagnostic" for a marked diagnostic page
	// (--diagnostic), else "not written".
	Verdict     string   `json:"verdict"`
	UnmetClaims []string `json:"unmet_claims,omitempty"`
	Page        string   `json:"page"`
	// Records and RecordsVerified are the records the bundle holds and those
	// that verify; ClaimsNotEvaluable of Claims are the claims the page shows
	// unsupported. StatusLine is the one line a build reports beside
	// the page path: counts with denominators, never a percentage.
	Records            int    `json:"records"`
	RecordsVerified    int    `json:"records_verified"`
	ClaimsNotEvaluable int    `json:"claims_not_evaluable"`
	StatusLine         string `json:"status_line"`
	// IgnoredReceipts are the exchange capsule ids of --receipts entries no
	// deal of the report cites: neither carried, held nor not closed, listed so a
	// mis-keyed id does not pass unnoticed.
	IgnoredReceipts []string `json:"ignored_receipts,omitempty"`
	// ReceiptsNotCarried are the --receipts entries the page was written
	// without; the command then exits checked in part.
	ReceiptsNotCarried []report.UncarriedReceipt `json:"receipts_not_carried,omitempty"`
	// Diagnostic is true for a page written under --diagnostic from a bundle
	// that does not verify; the command then still ends in the failure the
	// bundle earns, and DiagnosticReasons says what failed.
	Diagnostic        bool     `json:"diagnostic,omitempty"`
	DiagnosticReasons []string `json:"diagnostic_reasons,omitempty"`
	// PageSeal is the record sealing the page's bytes (--seal).
	PageSeal *report.Seal `json:"page_seal,omitempty"`
}

// verifiesByItself ends the reason of a left-off receipt that the command it
// names passes: --receipts has run deal verify on it, and the core page gate
// calls it VALID, not a producer selection.
const verifiesByItself = "; saved to a file, it still verifies by itself with `capsulectl deal verify --bundle FILE`"

// sayHowToCheck is left with that ending on each reason it is true of.
func sayHowToCheck(left []report.UncarriedReceipt, receipts *report.Receipts) []report.UncarriedReceipt {
	out := slices.Clone(left)
	for i := range out {
		for _, r := range receipts.Deals {
			if r.Exchange != out[i].Exchange || r.Bundle == "" {
				continue
			}
			if value, err := cli.DecodeBundleJSON([]byte(r.Bundle)); err == nil && cli.PageGate(value) == nil {
				out[i].Reason += verifiesByItself
			}
		}
	}
	return out
}

// exitCheckedInPart is the exit status of a page written without one of its
// receipts: neither success nor a failed report.
const exitCheckedInPart = 11

func reportCommands() *cobra.Command {
	group := &cobra.Command{Use: "report", Short: "Render a verified Result-root Evidence Bundle into an offline report"}
	build := &cobra.Command{Use: "build", Short: "Verify a held Evidence Bundle rooted at a sealed Result v0 and write report.html (and a permalink); touches no store unless --seal", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		bundlePath, _ := c.Flags().GetString("bundle")
		card, _ := c.Flags().GetString("card")
		out, _ := c.Flags().GetString("out")
		presentationPath, _ := c.Flags().GetString("presentation")
		permalink, _ := c.Flags().GetBool("permalink")
		dryRun, _ := c.Flags().GetBool("dry-run")
		diagnostic, _ := c.Flags().GetBool("diagnostic")
		if seal, _ := c.Flags().GetBool("seal"); diagnostic && (seal || permalink) {
			return cli.InputError("--diagnostic cannot be used with --seal or --permalink: a diagnostic page is never sealed and gets no permalink")
		}
		ownerPage, _ := c.Flags().GetBool("owner-page")
		exchangesPath, _ := c.Flags().GetString("exchanges")
		if seal, _ := c.Flags().GetBool("seal"); ownerPage && (seal || permalink || diagnostic) {
			return cli.InputError("--owner-page cannot be used with --seal, --permalink or --diagnostic: the owner's page holds the full records and is never made to be passed on")
		}
		if exchangesPath != "" && !ownerPage {
			return cli.InputError("--exchanges needs --owner-page: only the owner's own page names the exchanges")
		}
		demo, _ := c.Flags().GetBool("demo")
		if demo && permalink {
			return cli.InputError("--demo cannot be used with --permalink: a permalink carries the bundle alone, so it would not say the data is a sample")
		}
		var sealProfile *cli.Profile
		if seal, _ := c.Flags().GetBool("seal"); seal && !dryRun {
			p, err := selectedProfile(c)
			if err != nil {
				return err
			}
			if !isBook(p) {
				return cli.InputError("--seal needs a book profile: the page's seal is a record of its book")
			}
			sealProfile = &p
		}
		if bundlePath == "" || out == "" {
			return cli.InputError("--bundle and --out are required")
		}
		view := report.View{Card: card, Draft: dryRun, Diagnostic: diagnostic, VerifierHint: reportVerifyCommand(out)}
		// An ML-DSA record names its key only by thumbprint (AAC -07): the
		// public COSE_Keys of --candidate-key-file, and the sealing profile's
		// trusted_cose_keys, resolve it; without one the record is not checked.
		keyFiles, _ := c.Flags().GetStringArray("candidate-key-file")
		for _, path := range keyFiles {
			octets, e := cli.ReadInput(path)
			if e != nil {
				return e
			}
			key, e := cosekey.Parse(octets)
			if e != nil {
				return cli.InputError("--candidate-key-file " + path + ": " + e.Error())
			}
			view.ProducerKeys = append(view.ProducerKeys, key)
		}
		if sealProfile != nil {
			trusted, e := cli.ParseCOSEKeys(sealProfile.TrustedCOSEKeys)
			if e != nil {
				return e
			}
			view.ProducerKeys = append(view.ProducerKeys, trusted...)
		}
		wordingPath, _ := c.Flags().GetString("wording")
		wordingDigest, _ := c.Flags().GetString("wording-digest")
		if wordingPath != "" && permalink {
			return cli.InputError("--permalink cannot be used with --wording: the permalink carries the bundle alone, and the viewer it opens in would show its own words")
		}
		contractPath, _ := c.Flags().GetString("contract")
		contractDigest, _ := c.Flags().GetString("contract-digest")
		if contractPath != "" && permalink {
			return cli.InputError("--permalink cannot be used with --contract: the permalink carries the bundle alone, and the viewer it opens in would draw every tier undecided")
		}
		receiptsPath, _ := c.Flags().GetString("receipts")
		if receiptsPath != "" && permalink {
			return cli.InputError("--permalink cannot be used with --receipts: the permalink carries the bundle alone, and the viewer would draw no receipt")
		}
		if receiptsPath != "" && diagnostic {
			return cli.InputError("--diagnostic cannot be used with --receipts: a diagnostic page carries no receipt")
		}
		requireStates, _ := c.Flags().GetBool("require-receipt-state")
		if requireStates && receiptsPath == "" {
			return cli.InputError("--require-receipt-state needs --receipts: it refuses a deal on the page with no receipt state, and without a receipts file every deal has none")
		}
		acceptRefused, _ := c.Flags().GetStringArray("accept-refused-receipt")
		if len(acceptRefused) > 0 && !requireStates {
			return cli.InputError("--accept-refused-receipt needs --receipts and --require-receipt-state: without them no refused receipt stops the build")
		}
		var err error
		if view.Receipts, err = readReceipts(receiptsPath); err != nil {
			return err
		}
		if view.Receipts != nil {
			view.Receipts.RequireStates = requireStates
			view.Receipts.AcceptRefused = acceptRefused
		}
		if view.Wording, err = readWording(wordingPath, wordingDigest); err != nil {
			return err
		}
		if view.Contract, err = readContract(contractPath, contractDigest); err != nil {
			return err
		}
		if presentationPath != "" {
			if view.Presentation, err = readPresentation(presentationPath); err != nil {
				return err
			}
		}
		chartsPath, _ := c.Flags().GetString("charts")
		if chartsPath != "" {
			if permalink {
				return cli.InputError("--permalink cannot be used with --charts: the permalink carries the bundle alone, and the viewer it opens in draws no view")
			}
			if view.Charts, err = readCharts(chartsPath); err != nil {
				return err
			}
		}
		raw, err := cli.ReadBundleInput(bundlePath)
		if err != nil {
			return err
		}
		holderKey, _ := c.Flags().GetString("holder-checkpoint-key")
		witnessDirectory, _ := c.Flags().GetString("witness-directory")
		if view.CaseSet, err = caseSetView(raw, holderKey, witnessDirectory, diagnostic, permalink); err != nil {
			return err
		}
		if view.FetchEndpoint, _ = c.Flags().GetString("fetch-endpoint"); view.FetchEndpoint != "" {
			// A bundle that does not verify is left to report.Build, whose
			// verdict matters more than what the flag is for.
			if _, err := evidencebook.VerifyBundle(raw); err == nil && view.CaseSet == nil {
				return cli.InputError("--fetch-endpoint is for a report over case books: it names where a case left off the page is fetched from")
			}
			if err := checkPageEndpoint(view.FetchEndpoint); err != nil {
				return err
			}
		}
		if view.CaseSet == nil {
			if view.Coverage, err = windowCoverage(raw, holderKey, witnessDirectory, diagnostic, permalink); err != nil {
				return err
			}
		}
		// Nothing is written until everything report.Build checks has
		// passed; when only the page gate refuses, the result is still
		// reported, and the refusal says why.
		view.OwnerPage, view.Demo = ownerPage, demo
		if exchangesPath != "" {
			data, err := cli.ReadInput(exchangesPath)
			if err != nil {
				return err
			}
			if err := cli.DecodeJSONAs("--exchanges", data, &view.Exchanges); err != nil {
				return err
			}
		}
		page, err := report.Build(raw, view)
		if page == nil {
			if hinted := withCandidateKeyHint(err.Error()); err != nil && len(view.ProducerKeys) == 0 && hinted != err.Error() {
				err = fmt.Errorf("%w%s", err, strings.TrimPrefix(hinted, err.Error()))
			}
			return refused(err)
		}
		var unsized []string
		if page.CaseSet != nil {
			var serr error
			if unsized, serr = leftOffCaseSizes(c, page.CaseSet.Cases); serr != nil {
				return serr
			}
		}
		result := reportBuildResult{Root: page.Root, Form: page.Form, Member: page.Member, Card: card, Claims: page.Claims, UnsupportedClaims: page.UnsupportedClaims, ContractRefs: page.ContractRefs, Report: out, BundleDigest: page.BundleDigest, Verification: page.Verification, Draft: dryRun, ContractRef: page.ContractRef, ContractSHA256: page.ContractSHA256, Verdict: page.Verdict, UnmetClaims: page.UnmetClaims, Page: "written"}
		result.Records, result.RecordsVerified, result.ClaimsNotEvaluable, result.StatusLine = page.Records, page.RecordsVerified, page.UnsupportedClaims, page.StatusLine()
		result.Diagnostic, result.DiagnosticReasons = page.Diagnostic, page.DiagnosticReasons
		result.IgnoredReceipts, result.CasesNotSizeChecked = page.IgnoredReceipts, unsized
		result.ReceiptsNotCarried = sayHowToCheck(page.UncarriedReceipts, view.Receipts)
		if page.Diagnostic {
			result.Page = "diagnostic"
		}
		if err != nil {
			result.Page, result.Report = "not written", ""
			if outErr := cli.Output(c, result); outErr != nil {
				return outErr
			}
			return err
		}
		if permalink && !dryRun {
			base, _ := c.Flags().GetString("base-url")
			if result.Permalink, err = page.Permalink(base); err != nil {
				return err
			}
		}
		if err = cli.AtomicFile(out, page.HTML, false); errors.Is(err, os.ErrExist) {
			return cli.Hint(cli.ErrInput, fmt.Sprintf("--out %s already exists (or was created by another process while this one ran); nothing was overwritten; pass another path", out))
		} else if err != nil {
			return err
		}
		// An invalid bundle's diagnostic page gets no notice: it would say the
		// file is not invalid.
		if page.Verdict != "INVALID" {
			left := slices.Clone(page.IgnoredReceipts)
			for _, r := range page.UncarriedReceipts {
				left = append(left, r.Exchange)
			}
			result.ReaderNotice = sayOlderReaders(c, append([][]byte{raw}, carriedReceipts(view.Receipts, left)...)...)
		}
		if sealProfile != nil {
			// The page is on disk from here on: a failure sealing it still
			// reports the page, so the caller never loses it.
			sealed, err := sealReportWithKeys(c.Context(), *sealProfile, page.HTML, view.ProducerKeys)
			result.PageSeal = &sealed
			if err != nil {
				return errors.Join(err, cli.Output(c, result))
			}
		}
		if err := cli.Output(c, result); err != nil {
			return err
		}
		if len(page.UncarriedReceipts) == 0 {
			return page.Failure()
		}
		for _, r := range result.ReceiptsNotCarried {
			fmt.Fprintf(c.ErrOrStderr(), "Receipt not carried for %s, exchange %s: %s.\n", r.Deal, r.Exchange, r.Reason)
		}
		return errors.Join(page.Failure(), &cli.PluginExit{Code: exitCheckedInPart})
	}}
	build.Flags().String("bundle", "", "A held, disclosed Evidence Bundle whose root is a sealed Result v0")
	build.Flags().String("card", "", "Renderer card: "+strings.Join(report.Cards(), ", ")+" (recorded in the report's report-card/v1 block)")
	build.Flags().String("presentation", "", "presentation/v1 header block JSON: producer_display_name, logo_data_url (data:image/ only), title")
	build.Flags().String("wording", "", "An aac.wording-pack/v0 wording pack laid over the viewer's own words in the page; needs --wording-digest. Cannot be used with --permalink")
	build.Flags().String("wording-digest", "", "Lowercase hex SHA-256 of the --wording file's bytes; the build is refused and no page is written if they differ")
	build.Flags().String("contract", "", "The compiled Evidence Contract v0 the Result cites; the page reads each requirement's tier from it. Needs --contract-digest. Cannot be used with --permalink")
	build.Flags().String("contract-digest", "", "Lowercase hex SHA-256 of the --contract file's bytes; the build is refused and no page is written if they differ")
	build.Flags().Bool("require-receipt-state", false, "With --receipts, refuse the build, before any page is written or sealed, when a deal on the page has no receipt state (carried, held, not closed or no deal sealed), naming each such deal and why the node refused its receipt. A receipt no deal cites (a deal outside the report's window) is still ignored. Without it a deal with no entry reads \"Receipt not carried with this page\"")
	build.Flags().StringArray("accept-refused-receipt", nil, "With --receipts and --require-receipt-state, the exchange capsule id of a refused entry whose deal is let through; its claims read \"Receipt not carried with this page\". Repeatable. An id with no refused entry is refused; one no deal of this report cites is ignored")
	build.Flags().String("receipts", "", "A JSON list of the deal receipts the page carries: {\"exchange_capsule_id\", \"receipt\": <the bundle the node served>} or {\"exchange_capsule_id\", \"held\": true} when the holder's share policy keeps it off the page, or {\"exchange_capsule_id\", \"not_closed\": true} when the deal had not closed when the page was built, or {\"exchange_capsule_id\", \"no_deal\": true} when the node sealed no deal for it (with \"reason\": \"paid\", \"missed\" for a paid one a version that should have sealed it did not, \"served\" or \"no_invoice\" when its records show one; a deal of several takes the first of missed, paid, served, none, no_invoice), or {\"exchange_capsule_id\", \"refused\": <why>} when it sealed one and gives no receipt (one of these per entry). A receipt, held or not_closed of a deal wins over its no_deal; refused cancels its no_deal and is no state. Each entry is mapped to the deal whose claims cite its exchange capsule: the id of a book record a claim cites, or the capsule id of that record's payload when it is a Mesh exchange capsule, which is how a node names the capsule it serves a receipt by (an id no deal cites is ignored; one two deals cite is refused, as are entries of one deal whose states differ); a deal with no entry reads \"Receipt not carried with this page\", except that one whose cited records are all disclosed payment observations or settlement legs, with no exchange record, reads as having no receipt. Nothing is carried without it. Each carried receipt must be VALID by the deal plugin's capsulectl deal verify --bundle, so --receipts needs the deal plugin installed; without --receipts it is not needed. Cannot be used with --permalink or --diagnostic")
	build.Flags().String("fetch-endpoint", "", "The holder's origin (https://host) where a case left off a case-book page is fetched from; the page names it in its fetch line. The holder answers fetches only for a sealed page (--seal). Without it the page says it names no endpoint")
	build.Flags().String("holder-checkpoint-key", "", "For a report over a holder's windows (`report derive --chain`) or over case books (`case set seal`): the holder's checkpoint key (64 hex), obtained independently of the bundle. The page states the range or the cases covered; any gap is refused and no page is written")
	build.Flags().String("witness-directory", "", "For a report over windows: a witness directory under which every window's final checkpoint must carry a receipt that verifies under it")
	build.Flags().String("charts", "", "A JSON list of view entries (capsule-viewer docs/design/report-views.md: a calendar or by-period view of chart specs) the page draws over the Result's sealed dataset; the build states each chart's window and values from the dataset and refuses a view the viewer's checker refuses. Cannot be used with --permalink")
	build.Flags().Bool("owner-page", false, "For a settlement report: keep the deals' full records in the page, for the node's owner alone; it says so at its top. Without it the page embeds no record payload. Cannot be used with --seal, --permalink or --diagnostic")
	build.Flags().String("exchanges", "", "With --owner-page, a JSON list of strings, one line naming each exchange, listed at the top of the page")
	build.Flags().String("out", "", "Write the offline report.html here (new file)")
	build.Flags().Bool("permalink", false, "Also mint a viewer permalink over the same embedded bundle")
	build.Flags().String("base-url", cli.DefaultBundleURL, "Bundle viewer base URL for --permalink")
	build.Flags().Bool("dry-run", false, "Write the page marked draft in its report-card/v1 block and mint no permalink")
	build.Flags().Bool("diagnostic", false, "For a bundle that fails verification or is incomplete, write a page marked as a diagnostic page (title, banner and the viewer's failed-bundle callout) instead of none; the command still fails with the bundle's own error. Refused for a bundle that verifies, and with --seal or --permalink")
	build.Flags().StringArray("candidate-key-file", nil, "A public COSE_Key file (CBOR) of the ML-DSA key that signed a record of the bundle, so the record can be checked; repeatable. With --seal the profile's trusted_cose_keys are used as well. This sets no key policy: the file lets a record be verified, it does not show the key is the producer's")
	build.Flags().Bool("seal", false, "Also seal the written page's SHA-256 in the book of --profile, with the bundle digest and the Result root, and checkpoint it; `report check` checks a page against it. A --dry-run page is never sealed")
	build.Flags().Bool("demo", false, "Say on the page that its data is sample data. This is the publisher's own statement and is not in the sealed records, so the bundle does not carry it. Only an Outcomes page over a case set with conversations shows it. Never use it for real data. Cannot be used with --permalink.")
	group.AddCommand(build, reportCheckCommand(), reportFetchCommand(), reportCardsCommand(), reportCheckWordingCommand(), reportDeriveCommand(), reportCoverageCommand())
	return group
}

// reportVerifyCommand is the one command a reader runs to re-check the page
// offline, with nothing but the file and capsulectl: the page is the Evidence
// Bundle, so the core verb reads it (capsule-viewer#532: the viewer core names
// no command, the host passes it as verifierHint). A name with a character the
// shell would read is quoted.
func reportVerifyCommand(out string) string {
	name := filepath.Base(out)
	if !regexp.MustCompile(`^[A-Za-z0-9._-]+$`).MatchString(name) {
		name = "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
	}
	return "capsulectl verify --bundle " + name
}

// readCharts reads the --charts file: a JSON list of view entries, which
// report.Build completes from the sealed dataset and checks.
func readCharts(path string) ([]json.RawMessage, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, cli.InputError("--charts: " + err.Error())
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || len(entries) == 0 {
		return nil, cli.InputError("--charts must be a JSON list of one or more view entries")
	}
	return entries, nil
}

// reportCardsCommand prints the renderer cards a report view may name, so a
// host reads them from this build instead of keeping a copy
// (evidencebook#1243). It reads no profile.
func reportCardsCommand() *cobra.Command {
	return &cobra.Command{Use: "cards", Short: "Print the renderer cards a report may name, sorted (expert; reads no profile)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		return cli.Output(c, map[string]any{"cards": report.Cards()})
	}}
}
