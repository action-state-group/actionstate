package deal

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// An offer signs a keyed digest of its account number, never the number
// (actionstate#3842), in the form a check records one, under a value made new
// for each offer and in no record and no copy. The number and that value
// travel beside the signed offer, to the buyer only, in one member of the
// offer's file.
//
// The member's name is what an earlier version, which refuses any member it
// does not know, shows the person.
const offerAccountMember = "update_capsulectl_to_read_the_account"

type offerAccount struct {
	Number string `json:"number"`
	Nonce  string `json:"nonce"`
}

// signOfferAccounts is false only in tests of offers signed before this, which
// carry the number itself.
var signOfferAccounts = true

// sealOfferAccount replaces the account number in an offer's conditions with
// its digest, under a value made new at each call: a send that stopped part
// way keeps the record it began, whose number this store already holds.
func (s *dealSession) sealOfferAccount(ctx context.Context, body *xdealv1.ProposeBody) error {
	terms := &body.Terms
	value := terms.Conditions[bankAccountCondition]
	if !signOfferAccounts || value == "" {
		return nil
	}
	// One signed before would be sent with the number it was made from,
	// to whoever this offer is for.
	if accountFingerprint.MatchString(value) {
		return cli.InputError("terms.conditions.bank_account: give the account number itself, not a fingerprint of it")
	}
	// "ending" with more than the last four would otherwise read as a number.
	if strings.Contains(strings.ToUpper(value), "ENDING") && !accountEnding.MatchString(value) && numbersIn(value) >= 4 {
		return cli.InputError("terms.conditions.bank_account: give the account number alone, or only \"ending\" and its last four digits")
	}
	if err := checkAccountInput(&dealTerms{Conditions: map[string]string{bankAccountCondition: value}}); err != nil {
		return err
	}
	n, ok := normalizedAccount(value)
	if !ok {
		return nil // only an ending, or words
	}
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	form := accountForm(nonce, n)
	terms.Conditions = maps.Clone(terms.Conditions)
	terms.Conditions[bankAccountCondition] = form
	// The number written elsewhere in the offer would be signed with it.
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	g := &accountGate{offered: []offeredForm{{nonce, form}}, endings: map[string]bool{lastFour(n): true}}
	if g.check(raw) != nil {
		return cli.InputError("the offer writes the account number outside terms.conditions.bank_account: give it there only")
	}
	return s.keepOfferAccount(ctx, form, n, nonce)
}

func (s *dealSession) keepOfferAccount(ctx context.Context, form, number string, nonce []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO deal_offer_accounts (form, number, nonce) VALUES (?, ?, ?) ON CONFLICT(form) DO NOTHING`, form, number, nonce)
	return err
}

// heldOfferAccount is the number and value behind a signed digest, ok false
// when this store never had them.
func (s *dealSession) heldOfferAccount(ctx context.Context, form string) (number string, nonce []byte, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT number, nonce FROM deal_offer_accounts WHERE form=?`, form).Scan(&number, &nonce)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, false, nil
	}
	return number, nonce, err == nil, err
}

// offerAccountForm is the account an offer signed as a digest, or "".
func offerAccountForm(r xdealv1.Record) string {
	if p, ok := proposeOf(r); ok {
		if v := p.Terms.Conditions[bankAccountCondition]; accountFingerprint.MatchString(v) {
			return v
		}
	}
	return ""
}

// offerFile is the file an offer is sent in: the signed pair, and beside it
// the number its digest was made from, when this store has it.
func (s *dealSession) offerFile(ctx context.Context, sent dealapi.Sent) ([]byte, error) {
	pair := bytes.Clone(sent.Pair)
	var p struct {
		AgentInput struct {
			Body struct {
				Terms struct {
					Conditions struct {
						BankAccount string `json:"bank_account"`
					} `json:"conditions"`
				} `json:"terms"`
			} `json:"body"`
		} `json:"agent_input"`
	}
	// A decline or a cancellation has no terms.
	if err := json.Unmarshal(pair, &p); err != nil {
		return nil, err
	}
	form := p.AgentInput.Body.Terms.Conditions.BankAccount
	if !accountFingerprint.MatchString(form) {
		return pair, nil
	}
	number, nonce, ok, err := s.heldOfferAccount(ctx, form)
	if err != nil || !ok {
		return pair, err
	}
	beside, err := json.Marshal(offerAccount{number, hex.EncodeToString(nonce)})
	if err != nil {
		return nil, err
	}
	pair = bytes.TrimSuffix(bytes.TrimSpace(pair), []byte("}"))
	return append(append(pair, `,"`+offerAccountMember+`":`...), append(beside, '}')...), nil
}

// takeOfferAccount takes the member beside a signed pair off raw. It is the
// file's last member, so the signed pair is left as it was written.
func takeOfferAccount(raw []byte) (pair []byte, account *offerAccount, err error) {
	var members map[string]json.RawMessage
	if json.Unmarshal(raw, &members) != nil || members[offerAccountMember] == nil {
		return raw, nil, nil
	}
	altered := cli.InputError("the file's account number is not as it was written: ask the seller for the file again")
	i := bytes.LastIndex(raw, []byte(`"`+offerAccountMember+`"`))
	if i < 0 {
		return nil, nil, altered
	}
	head, ok := bytes.CutSuffix(bytes.TrimSpace(raw[:i]), []byte(","))
	var tail map[string]offerAccount
	if !ok || cli.DecodeJSON(append([]byte("{"), raw[i:]...), &tail) != nil || len(tail) != 1 {
		return nil, nil, altered
	}
	a := tail[offerAccountMember]
	return append(bytes.Clone(head), '}'), &a, nil
}

// checkOfferAccount holds the number beside an offer to the digest the offer
// signed. No value is echoed.
func checkOfferAccount(r xdealv1.Record, a offerAccount) (form string, nonce []byte, err error) {
	form = offerAccountForm(r)
	nonce, herr := hex.DecodeString(a.Nonce)
	n, ok := normalizedAccount(a.Number)
	if form == "" || herr != nil || len(nonce) != 32 || !ok || n != a.Number || accountForm(nonce, n) != form {
		return "", nil, cli.InputError("refusing the file: the account number beside the offer is not the one the offer signed, so do not pay to it; ask the seller for the file again")
	}
	return form, nonce, nil
}
