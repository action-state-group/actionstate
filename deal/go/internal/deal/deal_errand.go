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

const (
	errandState = "no_offer"
	// unattachedID keeps the shop's papers that belong to no errand. It is
	// not an errand: --deal never takes it.
	unattachedID    = dealapi.ErrandPrefix + "unattached"
	unattachedState = "unattached"
)

type errandNote struct {
	At    string `json:"at"`
	From  string `json:"from"`
	Words string `json:"words,omitempty"`
	// Email is set on an email: the domain it says it is from, and whether
	// its sender could be checked.
	Email *errandEmail `json:"email,omitempty"`
}

type errandEmail struct {
	FromDomain    string `json:"from_domain,omitempty"`
	SenderChecked bool   `json:"sender_checked"`
}

// errandFiled is where a paper was put and on what ground. A matching name,
// item, amount or sender is never a ground (actionstate#4567).
type errandFiled struct {
	In     string `json:"in"`
	Ground string `json:"ground"`
	Hint   string `json:"hint,omitempty"`
}

type errandAnswer struct {
	dealListing
	Filed *errandFiled `json:"filed,omitempty"`
}

var errandIDInText = regexp.MustCompile(`errand-[0-9a-f]{16}`)

// noteErrand is `deal note --from`: it begins an errand, or adds to the one
// --deal names.
func noteErrand(c *cobra.Command) (err error) {
	var other []string
	c.Flags().Visit(func(f *pflag.Flag) {
		if c.LocalNonPersistentFlags().Lookup(f.Name) != nil && !slices.Contains([]string{"from", "words", "deal", "email", "key-record", "dmarc-record"}, f.Name) {
			other = append(other, "--"+f.Name)
		}
	})
	if len(other) > 0 {
		return cli.InputError("--from goes with --words or --email, and --deal, not " + strings.Join(other, ", "))
	}
	from, _ := c.Flags().GetString("from")
	words, _ := c.Flags().GetString("words")
	emailPath, _ := c.Flags().GetString("email")
	keyPath, _ := c.Flags().GetString("key-record")
	dmarcPath, _ := c.Flags().GetString("dmarc-record")
	said := strings.TrimSpace(words)
	switch {
	case from != "person" && from != "shop":
		return cli.InputError("--from must be person or shop")
	case emailPath != "" && from != "shop":
		return cli.InputError("--email goes with --from shop")
	case emailPath == "" && (keyPath != "" || dmarcPath != ""):
		return cli.InputError("--key-record and --dmarc-record go with --email")
	case emailPath != "" && words != "":
		return cli.InputError("give --words or --email, one thing per call")
	case emailPath == "" && (said == "" || said == wordsPlaceholder):
		return cli.InputError("--from " + from + " needs what was said: --words, or for the shop --email")
	}
	// The sender is checked before the store is locked, as `note --kind
	// evidence --email` does.
	ev := dealEvent{Kind: "message", Message: &dealMessage{From: "user", Text: words}}
	paper := words
	if from == "shop" {
		ev.Message.From = "counterparty"
	}
	if emailPath != "" {
		var deferred *keysUnreachableError
		ev.Evidence = &dealEvidence{About: "a paper from the shop", Source: "merchant_email"}
		if err := attachEmail(ev.Evidence, emailPath, keyPath, dmarcPath); err != nil && !errors.As(err, &deferred) {
			return err
		}
		if ev.Evidence.Email == nil {
			// The keys could not be read: the mail is kept as it came, its
			// sender unchecked.
			raw, err := cli.ReadInput(emailPath)
			if err != nil {
				return err
			}
			ev.Evidence.Email = &merchantEmail{Raw: raw}
		}
		paper = string(ev.Evidence.Email.Raw)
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
	before, err := s.errandListings(ctx, nil)
	if err != nil {
		return err
	}
	var filed *errandFiled
	switch {
	case id != "":
		if !slices.ContainsFunc(before, func(l dealListing) bool { return l.DealID == id }) {
			return cli.InputError("unknown errand: " + id)
		}
		if from == "shop" {
			filed = &errandFiled{In: id, Ground: "you named it"}
		}
	case from == "person":
		raw := make([]byte, 8)
		if _, err = rand.Read(raw); err != nil {
			return err
		}
		id = dealapi.ErrandPrefix + hex.EncodeToString(raw)
	default:
		filed = filePaper(before, paper, ev.Evidence)
		id = filed.In
	}
	nonce := make([]byte, 32)
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	commitment, err := dealprofile.CommitText(hex.EncodeToString(nonce), paper)
	if err != nil {
		return err
	}
	producer := currentProducer()
	steps, err := st.SealJournal(ctx, id, dealapi.JournalStep{Kind: "message", Build: func(f dealapi.StepFacts) (dealapi.StepParts, error) {
		e := ev
		e.N, e.At, e.Prev, e.DealID = f.N, f.At, f.Prev, id
		e.Nonces = map[string]string{"content": hex.EncodeToString(nonce)}
		local, err := json.Marshal(e)
		if err != nil {
			return dealapi.StepParts{}, err
		}
		return dealapi.StepParts{Local: local, Record: &dealapi.JournalRecord{
			RecordType: xdealv1.TypeMessage,
			Block: map[string]any{"commit_alg": dealprofile.CommitAlg,
				"producer": map[string]any{"name": producer.Name, "version": producer.Version, "commit": producer.Commit}},
			Body: map[string]any{"from": e.Message.From, "content_commitment": commitment},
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
	return json.NewEncoder(c.OutOrStdout()).Encode(errandAnswer{listings[i], filed})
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
			l := dealListing{DealID: id, Kind: "errand", State: errandState, OpenedAt: ev.At}
			if id == unattachedID {
				l.Kind, l.State = "paper", unattachedState
			}
			out = append(out, l)
		}
		l := &out[len(out)-1]
		l.LastRecordAt = ev.At
		note := errandNote{At: ev.At, From: "person", Words: ev.Message.Text}
		if ev.Message.From == "counterparty" {
			note.From = "shop"
		}
		if ev.Evidence != nil && ev.Evidence.Email != nil {
			note.Email = &errandEmail{FromDomain: ev.Evidence.Email.DKIM.FromDomain, SenderChecked: ev.Evidence.Email.DKIM.Result == "pass"}
		}
		l.Noted = append(l.Noted, note)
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

// filePaper chooses where a shop's paper goes when the caller named no
// errand: the one whose exact id the paper carries, else none.
func filePaper(errands []dealListing, paper string, ev *dealEvidence) *errandFiled {
	var named []string
	for _, id := range errandIDInText.FindAllString(paper, -1) {
		if !slices.Contains(named, id) && slices.ContainsFunc(errands, func(l dealListing) bool { return l.DealID == id }) {
			named = append(named, id)
		}
	}
	switch len(named) {
	case 1:
		return &errandFiled{In: named[0], Ground: "the paper carries its id"}
	case 0:
	default:
		return &errandFiled{In: unattachedID, Ground: "the paper carries the ids of " + strings.Join(named, " and ") + ": ask the person which"}
	}
	out := &errandFiled{In: unattachedID, Ground: "nothing in the paper names an errand"}
	if ev == nil || ev.Email == nil || ev.Email.DKIM.Result != "pass" {
		return out
	}
	for _, l := range errands {
		if l.DealID != unattachedID && slices.ContainsFunc(l.Noted, func(n errandNote) bool {
			return n.Email != nil && n.Email.SenderChecked && n.Email.FromDomain == ev.Email.DKIM.FromDomain
		}) {
			out.Hint = "same checked sender as " + l.DealID + "; that alone does not file it there"
			break
		}
	}
	return out
}
