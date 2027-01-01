package deal

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// dealDisclosuresCommand reads back the disclosure records the deal's shares
// put on record (recordShare), as the holder's own store holds them. It is the
// holder's reader only: the output goes to stdout, carries each record's
// nonce, recipient and withheld records, and feeds no share, page or bundle.
func dealDisclosuresCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "disclosures", Short: "Your deal's sealed disclosure records, for your own reading (read-only)", Long: "The sealed disclosure record of each share of the deal, as your store holds it, each with its digest and its sequence on the deal's disclosure log. A History you wrote for someone else is listed too, as written for them; so are a History card made for the deal (standard-history card --deal) and a copy made for an adjudicator. Not listed: a History card made for no deal, agreement and settlement files. For your own reading only: never put the output in a share or a file you send. Read-only: seals and writes nothing, and reads the log not at all.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		dealID, _ := c.Flags().GetString("deal")
		if dealID == "" {
			return cli.InputError("--deal is required: " + dealIDHint)
		}
		if !dealIDPattern.MatchString(dealID) {
			return cli.InputError("--deal must be " + dealIDHint + ": deal- followed by 16 hex characters")
		}
		digest, _ := c.Flags().GetString("record")
		if digest != "" && !contentDigestPattern.MatchString(digest) {
			return cli.InputError("--record must be a disclosure record digest: 64 lowercase hex characters, as a share prints in disclosure_record")
		}
		// The records are read from the store, with no deal log opened: an
		// x-deal-v1 deal, which has no log of its own, is listed like any.
		s, err := openDealReadFor(c.Context(), p, dealID)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		if err = s.knownDeal(c.Context(), dealID); err != nil {
			return err
		}
		out, err := s.disclosures(c.Context(), dealID, digest)
		if err != nil {
			return err
		}
		if list, _ := out["disclosures"].([]map[string]any); len(list) == 0 {
			out = speakFor(c, out, func(w cli.Wording) cli.Narration {
				return cli.Narration{Voice: cli.VoiceReport, Say: w.Line("say.disclosures.none", nil)}
			})
		}
		return cli.Output(c, out)
	}}
	cmd.Flags().String("deal", "", "Deal id")
	cmd.Flags().String("record", "", "Only the record with this digest (a share's disclosure_record)")
	return cmd
}

// disclosures lists the deal's stored records in the order they were sealed,
// or the one with the given digest. Each record is the object recordShare
// stored. A row still at sequence 0 was never confirmed on the log (recordShare
// inserts before it appends), so it is not listed, as deal_requests rows are
// not (exchangeRows). Its JCS digest is
// recomputed and must be the digest stored with it (the one its share sealed);
// the log itself is not re-read.
func (s *dealSession) disclosures(ctx context.Context, dealID, only string) (_ map[string]any, err error) {
	q, args := `SELECT n, record_digest, cll_sequence, record FROM deal_disclosures WHERE deal_id=? AND cll_sequence>0 ORDER BY n`, []any{dealID}
	if only != "" {
		q, args = `SELECT n, record_digest, cll_sequence, record FROM deal_disclosures WHERE deal_id=? AND cll_sequence>0 AND record_digest=? ORDER BY n`, append(args, only)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	list := []map[string]any{}
	seen := map[string]bool{} // the History picks that have a record
	for rows.Next() {
		var n, seq int64
		var digest, raw string
		if err := rows.Scan(&n, &digest, &seq, &raw); err != nil {
			return nil, err
		}
		// Numbers as sealed: a full answer's record counts its records, and a
		// count read back as a float has another digest.
		record, err := cli.DecodeBundleJSON([]byte(raw))
		if err != nil {
			return nil, cli.ErrConflict
		}
		again, err := canonical.JSONDigest(record)
		if err != nil || again != digest {
			return nil, cli.ErrConflict
		}
		row := map[string]any{"n": n, "disclosure_record": digest, "sequence": seq, "log_id": dealDisclosureLogID(dealID), "record": record}
		if selection, ok := record["selection_record"].(string); ok {
			seen[selection] = true
			row["kind"], row["written_for"], row["payments"] = "history", record["recipient"], record["payments"]
		}
		list = append(list, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if only != "" && len(list) == 0 {
		return nil, cli.InputError("this deal has no disclosure record with digest " + only)
	}
	if only == "" {
		older, err := s.writtenHistories(ctx, dealID, seen)
		if err != nil {
			return nil, err
		}
		list = append(list, older...)
	}
	return map[string]any{"deal_id": dealID, "disclosures": list}, nil
}

// olderHistoryPayments stands where a row from before the disclosure record
// would say whether the file carried payments (Sherlock's words).
const olderHistoryPayments = "We can't tell whether this copy included payments."

// writtenHistories lists the Histories for someone else that hold the deal and
// have no disclosure record: each sealed pick on a History's own log
// (historyBundle), as an earlier version wrote them. A row says when and for
// whom; whether the file carried payments was not kept.
func (s *dealSession) writtenHistories(ctx context.Context, dealID string, recorded map[string]bool) (_ []map[string]any, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT log_id FROM cll_entries WHERE log_id LIKE ?`, HistoryLogPrefix+"%")
	if err != nil {
		return nil, err
	}
	var logs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		logs = append(logs, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, id := range logs {
		row, err := s.writtenHistory(ctx, id, dealID)
		if err != nil {
			return nil, fmt.Errorf("the History sealed on %s cannot be read: %w", id, err)
		}
		if row != nil && !recorded[row["selection_record"].(string)] {
			out = append(out, row)
		}
	}
	slices.SortFunc(out, func(a, b map[string]any) int { return strings.Compare(a["at"].(string), b["at"].(string)) })
	return out, nil
}

// writtenHistory is the row of the History sealed on logID, nil when it was
// the holder's own copy or did not pick the deal.
func (s *dealSession) writtenHistory(ctx context.Context, logID, dealID string) (_ map[string]any, err error) {
	dp := s.p
	dp.LogID = logID
	t, err := cli.OpenTarget(ctx, dp, cli.UseRead)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, t.Close()) }()
	entries, err := t.Log.ScanEntries(ctx, 0, cll.MaxScanLimit)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	capsuleID := hex.EncodeToString(entries[0].Value)
	record, err := t.Artifacts.Get(ctx, capsuleID)
	if err != nil {
		return nil, err
	}
	var content []byte
	for _, a := range record.Artifacts {
		if a.Binding == artifact.PayloadDigest && a.State == artifact.Present {
			content = a.Content
		}
	}
	var pick struct {
		Audience  string `json:"audience"`
		Recipient string `json:"recipient"`
		Selection []struct {
			DealID string `json:"deal_id"`
		} `json:"selection"`
	}
	if err := json.Unmarshal(content, &pick); err != nil {
		return nil, err
	}
	if pick.Audience != DealAudienceHistory {
		return nil, nil
	}
	for _, picked := range pick.Selection {
		if picked.DealID == dealID {
			return map[string]any{"kind": "history", "written_for": pick.Recipient, "selection_record": capsuleID,
				"at": entries[0].AppendedAt.UTC().Format(time.RFC3339), "payments": olderHistoryPayments}, nil
		}
	}
	return nil, nil
}

// knownDeal refuses a deal this profile does not hold, of either version.
func (s *dealSession) knownDeal(ctx context.Context, dealID string) error {
	v1, err := s.isV1Deal(ctx, dealID)
	if err != nil || v1 {
		return err
	}
	steps, err := s.index.stepCount(ctx, dealID)
	if err != nil && !strings.Contains(err.Error(), "no such table") {
		return err
	}
	if steps == 0 {
		return cli.InputError("unknown deal: " + dealID)
	}
	return nil
}
