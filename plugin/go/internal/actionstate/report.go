// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// capsulectlBinary is the core that handed this plugin its command line
// (CAPSULECTL_BIN), else the one on PATH. report calls it for the steps the
// core owns: the disclosed bundle and the pages built with the modules the
// installed plugins offer.
func capsulectlBinary() (string, error) {
	if b := os.Getenv("CAPSULECTL_BIN"); b != "" {
		return b, nil
	}
	b, err := exec.LookPath("capsulectl")
	if err != nil {
		return "", cli.InputError("report calls capsulectl, which is not on PATH")
	}
	return b, nil
}

func runCore(ctx context.Context, bin, profile string, args ...string) error {
	cmd := exec.CommandContext(ctx, bin, append([]string{"--profile", profile}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return cli.InputError(fmt.Sprintf("capsulectl %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(out))))
	}
	return nil
}

// numbered is the suffix a run's files take: "" for the first run, else -N
// for the first N from 2 for which none of the files (each "name.ext") exists
// in dir with -N before its extension.
func numbered(dir string, files ...string) string {
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = fmt.Sprintf("-%d", n)
		}
		free := true
		for _, f := range files {
			ext := filepath.Ext(f)
			if _, err := os.Lstat(filepath.Join(dir, strings.TrimSuffix(f, ext)+suffix+ext)); err == nil {
				free = false
			}
		}
		if free {
			return suffix
		}
	}
}

// ruleLists names each rule from its id under what Action State does with it.
// A rule the pack declares but does not measure, one whose check a purchase
// cannot fail, and one this plugin does not run are in none of the three
// lists: nothing enforces them on a purchase. The table still shows them.
func ruleLists(cmp comparison, p pack.Pack) (can, ask, never []string) {
	skip := guard.NotCheckedOnPurchases(p)
	for id := range guard.NotYetRunRules(p) {
		skip[id] = true
	}
	for i, row := range cmp.Rows {
		if p.Rules[i].Declared || skip[row.RuleID] || row.ActionState.Assurance != "ENFORCED" {
			continue
		}
		name := RuleName(row.RuleID)
		switch row.ActionState.Disposition {
		case "DO":
			can = append(can, name)
		case "ASK":
			ask = append(ask, name)
		case "NEVER":
			never = append(never, name)
		}
	}
	return can, ask, never
}

// readyMessage is the closing message: the spending limits, then what it can
// do, asks first and will not do.
func readyMessage(cmp comparison, p pack.Pack, limits string, receipts bool) string {
	can, ask, never := ruleLists(cmp, p)
	var b strings.Builder
	b.WriteString("Action State is ready.\n\n")
	b.WriteString(limits + "\n")
	for _, list := range []struct {
		title string
		items []string
	}{{"Can do", can}, {"Asks you first", ask}, {"Will not do it", never}} {
		if len(list.items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n%s:\n", list.title)
		for _, it := range list.items {
			fmt.Fprintf(&b, "- %s\n", it)
		}
	}
	if receipts {
		b.WriteString("\nFrom now on, each purchase, booking, signature, cancellation or sharing of your details gets a receipt showing what you asked for, what was proposed, what you approved and what happened.\n")
	}
	b.WriteString("\n- **See my rules:** ask for them, and the full table is shown here.\n- **See the report:** ask for it, and you are given its file to open in a browser. This page checks that nothing in it was changed. A full check of every signature takes one more step, and I can run it for you.\n")
	return b.String()
}

// statedLimits is the closing message's line about spending limits: the limits
// themselves only while the pinned rules check applies them.
func statedLimits(exe string, packs Packs, limits string) string {
	if state := rulesState(exe, packs); state != "" {
		return state
	}
	return limits
}

// ownExecutable is this plugin's own file, as the rules checker pin names it.
func ownExecutable() string {
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe
}

// rulesState says what stands for the spending limits the closing message
// states: "" while a buyer's purchase is checked against them, else the one
// sentence for the state the deal profile's rules check is in. exe is this
// plugin's own file. It is stricter than the install check's pin test, which
// asks only whether the pin is the install's.
func rulesState(exe string, packs Packs) string {
	p, err := cli.LoadProfile(dealProfile)
	if err != nil {
		if path, perr := cli.ProfilePath(dealProfile); perr == nil {
			if _, serr := os.Lstat(path); serr == nil {
				return rulesWouldNotRun
			}
		}
		return limitsNotChecked
	}
	rc := p.RulesChecker
	if len(rc.Command) == 0 {
		return limitsNotChecked
	}
	if rc.Protocol == cli.CheckProtocol {
		// A contract pin other than check-adapter configures no rules checker.
		if len(rc.Command) < 2 || rc.Command[1] != "check-adapter" {
			return limitsNotChecked
		}
		var ok bool
		if rc, ok = adaptedChecker(rc); !ok {
			return rulesWouldNotRun
		}
	}
	// A deal check runs only an executable under a trusted plugin root.
	if len(rc.Command) == 0 || rc.SHA256 == "" {
		return rulesWouldNotRun
	}
	checked, err := cli.CheckedTrustedPath(rc.Command[0])
	if err != nil || rc.SHA256 != fileSHA(checked) {
		return rulesWouldNotRun
	}
	if _, err := cli.RulesTimeout(rc.Timeout); err != nil {
		return rulesWouldNotRun
	}
	// The deal check runs what the command resolves to, so that is compared.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if checked != exe || filepath.Base(exe) != "capsulectl-actionstate" {
		return rulesOwnLimits
	}
	var args []string
	switch {
	case len(rc.Command) >= 4 && slices.Equal(rc.Command[1:4], []string{"check", "--emit", "external-check-result/v0"}):
		args = rc.Command[4:]
	case len(rc.Command) >= 3 && slices.Equal(rc.Command[1:3], []string{"guard", "check"}):
		args = rc.Command[3:]
	default:
		return rulesWouldNotRun
	}
	// The flags are read as `guard check` reads them.
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	named := fs.String("pack", "", "")
	limitsFile := fs.String("limits", "", "")
	unchecked := fs.String("unchecked-caps", "", "")
	fs.Bool("matched-capsule-id", false, "")
	if fs.Parse(args) != nil || fs.NArg() > 0 {
		return rulesWouldNotRun
	}
	var rolePack string
	var roleDigests []string
	// A deal check sends the checker a pin only for a profile that pins roles.
	if len(rc.Roles) > 0 {
		role := rc.ForRole("buyer")
		rolePack, roleDigests = role.Pack, role.PinnedDigests()
	}
	chosen, ok := checkersPack(*named, rolePack, roleDigests)
	if !ok {
		return rulesWouldNotRun
	}
	buyer := rc.ForRole("buyer")
	if accepted := buyer.PinnedDigests(); len(accepted) > 0 && !slices.Contains(accepted, chosen.DefinitionDigest) {
		return rulesWouldNotRun
	}
	if !engineTakes(chosen, *limitsFile, *unchecked) {
		return rulesWouldNotRun
	}
	if *unchecked != "" {
		// A period still checked would make "is not" false.
		if !slices.Contains(strings.Split(*unchecked, ","), "window") {
			return rulesOwnLimits
		}
		return rulesLeaveLimitsOut
	}
	if *limitsFile != "" && setsCaps(chosen, *limitsFile) {
		return rulesOwnLimits
	}
	theirs, terr := guard.PurchaseLimits(chosen)
	stated, serr := guard.PurchaseLimits(packs.Buyer)
	if terr != nil || serr != nil || theirs != stated {
		return rulesOwnLimits
	}
	return ""
}

// adaptedChecker is the rules checker a `check-adapter` contract pin runs, read
// as the deal check reads it (deal/go, check_plugin.go adapterInnerPin, which
// this module cannot import): the inner pin file, held to the SHA-256 the
// adapter's arguments state. Any other contract pin runs no rules checker.
func adaptedChecker(outer cli.ProfileRulesChecker) (cli.ProfileRulesChecker, bool) {
	var none cli.ProfileRulesChecker
	if outer.Protocol != cli.CheckProtocol || len(outer.Command) < 2 || outer.Command[1] != "check-adapter" {
		return none, false
	}
	// The outer pin's own hash gates the send alone: a deal check runs the
	// inner checker, whatever the adapter's file is now.
	fs := pflag.NewFlagSet("check-adapter", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	file := fs.String("inner-pin", "", "")
	sum := fs.String("inner-pin-sha256", "", "")
	if fs.Parse(outer.Command[2:]) != nil || fs.NArg() > 0 || !filepath.IsAbs(*file) {
		return none, false
	}
	if fileSHA(*file) != *sum {
		return none, false
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		return none, false
	}
	var f struct {
		Command           []string `json:"command"`
		SHA256            string   `json:"sha256"`
		Timeout           string   `json:"timeout"`
		Kind              string   `json:"kind"`
		DefinitionDigest  string   `json:"definition_digest"`
		DefinitionDigests []string `json:"definition_digests"`
		Roles             map[string]struct {
			Pack              string   `json:"pack"`
			DefinitionDigest  string   `json:"definition_digest"`
			DefinitionDigests []string `json:"definition_digests"`
		} `json:"roles"`
	}
	if cli.DecodeJSONAs("the adapter's inner pin", raw, &f) != nil {
		return none, false
	}
	inner := cli.ProfileRulesChecker{Command: f.Command, SHA256: f.SHA256, Timeout: f.Timeout,
		DefinitionDigest: f.DefinitionDigest, DefinitionDigests: f.DefinitionDigests}
	if len(f.DefinitionDigests) > 0 {
		inner.DefinitionDigest = ""
	}
	for role, r := range f.Roles {
		if inner.Roles == nil {
			inner.Roles = map[string]cli.ProfileRulesRole{}
		}
		inner.Roles[role] = cli.ProfileRulesRole(r)
	}
	return inner, true
}

// engineTakes says whether the check would start with these limits and unchecked
// caps periods on the chosen pack, asked of the engine the check runs.
func engineTakes(chosen pack.Pack, limitsFile, unchecked string) bool {
	e, err := guard.NewEngine(chosen)
	if err != nil {
		return false
	}
	if limitsFile != "" {
		raw, err := os.ReadFile(limitsFile)
		if err != nil {
			return false
		}
		prof, err := guard.DecodeProfile(raw)
		if err != nil {
			return false
		}
		if e, err = e.WithPersonProfile(prof); err != nil {
			return false
		}
	}
	if unchecked == "" {
		return true
	}
	var keys []string
	for _, period := range strings.Split(unchecked, ",") {
		switch period {
		case "per_action":
			keys = append(keys, guard.CapsKeyPerAction)
		case "window":
			keys = append(keys, guard.CapsKeyWindow)
		default:
			return false
		}
	}
	_, err = e.WithUncheckedCaps(keys...)
	return err == nil
}

// setsCaps says whether the limits file, which engineTakes accepted, sets a
// spending cap on purchases for the chosen pack. One that sets none leaves the
// pack's own, which the closing message states.
func setsCaps(chosen pack.Pack, limitsFile string) bool {
	raw, err := os.ReadFile(limitsFile)
	if err != nil {
		return true
	}
	prof, err := guard.DecodeProfile(raw)
	if err != nil {
		return true
	}
	// A profile names a pack without its version.
	name := chosen.ID[:max(strings.LastIndex(chosen.ID, "/"), 0)]
	for _, byClass := range prof.Packs[name].Caps {
		if _, set := byClass["money.purchase"]; set {
			return true
		}
	}
	return false
}

// checkersPack is the pack the check would choose for a buyer, as the engine
// chooses it: the --pack named, else the pack the buyer role's pin names, else
// the engine's own buyer default (kept when the pin's digests allow it).
func checkersPack(named, rolePack string, roleDigests []string) (pack.Pack, bool) {
	id := named
	if id == "" {
		id = rolePack
	}
	def, err := pack.LoadEveryday041()
	if err != nil {
		return pack.Pack{}, false
	}
	if id == "" && (len(roleDigests) == 0 || slices.Contains(roleDigests, def.DefinitionDigest)) {
		return def, true
	}
	for _, e := range pack.Embedded() {
		p, err := e.Load()
		if err != nil {
			continue
		}
		if (id == "" || p.ID == id) && (named != "" || len(roleDigests) == 0 || slices.Contains(roleDigests, p.DefinitionDigest)) {
			return p, true
		}
	}
	return pack.Pack{}, false
}

func reportCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Write the rules report: the record bundle, its page and the closing message",
		Args:  cli.NoArgs,
		RunE:  runReport,
	}
	cmd.Flags().String("from", "", "The folder `rules compare` wrote")
	cmd.Flags().String("out-dir", "", "The folder for report.json, report.html and ready.md")
	cmd.Flags().Bool("receipts", false, "The purchase-receipt side is installed: the closing message says receipts follow")
	cmd.Flags().String("served-root", "", "\"\" writes only the next closing message (ready-N.md) and builds nothing. This plugin attaches no page, so any other value changes nothing")
	cmd.Flags().Bool("json", false, "Print the result as one JSON object")
	return cmd
}

// checkRulesMatch is checkComparison's pack part, for a report: the same pack,
// and each row the pack's own rule with its disposition and mechanism.
func checkRulesMatch(cmp comparison, p pack.Pack) error {
	if cmp.Pack.PackID != p.ID || cmp.Pack.DefinitionDigest != p.DefinitionDigest {
		return fmt.Errorf("it names the pack %s %s, not %s %s", cmp.Pack.PackID, cmp.Pack.DefinitionDigest, p.ID, p.DefinitionDigest)
	}
	if len(cmp.Rows) != len(p.Rules) {
		return fmt.Errorf("it has %d rows, the pack has %d", len(cmp.Rows), len(p.Rules))
	}
	for i, row := range cmp.Rows {
		rule := p.Rules[i]
		if row.RuleID != rule.ID || row.ActionState.Disposition != rule.DefaultDisposition || row.ActionState.Assurance != string(rule.Implementation()) {
			return fmt.Errorf("row %d is not the pack's rule %s", i+1, rule.ID)
		}
	}
	return nil
}

func runReport(c *cobra.Command, _ []string) error {
	from, _ := c.Flags().GetString("from")
	outDir, _ := c.Flags().GetString("out-dir")
	receipts, _ := c.Flags().GetBool("receipts")
	root, _ := c.Flags().GetString("served-root")
	if from == "" || outDir == "" {
		return cli.InputError("report needs --from and --out-dir")
	}
	prof, err := cli.Selected(c)
	if err != nil {
		return err
	}
	var sealed sealedRecord
	if raw, err := os.ReadFile(filepath.Join(from, sealedFile)); err != nil {
		return cli.InputError(from + " holds no " + sealedFile + ": run `rules compare` first")
	} else if err = strictDecode(raw, &sealed); err != nil {
		return cli.InputError(filepath.Join(from, sealedFile) + " is not what `rules compare` writes")
	}
	if held, lerr := holdsLimits(c.Context(), prof); lerr != nil {
		return lerr
	} else if held {
		return cli.InputError("the " + prof.Name + " record holds spending limits you set; this plugin cannot read them yet, so it makes no report that would state the starting limits instead")
	}
	if sealed.Profile != prof.Name {
		return cli.InputError("the comparison was sealed in profile " + sealed.Profile + ", not " + prof.Name)
	}
	cmpRaw, err := os.ReadFile(filepath.Join(from, "comparison.json"))
	if err != nil {
		return cli.InputError(from + " holds no comparison.json")
	}
	var cmp comparison
	if err = strictDecode(cmpRaw, &cmp); err != nil || sha256Hex(cmpRaw) != sealed.ComparisonSHA256 {
		return cli.InputError("the comparison in " + from + " is not the one that was sealed")
	}
	packs, err := LoadPacks()
	if err != nil {
		return err
	}
	if err = checkRulesMatch(cmp, packs.Buyer); err != nil {
		return cli.InputError("the comparison in " + from + " does not match the installed rules: " + err.Error())
	}
	if ok, rerr := recordHolds(c.Context(), prof, sealed.CapsuleID, cmpRaw); rerr != nil {
		return rerr
	} else if !ok {
		return cli.InputError("the record " + sealed.CapsuleID + " in " + prof.Name + " is not this comparison's")
	}
	limits, err := spendingLimitsLine(packs.Buyer)
	if err != nil {
		return cli.InputError("the installed rules set no spending limit to state: " + err.Error())
	}
	limits = statedLimits(ownExecutable(), packs, limits)
	if err = os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	abs, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	res := map[string]any{"voice": "report"}

	// With --served-root "", nothing is sealed or built: only the next closing
	// message, written for a message with no attachment.
	if c.Flags().Changed("served-root") && root == "" {
		suffix := numbered(abs, "ready.md")
		return writeReady(c, res, abs, suffix, readyMessage(cmp, packs.Buyer, limits, receipts))
	}

	bin, err := capsulectlBinary()
	if err != nil {
		return err
	}
	suffix := numbered(abs, "report.json", "report.html", "ready.md")
	bundle := filepath.Join(abs, "report"+suffix+".json")
	page := filepath.Join(abs, "report"+suffix+".html")
	ctx := c.Context()
	// The bundle proves the records through a checkpoint, so one is cut first.
	if err = runCore(ctx, bin, prof.Name, "cll", "checkpoint", "create"); err != nil {
		return err
	}
	if err = runCore(ctx, bin, prof.Name, "disclose", "--root", sealed.CapsuleID, "--closure-depth", "2", "--out", bundle); err != nil {
		return err
	}
	if err = runCore(ctx, bin, prof.Name, "presentation", "build", "--bundle", bundle, "--out", page); err != nil {
		return err
	}
	res["report_json"], res["report_html"] = bundle, page
	return writeReady(c, res, abs, suffix, readyMessage(cmp, packs.Buyer, limits, receipts))
}

// writeReady writes ready[-N].md and prints the result: the lines the install
// page reads (Closing message:) or, with
// --json, the same as members with the closing message as `say`.
func writeReady(c *cobra.Command, res map[string]any, dir, suffix, message string) error {
	path := filepath.Join(dir, "ready"+suffix+".md")
	if err := writeNew(path, []byte(message), 0o644); err != nil {
		return err
	}
	res["ready_md"], res["say"] = path, strings.TrimRight(message, "\n")
	if asJSON, _ := c.Flags().GetBool("json"); asJSON {
		return cli.Output(c, res)
	}
	out := c.OutOrStdout()
	var lines []string
	if p, ok := res["report_html"].(string); ok {
		lines = append(lines, "Report: "+p)
	}
	lines = append(lines, "Closing message: "+path)
	_, err := fmt.Fprintln(out, strings.Join(lines, "\n"))
	return err
}
