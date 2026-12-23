package book

import (
	"encoding/json"
	"fmt"
	"github.com/action-state-group/actionstate/internal/plugin/standardhistoryhost"
	"io"

	"github.com/spf13/cobra"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	store "github.com/action-state-group/capsule-evidence/go/store"
)

// historyCheckMaxCard bounds the card octets read from standard input; a card
// is a few kilobytes, and the core hands it the artifact of one reply.
const historyCheckMaxCard = 8 << 20

// historyCheckerSchema names the answer `history-check` prints (the capsulectl
// core's History checker contract, docs/PLUGINS.md "History checkers").
const historyCheckerSchema = "history-checker-result/v0"

// historyCheckerResult is the one JSON object `history-check` prints: the
// decision the core acts on and the property rows it prints without reading
// their names.
type historyCheckerResult struct {
	Schema     string            `json:"schema"`
	Decision   string            `json:"decision"`
	Properties map[string]string `json:"properties"`
}

// historyCheckCommand is `capsulectl-book history-check <token>`: the card the
// core hands over on standard input is checked as Standard History §6 says
// (standardhistoryhost.CardChecker), and the answer is accept, refuse or not_checked.
// A token this plugin does not declare, or a card the checker cannot run on,
// answers not_checked or fails; the core never accepts either.
func historyCheckCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "history-check <token>",
		Short:  "Check a standard_history card read from standard input (called by `capsulectl verify --history`)",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			card, err := io.ReadAll(io.LimitReader(c.InOrStdin(), historyCheckMaxCard+1))
			if err != nil {
				return err
			}
			if len(card) > historyCheckMaxCard {
				return cli.InputError("the card is larger than " + fmt.Sprint(historyCheckMaxCard) + " bytes")
			}
			verdict, err := standardhistoryhost.CardChecker(args[0], card)
			if err != nil {
				return err
			}
			result := historyCheckerResult{Schema: historyCheckerSchema, Decision: string(verdict.State), Properties: map[string]string{}}
			for _, row := range verdict.Properties {
				result.Properties[row.Name] = row.Status
			}
			if verdict.State != store.CardAccept && verdict.State != store.CardRefuse {
				result.Decision = string(store.CardNotChecked)
			}
			out, err := json.Marshal(result)
			if err != nil {
				return err
			}
			_, err = c.OutOrStdout().Write(append(out, '\n'))
			return err
		},
	}
}

// historyCheckerTokens are the card tokens the plugin declares a checker for:
// standardhistoryhost.StandardHistoryCardTokens, as the pinned internal/plugin
// has them.
func historyCheckerTokens() []string {
	return append([]string(nil), standardhistoryhost.StandardHistoryCardTokens...)
}
