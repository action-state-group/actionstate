package deal

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"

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
				return g.named(file, err)
			}
		}
	}
	return nil
}

// sealCheck is next with the account read ahead of it: a record to send that
// writes the deal's account is refused before it is sealed. The deal's
// digests are read here, not inside the store's write.
func (s *dealSession) sealCheck(ctx context.Context, dealID string, next dealapi.BeforeSeal) (dealapi.BeforeSeal, error) {
	g, err := s.sendGate(ctx, dealID)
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

// sendGate is accountGateOf for what goes to the other side.
func (s *dealSession) sendGate(ctx context.Context, dealID string) (*accountGate, error) {
	g, err := s.accountGateOf(ctx, dealID)
	if g != nil {
		g.pastRefs = true
	}
	return g, err
}

// refuseInStep refuses a step before it is sealed when a field other than the
// bank account writes the deal's account (actionstate#3954): another member
// of its terms, a change's source, or an approval's own option label. The
// person's own words, the other side's messages and a payment reference are
// recorded as given, and so is what the offer itself states in that member.
func (s *dealSession) refuseInStep(ctx context.Context, dealID string, events []sealedEvent, ev dealEvent) error {
	g, err := s.accountGateFrom(ctx, dealID, append(slices.Clone(events), sealedEvent{Event: ev}))
	if err != nil || g == nil {
		return err
	}
	offered := map[string]string{}
	for _, se := range events {
		if o := se.Event.Open; o != nil {
			if err := termFields(o.Terms, offered); err != nil {
				return err
			}
		}
	}
	fields := map[string]string{}
	for _, t := range eventTerms(ev) {
		given := map[string]string{}
		if err := termFields(*t, given); err != nil {
			return err
		}
		for name, v := range given {
			if offered[name] != v {
				fields[name] = v
			}
		}
	}
	if c := ev.Change; c != nil && c.Source != "" {
		fields["source"] = c.Source
	}
	if a := ev.Approval; a != nil {
		for name, label := range a.ShownOptions {
			fields["the "+printableTerm(name)+" option"] = label
		}
	}
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		raw, err := json.Marshal(fields[field])
		if err != nil {
			return err
		}
		if err := g.check(raw); err != nil {
			return cli.InputError(`Not recorded: "` + field + `" contains this deal's bank account number. The number belongs only in the bank account field. Take it out of "` + field + `" and try again.`)
		}
	}
	return nil
}

// checkMember reads a leg's payment_ref before it is sealed: every member of
// it but its value.
func (g *accountGate) checkMember(ref []byte) error {
	if g == nil {
		return nil
	}
	wrapped, err := json.Marshal(map[string]json.RawMessage{"payment_ref": ref})
	if err != nil {
		return err
	}
	return g.check(wrapped)
}

// named says the refusal came from a payment reference, when the file passes
// once the deal's references are read past.
func (g *accountGate) named(file []byte, refused error) error {
	if g == nil {
		return refused
	}
	past := *g
	past.pastRefs = true
	if past.check(file) != nil {
		return refused
	}
	return cli.InputError(refused.Error() + " (payment_ref)")
}

// termFields writes each text member of t, by the name the person sees, into
// fields; the bank account itself is left out.
func termFields(t dealTerms, fields map[string]string) error {
	conditions := t.Conditions
	t.Conditions = nil
	for name, v := range conditions {
		if name != bankAccountCondition {
			fields[agreedWords(printableTerm(name))] = v
		}
	}
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	var members map[string]any
	if err := json.Unmarshal(raw, &members); err != nil {
		return err
	}
	for name, v := range members {
		switch v := v.(type) {
		case string:
			fields[agreedWords(name)] = v
		case map[string]any, []any:
			// A nested member is read whole, its keys and strings.
			nested, err := json.Marshal(v)
			if err != nil {
				return err
			}
			fields[agreedWords(name)] = string(nested)
		}
	}
	return nil
}

type accountGate struct {
	key     []byte // not 32 bytes: the store no longer holds it
	forms   map[string]bool
	endings map[string]bool
	// pastRefs reads past the payment_ref members, and nothing else: a
	// payment reference is the bank's own fact, recorded as given and sent to
	// the other side (actionstate#3954). A copy for anyone else reads them.
	pastRefs bool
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
	return s.accountGateFrom(ctx, dealID, events)
}

// accountGateFrom is accountGateOf over events, a step about to be sealed
// among them.
func (s *dealSession) accountGateFrom(ctx context.Context, dealID string, events []sealedEvent) (*accountGate, error) {
	g := &accountGate{forms: map[string]bool{}, endings: map[string]bool{}}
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
	err := s.db.QueryRowContext(ctx, `SELECT account_key FROM deal_account_keys WHERE deal_id=?`, dealID).Scan(&g.key)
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

// check refuses data that writes one of the deal's accounts, spaced or glued
// to other words: in the whole text and, for JSON, in every key and string.
func (g *accountGate) check(data []byte) error {
	if g == nil {
		return nil
	}
	if len(g.key) != 32 {
		return cli.InputError("refusing to write the copy: this store no longer holds the deal's account key, so the copy cannot be checked for the deal's bank account")
	}
	if g.pastRefs {
		var v any
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		if dec.Decode(&v) == nil {
			return g.readPastRefs(v, 0)
		}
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

// readPastRefs reads every key and value of v but a payment_ref's value,
// opening what is encoded so that a reference inside it is known by its name.
func (g *accountGate) readPastRefs(v any, depth int) error {
	switch t := v.(type) {
	case map[string]any:
		for k, m := range t {
			if err := g.read(k, depth); err != nil {
				return err
			}
			if k == "payment_ref" {
				ref, ok := m.(map[string]any)
				if !ok {
					continue
				}
				ref = maps.Clone(ref)
				delete(ref, "value")
				m = ref
			}
			if err := g.readPastRefs(m, depth); err != nil {
				return err
			}
		}
	case []any:
		for _, m := range t {
			if err := g.readPastRefs(m, depth); err != nil {
				return err
			}
		}
	case json.Number:
		return g.read(t.String(), depth)
	case string:
		if depth < 2 {
			for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawURLEncoding} {
				raw, err := enc.DecodeString(t)
				var inner any
				if err == nil {
					dec := json.NewDecoder(bytes.NewReader(raw))
					dec.UseNumber()
					if dec.Decode(&inner) == nil {
						return g.readPastRefs(inner, depth+1)
					}
				}
			}
		}
		return g.read(t, depth)
	}
	return nil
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
