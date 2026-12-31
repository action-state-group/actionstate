// SPDX-License-Identifier: Apache-2.0

package deal

// An errand is what a person asked for before there is any offer: their words,
// sealed as messages in the journal under an errand id (actionstate#4567). It
// is not a deal, and no command that takes a deal id takes it.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var errandIDPattern = regexp.MustCompile(`^errand-[0-9a-f]{16}$`)

const errandState = "no_offer"

type errandNote struct {
	At    string `json:"at"`
	From  string `json:"from"`
	Words string `json:"words"`
}

// noteErrand is `deal note --from`: it begins an errand, or adds to the one
// --deal names.
func noteErrand(c *cobra.Command) (err error) {
	var other []string
	c.Flags().Visit(func(f *pflag.Flag) {
		if c.LocalNonPersistentFlags().Lookup(f.Name) != nil && !slices.Contains([]string{"from", "words", "deal"}, f.Name) {
			other = append(other, "--"+f.Name)
		}
	})
	if len(other) > 0 {
		return cli.InputError("--from goes with --words and --deal only, not " + strings.Join(other, ", "))
	}
	if from, _ := c.Flags().GetString("from"); from != "person" {
		return cli.InputError("--from must be person")
	}
	words, _ := c.Flags().GetString("words")
	if strings.TrimSpace(words) == "" || strings.TrimSpace(words) == wordsPlaceholder {
		return cli.InputError("--from person needs --words: what the person said")
	}
	id, _ := c.Flags().GetString("deal")
	if id != "" && !errandIDPattern.MatchString(id) {
		return cli.InputError("--from adds to an errand: --deal is its errand- id, or left out to begin one")
	}
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	s, err := openDealSession(ctx, p)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	if _, err := s.requireV1(ctx); err != nil {
		return err
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return err
	}
	var begun []dealapi.Step
	if id == "" {
		raw := make([]byte, 8)
		if _, err = rand.Read(raw); err != nil {
			return err
		}
		id = dealapi.ErrandPrefix + hex.EncodeToString(raw)
	} else if begun, err = st.Steps(ctx, id); err != nil {
		return err
	} else if len(begun) == 0 {
		return cli.InputError("unknown errand: " + id)
	}
	nonce := make([]byte, 32)
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	commitment, err := dealprofile.CommitText(hex.EncodeToString(nonce), words)
	if err != nil {
		return err
	}
	producer := currentProducer()
	steps, err := st.SealJournal(ctx, id, dealapi.JournalStep{Kind: "message", Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		local, err := json.Marshal(dealEvent{Kind: "message", N: f.N, At: f.At, Prev: f.Prev, DealID: id,
			Message: &dealMessage{From: "user", Text: words}, Nonces: map[string]string{"content": hex.EncodeToString(nonce)}})
		if err != nil {
			return dealapi.StepParts{}, err
		}
		return dealapi.StepParts{Local: local, Record: &dealapi.JournalRecord{
			RecordType: xdealv1.TypeMessage,
			Block: map[string]any{"commit_alg": dealprofile.CommitAlg,
				"producer": map[string]any{"name": producer.Name, "version": producer.Version, "commit": producer.Commit}},
			Body: map[string]any{"from": "user", "content_commitment": commitment},
		}}, nil
	}})
	if err != nil {
		return libErr(err)
	}
	listings, err := s.errandListings(ctx, nil)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(listings, func(l dealListing) bool { return l.DealID == id })
	if i < 0 || len(steps) != 1 {
		return cli.ErrConflict
	}
	return json.NewEncoder(c.OutOrStdout()).Encode(listings[i])
}

// errandListings are the store's errands, oldest first; with in, those with
// something said in the range, holding nothing said at or after its end.
func (s *dealSession) errandListings(ctx context.Context, in *dealListBounds) (_ []dealListing, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, local FROM deal_v1_events WHERE deal_id LIKE ? ORDER BY deal_id, n`, dealapi.ErrandPrefix+"%")
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var out []dealListing
	within := map[string]bool{}
	for rows.Next() {
		var id, local string
		if err := rows.Scan(&id, &local); err != nil {
			return nil, err
		}
		var ev dealEvent
		if err := json.Unmarshal([]byte(local), &ev); err != nil || ev.Message == nil {
			return nil, errors.Join(cli.ErrConflict, err)
		}
		at, err := time.Parse(time.RFC3339, ev.At)
		if err != nil {
			return nil, errors.Join(cli.ErrConflict, err)
		}
		if in != nil && !in.until.IsZero() && !at.Before(in.until) {
			continue
		}
		if len(out) == 0 || out[len(out)-1].DealID != id {
			out = append(out, dealListing{DealID: id, Kind: "errand", State: errandState, OpenedAt: ev.At})
		}
		l := &out[len(out)-1]
		l.LastRecordAt = ev.At
		l.Noted = append(l.Noted, errandNote{At: ev.At, From: "person", Words: ev.Message.Text})
		if in != nil && in.contains(at) {
			within[id] = true
		}
	}
	if in != nil {
		out = slices.DeleteFunc(out, func(l dealListing) bool { return !within[l.DealID] })
	}
	slices.SortStableFunc(out, func(a, b dealListing) int { return strings.Compare(a.OpenedAt, b.OpenedAt) })
	return out, rows.Err()
}
