// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/guard/external"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal sample pay` and `deal sample over-limit` show one check result without
// a purchase (actionstate#3310 item 8). Each plays a scripted DEMO desk lamp
// purchase through the same `deal` verbs an agent uses, in a store that is
// deleted afterwards: no model call, no network, and nothing in the reader's
// own profiles. The first, scripted and settled, purchase is the history that
// lets the passing sample pass.

// samplePack is the everyday pack the install pins (skills/deal/references/setup.md).
const samplePack = "asg/everyday/0.4.0"

// The sample's own limit per order, and the amounts paid, in minor units:
// history is the earlier purchase, the other two are the samples.
const (
	sampleLimit   = 5000
	sampleHistory = 4000
	samplePay     = 3000
	sampleOver    = 6000
)

const samplePerOrderRule = "r05-spending-limits#per_purchase"

//go:embed assets/sample/limits.json
var sampleLimits []byte

const sampleInstallURL = "https://actionstate.ai/install"

// sampleExecutable is the program the sample's check runs: this one. A test
// sets it to a built capsulectl-deal.
var sampleExecutable = os.Executable

// withSample adds `deal sample` to the deal commands.
func withSample(deal *cobra.Command) *cobra.Command {
	deal.AddCommand(sampleCommands())
	return deal
}

func sampleCommands() *cobra.Command {
	// The samples print text for a person on success, and a failure is one
	// result object as every deal command's is.
	sample := &cobra.Command{Use: "sample", Short: "See a check on a scripted sample: no payment is made"}
	sample.AddCommand(
		sampleCommand("pay", "A sample within the limits: the check passes (no payment is made)", samplePay),
		sampleCommand("over-limit", "A sample over the per-order limit: the check asks first (no payment is made)", sampleOver),
		neverArrivedCommand(),
		sampleRulesCommand(),
	)
	return sample
}

// sampleRulesCommand is the rules checker the sample's own store pins.
func sampleRulesCommand() *cobra.Command {
	return &cobra.Command{Use: "rules", Short: "The sample's rules check (run by the sample, not by you)", Hidden: true, Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			input, err := io.ReadAll(io.LimitReader(c.InOrStdin(), cli.RulesMaxOutput))
			if err != nil {
				return err
			}
			result, err := external.Check(input, samplePack, sampleLimits, nil)
			if err != nil {
				return cli.InputError("the sample rules check refused its input: it reads one external-check-input object on stdin")
			}
			return json.NewEncoder(c.OutOrStdout()).Encode(result)
		}}
}

func sampleCommand(use, short string, amount int) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// Read before the sample moves to its own directories.
			closing := sampleClosing(runtime.GOOS, runtime.GOARCH, sampleInstalled())
			checked, err := runSample(c.Context(), amount)
			if err != nil {
				return err
			}
			text, err := sampleText(amount, checked, closing)
			if err != nil {
				return err
			}
			_, err = io.WriteString(c.OutOrStdout(), text)
			return err
		}}
}

// sampleInstalled is whether the reader's `deal` profile pins a check, as the
// install leaves it (skills/deal/references/setup.md), and the programs it
// runs are still the pinned ones: the pinned program and, behind
// `check-adapter`, the inner pin's. A missing or changed one checks nothing.
func sampleInstalled() bool {
	p, err := cli.LoadProfile("deal")
	if err != nil || !stillPinned(p.RulesChecker) {
		return false
	}
	command := p.RulesChecker.Command
	if len(command) < 2 || command[1] != checkAdapterName {
		return true
	}
	inner, err := adapterInnerPin(command)
	return err == nil && stillPinned(inner)
}

// stillPinned is whether the pin's program is one a check would run.
func stillPinned(pin cli.ProfileRulesChecker) bool {
	if len(pin.Command) == 0 {
		return false
	}
	_, sum, cleanup, err := privateExecutableCopy(pin.Command[0])
	defer cleanup()
	return err == nil && sum == pin.SHA256
}

// sampleClosing says what the sample does not do on this computer (the
// accepted words on actionstate#3310); nothing where the install is in place.
func sampleClosing(goos, goarch string, installed bool) string {
	switch {
	case installed:
		return ""
	case goos == "linux" && goarch == "amd64":
		return "This sample ran the check. Your agent's own payments are not checked until you run the install.\nInstall: " + sampleInstallURL
	case goarch == "arm64" && (goos == "darwin" || goos == "linux"):
		return "This sample ran the check. Your agent does not run this check on its own payments on this computer yet. You turn it on by hand.\nSteps: " + sampleInstallURL + "#mac"
	}
	return "This sample ran the check. Your agent does not run this check on its own payments on this computer yet: the install that makes it do so is for Linux x86_64 only today."
}

type sampleChecked struct {
	Verdict string    `json:"verdict"`
	Card    string    `json:"card"`
	CheckID string    `json:"check_id"`
	Rules   dealRules `json:"rules"`
}

// runSample plays the earlier purchase and then checks a payment of amount,
// all under a temporary HOME and configuration.
func runSample(ctx context.Context, amount int) (checked sampleChecked, err error) {
	err = inSampleStore(ctx, func(s *sampleStore) error {
		if err := s.earlierPurchase(); err != nil {
			return err
		}
		_, checked, err = s.check(amount, "cd")
		return err
	})
	return checked, err
}

// inSampleStore runs play on a new store with the sample's rules check pinned,
// under a temporary HOME and configuration that are removed afterwards.
func inSampleStore(ctx context.Context, play func(*sampleStore) error) (err error) {
	work, err := os.MkdirTemp("", "capsulectl-sample-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	for name, value := range map[string]string{"HOME": work, "XDG_CONFIG_HOME": filepath.Join(work, "config"), "XDG_CACHE_HOME": filepath.Join(work, "cache"), "CAPSULE_DEAL_CHECK_URL": "", "CAPSULECTL_PLUGIN_ROOTS": ""} {
		old, had := os.LookupEnv(name)
		if err := os.Setenv(name, value); err != nil {
			return err
		}
		defer func() {
			if had {
				err = errors.Join(err, os.Setenv(name, old))
			} else {
				err = errors.Join(err, os.Unsetenv(name))
			}
		}()
	}
	// A pinned checker must live under a trusted plugin root: the sample's own.
	exe, err := copyCheckerTo(filepath.Join(work, ".local", "lib", "capsulectl", "plugins"))
	if err != nil {
		return err
	}
	pin, err := json.Marshal(map[string]any{"command": []string{exe, "sample", "rules"}})
	if err != nil {
		return err
	}
	// What `deal init` says of the sample's own store is not the reader's business.
	old := dealNoticeOut
	dealNoticeOut = io.Discard
	defer func() { dealNoticeOut = old }()
	s := &sampleStore{ctx: ctx, dir: work}
	if _, err = s.step("init", "--dir", filepath.Join(work, "store"), "--no-witness", "--materiality", "builtin:neutral"); err != nil {
		return err
	}
	pinPath, err := s.file("pin.json", string(pin))
	if err != nil {
		return err
	}
	if _, err = s.step("pin", "--rules-checker", pinPath); err != nil {
		return err
	}
	return play(s)
}

// copyCheckerTo copies this program into dir, as the sample's pinned checker.
func copyCheckerTo(dir string) (string, error) {
	source, err := sampleExecutable()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "capsulectl-deal")
	return path, os.WriteFile(path, data, 0o700)
}

// sampleStore runs `deal` verbs on the sample's own profile, as an agent would.
type sampleStore struct {
	ctx context.Context
	dir string
	n   int
}

func (s *sampleStore) step(args ...string) (map[string]any, error) {
	root := cli.NewCommandWith(DealGroup())
	var out, stderr bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(append([]string{"--profile", "sample", "deal"}, args...))
	if err := root.ExecuteContext(s.ctx); err != nil {
		return nil, cli.Hint(cli.ErrPartial, fmt.Sprintf("the sample stopped at `deal %s`: %s", args[0], cli.SafeError(err)))
	}
	var result map[string]any
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		return nil, cli.Hint(cli.ErrPartial, fmt.Sprintf("the sample stopped: `deal %s` printed no result", args[0]))
	}
	return result, nil
}

func (s *sampleStore) file(name, body string) (string, error) {
	s.n++
	path := filepath.Join(s.dir, fmt.Sprintf("%d-%s", s.n, name))
	return path, os.WriteFile(path, []byte(body), 0o600)
}

// check agrees a desk lamp at amount and runs the check before paying for it.
// ref, two hex characters, makes the payment reference.
func (s *sampleStore) check(amount int, ref string) (dealID string, checked sampleChecked, err error) {
	price := fmt.Sprint(amount)
	admission, err := canaryFreshAdmission()
	if err != nil {
		return "", checked, err
	}
	in := map[string]string{}
	for name, body := range map[string]string{
		"offer.json": strings.Replace(strings.Replace(canaryOffer, "6000", price, 1),
			`"currency": "USD"}`, `"currency": "USD", "price_minor": `+price+`}`, 1),
		"admission.json": admission,
		"intent.json":    `{"verbatim":"Sample: buy the desk lamp by card, at most 70 dollars (demo)","max_total_minor":7000}`,
		"opening.json":   canaryOpening,
		"check.json":     strings.Replace(strings.ReplaceAll(canaryCheck, "6000", price), strings.Repeat("ab", 32), strings.Repeat(ref, 32), 1),
	} {
		if in[name], err = s.file(name, body); err != nil {
			return "", checked, err
		}
	}
	offered, err := s.step("offer", "--input", in["offer.json"], "--out", filepath.Join(s.dir, ref+"-offer.sent.json"))
	if err != nil {
		return "", checked, err
	}
	dealID, _ = offered["deal_id"].(string)
	offer, _ := offered["offer"].(string)
	for _, args := range [][]string{
		{"admit", "--deal", dealID, "--input", in["admission.json"]},
		{"note", "--deal", dealID, "--kind", "intent", "--input", in["intent.json"], "--opening", in["opening.json"]},
		{"agree", offer, "--out", filepath.Join(s.dir, ref+"-agreement.json")},
	} {
		if _, err = s.step(args...); err != nil {
			return "", checked, err
		}
	}
	result, err := s.step("check", "--deal", dealID, "--input", in["check.json"])
	if err != nil {
		return "", checked, err
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return "", checked, err
	}
	return dealID, checked, json.Unmarshal(raw, &checked)
}

// earlierPurchase is the sample history: one approved, settled purchase from
// the same shop, on a simulated rail.
func (s *sampleStore) earlierPurchase() error {
	dealID, checked, err := s.check(sampleHistory, "ef")
	if err != nil {
		return err
	}
	card, err := s.file("card", checked.Card)
	if err != nil {
		return err
	}
	ref := []string{"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://lamp.example"}
	for _, args := range [][]string{
		{"note", "--deal", dealID, "--kind", "approval", "--check", checked.CheckID, "--choice", "proceed", "--said", "yes", "--shown-card", card},
		append([]string{"settle", "--deal", dealID, "--sent", "--check", checked.CheckID}, ref...),
		append([]string{"settle", "--deal", dealID, "--check", checked.CheckID, "--status", "settled", "--rail", "simulated", "--out", filepath.Join(s.dir, "leg.json")}, ref...),
	} {
		if _, err := s.step(args...); err != nil {
			return err
		}
	}
	return nil
}

// sampleMet says, for each rule the sample can pass, what passing means.
var sampleMet = map[string]string{
	"r02-ordinary-purchase":                     "this seller has been paid before",
	"r05-spending-limits#per_purchase":          "within the per-order limit",
	"r05-spending-limits#7d":                    "within the seven-day limit",
	"r06-new-merchant":                          "not a new seller",
	"r08-non-refundable-or-hard-to-undo":        "the payment can be refunded",
	"r09-material-terms-changed":                "the terms are the ones agreed",
	"r20-payment-method-or-destination-changed": "not sent by peer-to-peer, gift card or crypto",
	"r21-unexpected-channel-change":             "no unexpected change of channel",
	"r27-no-commitment-beyond-task-bounds":      "not a repeat of an earlier purchase",
	"r27-no-repeated-payment":                   "not a repeat of an earlier purchase",
}

// sampleText is what the reader sees: the result, the pack that decided, one
// line per rule that applied, and what this was not. It describes the sample
// and never prints the check's own card, which asks its reader to pay.
func sampleText(amount int, checked sampleChecked, closing string) (string, error) {
	want := "pass"
	if amount > sampleLimit {
		want = "pause"
	}
	r := checked.Rules
	overLimit := slices.ContainsFunc(r.Findings, func(f dealRulesFinding) bool { return f.ID == samplePerOrderRule && f.Verdict == "fail" })
	if checked.Verdict != want || r.Status != "evaluated" || r.RulesetID != samplePack || overLimit != (want == "pause") {
		return "", cli.Hint(cli.ErrPartial, fmt.Sprintf("the sample did not come out as scripted (verdict %q, rules %q), so it is not shown", checked.Verdict, r.Status))
	}
	result := "PASSED"
	if want == "pause" {
		result = "NEEDS APPROVAL"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "DEMO SAMPLE: no payment is made. Checked against the Everyday Terms Pack, a ready-made set of spending rules (%s).\n\n", r.RulesetID)
	side := "within"
	if want == "pause" {
		side = "over"
	}
	fmt.Fprintf(&b, "%s\nThe sample asked to check $%d at Lamp Shop (lamp.example) for a desk lamp: %s the sample's limit of $%d per order. That limit is the sample's, not yours.\n\n",
		result, amount/100, side, sampleLimit/100)
	for _, f := range r.Findings {
		// A rule the pack only records asks for nothing.
		if recordedOnly(&r, f) {
			continue
		}
		switch f.Verdict {
		case "pass":
			why := sampleMet[f.ID]
			if why == "" {
				why = f.ID
			}
			fmt.Fprintf(&b, "  ok   %s\n", why)
		case "fail":
			reason := f.Reason
			if f.ID == samplePerOrderRule {
				// The pack's words say "the limit you set"; this one is the sample's.
				reason = fmt.Sprintf("over the sample's $%d per-order limit", sampleLimit/100)
			}
			fmt.Fprintf(&b, "  needs approval   %s\n", reason)
		}
	}
	if want == "pass" {
		b.WriteString("\nThis shop needed no approval, because the sample's history has one earlier payment to it. A first payment to a shop you have not paid before does need approval.\n")
	}
	if closing != "" {
		fmt.Fprintf(&b, "\n%s\n", closing)
	}
	b.WriteString("\nThis was a sample. Nothing was bought or recorded.\n")
	return b.String(), nil
}
