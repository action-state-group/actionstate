package deal

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/spf13/cobra"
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
		if g != nil && s.refereeSeesAccount {
			g.pastRefs = true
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
	offered := map[accountField]bool{}
	for _, se := range events {
		if o := se.Event.Open; o != nil {
			fields, err := membersOf("", o.Terms)
			if err != nil {
				return err
			}
			for _, f := range fields {
				offered[f] = true
			}
		}
	}
	var fields []accountField
	add := func(label string, v any) error {
		got, err := membersOf(label, v)
		fields = append(fields, got...)
		return err
	}
	for _, t := range eventTerms(ev) {
		got, err := membersOf("", *t)
		if err != nil {
			return err
		}
		for _, f := range got {
			if !offered[f] {
				fields = append(fields, f)
			}
		}
	}
	if c := ev.Change; c != nil {
		change := *c
		change.Terms = nil
		if err := add("", change); err != nil {
			return err
		}
	}
	if e := ev.Evidence; e != nil {
		if err := add("", map[string]any{"about": e.About, "source": e.Source, "detail": e.Detail, "who": e.Who}); err != nil {
			return err
		}
	}
	if e := ev.Evidence; e != nil && e.Wrapped != nil {
		if err := add("", map[string]any{"object type": e.Wrapped.Type}); err != nil {
			return err
		}
	}
	if a := ev.Approval; a != nil {
		for name, label := range a.ShownOptions {
			fields = append(fields, accountField{label: "the name of an option", value: name}, accountField{label: "the " + printableTerm(name) + " option", value: label})
		}
	}
	for _, f := range fields {
		// The value is checked as JSON so that its own digits are read and no
		// name is joined to them.
		raw, err := json.Marshal([]string{f.value})
		if err != nil {
			return err
		}
		if g.check(raw) != nil {
			return cli.InputError(`Not recorded: "` + f.label + `" contains this deal's bank account number. The number belongs only in the bank account field. Take it out of "` + f.label + `" and try again.`)
		}
	}
	return nil
}

// accountField is one text an agent filled in: the name the person sees and
// what it says.
type accountField struct{ path, label, value string }

// membersOf is every name and text of v's JSON form, the bank account's own
// left out. A name is read as a text of its own, and is never repeated in the
// refusal.
func membersOf(label string, v any) ([]accountField, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var tree any
	dec := json.NewDecoder(bytes.NewReader(raw))
	// An amount or a quantity is read as written.
	dec.UseNumber()
	if err := dec.Decode(&tree); err != nil {
		return nil, err
	}
	var out []accountField
	var walk func(path, label string, v any)
	walk = func(path, label string, v any) {
		switch t := v.(type) { //nolint:antislop // decoded JSON of any shape
		case string:
			out = append(out, accountField{path, label, t})
		case json.Number:
			out = append(out, accountField{path, label, t.String()})
		case []any:
			for _, m := range t {
				walk(path, label, m)
			}
		case map[string]any:
			for _, name := range slices.Sorted(maps.Keys(t)) {
				if name == bankAccountCondition {
					continue
				}
				out = append(out, accountField{path + "/", "a name under " + cmp.Or(label, "the terms"), name})
				walk(path+"/"+name, agreedWords(printableTerm(name)), t[name])
			}
		}
	}
	walk(label, label, tree)
	return out, nil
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

// maxAccountText is longer than any account number as typed, separators and
// all.
const maxAccountText = 80

// refereeAccountFlag is the sender's answer to whether the referee's copy may
// show the account their bank wrote into a payment reference.
const refereeAccountFlag = "referee-account"

const refereeAccountUsage = "On a referee's copy: the person's answer, yes or no, to whether it may show the bank account number their bank wrote into a payment reference"

// refereeAccountQuestion is put to whoever sends the dispute, each time.
const refereeAccountQuestion = "The payment reference from your bank contains the bank account number used in this deal. " +
	"The referee named in this deal would see it in their copy. Include it? If not, no copy is made for the referee, " +
	"and this dispute cannot go to them. No other third party receives it."

// refereeAccount asks before the copy for the deal's referee shows the account
// in a payment reference, and records the answer (actionstate#3954). An
// account anywhere else in the copy is refused as in any other.
func (s *dealSession) refereeAccount(c *cobra.Command, dealID, referee string, file []byte) error {
	ctx := c.Context()
	g, err := s.accountGateOf(ctx, dealID)
	if err != nil || g == nil || g.check(file) == nil {
		return err
	}
	past := *g
	past.pastRefs = true
	if err := past.check(file); err != nil {
		return err
	}
	answer, _ := c.Flags().GetString(refereeAccountFlag)
	switch answer {
	case "yes", "no":
	case "":
		return cli.InputError(refereeAccountQuestion + " Ask them, then run this again with --" + refereeAccountFlag + " yes or --" + refereeAccountFlag + " no.")
	default:
		return cli.InputError("--" + refereeAccountFlag + " takes yes or no")
	}
	if _, err := s.recordExchange(ctx, dealID, dealExchangeRefereeAccount, "", map[string]interface{}{"answer": answer, "recipient": referee}); err != nil {
		return err
	}
	if answer == "no" {
		return cli.InputError("No copy is made for the referee, and this dispute cannot go to them.")
	}
	s.refereeSeesAccount = true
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
	offered  []offeredForm
}

// offeredForm is an offer's account digest and the value it was made under.
type offeredForm struct {
	nonce []byte
	form  string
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
	// An offer's digest is not made under the deal's key: it is read with the
	// value its offer carried, below.
	forms := offeredForms(events)
	if v := s.heldOfferConditions(ctx, dealID)[bankAccountCondition]; accountFingerprint.MatchString(v) && !slices.Contains(forms, v) {
		forms, given[v] = append(forms, v), true
	}
	add := func(v string) {
		if accountFingerprint.MatchString(v) && !given[v] && !slices.Contains(forms, v) {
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
	// The offer is held before any local step is: a seller may settle with none.
	for _, form := range forms {
		if _, nonce, held, err := s.heldOfferAccount(ctx, form); err != nil {
			return nil, err
		} else if held {
			g.offered = append(g.offered, offeredForm{nonce, form})
			g.endings[form[len("ending "):len("ending 0000")]] = true
		}
	}
	if len(g.forms) == 0 {
		if len(g.offered) == 0 {
			return nil, nil
		}
		return g, nil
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
	if len(g.forms) > 0 && len(g.key) != 32 {
		return cli.InputError("refusing to write the copy: this store no longer holds the deal's account key, so the copy cannot be checked for the deal's bank account")
	}
	// The value an offer's digest was made under opens it to guessing.
	lower := bytes.ToLower(data)
	for _, o := range g.offered {
		if bytes.Contains(lower, []byte(hex.EncodeToString(o.nonce))) {
			return cli.InputError("refusing to write the copy: it carries the value the offer's account digest was made under")
		}
	}
	data = withoutEncoded(data)
	if g.pastRefs {
		// An offer's own number goes in no record, a payment reference
		// included (actionstate#3842).
		if len(g.offered) > 0 {
			signed := &accountGate{offered: g.offered, endings: g.endings}
			if err := signed.check(data); err != nil {
				return err
			}
		}
		var v any
		if wholeJSON(data, &v) {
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

// wholeJSON decodes data into v when the whole of it is one object, as a
// record is. Anything else is read as text: a number's first digits, and some
// account numbers, decode as JSON too.
func wholeJSON(data []byte, v *any) bool {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' || !json.Valid(data) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return dec.Decode(v) == nil
}

// readPastRefs reads every key and value of v but a payment_ref's value,
// opening what is encoded so that a reference inside it is known by its name.
func (g *accountGate) readPastRefs(v any, depth int) error {
	switch t := v.(type) { //nolint:antislop // decoded JSON of any shape
	case map[string]any:
		for k, m := range t {
			if err := g.read(k, depth); err != nil {
				return err
			}
			// Only the reference itself: a string, or a reference member's
			// value. Anything else under the name is read.
			if k == "payment_ref" {
				switch ref := m.(type) { //nolint:antislop // a payment_ref is a string or an object
				case string:
					continue
				case map[string]any:
					ref = maps.Clone(ref)
					if _, ok := ref["value"].(string); ok {
						delete(ref, "value")
					}
					m = ref
				}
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
				if err == nil && wholeJSON(raw, &inner) {
					if err := g.readPastRefs(inner, depth+1); err != nil {
						return err
					}
					// A short string is no record, and may be the account
					// itself: it is read as text too.
					if len(t) > maxAccountText {
						return nil
					}
					break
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
	if !accountNumber.MatchString(n) || len(nonDigit.ReplaceAllString(n, "")) < accountMinDigits {
		return false
	}
	for _, o := range g.offered {
		if accountForm(o.nonce, n) == o.form {
			return true
		}
	}
	return len(g.forms) > 0 && g.forms[accountForm(g.key, n)]
}
