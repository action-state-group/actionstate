// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

type listedRule struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Statement          string `json:"statement"`
	DefaultDisposition string `json:"default_disposition"`
	Check              string `json:"check"`
}

// listResult is what `rules list` says: the pack the plugin evaluates, as the
// install page reads it (pack_id and definition_digest).
type listResult struct {
	PackID           string       `json:"pack_id"`
	DefinitionDigest string       `json:"definition_digest"`
	RuleCount        int          `json:"rule_count"`
	Rules            []listedRule `json:"rules"`
}

func rulesListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the installed rules: the pack id, its definition digest and each rule",
		Args:  cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			packs, err := LoadPacks()
			if err != nil {
				return err
			}
			word := checkWords(packs.Buyer)
			res := listResult{PackID: packs.Buyer.ID, DefinitionDigest: packs.Buyer.DefinitionDigest, RuleCount: len(packs.Buyer.Rules)}
			for _, r := range packs.Buyer.Rules {
				res.Rules = append(res.Rules, listedRule{ID: r.ID, Name: RuleName(r.ID), Statement: r.Statement, DefaultDisposition: r.DefaultDisposition, Check: word(r)})
			}
			if asJSON {
				// One member per line, as the install skill reads it.
				out, err := json.MarshalIndent(res, "", "  ")
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(c.OutOrStdout(), "%s\n", out)
				return err
			}
			return writeList(c.OutOrStdout(), res)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print the result as one JSON object")
	return cmd
}

func writeList(w io.Writer, res listResult) error {
	if _, err := fmt.Fprintf(w, "Rules: %s, definition digest %s\n", res.PackID, res.DefinitionDigest); err != nil {
		return err
	}
	for _, r := range res.Rules {
		if _, err := fmt.Fprintf(w, "%s  %s  %s\n", r.ID, r.DefaultDisposition, r.Statement); err != nil {
			return err
		}
	}
	return nil
}
