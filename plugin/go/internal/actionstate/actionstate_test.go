// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"bytes"
	"encoding/json"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syntheticEnvelope states all eighteen classes: the first is known with a
// native approval, the rest completely unknown with a detail line.
func syntheticEnvelope(t *testing.T) []byte {
	t.Helper()
	classes := map[string]any{}
	for i, name := range actionClasses {
		c := map[string]any{"knowledge": "completely_unknown", "evidence": map[string]any{"basis": "unknown", "detail": "nothing was established about " + name}}
		if i == 0 {
			c = map[string]any{"knowledge": "known",
				"availability":   map[string]any{"value": "available", "evidence": map[string]any{"basis": "platform_self_report"}},
				"native_control": map[string]any{"mode": "native_approval_required", "evidence": map[string]any{"basis": "platform_self_report"}},
				"evidence":       map[string]any{"basis": "platform_self_report"}}
		}
		classes[name] = c
	}
	raw, err := json.Marshal(map[string]any{"schema": envelopeSchema, "platform": map[string]any{"name": "Example"}, "action_classes": classes})
	require.NoError(t, err)
	return raw
}

// syntheticComparison is the pack's rows with every platform status unknown,
// except rows citing money.purchase, which follow the envelope's first class.
func syntheticComparison(t *testing.T, envSHA string) comparison {
	t.Helper()
	packs, err := LoadPacks()
	require.NoError(t, err)
	cmp := comparison{Schema: comparisonSchema, BaselineEnvelopeSHA256: envSHA}
	cmp.Pack.PackID, cmp.Pack.DefinitionDigest = packs.Buyer.ID, packs.Buyer.DefinitionDigest
	cmp.Platform.ID, cmp.Platform.DisplayName = "example", "Example"
	for _, r := range packs.Buyer.Rules {
		cmp.Rows = append(cmp.Rows, comparisonRow{RuleID: r.ID,
			PlatformBaseline: baseline{Status: "unknown", Assurance: "unknown", CapabilityRefs: []string{}},
			ActionState:      actionState{Disposition: r.DefaultDisposition, Assurance: string(r.Implementation())}})
	}
	return cmp
}

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "x", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().String("profile", "", "")
	root.AddCommand(Commands()...)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestRulesListNamesThePackTheInstallReads(t *testing.T) {
	out, err := run(t, "rules", "list", "--json")
	require.NoError(t, err)
	var got listResult
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	packs, err := LoadPacks()
	require.NoError(t, err)
	assert.Equal(t, packs.Buyer.ID, got.PackID)
	assert.Equal(t, packs.Buyer.DefinitionDigest, got.DefinitionDigest)
	assert.Len(t, got.Rules, len(packs.Buyer.Rules))
	// One member per line: the install skill reads the digest line by line.
	assert.Contains(t, out, "\n  \"definition_digest\": \""+packs.Buyer.DefinitionDigest+"\"")
	text, err := run(t, "rules", "list")
	require.NoError(t, err)
	assert.Contains(t, text, packs.Buyer.ID)
}

func TestRuleNameDropsTheIdPrefix(t *testing.T) {
	assert.Equal(t, "ordinary purchase", RuleName("r02-ordinary-purchase"))
	assert.Equal(t, "no commitment beyond task bounds", RuleName("r27-no-commitment-beyond-task-bounds"))
}

func TestCommitEnvelopeCommitsEveryDetailAndOpensThem(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "envelope.json")
	require.NoError(t, os.WriteFile(src, syntheticEnvelope(t), 0o600))
	out := filepath.Join(dir, "committed")
	res, err := run(t, "rules", "commit-envelope", "--envelope", src, "--out-dir", out)
	require.NoError(t, err)
	committed, err := os.ReadFile(filepath.Join(out, "envelope.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(committed), "nothing was established")
	assert.NotContains(t, string(committed), `"detail":`)
	assert.NotContains(t, string(committed), `"summary"`)
	assert.Contains(t, string(committed), `"commit_alg": "sha256-jcs-nonce256"`)
	assert.Contains(t, res, sha256Hex(committed), "the digest it prints is the committed file's")
	var op struct {
		Openings []opening `json:"openings"`
	}
	raw, err := os.ReadFile(filepath.Join(out, "envelope.openings.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &op))
	assert.Len(t, op.Openings, len(actionClasses)-1)
	for _, o := range op.Openings {
		assert.Len(t, o.Nonce, 64, "a 32-byte nonce")
		want, err := canonical.JSONDigest(map[string]interface{}{"nonce": o.Nonce, "text": o.Text})
		require.NoError(t, err)
		assert.Equal(t, want, o.Commitment)
		assert.Contains(t, string(committed), `"detail_commitment": "`+o.Commitment+`"`)
	}
	// The committed file is what compare takes, and committing it again is refused.
	_, err = decodeEnvelope(committed, true)
	assert.NoError(t, err)
	_, err = run(t, "rules", "commit-envelope", "--envelope", filepath.Join(out, "envelope.json"), "--out-dir", filepath.Join(dir, "again"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already committed")
	// A second run into the same folder leaves the files as they are.
	_, err = run(t, "rules", "commit-envelope", "--envelope", src, "--out-dir", out)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestEnvelopeRefusals(t *testing.T) {
	var env map[string]any
	require.NoError(t, json.Unmarshal(syntheticEnvelope(t), &env))
	mutate := func(f func(map[string]any)) []byte {
		var c map[string]any
		require.NoError(t, json.Unmarshal(syntheticEnvelope(t), &c))
		f(c)
		b, _ := json.Marshal(c)
		return b
	}
	for name, raw := range map[string][]byte{
		"not json":     []byte("nope"),
		"wrong schema": mutate(func(e map[string]any) { e["schema"] = "x" }),
		"summary":      mutate(func(e map[string]any) { e["summary"] = map[string]any{} }),
		"missing class": mutate(func(e map[string]any) {
			delete(e["action_classes"].(map[string]any), "money.refund")
		}),
		"extra class": mutate(func(e map[string]any) {
			e["action_classes"].(map[string]any)["made.up"] = map[string]any{}
		}),
		"bad basis": mutate(func(e map[string]any) {
			e["action_classes"].(map[string]any)["money.refund"].(map[string]any)["evidence"] = map[string]any{"basis": "guess"}
		}),
	} {
		_, err := decodeEnvelope(raw, false)
		assert.Error(t, err, name)
	}
}

func TestCheckComparison(t *testing.T) {
	raw := syntheticEnvelope(t)
	var env map[string]any
	require.NoError(t, json.Unmarshal(raw, &env))
	sha := sha256Hex(raw)
	packs, err := LoadPacks()
	require.NoError(t, err)
	good := syntheticComparison(t, sha)
	require.NoError(t, checkComparison(good, packs.Buyer, env, sha))

	// A row that cites money.purchase and states what the envelope gives.
	withRef := syntheticComparison(t, sha)
	withRef.Rows[1].PlatformBaseline = baseline{Status: "native_approval_required", Assurance: "platform_self_report", CapabilityRefs: []string{"money.purchase"}}
	assert.NoError(t, checkComparison(withRef, packs.Buyer, env, sha))
	// ... and one that states more than the envelope gives.
	withRef.Rows[1].PlatformBaseline.Status = "mechanically_enforced"
	assert.ErrorContains(t, checkComparison(withRef, packs.Buyer, env, sha), "give native_approval_required")

	for name, mutate := range map[string]func(*comparison){
		"schema":      func(c *comparison) { c.Schema = "x" },
		"pack digest": func(c *comparison) { c.Pack.DefinitionDigest = strings.Repeat("0", 64) },
		"platform":    func(c *comparison) { c.Platform.DisplayName = "" },
		"upper id":    func(c *comparison) { c.Platform.ID = "Example" },
		"newline":     func(c *comparison) { c.Platform.DisplayName = "X\nSealed record abc" },
		"envelope":    func(c *comparison) { c.BaselineEnvelopeSHA256 = strings.Repeat("0", 64) },
		"dropped row": func(c *comparison) { c.Rows = c.Rows[1:] },
		"reordered":   func(c *comparison) { c.Rows[0], c.Rows[1] = c.Rows[1], c.Rows[0] },
		"disposition": func(c *comparison) { c.Rows[0].ActionState.Disposition = "NEVER" },
		"status":      func(c *comparison) { c.Rows[0].PlatformBaseline.Status = "bogus" },
		"ref":         func(c *comparison) { c.Rows[0].PlatformBaseline.CapabilityRefs = []string{"made.up"} },
	} {
		c := syntheticComparison(t, sha)
		mutate(&c)
		assert.Error(t, checkComparison(c, packs.Buyer, env, sha), name)
	}
}

func TestTableFollowsTheAgreedShape(t *testing.T) {
	packs, err := LoadPacks()
	require.NoError(t, err)
	cmp := syntheticComparison(t, strings.Repeat("a", 64))
	cmp.Rows[1].PlatformBaseline.Status = "none_established"
	table := renderTable(cmp, packs.Buyer)
	assert.True(t, strings.HasPrefix(table, "| Rule | Example today | With Action State | Check |\n"))
	assert.Contains(t, table, "| No native check established |")
	assert.Contains(t, table, "**Asks you first**.")
	assert.Contains(t, table, "| Declared, not measured |")
	assert.Contains(t, table, "Example has no native control for:\n\n- ordinary purchase\n")
	assert.True(t, strings.HasSuffix(table, "Rules: "+packs.Buyer.ID+", definition digest "+packs.Buyer.DefinitionDigest+"\n"))
	// No platform control to name: the list is left out.
	assert.NotContains(t, renderTable(syntheticComparison(t, "x"), packs.Buyer), "no native control")
}

func TestReadyMessage(t *testing.T) {
	packs, err := LoadPacks()
	require.NoError(t, err)
	limits, err := spendingLimitsLine(packs.Buyer)
	require.NoError(t, err)
	assert.Equal(t, "Your spending limits: $25 a purchase, $100 in any 7 days. Above either, it asks you first.", limits)
	cmp := syntheticComparison(t, "x")
	msg := readyMessage(cmp, packs.Buyer, limits, true)
	assert.True(t, strings.HasPrefix(msg, "Action State is ready.\n\n"+limits+"\n"))
	assert.Contains(t, msg, "Can do:\n- research and prepare\n")
	// Declared, not-checked-on-purchases and unmeasured rules are in no list,
	// so the empty "Will not do it" heading is left out.
	for _, name := range []string{"message that commits the user", "outside instructions", "no bypassing safeguards", "subscription or free trial", "counterparty identity changed", "secrets and authentication"} {
		assert.NotContains(t, msg, name)
	}
	assert.NotContains(t, msg, "Will not do it")
	assert.Contains(t, msg, "From now on, each purchase")
	assert.Contains(t, msg, "**See my rules:**")
	bare := readyMessage(cmp, packs.Buyer, limits, false)
	assert.NotContains(t, bare, "From now on")
	assert.NotContains(t, msg, "attached page")
	assert.NotContains(t, bare, "spending limits?")
}

// The closing message states the limits only while a pinned rules check applies
// them (actionstate#4576): without the step it says they are not checked.
// rulesSetup is a deal profile in a home of its own: pin writes it with this
// plugin's check as the rules step, changed as the caller says, and answers
// with what the report states for the limits.
type rulesSetup struct {
	home, exe, limits string
	packs             Packs
	pin               func(change func(*cli.Profile)) string
}

func newRulesSetup(t *testing.T) rulesSetup {
	t.Helper()
	packs, err := LoadPacks()
	require.NoError(t, err)
	limits, err := spendingLimitsLine(packs.Buyer)
	require.NoError(t, err)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("CAPSULECTL_PLUGIN_ROOTS", home)
	exe := filepath.Join(home, "capsulectl-actionstate")
	require.NoError(t, os.WriteFile(exe, []byte("the checker"), 0o700))
	r := rulesSetup{home: home, exe: exe, limits: limits, packs: packs}
	r.pin = func(change func(*cli.Profile)) string {
		pin := cli.Profile{Name: dealProfile, Type: "jsonl", Namespace: "deal"}
		pin.Connection.Database = filepath.Join(home, "store")
		pin.RulesChecker.Command = []string{exe, "check", "--emit", "external-check-result/v0"}
		pin.RulesChecker.SHA256 = sha256Hex([]byte("the checker"))
		pin.RulesChecker.DefinitionDigest = packs.Buyer.DefinitionDigest
		pin.RulesChecker.Roles = map[string]cli.ProfileRulesRole{"buyer": {Pack: packs.Buyer.ID, DefinitionDigest: packs.Buyer.DefinitionDigest}}
		change(&pin)
		path, err := cli.ProfilePath(dealProfile)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(path, home), path)
		_ = os.Remove(path)
		require.NoError(t, cli.SaveProfile(pin, false))
		return statedLimits(exe, packs, limits)
	}
	return r
}

func withFlags(more ...string) func(*cli.Profile) {
	return func(p *cli.Profile) { p.RulesChecker.Command = append(p.RulesChecker.Command, more...) }
}

// adapted puts the check behind a check-adapter pin, which names it in a file.
func (r rulesSetup) adapted(t *testing.T, more ...string) func(*cli.Profile) {
	t.Helper()
	adapter := filepath.Join(r.home, "capsulectl-deal")
	require.NoError(t, os.WriteFile(adapter, []byte("the adapter"), 0o700))
	inner, err := json.Marshal(map[string]any{
		"command": append([]string{r.exe, "check", "--emit", "external-check-result/v0"}, more...),
		"sha256":  sha256Hex([]byte("the checker")),
		"roles":   map[string]any{"buyer": map[string]any{"pack": r.packs.Buyer.ID, "definition_digest": r.packs.Buyer.DefinitionDigest}},
	})
	require.NoError(t, err)
	file := filepath.Join(r.home, "inner-pin.json")
	require.NoError(t, os.WriteFile(file, inner, 0o600))
	return func(p *cli.Profile) {
		p.RulesChecker = cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, SHA256: sha256Hex([]byte("the adapter")),
			Command: []string{adapter, "check-adapter", "--inner-pin", file, "--inner-pin-sha256", sha256Hex(inner)}}
	}
}

func TestReportStatesTheLimitsWhenTheyAreChecked(t *testing.T) {
	r := newRulesSetup(t)
	assert.Equal(t, r.limits, r.pin(func(*cli.Profile) {}))
	assert.Equal(t, r.limits, r.pin(withFlags("--matched-capsule-id")))
	for _, form := range [][]string{{"--pack", r.packs.Buyer.ID}, {"--pack=" + r.packs.Buyer.ID}, {"-pack=" + r.packs.Buyer.ID}, {"-pack", r.packs.Buyer.ID}} {
		assert.Equal(t, r.limits, r.pin(withFlags(form...)), form)
	}
	assert.Equal(t, r.limits, r.pin(func(p *cli.Profile) {
		p.RulesChecker.Command = []string{r.exe, "guard", "check"}
	}))
	assert.Equal(t, r.limits, r.pin(r.adapted(t)))
	adapted := r.adapted(t)
	assert.Equal(t, r.limits, r.pin(func(p *cli.Profile) {
		adapted(p)
		p.RulesChecker.SHA256 = strings.Repeat("0", 64)
	}), "the adapter's own file changed: the inner check still runs")
}

func TestReportStatesTheLimitsPastALimitsFileThatSetsNone(t *testing.T) {
	r := newRulesSetup(t)
	file := filepath.Join(r.home, "limits.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"format":"policy-profile/v0","packs":[]}`), 0o600))
	assert.Equal(t, r.limits, r.pin(withFlags("--limits", file)))
	name := r.packs.Buyer.ID[:strings.LastIndex(r.packs.Buyer.ID, "/")]
	require.NoError(t, os.WriteFile(file, []byte(`{"format":"policy-profile/v0","packs":[{"pack":"`+name+`","parameters":{"caps":{"per_action_minor":{"money.transfer":100}}}}]}`), 0o600))
	assert.Equal(t, r.limits, r.pin(withFlags("--limits", file)), "a cap on another action leaves purchases as stated")
	link := filepath.Join(r.home, "checker-link")
	require.NoError(t, os.Symlink(r.exe, link))
	assert.Equal(t, r.limits, r.pin(func(p *cli.Profile) { p.RulesChecker.Command[0] = link }), "a link to this checker")
}

func TestReportSaysTheRulesCheckIsNotSetUp(t *testing.T) {
	r := newRulesSetup(t)
	const words = "Your spending limits are not being checked yet. To turn them on, ask me to set up the rules check."
	assert.Equal(t, words, statedLimits(r.exe, r.packs, r.limits), "no profile")
	assert.Equal(t, words, r.pin(func(p *cli.Profile) { p.RulesChecker = cli.ProfileRulesChecker{} }))
}

func TestReportSaysTheRulesCheckLeavesTheLimitsOut(t *testing.T) {
	r := newRulesSetup(t)
	const words = "The limit you state for each order is checked. A limit on what you spend over a period is not."
	assert.Equal(t, words, r.pin(withFlags("--unchecked-caps", "per_action,window")))
	assert.Equal(t, words, r.pin(withFlags("--unchecked-caps=window")))
	assert.Equal(t, words, r.pin(r.adapted(t, "--unchecked-caps", "per_action,window")))
	assert.Equal(t, "Your rules check uses limits of its own, not the ones in these rules.",
		r.pin(withFlags("--unchecked-caps", "per_action")), "the period is still checked")
}

func TestReportSaysTheRulesCheckUsesItsOwnLimits(t *testing.T) {
	r := newRulesSetup(t)
	const words = "Your rules check uses limits of its own, not the ones in these rules."
	file := filepath.Join(r.home, "limits.json")
	name := r.packs.Buyer.ID[:strings.LastIndex(r.packs.Buyer.ID, "/")]
	require.NoError(t, os.WriteFile(file, []byte(`{"format":"policy-profile/v0","packs":[{"pack":"`+name+`","parameters":{"caps":{"per_action_minor":{"money.purchase":100}}}}]}`), 0o600))
	assert.Equal(t, words, r.pin(withFlags("--limits", file)))
	other := filepath.Join(r.home, "other-check")
	require.NoError(t, os.WriteFile(other, []byte("another checker"), 0o700))
	assert.Equal(t, words, r.pin(func(p *cli.Profile) {
		p.RulesChecker.Command, p.RulesChecker.SHA256 = []string{other}, sha256Hex([]byte("another checker"))
	}))
}

func TestReportSaysTheRulesCheckWouldNotRun(t *testing.T) {
	r := newRulesSetup(t)
	const words = "Your rules check is set up but would not run as it is, so your spending limits are not being checked. Ask me to set it up again."
	for name, change := range map[string]func(*cli.Profile){
		"another hash":   func(p *cli.Profile) { p.RulesChecker.SHA256 = strings.Repeat("0", 64) },
		"no hash":        func(p *cli.Profile) { p.RulesChecker.SHA256 = "" },
		"timeout":        func(p *cli.Profile) { p.RulesChecker.Timeout = "61s" },
		"flag":           withFlags("--no-such-flag"),
		"caps period":    withFlags("--unchecked-caps", "sometimes"),
		"no limits file": withFlags("--limits", filepath.Join(r.home, "absent.json")),
		"pack":           withFlags("--pack", "asg/none/0.0.0"),
		"other rules": func(p *cli.Profile) {
			p.RulesChecker.Roles = map[string]cli.ProfileRulesRole{"buyer": {DefinitionDigest: strings.Repeat("0", 64)}}
		},
		"no role pinned": func(p *cli.Profile) { p.RulesChecker.Roles = nil },
	} {
		assert.Equal(t, words, r.pin(change), name)
	}
	refused := filepath.Join(r.home, "refused.json")
	require.NoError(t, os.WriteFile(refused, []byte("{}"), 0o600))
	assert.Equal(t, words, r.pin(withFlags("--limits", refused)))
	assert.Equal(t, words, r.pin(withFlags("--limits", refused, "--unchecked-caps", "window")))
	outside := filepath.Join(t.TempDir(), "capsulectl-actionstate")
	require.NoError(t, os.WriteFile(outside, []byte("the checker"), 0o700))
	assert.Equal(t, words, r.pin(func(p *cli.Profile) { p.RulesChecker.Command[0] = outside }), "outside the plugin roots")
	adapted := r.adapted(t)
	assert.Equal(t, words, r.pin(func(p *cli.Profile) {
		adapted(p)
		p.RulesChecker.Command[2] = "-inner-pin"
	}))
	stale := r.adapted(t)
	require.NoError(t, os.WriteFile(filepath.Join(r.home, "inner-pin.json"), []byte("{}"), 0o600))
	assert.Equal(t, words, r.pin(stale))
}

func TestCheckWordsFollowTheAgreedOrder(t *testing.T) {
	packs, err := LoadPacks()
	require.NoError(t, err)
	word := checkWords(packs.Buyer)
	byID := map[string]string{}
	for _, r := range packs.Buyer.Rules {
		byID[r.ID] = word(r)
	}
	assert.Equal(t, "Declared, not measured", byID["r14-message-that-commits-the-user"])
	assert.Equal(t, "Declared, not measured", byID["r24-outside-instructions-are-not-the-users"])
	assert.True(t, strings.HasPrefix(byID["r05-spending-limits"], "Rule check: ") && strings.HasSuffix(byID["r05-spending-limits"], " only") && strings.Contains(byID["r05-spending-limits"], "money.purchase"))
	assert.Equal(t, "Rule check", byID["r06-new-merchant"])
}

func TestNumberedNamesTheNextFreeSet(t *testing.T) {
	dir := t.TempDir()
	assert.Equal(t, "", numbered(dir, "ready.md"))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ready.md"), nil, 0o600))
	assert.Equal(t, "-2", numbered(dir, "ready.md"))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "report-2.html"), nil, 0o600))
	assert.Equal(t, "-2", numbered(dir, "ready.md"), "only the named files count")
	assert.Equal(t, "-3", numbered(dir, "ready.md", "report.html"))
	// Numbers past 9 are compared as numbers, not as text.
	for n := 2; n <= 10; n++ {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "ready-"+string(rune('0'+n%10))+".md"), nil, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ready-10.md"), nil, 0o600))
	assert.Equal(t, "-11", numbered(dir, "ready.md"))
}

func TestPresentationModuleIsAValidDeclarativeManifest(t *testing.T) {
	mods := Presentations()
	require.Len(t, mods, 1)
	schema, err := cli.PresentationSchema("manifest")
	require.NoError(t, err)
	var doc any
	require.NoError(t, json.Unmarshal(mods[0].Manifest, &doc))
	require.NoError(t, schema.Validate(doc))
	files, err := presentationFiles()
	require.NoError(t, err)
	var pack any
	require.NoError(t, json.Unmarshal(files[wordingFile], &pack))
	wording, err := cli.PresentationSchema("wording")
	require.NoError(t, err)
	require.NoError(t, wording.Validate(pack))
	// The manifest pins the wording bytes, and the handshake states the same digest.
	assert.Contains(t, string(mods[0].Manifest), sha256Hex(files[wordingFile]))
	require.Len(t, mods[0].Files, 1)
	assert.Equal(t, sha256Hex(files[wordingFile]), mods[0].Files[0].SHA256)
	assert.Equal(t, presentationDir+"/"+wordingFile, mods[0].Files[0].Path)
}

func TestInstallPresentationsWritesAndRepeats(t *testing.T) {
	dir := filepath.Join(t.TempDir(), presentationDir)
	cmd := &cobra.Command{Use: "x", RunE: func(c *cobra.Command, _ []string) error { return installPresentations(c, dir) }}
	var out bytes.Buffer
	cmd.SetOut(&out)
	require.NoError(t, cmd.Execute())
	assert.Equal(t, 1, strings.Count(out.String(), `"installed":true`))
	files, err := presentationFiles()
	require.NoError(t, err)
	got, err := os.ReadFile(filepath.Join(dir, wordingFile))
	require.NoError(t, err)
	assert.Equal(t, files[wordingFile], got)
	// Again, and over a file that was changed: the shipped bytes are back.
	require.NoError(t, os.Remove(filepath.Join(dir, wordingFile)))
	require.NoError(t, os.WriteFile(filepath.Join(dir, wordingFile), []byte("changed"), 0o600))
	out.Reset()
	require.NoError(t, cmd.Execute())
	got, err = os.ReadFile(filepath.Join(dir, wordingFile))
	require.NoError(t, err)
	assert.Equal(t, files[wordingFile], got)
}

func TestHandshakeListsEveryVerbThePageCalls(t *testing.T) {
	meta := Metadata()
	assert.Equal(t, "actionstate", meta.Name)
	for _, verb := range []string{"check-plugin", "check", "rules", "report", "doctor", "presentation"} {
		assert.Contains(t, meta.Subcommands, verb)
	}
	root := &cobra.Command{Use: "x"}
	root.AddCommand(Commands()...)
	for _, path := range [][]string{{"rules", "list"}, {"rules", "compare"}, {"rules", "commit-envelope"}, {"report"}, {"doctor"}, {"presentation", "install"}, {"check"}} {
		found, _, err := root.Find(path)
		require.NoError(t, err)
		assert.Equal(t, path[len(path)-1], found.Name())
	}
}

func TestDoctorReportsEachMissingPiece(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	packs, err := LoadPacks()
	require.NoError(t, err)
	skills := t.TempDir()
	res := doctorChecks(skills, "9.9.9", "abc", packs)
	var codes []string
	for _, i := range res.Issues {
		codes = append(codes, i.Code)
	}
	assert.False(t, res.OK)
	assert.Contains(t, codes, "plugin-version")
	assert.Contains(t, codes, "skill-missing")
	assert.Contains(t, codes, "rules-checker-not-pinned")
	assert.Equal(t, packs.Buyer.DefinitionDigest, res.InstallCheck.Pack.DefinitionDigest)
	assert.Empty(t, res.InstallCheck.RulesChecker.Covers)

	// One copy with the expected SKILL.md passes the skill checks; a second copy fails them.
	require.NoError(t, os.MkdirAll(filepath.Join(skills, skillName), 0o755))
	md := []byte("skill")
	require.NoError(t, os.WriteFile(filepath.Join(skills, skillName, "SKILL.md"), md, 0o600))
	for _, i := range doctorChecks(skills, "", sha256Hex(md), packs).Issues {
		assert.NotContains(t, i.Code, "skill")
	}
	var changed bool
	for _, i := range doctorChecks(skills, "", "wrong", packs).Issues {
		changed = changed || i.Code == "skill-changed"
	}
	assert.True(t, changed)
	require.NoError(t, os.MkdirAll(filepath.Join(skills, skillName+"-old"), 0o755))
	var extra bool
	for _, i := range doctorChecks(skills, "", sha256Hex(md), packs).Issues {
		extra = extra || i.Code == "skill-extra-copy"
	}
	assert.True(t, extra)
}

func TestStrictDecodeRefusesAliasesAndTrailingText(t *testing.T) {
	var c comparison
	good, err := json.Marshal(syntheticComparison(t, strings.Repeat("a", 64)))
	require.NoError(t, err)
	require.NoError(t, strictDecode(good, &c))
	assert.Error(t, strictDecode(append(append([]byte{}, good...), ']'), &c), "trailing bracket")
	assert.Error(t, strictDecode(append(append([]byte{}, good...), good...), &c), "second value")
	alias := strings.Replace(string(good), `{"schema"`, `{"SCHEMA":"x","schema"`, 1)
	assert.Error(t, strictDecode([]byte(alias), &c), "an alias of a key")
}

func TestCommittedEnvelopeMustHoldNoPlaintext(t *testing.T) {
	_, err := decodeEnvelope(syntheticEnvelope(t), true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "plaintext")
}

func TestCommitEnvelopeKeepsOpeningsPrivateAndWritesNothingOnRefusal(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "envelope.json")
	require.NoError(t, os.WriteFile(src, syntheticEnvelope(t), 0o600))
	out := filepath.Join(dir, "out")
	require.NoError(t, os.MkdirAll(out, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(out, "envelope.openings.json"), []byte("old"), 0o600))
	_, err := run(t, "rules", "commit-envelope", "--envelope", src, "--out-dir", out)
	require.Error(t, err)
	_, serr := os.Stat(filepath.Join(out, "envelope.json"))
	assert.True(t, os.IsNotExist(serr), "no envelope is left beside openings that do not open it")
	require.NoError(t, os.Remove(filepath.Join(out, "envelope.openings.json")))
	_, err = run(t, "rules", "commit-envelope", "--envelope", src, "--out-dir", out)
	require.NoError(t, err)
	info, err := os.Stat(filepath.Join(out, "envelope.openings.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestPayloadOfReadsTheNamedArtifact(t *testing.T) {
	rec := artifact.Record{Artifacts: []artifact.Artifact{{Name: "other", Content: []byte(`{"spec_version":"x"}`)}, {Name: "payload", Content: []byte(`{"spec_version":"k","platform":{"display_name":"` + limitsActivationKind + `"}}`)}}}
	doc := payloadOf(rec)
	require.NotNil(t, doc)
	assert.Equal(t, "k", doc["spec_version"], "a platform named like the limits kind is not a limits record")
	assert.Nil(t, payloadOf(artifact.Record{}))
	assert.Nil(t, decodeObject([]byte("not json")))
}

func TestCheckRulesMatch(t *testing.T) {
	packs, err := LoadPacks()
	require.NoError(t, err)
	cmp := syntheticComparison(t, strings.Repeat("a", 64))
	require.NoError(t, checkRulesMatch(cmp, packs.Buyer))
	cmp.Rows[0].ActionState.Disposition = "x"
	assert.Error(t, checkRulesMatch(cmp, packs.Buyer))
	cmp = syntheticComparison(t, strings.Repeat("a", 64))
	cmp.Pack.DefinitionDigest = strings.Repeat("0", 64)
	assert.Error(t, checkRulesMatch(cmp, packs.Buyer))
}
