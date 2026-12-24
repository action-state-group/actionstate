// SPDX-License-Identifier: Apache-2.0

// Command ucp-link runs the pinned capsule-evidence UCP reader over one
// purchase the demo seller wrote (actionstate#2175): the completed checkout and
// the delivered order, with the seller's profile, its three capsules, its terms
// document and the buyer's mandate. It reads one JSON object from stdin and
// fails unless every evidence-link row passes.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/action-state-group/capsule-evidence/go/store/adapter"
	"github.com/action-state-group/capsule-evidence/go/store/adapter/ucp"
)

type purchase struct {
	Origin   string          `json:"origin"`
	Profile  json.RawMessage `json:"profile"`
	Checkout json.RawMessage `json:"checkout"`
	Order    json.RawMessage `json:"order"`
	Capsules json.RawMessage `json:"capsules"`
	Terms    json.RawMessage `json:"terms"`
	Mandate  json.RawMessage `json:"mandate"`
}

// The rows that must be there, so a reader that skips a record is not a pass.
var wanted = []string{
	ucp.PropELTermsRole + " terms", ucp.PropELTermsStanding + " terms", ucp.PropELTermsDocument + " terms",
	ucp.PropELDealRole + " deal", ucp.PropELDealCheckout + " deal", ucp.PropELDealTerms + " deal",
	ucp.PropELDealMandate + " deal", ucp.PropELChain + " ",
}

func main() {
	var p purchase
	if err := json.NewDecoder(os.Stdin).Decode(&p); err != nil {
		fmt.Fprintln(os.Stderr, "ucp-link:", err)
		os.Exit(2)
	}
	policy := adapter.TrustPolicy{
		Pins:    map[string]string{ucp.PinKeysOrigin: p.Origin, ucp.PinProfileOrigin: p.Origin},
		KeySets: map[string]json.RawMessage{ucp.KeySetName: p.Profile, ucp.KeyProfile: p.Profile},
		Recorded: map[string]json.RawMessage{
			ucp.RecordedCapsules: p.Capsules, ucp.RecordedTermsFiles: p.Terms,
			ucp.RecordedMandate: p.Mandate, ucp.RecordedCheckout: p.Checkout,
		},
	}
	passed, failed := map[string]bool{}, 0
	for _, body := range []json.RawMessage{p.Checkout, p.Order} {
		for _, r := range (ucp.Adapter{}).Check(body, policy) {
			check := r.DetailFields["check"]
			// No platform key set is supplied: the mandate's signature is the one row not checked.
			if !strings.HasPrefix(check, "ucp.evidence_link.") || check == ucp.PropELMandateSig {
				continue
			}
			if r.Status != adapter.Pass {
				failed++
				fmt.Printf("%s %s: %s %s\n", check, r.DetailFields["target"], r.Status, r.Detail)
				continue
			}
			passed[check+" "+r.DetailFields["target"]] = true
		}
	}
	entries := 0
	for row := range passed {
		if strings.HasPrefix(row, ucp.PropELRecordEntry+" fulfillment_event/") {
			entries++
		}
	}
	for _, row := range wanted {
		if !passed[row] {
			failed++
			fmt.Println("missing:", row)
		}
	}
	if failed > 0 || entries != 1 {
		fmt.Printf("ucp-link: %d rows did not pass, %d delivery records\n", failed, entries)
		os.Exit(1)
	}
	fmt.Println("ucp-link: the pinned reader accepts the purchase's three capsules")
}
