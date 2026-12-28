package guard

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

// recurring_charge/1.2.0, counterparty_identity_change/1.2.0 and
// destination_rail/1.1.0 check a purchase. Python twin:
// engine/python/tests/test_payment_rules_purchases.py.
func TestTheNewPaymentDefinitionsCheckAPurchase(t *testing.T) {
	load := func(file string, cfg any) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("../../python/capsule_engine/guards/wickets/catalog_defs", file))
		if err != nil {
			t.Fatal(err)
		}
		var w pack.Wicket
		var doc struct {
			ID     string    `yaml:"wicket_id"`
			Config yaml.Node `yaml:"config"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		w.ID, w.Config = doc.ID, doc.Config
		switch c := cfg.(type) {
		case *recurringConfig:
			*c, err = decodeConfig[recurringConfig](w)
		case *counterpartyConfig:
			*c, err = decodeConfig[counterpartyConfig](w)
		case *railConfig:
			*c, err = decodeConfig[railConfig](w)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := portedDefinitions[w.ID]; !ok {
			t.Errorf("%s is not registered", w.ID)
		}
	}
	var recurring recurringConfig
	var account counterpartyConfig
	var rail railConfig
	load("recurring_charge.v1.2.yaml", &recurring)
	load("counterparty_identity_change.v1.2.yaml", &account)
	load("destination_rail.v1.1.yaml", &rail)
	class := "money.purchase"
	a := Action{ActionClass: &class, Target: ptr("shop.example"), Recurrence: ptr("monthly"),
		Rail: ptr("gift_card"), CounterpartyAccountRef: ptr("account-b")}
	ledger := MemoryHistory{{ActionType: "commit", Target: ptr("shop.example"),
		CounterpartyAccountRef: ptr("account-a"), Decision: ptr("accept")}}
	for name, got := range map[string]Result{
		"recurring": checkRecurringCharge(a, recurring).Result,
		"account":   checkCounterpartyIdentityChange(a, &historyReader{h: ledger}, account).Result,
		"rail":      checkDestinationRail(a, rail).Result,
	} {
		if got != Fail {
			t.Errorf("%s: %s, want %s", name, got, Fail)
		}
	}
}
