// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"fmt"
	"slices"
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
func verifyWordsChain(records []wordsRecord, dealID, cited string, agreedAt *time.Time) error {
	intents := map[string]wordsRecord{}
	var later []wordsRecord
	for _, r := range records {
		if _, ok := r.rec.Body.(*IntentBody); !ok {
			continue
		}
		intents[r.digest] = r
		// The cited one may serve more than one deal, never another deal.
		if r.digest == cited && r.rec.Block.DealID != "" && r.rec.Block.DealID != dealID {
			return fmt.Errorf("the intent the agreement cites is another deal's")
		}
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

	// The agreement cites an intent that waits for no yes when it is sealed.
	if c, ok := intents[cited]; ok {
		over, carried := intents[replaced(c.rec)]
		inTime := slices.ContainsFunc(yes[cited], func(a wordsRecord) bool {
			return agreedAt == nil || !a.at.After(*agreedAt)
		})
		// The opening intent never waits, whatever was asked about it later.
		if !inTime && (answered[cited] && replaced(c.rec) != "" || carried && raises(c.rec, over.rec)) {
			return fmt.Errorf("the agreement cites a change that never had its yes")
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
		if answered[x.digest] && replaced(x.rec) != "" && len(yes[x.digest]) == 0 {
			return fmt.Errorf("a later intent replaces one that never took effect")
		}
		// One that raised what it replaced waited for its yes.
		if over, ok := intents[replaced(x.rec)]; ok && raises(x.rec, over.rec) &&
			!slices.ContainsFunc(yes[x.digest], func(a wordsRecord) bool { return a.before(l) }) {
			return fmt.Errorf("a later intent replaces a raise that had no yes before it")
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

// raises is whether the intent x asks for more than over, the one it
// replaces, by what a copy shows: a higher total or an action over did not
// allow. Such a change waits for a yes (section 8).
func raises(x, over Record) bool {
	a, b := intentV0(x.Body), intentV0(over.Body)
	if a == nil || b == nil {
		return false
	}
	if a.MaxTotalMinor != nil && b.MaxTotalMinor != nil && *a.MaxTotalMinor > *b.MaxTotalMinor {
		return true
	}
	return a.Allowed != nil && b.Allowed != nil &&
		slices.ContainsFunc(a.Allowed, func(action string) bool { return !slices.Contains(b.Allowed, action) })
}
