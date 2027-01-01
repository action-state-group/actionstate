package deal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// dealCountersignLong is how to get a countersignature, which the help carries
// since the skill no longer has a page for it (#4508). An x-deal-v0 deal has no
// such path.
const dealCountersignLong = `Verify (and with --entry, attach) a countersignature on this deal's report
bundle and keep it with that bundle. This command sends nothing.

To get one, on an x-deal-v1 deal, and only when the person asks:

  1. Write the withheld form, the file the countersigner is shown:
     capsulectl --profile deal deal report --deal DEAL_ID --bundle bundle.json --withheld
     It names your operator, log and key, and carries each record's time and
     digests and each payment's amount, fees, reference and status.
  2. Ask the countersigner the person chose, whose retention and publication
     policy they accept; it attaches its entry to the file:
     capsulectl --profile deal countersign request --service COUNTERSIGNER_URL --window WINDOW --bundle bundle.json
  3. Verify it and keep it with the deal:
     capsulectl --profile deal deal countersign --deal DEAL_ID --bundle bundle.json --directory DIRECTORY

DIRECTORY lists the countersigners you trust; none is built in. Set it once with
capsulectl profile update --profile deal --countersign-directory DIRECTORY.`

// Every deal receipt names its countersign rung. Today the honest value is
// "not countersigned": the receipt stands on the agent's own seal and any
// witness receipt. A countersignature is a signature by another party over
// one exact Evidence Bundle's digest (the countersign/v1 entries `countersign
// request` and `countersign verify` already handle). capsulectl never sends a
// deal's content anywhere to get one: `deal countersign` only verifies an
// entry over a bundle file this deal produced, and `deal report --from-bundle`
// renders the receipt from that same file, so the signature covers what the
// receipt shows. A countersignature by the producer's own key (a key in the
// profile's trusted_keys, or the one the bundle's producer-key/v1 extension
// declares), or by a key that signs a record in the bundle, is shown as
// NOT INDEPENDENT, never as a countersignature.

// dealCountersignView is the countersign line on the receipt, the report JSON
// and the page. The page renders it as written: it spells no rung of its
// own.
type dealCountersignView struct {
	// Rung is a rung of the grade ladder (gradeLadder) when one is reached:
	// countersigned. Absent otherwise.
	Rung string `json:"rung,omitempty"`
	// Finding is what was found when no rung was reached: a
	// countersignature annotation (gradeAnnotations: self_countersigned,
	// unresolved_signer), or a value that names no rung (gradeNoRung:
	// not_countersigned, unverified, unchecked). The strongest entry decides.
	Finding string `json:"finding,omitempty"`
	Text    string `json:"text"`
	// Note says how this was checked and how to check it again; Flag marks a
	// finding the reader must not mistake for a countersignature.
	Note      string                       `json:"note,omitempty"`
	Flag      bool                         `json:"flag,omitempty"`
	Directory string                       `json:"directory,omitempty"`
	Entries   []cli.CountersignatureReport `json:"entries,omitempty"`
}

const dealNotCountersignedText = "Not countersigned: no other party has signed this record. It stands on the agent's own seal and any witness signature this file carries."

const dealCountersignCheckYourself = "Check it yourself with capsulectl countersign verify FILE --directory DIRECTORY, using a directory you trust."

func dealNotCountersigned() dealCountersignView {
	return dealCountersignView{Finding: "not_countersigned", Text: dealNotCountersignedText}
}

// dealCountersignVerify verifies every countersignature the bundle carries,
// resolving signers in directory, and states the rung. An invalid entry (a
// signature or digest that does not verify) refuses: it is never rendered.
func dealCountersignVerify(ctx context.Context, b map[string]interface{}, directory string, p cli.Profile) (dealCountersignView, error) {
	entries, _ := b["countersignatures"].([]interface{})
	if len(entries) == 0 {
		return dealNotCountersigned(), nil
	}
	if directory == "" {
		return dealCountersignView{}, cli.InputError("the bundle carries countersignatures: --directory is required (a countersigner directory URL or file you choose) to resolve who signed")
	}
	trusted, err := cli.ParseKeys(p.TrustedKeys)
	if err != nil {
		return dealCountersignView{}, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	_, reports, summary, err := cli.VerifyCountersignatures(ctx, client, directory, b, trusted)
	if err != nil {
		return dealCountersignView{}, err
	}
	if err = cli.HasInvalidCountersignature(reports); err != nil {
		return dealCountersignView{}, cli.InputError("refusing to show a countersignature that does not verify: " + err.Error())
	}
	view := dealCountersignView{Directory: directory, Entries: reports}
	var lines []string
	for _, r := range reports {
		lines = append(lines, dealCountersignLine(r))
	}
	switch summary {
	case "resolved":
		view.Rung = "countersigned"
	case "not_independent":
		view.Finding, view.Flag = "self_countersigned", true
	case "unresolved_signer":
		view.Finding = "unresolved_signer"
	case "unverified":
		view.Finding = "unverified"
	default:
		return dealNotCountersigned(), nil
	}
	view.Text = strings.Join(lines, " ")
	view.Note = "Checked by capsulectl when this page was written, against the directory " + directory + ". " + dealCountersignCheckYourself
	return view, nil
}

// dealCountersignLine is one countersignature in plain words.
func dealCountersignLine(r cli.CountersignatureReport) string {
	receipt := ""
	switch r.Receipt {
	case "verified":
		receipt = " Its log signature verifies."
	case "absent":
		receipt = " It carries no log signature."
	case "unverified":
		receipt = " Its log signature does not verify."
	}
	switch r.State {
	case "resolved":
		var checks []string
		for _, c := range r.Checks {
			checks = append(checks, c.Name+": "+c.Result)
		}
		line := fmt.Sprintf("Countersigned by %s, a signer listed in the directory you chose: it signed this exact bundle", r.SignerName)
		if len(checks) > 0 {
			line += ", with its own results (" + strings.Join(checks, ", ") + ")"
		}
		return line + ". It vouches only as far as you trust that directory." + receipt
	case "not_independent":
		return "NOT INDEPENDENT: countersigned by a key that signs a record in this Bundle, or by one named as its producer's. A self-countersignature is not a check by anyone else."
	case "unresolved_signer":
		return fmt.Sprintf("Countersigned by a key the directory you chose does not list (%s): its signer is unknown.", short(r.Signer.KeyID)) + receipt
	default:
		return "A countersignature of a type capsulectl does not check is attached; it is not counted."
	}
}

func short(keyHex string) string {
	if len(keyHex) > 16 {
		return keyHex[:16] + "…"
	}
	return keyHex
}

// dealBundleOf reads a bundle file and requires it to be this deal's own
// report bundle: it verifies, its log is the deal's, its checkpoint is signed
// by the profile's checkpoint key, its root is one of the deal's steps, and
// its x-deal-v0 extension names the deal.
func (s *dealSession) dealBundleOf(path, dealID string, events []sealedEvent) (map[string]interface{}, error) {
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	return s.dealBundleFrom(raw, dealID, events, func(why string) error {
		return cli.InputError("--bundle " + path + " is not this deal's report bundle: " + why + " (write one with `deal report --deal " + dealID + " --bundle FILE`)")
	})
}

// dealBundleCheck is dealBundleOf over a bundle's bytes, a stored
// countersigned bundle's (deal_grade.go).
func (s *dealSession) dealBundleCheck(raw []byte, dealID string, events []sealedEvent) (map[string]interface{}, error) {
	return s.dealBundleFrom(raw, dealID, events, func(why string) error {
		return fmt.Errorf("%w: a stored countersigned bundle is not this deal's report bundle: %s", cli.ErrConflict, why)
	})
}

func (s *dealSession) dealBundleFrom(raw []byte, dealID string, events []sealedEvent, notThis func(why string) error) (map[string]interface{}, error) {
	b, err := cli.DecodeBundleJSON(raw)
	if err != nil {
		return nil, err
	}
	if err = s.verifyProducedBundle(b, true); err != nil {
		return nil, notThis("it does not verify")
	}
	if err = CheckDealStandaloneReport(b); err != nil {
		return nil, notThis("its report does not verify")
	}
	cert, _ := b["completeness_certificate"].(map[string]interface{})
	if fmt.Sprint(cert["log_id"]) != s.dp.LogID {
		return nil, notThis("its log is not this deal's")
	}
	cp, _ := b["checkpoint"].(map[string]interface{})
	statement, err := base64.RawURLEncoding.DecodeString(fmt.Sprint(cp["cose"]))
	if err != nil {
		return nil, notThis("its checkpoint is unreadable")
	}
	if _, err = cli.VerifyCheckpoint(s.dp, statement); err != nil {
		return nil, notThis("its checkpoint is not signed by this profile's checkpoint key")
	}
	root := fmt.Sprint(b["root"])
	found := false
	for _, se := range events {
		found = found || se.CapsuleID == root
	}
	if !found {
		return nil, notThis("its root is not a step of this deal")
	}
	deal := dealReportOf(b)
	if deal["deal_id"] != dealID {
		return nil, notThis("its x-deal-v0 extension names another deal")
	}
	return b, nil
}

// decodeCountersignEntries reads one countersign/v1 entry, or an array of
// them, from a file.
func decodeCountersignEntries(path string) ([]cli.CountersignatureEntry, error) {
	raw, err := cli.ReadInput(path)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimLeft(string(raw), " \t\r\n")
	var entries []cli.CountersignatureEntry
	if strings.HasPrefix(trimmed, "[") {
		err = json.Unmarshal(raw, &entries)
	} else {
		var one cli.CountersignatureEntry
		err = json.Unmarshal(raw, &one)
		entries = []cli.CountersignatureEntry{one}
	}
	if err != nil || len(entries) == 0 {
		return nil, cli.InputError("--entry " + path + " must hold a countersign/v1 entry ({type, signer, over, statement, signature, receipt?}) or an array of them")
	}
	return entries, nil
}

var errNoCountersignDirectory = cli.InputError("--directory is required when the profile names no countersigner directory (profile update --countersign-directory): a countersigner directory URL or file you choose, to resolve who signed")

// countersignBundle is `deal countersign` once b is known to be this deal's
// bundle, read from bundlePath: it attaches the entries at entryPath (when
// given), verifies every countersignature b carries against directory,
// keeps a verified one with the exact bundle it covers, and rewrites
// bundlePath when something was attached.
func (s *dealSession) countersignBundle(c *cobra.Command, dealID string, b map[string]interface{}, bundlePath, entryPath, directory string) error {
	ctx := c.Context()
	if entryPath != "" {
		entries, err := decodeCountersignEntries(entryPath)
		if err != nil {
			return err
		}
		if err = cli.AttachCountersignatures(b, entries); err != nil {
			return err
		}
	}
	view, err := dealCountersignVerify(ctx, b, directory, s.p)
	if err != nil {
		return err
	}
	// Every countersignature that verified is kept with the exact bundle it
	// covers, so a later report states it (deal_grade.go) whichever file the
	// user keeps.
	if view.Finding != "not_countersigned" {
		if err = s.storeCountersigned(ctx, dealID, b); err != nil {
			return err
		}
	}
	out := map[string]any{"deal_id": dealID, "bundle": bundlePath, "countersign": view}
	if entryPath != "" {
		data, err := json.Marshal(b)
		if err != nil {
			return err
		}
		if err = cli.AtomicFile(bundlePath, data, true); err != nil {
			return err
		}
		out["attached"] = true
	}
	cli.Speak(out, s.p, func(w cli.Wording) cli.Narration { return countersignLine(w, view) })
	return cli.Output(c, out)
}

func dealCountersignCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "countersign", Short: "Verify (and with --entry, attach) a countersignature on this deal's report bundle and keep it with that bundle; sends nothing", Long: dealCountersignLong, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		bundlePath, _ := c.Flags().GetString("bundle")
		entryPath, _ := c.Flags().GetString("entry")
		directory, _ := c.Flags().GetString("directory")
		if bundlePath == "" {
			return cli.InputError("--bundle is required: this deal's report bundle file, from `deal report --bundle`")
		}
		// An x-deal-v1 deal checks its bundle against its deal book
		// (deal_v1_countersign.go).
		if v1, err := v1DealOfFlag(c); err != nil {
			return err
		} else if v1 {
			return runV1Countersign(c, bundlePath, entryPath, directory)
		}
		return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
			if directory == "" {
				directory = profileCountersignDirectory(s.p)
			}
			if directory == "" {
				return errNoCountersignDirectory
			}
			b, err := s.dealBundleOf(bundlePath, dealID, events)
			if err != nil {
				return err
			}
			return s.countersignBundle(c, dealID, b, bundlePath, entryPath, directory)
		})
	}}
	cmd.Flags().String("deal", "", dealFlagHelp)
	cmd.Flags().String("bundle", "", "This deal's report bundle file (from `deal report --bundle`)")
	cmd.Flags().String("entry", "", "A countersign/v1 entry (or an array of them) to attach to the bundle once it verifies")
	cmd.Flags().String("directory", "", "Countersigner directory (HTTPS URL or file) used to identify who signed; default: the profile's countersign.directory")
	return cmd
}
