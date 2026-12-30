package deal

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// refuseAccounts is the one read of a finished file that leaves for someone
// else for the bank accounts of the deals in it (actionstate#3827): a share,
// a History, an answer. A record to send is read by sealCheck. The store holds no number, only its keyed
// digest, so every run of the file that could be written as an account is
// digested under the deal's key and compared. It does not find a number
// split over two fields, written in words or shown in a picture.
func (s *dealSession) refuseAccounts(ctx context.Context, dealIDs []string, files ...[]byte) error {
	for _, id := range dealIDs {
		g, err := s.accountGateOf(ctx, id)
		if err != nil {
			return err
		}
		for _, file := range files {
			if err := g.check(file); err != nil {
				return err
			}
		}
	}
	return nil
}

// sealCheck is next with the account read ahead of it: a record to send that
// writes the deal's account is refused before it is sealed. The deal's
// digests are read here, not inside the store's write.
func (s *dealSession) sealCheck(ctx context.Context, dealID string, next dealapi.BeforeSeal) (dealapi.BeforeSeal, error) {
	g, err := s.accountGateOf(ctx, dealID)
	if err != nil {
		return nil, err
	}
	return func(rec xdealv1.Record, auth *xdealv1.ActAuthorization) error {
		raw, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		if err := g.check(raw); err != nil {
			return err
		}
		return next(rec, auth)
	}, nil
}

type accountGate struct {
	dealID  string
	key     []byte // not 32 bytes: the store no longer holds it
	forms   map[string]bool
	endings map[string]bool
}

// accountSteps reads a deal's local steps as stored, writing nothing.
func (s *dealSession) accountSteps(ctx context.Context, dealID string) ([]sealedEvent, error) {
	v1, err := s.isV1Deal(ctx, dealID)
	if err != nil {
		return nil, err
	}
	if v1 {
		return s.v1StoredEvents(ctx, dealID)
	}
	rows, err := s.index.steps(ctx, stepFilter{DealID: dealID})
	if err != nil {
		return nil, err
	}
	events := make([]sealedEvent, len(rows))
	for i, r := range rows {
		if err := cli.DecodeJSON([]byte(r.Local), &events[i].Event); err != nil {
			return nil, cli.ErrConflict
		}
	}
	return events, nil
}

// accountGateOf is nil for a deal that never recorded an account in that form.
func (s *dealSession) accountGateOf(ctx context.Context, dealID string) (*accountGate, error) {
	events, err := s.accountSteps(ctx, dealID)
	if err != nil {
		return nil, err
	}
	g := &accountGate{dealID: dealID, forms: map[string]bool{}, endings: map[string]bool{}}
	// A form the offer itself states is its writer's text, not a digest made
	// under this deal's key.
	given := map[string]bool{}
	for _, se := range events {
		if o := se.Event.Open; o != nil {
			given[o.Terms.Conditions[bankAccountCondition]] = true
		}
	}
	add := func(v string) {
		if accountFingerprint.MatchString(v) && !given[v] {
			g.forms[v] = true
			g.endings[v[len("ending "):len("ending 0000")]] = true
		}
	}
	for _, se := range events {
		for _, t := range eventTerms(se.Event) {
			add(t.Conditions[bankAccountCondition])
		}
		if sn := se.Event.Snapshot; sn != nil && sn.ComparedAccounts != nil {
			add(sn.ComparedAccounts.Asked)
			add(sn.ComparedAccounts.Agreed)
			add(sn.ComparedAccounts.Terms)
		}
	}
	if len(g.forms) == 0 {
		return nil, nil
	}
	err = s.db.QueryRowContext(ctx, `SELECT account_key FROM deal_account_keys WHERE deal_id=?`, dealID).Scan(&g.key)
	if errors.Is(err, sql.ErrNoRows) {
		return g, nil
	}
	return g, err
}

var (
	accountRuns = regexp.MustCompile(`[A-Za-z0-9]+`)
	// accountGap is what normalizedAccount takes out of a number, and
	// white space of any kind.
	accountGap = regexp.MustCompile(`^[\s\p{Z}\x{0B}\x{85}\-./]+$`)
)

const (
	accountMaxLength = 34 // accountNumber's upper bound
	accountMinDigits = 4
)

// keyLost reports that values were made under a deal key the store no longer
// has.
func (g *accountGate) keyLost() bool {
	return g != nil && len(g.forms) > 0 && len(g.key) != 32
}

// check refuses data that writes one of the deal's accounts, spaced or glued
// to other words: in the whole text and, for JSON, in every key and string.
func (g *accountGate) check(data []byte) error {
	if g == nil {
		return nil
	}
	if len(g.key) != 32 {
		return cli.InputError("refusing to write the copy: this store no longer holds the deal's account key, so the copy cannot be checked for the deal's bank account")
	}
	data = withoutEncoded(data)
	// The deal's own id is random hex too.
	if g.dealID != "" {
		data = bytes.ReplaceAll(data, []byte(g.dealID), []byte("~"))
	}
	if err := g.read(string(data), 0); err != nil {
		return err
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return nil
	}
	var walk func(any) error
	walk = func(x any) error {
		switch t := x.(type) {
		case map[string]any:
			for k, v := range t {
				if err := g.read(k, 0); err != nil {
					return err
				}
				if err := walk(v); err != nil {
					return err
				}
			}
		case []any:
			for _, v := range t {
				if err := walk(v); err != nil {
					return err
				}
			}
		case string:
			return g.read(t, 0)
		}
		return nil
	}
	return walk(v)
}

// read reads s as written and with its escapes (URL, HTML, JSON) decoded,
// each folded the same way, and what its encoded runs hold.
func (g *accountGate) read(s string, depth int) error {
	written, decoded := foldDecoded(s), foldText(s)
	texts := []string{written}
	if decoded != written {
		texts = append(texts, decoded)
	}
	for _, text := range texts {
		if depth < 2 {
			for _, run := range gateEncoded.FindAllString(text, -1) {
				if inner, ok := gateDecode(run); ok {
					if err := g.read(inner, depth+1); err != nil {
						return err
					}
				}
			}
		}
		if err := g.scan([]byte(text)); err != nil {
			return err
		}
	}
	return nil
}

func (g *accountGate) scan(text []byte) error {
	// The text's letters and digits, joined where only what
	// normalizedAccount removes stands between them; a break elsewhere.
	joined := make([]byte, 0, len(text))
	end := 0
	for _, loc := range accountRuns.FindAllIndex(text, -1) {
		if len(joined) > 0 && !accountGap.Match(text[end:loc[0]]) {
			joined = append(joined, '\n')
		}
		joined = append(joined, bytes.ToUpper(text[loc[0]:loc[1]])...)
		end = loc[1]
	}
	// An account ends with its recorded last four, so only the runs ending
	// there are digested, each at most accountMaxLength long: the work grows
	// with the text's length, and a number glued to other words is found.
	for e := accountMinDigits; e <= len(joined); e++ {
		if !g.endings[string(joined[e-4:e])] {
			continue
		}
		for b := e - 4; b >= 0 && e-b <= accountMaxLength && joined[b] != '\n'; b-- {
			if g.holds(string(joined[b:e])) {
				return cli.InputError("refusing to write the copy: it carries the deal's bank account number")
			}
		}
	}
	return nil
}

func (g *accountGate) holds(n string) bool {
	return accountNumber.MatchString(n) && len(nonDigit.ReplaceAllString(n, "")) >= accountMinDigits && g.forms[accountForm(g.key, n)]
}
