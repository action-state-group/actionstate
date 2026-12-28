package deal

import (
	"errors"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// isDealProfile reports a profile this plugin keeps: a SQLite profile whose log
// owner is the deal plugin, or a history one that names the deal namespace and
// no owner (deal init wrote the namespace before the log field existed).
func isDealProfile(p cli.Profile) bool {
	return p.Type == "sqlite" && (p.LogOwner() == Name || (p.Namespace == "deal" && p.Log == ""))
}

// dealPinCommand replaces or clears the deal-only pins of an existing profile:
// its materiality predicate and its legacy rules checker. The core's
// `profile update` no longer takes either (capsule-cli#838): they are
// deal policy, and this is the one place an existing profile's are changed
// (deal init sets the materiality pin of a new one).
func dealPinCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pin",
		Short: "Replace or clear this profile's materiality predicate or legacy rules checker (policy: the user's to run, never the agent's)",
		Long: `Replace or clear a deal profile's pins: the materiality predicate (which of
the agent's own picks pause a check) and the legacy rules checker (a deal
checker pinned without a protocol). Each flag takes the file to pin, or an
empty value to remove the pin. A flag not given leaves its pin as it is.

A check-plugin/v0 rules checker is pinned or cleared with the core's
` + "`profile update --rules-checker`" + `, not here.`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if !c.Flags().Changed("materiality") && !c.Flags().Changed("rules-checker") {
				return cli.InputError("deal pin needs --materiality or --rules-checker (an empty value removes the pin)")
			}
			p, err := cli.Selected(c)
			if err != nil {
				return err
			}
			if !isDealProfile(p) {
				return cli.InputError("this is not a deal profile: deal pin changes the pins of a deal profile")
			}
			var replaced []string
			if c.Flags().Changed("rules-checker") {
				replaced = pinnedRules(p.RulesChecker)
			}
			if c.Flags().Changed("materiality") {
				path, _ := c.Flags().GetString("materiality")
				if err = dealcheck.PinMateriality(&p, path); err != nil {
					return err
				}
			}
			if c.Flags().Changed("rules-checker") {
				path, _ := c.Flags().GetString("rules-checker")
				// A check-plugin pin is the core's, to replace or to clear: clearing it
				// here would let `record action` run with no check.
				if p.RulesChecker.Protocol == cli.CheckProtocol {
					return cli.InputError("this profile pins a check plugin: change or remove it with `profile update --rules-checker`")
				}
				if err = dealcheck.PinRulesChecker(&p, path); err != nil {
					return err
				}
			}
			if err = cli.SaveProfile(p, true); err != nil {
				return err
			}
			out := map[string]any{"profile": p.Name, "materiality": p.Materiality.Predicate, "rules_checker": len(p.RulesChecker.Command) > 0}
			// A profile holds one rules checker: say what this one took the
			// place of, and which side has no rules of its own.
			if len(replaced) > 0 {
				out["replaced_rules"] = replaced
			}
			if c.Flags().Changed("rules-checker") && len(p.RulesChecker.Command) > 0 {
				if shared := rolesWithoutOwnRules(p.RulesChecker); len(shared) > 0 {
					out["roles_without_own_rules"] = shared
				}
			}
			return cli.Output(c, out)
		},
	}
	cmd.Flags().String("materiality", "", "A materiality predicate (a materiality-predicate/v0 JSON file, or builtin:neutral), pinned by its digest; empty to remove it (every agent pick then pauses)")
	cmd.Flags().String("rules-checker", "", "A legacy deal rules checker pin: a JSON file {\"command\": [\"/absolute/path\", \"arg\", ...], \"timeout\": \"10s\", \"definition_digest\" or \"definition_digests\", \"kind\", \"roles\"}, its executable under a trusted plugin root and pinned by its SHA-256; empty to remove it")
	return cmd
}

// pinnedRules names what a rules checker pin checks against: each pack it
// names (in its command or per role), else its program.
func pinnedRules(r cli.ProfileRulesChecker) []string {
	if len(r.Command) == 0 {
		return nil
	}
	var names []string
	for i, arg := range r.Command {
		if arg == "--pack" && i+1 < len(r.Command) {
			names = append(names, r.Command[i+1])
		}
	}
	for _, role := range []string{dealRoleBuyer, dealRoleSeller} {
		if pin, ok := r.Roles[role]; ok && pin.Pack != "" {
			names = append(names, role+": "+pin.Pack)
		}
	}
	if len(names) == 0 {
		names = []string{strings.Join(r.Command, " ")}
	}
	return names
}

// rolesWithoutOwnRules are the sides of a deal the pin names no rules for: it
// checks them with whatever its command checks every side with.
func rolesWithoutOwnRules(r cli.ProfileRulesChecker) []string {
	var roles []string
	for _, role := range []string{dealRoleBuyer, dealRoleSeller} {
		if _, ok := r.Roles[role]; !ok {
			roles = append(roles, role)
		}
	}
	return roles
}

// dealDoctorCommand is the deal plugin's `doctor` (the core's doctor names it
// and runs it): it checks what the plugin owns, the profile's materiality pin.
// None configured is a notice, since checks fail safe; one that cannot be read
// refuses every check, so it is reported and the exit is 3.
func dealDoctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check this deal profile's materiality pin: exit 3 if it cannot be read",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			p, err := cli.Selected(c)
			if err != nil {
				return err
			}
			if !isDealProfile(p) {
				return cli.InputError("this is not a deal profile: deal doctor checks a deal profile's pins")
			}
			report := map[string]any{"profile": p.Name}
			unreadable := false
			materiality := map[string]any{"configured": p.Materiality.Predicate != ""}
			switch predicate, perr := dealcheck.PinnedMateriality(p); {
			case p.Materiality.Predicate == "" && p.Materiality.Digest == "":
				materiality["notice"] = "no materiality predicate: every attribute the agent picks pauses the check (set one with deal init --materiality, or deal pin --materiality on an existing profile)"
			case perr != nil:
				materiality["ok"], materiality["issue"] = false, cli.SafeError(perr)
				unreadable = true
			default:
				materiality["ok"], materiality["name"], materiality["version"], materiality["digest"] = true, predicate.Name, predicate.Version, predicate.Digest
			}
			report["materiality"] = materiality
			if on, err := (&dealSession{p: p}).sellersOn(); err != nil {
				return err
			} else if on {
				s, err := openDealStoreRead(c.Context(), p)
				if err != nil {
					return err
				}
				_, unread, err := s.readableStores(c.Context())
				if err = errors.Join(err, s.close()); err != nil {
					return err
				}
				sellers := map[string]any{"ok": len(unread) == 0}
				if len(unread) > 0 {
					sellers["issue"], unreadable = strings.Join(unread, "; "), true
				}
				report["sellers"] = sellers
			}
			if err = cli.Output(c, report); err != nil || !unreadable {
				return err
			}
			return cli.ErrPartial
		},
	}
}
