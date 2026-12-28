// SPDX-License-Identifier: Apache-2.0

package admission

import "testing"

func TestPinAdmissionMembershipHelperCallers(t *testing.T) {
	roots := TrustRoots{Witnesses: []string{"w1", "w2"}}

	if got := witnessLabel(Card{Witness: "w2"}, roots); got != LabelWitnessed {
		t.Fatalf("witnessLabel matched = %q, want %q", got, LabelWitnessed)
	}
	if got := witnessLabel(Card{Witness: "w3"}, roots); got != LabelUnknownWitness {
		t.Fatalf("witnessLabel unmatched = %q, want %q", got, LabelUnknownWitness)
	}
	if got := witnessLabel(Card{}, roots); got != LabelUnwitnessed {
		t.Fatalf("witnessLabel empty = %q, want %q", got, LabelUnwitnessed)
	}
	if got := witnessLabel(Card{Witness: "w1"}, TrustRoots{}); got != LabelUnknownWitness {
		t.Fatalf("witnessLabel nil roots = %q, want %q", got, LabelUnknownWitness)
	}
}
