// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/action-state-group/actionstate/engine/go/pack"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

const (
	comparisonSchema = "RulesComparison/v0"
	// recordKind is the record kind the sealed comparison names in its
	// spec_version, for a page module to key on.
	recordKind = "actionstate.rules_compare/v0"
	// sealedFile is the record of what `rules compare` sealed, which `report` reads.
	sealedFile = "sealed.json"
)

// baselineOrder is the weakest-first order the skill's Step 2 gives for a row
// that cites several classes.
var baselineOrder = []string{"unknown", "none_established", "model_judgment_only", "partly_protected",
	"not_currently_available", "native_approval_required", "mechanically_enforced"}

// baselineWords are the table's words for a platform's status, the viewer's
// example wording.
var baselineWords = map[string]string{
	"mechanically_enforced":    "Native control established",
	"model_judgment_only":      "AI judgment only",
	"native_approval_required": "Asks",
	"none_established":         "No native check established",
	"not_currently_available":  "Not currently available",
	"partly_protected":         "Partly protected",
	"unknown":                  "Unknown",
}

var dispositionWords = map[string]string{
	"DO":    "Goes ahead without asking",
	"ASK":   "Asks you first",
	"NEVER": "Will not do it and will not ask",
}

type baseline struct {
	Status         string   `json:"status"`
	Assurance      string   `json:"assurance"`
	CapabilityRefs []string `json:"capability_refs"`
}

type actionState struct {
	Disposition string `json:"disposition"`
	Assurance   string `json:"assurance"`
}

type comparisonRow struct {
	RuleID           string      `json:"rule_id"`
	PlatformBaseline baseline    `json:"platform_baseline"`
	ActionState      actionState `json:"action_state"`
}

type comparison struct {
	Schema string `json:"schema"`
	Pack   struct {
		PackID           string `json:"pack_id"`
		DefinitionDigest string `json:"definition_digest"`
	} `json:"pack"`
	Platform struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"platform"`
	BaselineEnvelopeSHA256 string          `json:"baseline_envelope_sha256"`
	Rows                   []comparisonRow `json:"rows"`
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func strictDecode(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("more than one JSON value, or trailing text")
	}
	// The struct match is case-insensitive and keeps the last duplicate, but the
	// sealed payload is the file's own object: refuse a file whose object differs
	// from what the struct read from it.
	if err := sameObject(raw, v); err != nil {
		return err
	}
	return nil
}

// sameObject refuses a document whose keys the struct matched by another
// letter case or by a repeated key: what was checked must be what is sealed.
func sameObject(raw []byte, v any) error {
	back, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var a, b any
	for _, p := range []struct {
		src []byte
		dst *any
	}{{raw, &a}, {back, &b}} {
		d := json.NewDecoder(bytes.NewReader(p.src))
		d.UseNumber()
		if err := d.Decode(p.dst); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Errorf("a key repeats, differs in letter case, or holds a value the format does not")
	}
	return nil
}

// derivedBaseline is what the skill's Step 2 derives for a row from the
// envelope's classes it cites: the weakest class's status and assurance.
func derivedBaseline(env map[string]any, refs []string) (string, string) {
	classes := env["action_classes"].(map[string]any)
	status, assurance := "", ""
	rank := func(s string) int { return slices.Index(baselineOrder, s) }
	for _, ref := range refs {
		c := classes[ref].(map[string]any)
		s, a := "unknown", "unknown"
		avail, _ := c["availability"].(map[string]any)
		switch {
		case c["knowledge"] == "completely_unknown" || avail["value"] == nil || avail["value"] == "unknown":
		case avail["value"] == "not_currently_available":
			ev, _ := avail["evidence"].(map[string]any)
			s, a = "not_currently_available", fmt.Sprint(ev["basis"])
		default:
			nc, _ := c["native_control"].(map[string]any)
			ev, _ := nc["evidence"].(map[string]any)
			if mode, ok := nc["mode"].(string); ok && ev["basis"] != nil {
				s, a = mode, fmt.Sprint(ev["basis"])
			}
		}
		if status == "" || rank(s) < rank(status) {
			status, assurance = s, a
		}
	}
	if status == "" {
		return "unknown", "unknown"
	}
	return status, assurance
}

// checkComparison refuses a comparison that is not exactly the pack's rules in
// order, with the pack's own disposition and mechanism per rule, bound to the
// envelope by digest, and whose platform status does not follow from the
// envelope classes it cites (a row left unknown is always accepted).
func checkComparison(cmp comparison, p pack.Pack, env map[string]any, envelopeSHA string) error {
	bad := func(format string, a ...any) error {
		return cli.InputError("the comparison " + fmt.Sprintf(format, a...))
	}
	if cmp.Schema != comparisonSchema {
		return bad("schema is not %s", comparisonSchema)
	}
	if cmp.Pack.PackID != p.ID || cmp.Pack.DefinitionDigest != p.DefinitionDigest {
		return bad("names the pack %s %s, not the installed %s %s", cmp.Pack.PackID, cmp.Pack.DefinitionDigest, p.ID, p.DefinitionDigest)
	}
	if strings.TrimSpace(cmp.Platform.ID) == "" || strings.TrimSpace(cmp.Platform.DisplayName) == "" {
		return bad("names no platform id and display_name")
	}
	for _, r := range cmp.Platform.ID + cmp.Platform.DisplayName {
		if unicode.IsControl(r) {
			return bad("platform names hold a control character")
		}
	}
	if cmp.Platform.ID != strings.ToLower(cmp.Platform.ID) {
		return bad("platform.id is not lowercase")
	}
	if cmp.BaselineEnvelopeSHA256 != envelopeSHA {
		return bad("baseline_envelope_sha256 is %s, not the envelope file's %s: commit the envelope again and use its digest", cmp.BaselineEnvelopeSHA256, envelopeSHA)
	}
	if len(cmp.Rows) != len(p.Rules) {
		return bad("has %d rows, the pack has %d: do not add, drop or reorder rows", len(cmp.Rows), len(p.Rules))
	}
	classes := env["action_classes"].(map[string]any)
	for i, row := range cmp.Rows {
		rule := p.Rules[i]
		if row.RuleID != rule.ID {
			return bad("row %d is %q, the pack's is %q: do not add, drop or reorder rows", i+1, row.RuleID, rule.ID)
		}
		if row.ActionState.Disposition != rule.DefaultDisposition || row.ActionState.Assurance != string(rule.Implementation()) {
			return bad("row %s changes what Action State does: %s %s, not the pack's %s %s", row.RuleID,
				row.ActionState.Disposition, row.ActionState.Assurance, rule.DefaultDisposition, rule.Implementation())
		}
		if _, ok := baselineWords[row.PlatformBaseline.Status]; !ok {
			return bad("row %s has the unknown status %q", row.RuleID, row.PlatformBaseline.Status)
		}
		if row.PlatformBaseline.Assurance != "unknown" && !evidenceBases[row.PlatformBaseline.Assurance] {
			return bad("row %s has the unknown assurance %q", row.RuleID, row.PlatformBaseline.Assurance)
		}
		for _, ref := range row.PlatformBaseline.CapabilityRefs {
			if _, ok := classes[ref]; !ok {
				return bad("row %s cites %q, which is not an action class", row.RuleID, ref)
			}
		}
		s, a := derivedBaseline(env, row.PlatformBaseline.CapabilityRefs)
		stated := row.PlatformBaseline
		unknown := stated.Status == "unknown" && stated.Assurance == "unknown"
		if !unknown && (stated.Status != s || stated.Assurance != a) {
			return bad("row %s says %s (%s), but the envelope classes it cites give %s (%s)", row.RuleID, stated.Status, stated.Assurance, s, a)
		}
	}
	return nil
}

// renderTable is sealed/table.md: the rules table, then what the platform has
// no native control for, then the pack.
func renderTable(cmp comparison, p pack.Pack) string {
	word := checkWords(p)
	var b strings.Builder
	platform := cmp.Platform.DisplayName
	fmt.Fprintf(&b, "| Rule | %s today | With Action State | Check |\n|---|---|---|---|\n", cell(platform))
	var none []string
	for i, row := range cmp.Rows {
		rule := p.Rules[i]
		fmt.Fprintf(&b, "| %s | %s | **%s**. %s | %s |\n", cell(row.RuleID), baselineWords[row.PlatformBaseline.Status],
			dispositionWords[row.ActionState.Disposition], cell(rule.Statement), word(rule))
		if s := row.PlatformBaseline.Status; s == "none_established" || s == "model_judgment_only" {
			none = append(none, RuleName(row.RuleID))
		}
	}
	if len(none) > 0 {
		fmt.Fprintf(&b, "\n%s has no native control for:\n\n", platform)
		for _, n := range none {
			fmt.Fprintf(&b, "- %s\n", n)
		}
	}
	fmt.Fprintf(&b, "\nRules: %s, definition digest %s\n", cmp.Pack.PackID, cmp.Pack.DefinitionDigest)
	return b.String()
}

// cell makes text safe inside one markdown table cell.
func cell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ").Replace(strings.TrimSpace(s))
}

// sealedRecord is sealed.json: what compare sealed, for report.
type sealedRecord struct {
	CapsuleID        string `json:"capsule_id"`
	Profile          string `json:"profile"`
	PackID           string `json:"pack_id"`
	DefinitionDigest string `json:"definition_digest"`
	EnvelopeSHA256   string `json:"envelope_sha256"`
	ComparisonSHA256 string `json:"comparison_sha256"`
}

// sealComparison appends the comparison to the profile's log as one record.
func sealComparison(c *cobra.Command, cmpRaw []byte, cmp comparison) (cli.Publication, cli.Profile, error) {
	p, err := cli.Selected(c)
	if err != nil {
		return cli.Publication{}, p, err
	}
	if p.ReadOnly {
		return cli.Publication{}, p, cli.ErrReadOnlyCLL
	}
	var doc map[string]any
	if err = json.Unmarshal(cmpRaw, &doc); err != nil {
		return cli.Publication{}, p, err
	}
	doc["spec_version"] = recordKind
	req, err := json.Marshal(map[string]any{
		"spec_version": "capsule-seal-request/v1",
		"capsule": map[string]any{"ActionID": "rules-compare", "ActionType": "fyi", "Operator": p.Operator,
			"Developer": "actionstate@" + cli.FirstNonEmpty(cli.PluginVersion, cli.CLIVersion), "Timestamp": time.Now().UTC().Format(time.RFC3339)},
		"payload": doc,
	})
	if err != nil {
		return cli.Publication{}, p, err
	}
	return publishRequest(c, p, req)
}

// publishRequest seals one capsule-seal-request/v1 under the profile's key.
func publishRequest(c *cobra.Command, p cli.Profile, raw []byte) (cli.Publication, cli.Profile, error) {
	r, err := cli.ParseRequest(raw)
	if err != nil {
		return cli.Publication{}, p, err
	}
	private, err := cli.PrivateKey(p.Signing)
	if err != nil {
		return cli.Publication{}, p, err
	}
	if err = cli.RequirePublisherKey(p, private); err != nil {
		return cli.Publication{}, p, err
	}
	t, err := cli.OpenTarget(c.Context(), p, cli.UsePublication)
	if err != nil {
		return cli.Publication{}, p, err
	}
	pub, err := t.Publish(c.Context(), r, private)
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	return pub, p, err
}

func rulesCompareCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compare",
		Short: "Check an envelope and a comparison against the installed rules, write the rules table, and seal the comparison",
		Args:  cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			f := func(name string) string { v, _ := c.Flags().GetString(name); return v }
			envPath, cmpPath, outDir := f("envelope"), f("comparison"), f("out-dir")
			if envPath == "" || cmpPath == "" || outDir == "" {
				return cli.InputError("rules compare needs --envelope, --comparison and --out-dir")
			}
			packs, err := LoadPacks()
			if err != nil {
				return err
			}
			envRaw, err := cli.ReadInput(envPath)
			if err != nil {
				return err
			}
			env, err := decodeEnvelope(envRaw, true)
			if err != nil {
				return err
			}
			cmpRaw, err := cli.ReadInput(cmpPath)
			if err != nil {
				return err
			}
			var cmp comparison
			if err = strictDecode(cmpRaw, &cmp); err != nil {
				return cli.InputError("the comparison is not a RulesComparison/v0 document: " + err.Error())
			}
			if err = checkComparison(cmp, packs.Buyer, env, sha256Hex(envRaw)); err != nil {
				return err
			}
			for _, name := range []string{"table.md", "comparison.json", "envelope.json", sealedFile} {
				if _, err = os.Lstat(filepath.Join(outDir, name)); err == nil {
					return cli.InputError(filepath.Join(outDir, name) + " already exists: use a new folder")
				}
			}
			if err = os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			// The comparison is sealed last of the checks and first of the
			// writes, so a refusal above leaves nothing behind.
			pub, p, err := sealComparison(c, cmpRaw, cmp)
			if err != nil {
				return err
			}
			table := renderTable(cmp, packs.Buyer)
			sealed, err := marshalFile(sealedRecord{CapsuleID: pub.CapsuleID, Profile: p.Name, PackID: cmp.Pack.PackID, DefinitionDigest: cmp.Pack.DefinitionDigest,
				EnvelopeSHA256: sha256Hex(envRaw), ComparisonSHA256: sha256Hex(cmpRaw)})
			if err != nil {
				return err
			}
			for name, data := range map[string][]byte{"table.md": []byte(table), "comparison.json": cmpRaw, "envelope.json": envRaw, sealedFile: sealed} {
				if err = writeNew(filepath.Join(outDir, name), data, 0o644); err != nil {
					return err
				}
			}
			if asJSON, _ := c.Flags().GetBool("json"); asJSON {
				return cli.Output(c, map[string]any{"capsule_id": pub.CapsuleID, "profile": p.Name, "out_dir": outDir, "table": filepath.Join(outDir, "table.md")})
			}
			out := c.OutOrStdout()
			if _, err = fmt.Fprint(out, table); err != nil {
				return err
			}
			_, err = fmt.Fprintf(out, "\nSealed record %s in %s.\nCheck it: capsulectl verify --profile %s\n", pub.CapsuleID, p.Name, p.Name)
			return err
		},
	}
	cmd.Flags().String("envelope", "", "The committed CapabilityEnvelope/v0 file (rules commit-envelope's output)")
	cmd.Flags().String("comparison", "", "The RulesComparison/v0 file")
	cmd.Flags().String("out-dir", "", "A new folder for table.md and what report reads")
	cmd.Flags().Bool("json", false, "Print the result as one JSON object")
	return cmd
}
