// SPDX-License-Identifier: Apache-2.0

package xdealv1

// BackupNamed says agreement is one that names a backup adjudicator.
//
// It is the one place that decides which rulings count when a backup is
// named: none does. This version does not work out which of the referee's
// and the backup's rulings counts (PROFILE.md "One ruling counts"; the full
// rule is https://github.com/action-state-group/actionstate/issues/4452), so
// no ruling of such a deal reads as final: rows, disputes and remedies are
// computed as with no ruling, and a report states the ruling provisional.
func BackupNamed(agreement Record) bool {
	a, ok := asAgree(agreement.Body)
	return ok && a.BackupAdjudicator.V != nil
}

// steppedInUnnamed is a ruling marked stepped_in on a deal that names no
// backup adjudicator. PROFILE.md refuses it, so it is read as no ruling.
func steppedInUnnamed(rb *RulingBody, backup bool) bool { return rb.SteppedIn != "" && !backup }

// countsAsFinal is whether a ruling is one to apply: marked final, on a deal
// with no backup adjudicator (BackupNamed), and not stepped_in.
func countsAsFinal(rb *RulingBody, backup bool) bool {
	return rb.Final && !backup && rb.SteppedIn == ""
}
