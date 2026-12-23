package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/engine/go/admission"
)

// The shipped baseline pack trusts placeholder names, so a verified card from a
// real witness fails its witness row and the command says why, once. A passing
// decision, or a pack with its own names, says nothing.
func TestWarnPlaceholders(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "admission-baseline", "compiled", "pack-definition.json"))
	if err != nil {
		t.Fatal(err)
	}
	pack, err := admission.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	decide := func(amount, witness, controller string) admission.Decision {
		return admission.Evaluate(pack, admission.Inputs{
			Now: now, Amount: amount, Currency: "USD",
			Card: admission.Card{State: admission.CardVerified, LatestCheckpointAt: now, Witness: witness, Controller: controller},
		})
	}
	line := func(rows string) string {
		return "capsule-engine: `asg/admission_baseline/1.4.0` still trusts placeholder names, so " + rows + " can't pass; " +
			"see https://github.com/action-state-group/actionstate/blob/main/packs/admission-baseline/README.md\n"
	}
	warn := func(p *admission.Pack, d admission.Decision) string {
		var out bytes.Buffer
		warnPlaceholders(&out, []*admission.Pack{p}, d)
		return out.String()
	}
	own := *pack
	own.TrustRoots.Witnesses = []string{"my witness"}
	own.TrustRoots.Controllers = []string{"my controller"}

	mixed := *pack
	mixed.TrustRoots.Witnesses = []string{"placeholder-witness", "my witness"}
	mixed.TrustRoots.Controllers = []string{"placeholder-controller", "my controller"}

	// Composed with the Muse pack, 5,000 sat is a micro deal for the baseline,
	// which reads no card, and a small deal for the Muse pack: only the Muse
	// pack's failed row is its own.
	rawMuse, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "admission-muse-buyer", "compiled", "pack-definition.json"))
	if err != nil {
		t.Fatal(err)
	}
	muse, err := admission.Load(rawMuse)
	if err != nil {
		t.Fatal(err)
	}
	packs := []*admission.Pack{pack, muse}
	composed, err := admission.Compose(packs, admission.Inputs{
		Now: now, Amount: "5000", Currency: "sat",
		Card: admission.Card{State: admission.CardVerified, LatestCheckpointAt: now, Witness: "a real witness", Controller: "a real controller"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var both bytes.Buffer
	warnPlaceholders(&both, packs, composed)
	museLine := "capsule-engine: `asg/admission_muse_buyer/1.4.0` still trusts placeholder names, so `card-witnessed` can't pass; " +
		"see https://github.com/action-state-group/actionstate/blob/main/packs/admission-muse-buyer/README.md\n"

	for name, c := range map[string]struct{ got, want string }{
		"two packs, one of which failed":   {both.String(), museLine},
		"a real name beside a placeholder": {warn(&mixed, decide("50", "a real witness", "a real controller")), ""},
		"a small deal's witness row":       {warn(pack, decide("5", "a real witness", "a real controller")), line("`card-witnessed`")},
		"a larger deal's two rows":         {warn(pack, decide("50", "a real witness", "a real controller")), line("`card-witnessed` and `controller-trusted`")},
		"no trust-root row failed":         {warn(pack, decide("50", "placeholder-witness", "placeholder-controller")), ""},
		"a pack with its own names":        {warn(&own, decide("50", "a real witness", "a real controller")), ""},
		"a micro deal, which reads none":   {warn(pack, decide("0.5", "a real witness", "a real controller")), ""},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", name, c.got, c.want)
		}
	}
}
