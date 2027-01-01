// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

const (
	rulesProfile = "actionstate-rules"
	dealProfile  = "deal"
	skillName    = "actionstate-rules"
)

type installIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// installCheck is what `doctor --install-check` answers; the install page
// reads install_check.pack and install_check.rules_checker.covers.
type installCheck struct {
	Version      string `json:"version"`
	Skill        any    `json:"skill"`
	RulesProfile any    `json:"rules_profile"`
	Pack         struct {
		PackID           string `json:"pack_id"`
		DefinitionDigest string `json:"definition_digest"`
	} `json:"pack"`
	RulesChecker struct {
		Pinned bool     `json:"pinned"`
		Covers []string `json:"covers"`
	} `json:"rules_checker"`
}

type doctorResult struct {
	OK           bool           `json:"ok"`
	InstallCheck installCheck   `json:"install_check"`
	Issues       []installIssue `json:"issues"`
}

// doctorChecks runs the install check: this plugin's version, exactly one copy
// of the skill with the expected SKILL.md, the logged actionstate-rules
// profile, and the deal profile's rules checker pin. It changes nothing.
func doctorChecks(skillsDir, wantVersion, wantSkillSHA string, packs Packs) doctorResult {
	var res doctorResult
	res.Issues = []installIssue{}
	issue := func(code, msg string) { res.Issues = append(res.Issues, installIssue{code, msg}) }
	ic := &res.InstallCheck
	ic.Pack.PackID, ic.Pack.DefinitionDigest = packs.Buyer.ID, packs.Buyer.DefinitionDigest
	ic.Version = cli.FirstNonEmpty(cli.PluginVersion, cli.CLIVersion)
	ic.RulesChecker.Covers = []string{}
	if wantVersion != "" && ic.Version != wantVersion {
		issue("plugin-version", "this plugin is "+ic.Version+", not the "+wantVersion+" the install expects")
	}

	// The skill: one copy, the expected SKILL.md.
	skill := map[string]any{"copies": 0}
	if skillsDir == "" {
		issue("skill-missing", "no --skills-dir was given")
	} else {
		entries, _ := os.ReadDir(skillsDir)
		var copies []string
		for _, e := range entries {
			if e.Name() == skillName || strings.HasPrefix(e.Name(), skillName+".") || strings.HasPrefix(e.Name(), skillName+"-") {
				copies = append(copies, e.Name())
			}
		}
		skill["copies"] = len(copies)
		switch {
		case !slices.Contains(copies, skillName):
			issue("skill-missing", "no "+skillName+" skill in "+skillsDir)
		case len(copies) > 1:
			issue("skill-extra-copy", "more than one copy of the "+skillName+" skill in "+skillsDir+": "+strings.Join(copies, ", "))
		default:
			md, err := os.ReadFile(filepath.Join(skillsDir, skillName, "SKILL.md"))
			if err != nil {
				issue("skill-unreadable", "the skill's SKILL.md cannot be read")
			} else {
				got := sha256Hex(md)
				skill["sha256"] = got
				if wantSkillSHA != "" && got != wantSkillSHA {
					issue("skill-changed", "the skill's SKILL.md is not the one this install expects")
				}
			}
		}
	}
	ic.Skill = skill

	// The rules record the report seals into.
	rp := map[string]any{"name": rulesProfile}
	if p, err := cli.LoadProfile(rulesProfile); err != nil {
		issue("rules-profile-missing", "no "+rulesProfile+" profile: "+cli.SafeError(err))
	} else {
		rp["operator"], rp["log_id"] = p.Operator, p.LogID
		switch {
		case p.LogID == "" || p.Checkpoint.Signing == cli.Secret{}:
			issue("rules-profile-not-logged", "the "+rulesProfile+" profile has no log or no checkpoint signing key")
		case p.Operator != rulesProfile:
			issue("rules-profile-operator", "the "+rulesProfile+" profile's operator is not "+rulesProfile)
		case p.ReadOnly:
			issue("rules-profile-read-only", "the "+rulesProfile+" profile is read-only, so `rules compare` cannot seal a comparison in it")
		default:
			if held, lerr := holdsLimits(context.Background(), p); lerr != nil {
				issue("limits-unreadable", "the "+rulesProfile+" record could not be read, so this check can't tell whether you set your own spending limits")
			} else if held {
				issue("limits-set", "the "+rulesProfile+" record holds spending limits you set: purchases would be checked against the starting limits, not yours")
			}
		}
	}
	ic.RulesProfile = rp

	// The deal profile's rules checker: this plugin, current, both packs.
	pin := rulesCheckerPin(ownExecutable(), packs)
	ic.RulesChecker.Pinned, ic.RulesChecker.Covers = pin.pinned, pin.covers
	if pin.code != "" {
		issue(pin.code, pin.msg)
	}
	res.OK = len(res.Issues) == 0
	return res
}

// ownExecutable is this plugin's own file, as the rules checker pin names it.
func ownExecutable() string {
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe
}

// checkerPin is what the deal profile's rules checker pin says: whether there
// is one, which sides it covers, and the first thing wrong with it.
type checkerPin struct {
	pinned    bool
	covers    []string
	code, msg string
}

// holdsBuyersLimits says whether the pinned check applies the buyer's spending
// limits: this plugin, current, with the installed rules and no cap left out. A
// pin that does not cover a seller's deals still holds a buyer to them.
func (c checkerPin) holdsBuyersLimits() bool {
	return c.code == "" || c.code == "rules-checker-role-not-covered"
}

// rulesCheckerPin reads the deal profile's rules checker pin; exe is this
// plugin's own file.
func rulesCheckerPin(exe string, packs Packs) checkerPin {
	res := checkerPin{covers: []string{}}
	wrong := func(code, msg string) checkerPin { res.code, res.msg = code, msg; return res }
	p, err := cli.LoadProfile(dealProfile)
	if err != nil {
		return wrong("rules-checker-not-pinned", "no "+dealProfile+" profile to pin the rules checker on")
	}
	rc := p.RulesChecker
	if len(rc.Command) == 0 {
		return wrong("rules-checker-not-pinned", "the "+dealProfile+" profile pins no rules checker")
	}
	res.pinned = true
	digests := rc.DefinitionDigests
	if len(digests) == 0 && rc.DefinitionDigest != "" {
		digests = []string{rc.DefinitionDigest}
	}
	if packs.Buyer.DefinitionDigest != "" && slices.Contains(digests, packs.Buyer.DefinitionDigest) {
		res.covers = append(res.covers, "buyer")
	}
	if slices.Contains(digests, packs.Seller.DefinitionDigest) {
		res.covers = append(res.covers, "seller")
	}
	switch {
	case len(rc.Command) < 4 || filepath.Base(rc.Command[0]) != "capsulectl-actionstate" ||
		!slices.Equal(rc.Command[1:], []string{"check", "--emit", "external-check-result/v0"}):
		return wrong("rules-checker-wrong-command", "the "+dealProfile+" profile pins a different rules checker command")
	case rc.Command[0] != exe:
		return wrong("rules-checker-wrong-command", "the pinned checker is not this plugin's launcher")
	case !slices.Contains(digests, packs.Buyer.DefinitionDigest):
		return wrong("rules-checker-wrong-digest", "the pin does not hold the installed rules' digest")
	case rc.SHA256 != "" && fileSHA(exe) != rc.SHA256:
		return wrong("rules-checker-stale", "the pinned checker's SHA-256 is not this plugin's: pinned by an earlier install")
	case !slices.Contains(res.covers, "seller"):
		return wrong("rules-checker-role-not-covered", "the pin does not cover a seller's deals")
	}
	return res
}

func fileSHA(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return sha256Hex(b)
}

func doctorCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check that this install is complete: --install-check checks the plugin, the skill, the rules record and the rules checker pin",
		Args:  cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if on, _ := c.Flags().GetBool("install-check"); !on {
				return cli.InputError("doctor needs --install-check")
			}
			packs, err := LoadPacks()
			if err != nil {
				return err
			}
			dir, _ := c.Flags().GetString("skills-dir")
			ver, _ := c.Flags().GetString("expect-version")
			sha, _ := c.Flags().GetString("expect-skill-sha256")
			res := doctorChecks(dir, ver, sha, packs)
			if err = cli.Output(c, res); err != nil || res.OK {
				return err
			}
			return cli.ErrPartial
		},
	}
	cmd.Flags().Bool("install-check", false, "Check the install: this plugin, the skill, the rules record and the rules checker pin")
	cmd.Flags().String("skills-dir", "", "The folder the actionstate-rules skill was installed in")
	cmd.Flags().String("expect-version", "", "The plugin version the install expects")
	cmd.Flags().String("expect-skill-sha256", "", "The SHA-256 of the skill's SKILL.md the install expects")
	return cmd
}
