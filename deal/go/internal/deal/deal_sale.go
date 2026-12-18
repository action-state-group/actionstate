package deal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// saleOf is a sale's root (what is for sale, the request, the item
// reference) and the digest of its one task authority, read from this
// device's store.
func (s *dealSession) saleOf(ctx context.Context, saleID string) (dealOpen, string, error) {
	if !saleIDPattern.MatchString(saleID) {
		return dealOpen{}, "", cli.InputError("a sale id is sale- followed by 16 hex characters, as `deal list` lists it")
	}
	root, err := s.index.steps(ctx, stepFilter{DealID: saleID, N: 1, Kinds: []string{"sale"}})
	if err != nil {
		return dealOpen{}, "", err
	}
	if len(root) == 0 {
		return dealOpen{}, "", cli.InputError("unknown sale: " + saleID)
	}
	authority, err := s.index.steps(ctx, stepFilter{DealID: saleID, N: 2, Kinds: []string{"task_authority"}})
	if err == nil && len(authority) == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		return dealOpen{}, "", errors.Join(cli.InputError("the sale "+saleID+" has no task authority"), err)
	}
	digest := authority[0].Digest
	var ev dealEvent
	if err = json.Unmarshal([]byte(root[0].Local), &ev); err != nil || ev.Open == nil || ev.Open.ItemRef == "" {
		return dealOpen{}, "", errors.Join(cli.InputError("the sale "+saleID+" cannot be read"), err)
	}
	return *ev.Open, digest, nil
}

// dealThreadCounterpartyVersion marks a step whose check on a sale's thread
// seals the thread's buyer as its counterparty when the check names no one
// (rules keyed on the counterparty, such as one commitment per sale, need a
// target). A step sealed before has none and re-derives unchanged.
const dealThreadCounterpartyVersion = "1"

// saleAuthorityOpening is, on a sale's thread, the opening of its
// sale_authority_commitment: the record that carries it, its nonce, and the
// sale's task-authority digest. Only the user's own copy and an
// adjudicator's carry it: with it, a reader can tie the thread to the sale.
func saleAuthorityOpening(events []sealedEvent) map[string]interface{} {
	for _, se := range events {
		if se.Event.Kind == "task_authority" && se.Event.SaleAuthority != "" {
			return map[string]interface{}{"record_digest": se.Digest, "nonce": se.Event.Nonces["sale_authority"], "text": se.Event.SaleAuthority}
		}
	}
	return nil
}

// saleUnchanged refuses a step on a sale's thread when the sale's task
// authority is no longer the one the thread was opened under.
func (s *dealSession) saleUnchanged(ctx context.Context, events []sealedEvent) error {
	open := events[0].Event.Open
	if open.Sale == "" {
		return nil
	}
	_, authority, err := s.saleOf(ctx, open.Sale)
	if err != nil {
		return err
	}
	if authority != open.SaleAuthority {
		return cli.InputError("the sale's task authority is not the one this thread was opened under")
	}
	return nil
}

// dealThreadRegistrationVersion marks a step sealed after a sale's threads
// were registered (dealEvent.ThreadRegistration).
const dealThreadRegistrationVersion = "1"

// dealRegistersThreads is whether a step is sealed as one after a sale's
// threads were registered; tests turn it off to seal a sale's thread as a
// release before registration did.
var dealRegistersThreads = true

// dealThread is a sale's registration of one thread: the thread's deal id,
// sealed as a commitment on the sale's own log.
type dealThread struct {
	ThreadID string `json:"thread_id"`
}

// dealThreadOpened is a sale's evidence that a registered thread opened.
type dealThreadOpened struct {
	// Registration is the record digest of the thread's registration.
	Registration string `json:"registration"`
	// TaskAuthority is the thread's task-authority record digest.
	TaskAuthority string `json:"task_authority"`
}

// dealSaleCut is the cut a sale bundle is made at.
type dealSaleCut struct {
	Heads []dealThreadHead `json:"heads"`
}

// dealThreadHead is one opened thread at a cut: its registration's record
// digest, and its last record's digest then.
type dealThreadHead struct {
	Registration string `json:"registration"`
	Head         string `json:"head"`
}
