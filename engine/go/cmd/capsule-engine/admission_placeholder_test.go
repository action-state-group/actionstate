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

	for name, c := range map[string]struct{ got, want string }{
		"a small deal's witness row":     {warn(pack, decide("5", "a real witness", "a real controller")), line("`card-witnessed`")},
		"a larger deal's two rows":       {warn(pack, decide("50", "a real witness", "a real controller")), line("`card-witnessed` and `controller-trusted`")},
		"no trust-root row failed":       {warn(pack, decide("50", "placeholder-witness", "placeholder-controller")), ""},
		"a pack with its own names":      {warn(&own, decide("50", "a real witness", "a real controller")), ""},
		"a micro deal, which reads none": {warn(pack, decide("0.5", "a real witness", "a real controller")), ""},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", name, c.got, c.want)
		}
	}
}
