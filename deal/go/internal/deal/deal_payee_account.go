// SPDX-License-Identifier: Apache-2.0

// What a pay check says about its bank account against the payments the person
// has already made to the same payee (actionstate#4090). It is said to the
// person and nothing more: it is in no record, card, report or copy, so one
// deal's records say nothing about another. Nothing new is kept: the number is
// digested under each earlier deal's own account key and compared with what
// that deal sealed.
package deal

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// accountUnnamed stands for the account of a bank transfer whose check named
// none: it cannot be compared.
const accountUnnamed = "unnamed"

// statedAccount is the account number a check's input states, "" when it
// states none or only an ending, which is not compared.
func statedAccount(terms *dealTerms) string {
	if terms == nil {
		return ""
	}
	// Trimmed, so "ending 6819 " is an ending and never a number.
	value := strings.TrimSpace(terms.Conditions[bankAccountCondition])
	if n, ok := normalizedAccount(value); ok {
		return n
	}
	if accountEnding.MatchString(value) || accountFingerprint.MatchString(value) || numbersIn(value) < 4 {
		return ""
	}
	// As fingerprintAccount compares a value no check would take as input.
	return strings.ToUpper(value)
}

// accountNotice is what to tell the person before a payment to number when
// they have paid this seller before and never to it, else "". A payment
// counts once its leg says it settled, and any account so paid is known. It
// says nothing whenever "never" is not known: a store or a deal that cannot be
// read, or an earlier account that cannot be compared (only its ending was
// given, its deal's account key is lost, or a bank transfer's check named
// none).
func (s *dealSession) accountNotice(ctx context.Context, w cli.Wording, state dealState, snap dealSnapshot, number string) string {
	if snap.Action != "pay" || number == "" {
		return ""
	}
	paying := state.who
	if snap.Who != nil {
		paying = overlayWho(paying, *snap.Who)
	}
	keys := counterpartyKeys(paying, state.open.Channel)
	stores, unread, err := s.readableStores(ctx)
	if err != nil || len(unread) > 0 {
		return ""
	}
	defer func() {
		for _, store := range stores {
			store.journalRead, store.namedRead = nil, nil
		}
	}()
	compared := 0
	for _, store := range stores {
		// From the sends, the payments' own rows, so a deal whose local acts
		// are gone is still read.
		deals, err := store.dealsThatSent(ctx)
		if err != nil {
			return ""
		}
		// The journal is read once for all the store's deals, not once each.
		if store.journalRead, err = store.sealedJournal(ctx); err != nil {
			return ""
		}
		if store.namedRead, err = store.namedRecords(ctx); err != nil {
			return ""
		}
		for _, deal := range deals {
			// A test payment moved no money (v1RulesActs): only the offer the
			// sealed agreement cites says it was one (actionstate#4319).
			if store.shopSaysTest(ctx, deal) && store.shopOfferAsSealed(ctx, deal) {
				continue
			}
			accounts, err := store.settledAccounts(ctx, deal, keys, paying)
			if err != nil {
				return ""
			}
			for _, sealed := range accounts {
				// A payment that went to no bank account says nothing.
				if sealed == "" {
					continue
				}
				if !accountFingerprint.MatchString(sealed) {
					return ""
				}
				var key []byte
				if err := store.db.QueryRowContext(ctx, `SELECT account_key FROM deal_account_keys WHERE deal_id=?`, deal).Scan(&key); err != nil || len(key) != 32 {
					return ""
				}
				// An ending typed with stray spaces was sealed as if it were a
				// number (fingerprintAccount): it is still only an ending.
				ending := sealed[len("ending "):len("ending 0000")]
				if accountForm(key, "ENDING"+ending) == sealed {
					return ""
				}
				if accountForm(key, number) == sealed {
					return ""
				}
				compared++
			}
		}
	}
	if compared == 0 {
		return ""
	}
	return w.Line("say.account.never_paid", cli.V{
		"seller": cmp.Or(paying.Name, paying.Payee, paying.Domain), "ending": lastFour(number),
	})
}

// dealsThatSent are the deals of this store that sent a payment.
func (s *dealSession) dealsThatSent(ctx context.Context) (deals []string, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT deal_id FROM deal_v1_sends ORDER BY deal_id`)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		deals = append(deals, id)
	}
	return deals, rows.Err()
}

// settledAccounts is, for each settled payment of a deal to the party that
// keys and paying name, the account its check sealed: "" when the payment went
// to no bank account, accountUnnamed when a bank transfer's check named none.
func (s *dealSession) settledAccounts(ctx context.Context, dealID string, keys []string, paying dealWho) ([]string, error) {
	d, err := s.v1DealOf(ctx, dealID)
	if err == nil && d == nil {
		err = fmt.Errorf("deal %s sent a payment and has no record here", dealID)
	}
	if err != nil {
		return nil, err
	}
	// A deal that sent a payment has a book: without it, what was paid is not
	// known.
	if d.OwnLogID == "" {
		return nil, fmt.Errorf("deal %s sent a payment and its deal book is not held", dealID)
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, err
	}
	// The last leg of a check says where its payment stands.
	settled := map[string]bool{}
	bank := map[string]bool{}
	for i, r := range book {
		body, ok := settleOf(r)
		if !ok || body.Leg != xdealv1.LegPayer || body.Check == nil || body.Reverses != nil {
			continue
		}
		raw, err := s.ownSettleMember(ctx, d, i+1)
		if err != nil {
			return nil, err
		}
		var m struct {
			Status     string `json:"status"`
			PaymentRef struct {
				Type string `json:"type"`
			} `json:"payment_ref"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, err
		}
		settled[body.Check.Digest] = m.Status == legSettled
		bank[body.Check.Digest] = strings.HasPrefix(m.PaymentRef.Type, "iso20022.")
	}
	// Failed and pending payments are no payment to this seller.
	maps.DeleteFunc(settled, func(_ string, paid bool) bool { return !paid })
	if len(settled) == 0 {
		return nil, nil
	}
	// Whether it was a test payment is the offer's word: unreadable, it is
	// not known that money moved.
	if offer, err := s.offerByDigest(ctx, d.OfferDigest); err != nil || offer == nil {
		return nil, cmp.Or(err, fmt.Errorf("deal %s: its offer is not held", dealID))
	}
	// Only records that verify are read (actionstate#4496). What the read
	// finds of an earlier deal is not the deciding deal's to keep.
	bad, uncompared := s.badRecords, s.uncompared
	events, err := s.verifiedEvents(ctx, dealID)
	s.badRecords, s.uncompared = bad, uncompared
	if err != nil {
		return nil, err
	}
	var accounts []string
	for i, se := range events {
		snap := se.Event.Snapshot
		if snap == nil || !settled[se.Digest] {
			continue
		}
		delete(settled, se.Digest)
		then, err := foldDeal(events[:i])
		if err != nil {
			return nil, err
		}
		paid := then.who
		if snap.Who != nil {
			paid = overlayWho(paid, *snap.Who)
		}
		paidKeys := counterpartyKeys(paid, then.open.Channel)
		same := sameParty(keys, paidKeys)
		if len(keys) == 0 && len(paidKeys) == 0 {
			same = sameName(paying, paid)
		}
		if !same {
			continue
		}
		account := ""
		if snap.Terms != nil {
			account = snap.Terms.Conditions[bankAccountCondition]
		}
		if account == "" && bank[se.Digest] {
			account = accountUnnamed
		}
		accounts = append(accounts, account)
	}
	// A settled payment whose check is not among the events: who was paid, and
	// where, is not known.
	for check := range settled {
		return nil, fmt.Errorf("deal %s: settled check %s has no event", dealID, check)
	}
	return accounts, nil
}
