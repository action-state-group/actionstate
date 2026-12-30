// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"fmt"
	"time"
)

// relReplaces is the one ref a later intent carries: the intent in force
// before it (actionstate#3472).
const relReplaces = "replaces"

// replaced is the digest a later intent's replaces ref names, "" for an
// intent that carries none.
func replaced(rec Record) string {
	for _, ref := range rec.Block.Refs {
		if ref.Rel == relReplaces {
			return ref.Digest
		}
	}
	return ""
}

// wordsRecord is one verified line of the words with its place in the
// journal.
type wordsRecord struct {
	digest string
	rec    Record
	at     time.Time
	log    string
	leaf   uint64
}

// before is whether a is earlier in the journal than b: by time, which never
// goes back in a journal, then by place in one window's log. Two records of
// one instant in two windows are in no order a copy shows.
func (a wordsRecord) before(b wordsRecord) bool {
	if !a.at.Equal(b.at) {
		return a.at.Before(b.at)
	}
	return a.log == b.log && a.leaf < b.leaf
}

// verifyWordsChain is the checks of the deal's chain of intents on its own
// copy (actionstate#3472): which intents and approvals it may carry, and that
// no replaces ref names a limit the copy shows was not in force.
func verifyWordsChain(records []wordsRecord, dealID, cited string) error {
	intents := map[string]wordsRecord{}
	var later []wordsRecord
	for _, r := range records {
		if _, ok := r.rec.Body.(*IntentBody); !ok {
			continue
		}
		intents[r.digest] = r
		if r.digest != cited && replaced(r.rec) != "" {
			if r.rec.Block.DealID != dealID {
				return fmt.Errorf("a later intent the agreement does not cite is not this deal's")
			}
			later = append(later, r)
		}
	}
	named := map[string]bool{}
	for _, r := range intents {
		if d := replaced(r.rec); d != "" && r.rec.Block.DealID == dealID {
			named[d] = true
		}
	}
	openings := 0
	for _, r := range intents {
		if replaced(r.rec) != "" {
			continue
		}
		openings++
		if r.digest != cited && !named[r.digest] {
			return fmt.Errorf("its intent is not the intent the agreement cites, and no later intent of the deal replaces it")
		}
	}
	if openings > 1 {
		return fmt.Errorf("the words carry two opening intents")
	}
	if _, ok := intents[cited]; !ok && len(later) > 0 {
		return fmt.Errorf("the words carry a later intent without the intent the agreement cites")
	}

	// The confirmations of each intent that said yes, and the intents that were
	// only answered too late.
	yes, answered := map[string][]wordsRecord{}, map[string]bool{}
	for _, r := range records {
		body, ok := r.rec.Body.(*ApprovalBody)
		if !ok {
			continue
		}
		for digest := range intents {
			if body.Choice != ChoiceConfirm || !approvesOnly(r.rec, digest) {
				continue
			}
			answered[digest] = true
			if body.Proceed {
				yes[digest] = append(yes[digest], r)
			}
		}
	}

	for _, l := range intents {
		d := replaced(l.rec)
		x, carried := intents[d]
		if l.rec.Block.DealID != dealID || !carried {
			continue
		}
		if !x.before(l) {
			return fmt.Errorf("a later intent replaces one the journal does not hold before it")
		}
		if answered[x.digest] && len(yes[x.digest]) == 0 {
			return fmt.Errorf("a later intent replaces one that never took effect")
		}
		for _, y := range intents {
			if !x.before(y) || !y.before(l) {
				continue
			}
			for _, a := range yes[y.digest] {
				if a.before(l) {
					return fmt.Errorf("a later intent replaces one that was no longer in force: another of the chain had its yes")
				}
			}
		}
	}
	return nil
}
