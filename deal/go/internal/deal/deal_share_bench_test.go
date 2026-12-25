package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

func BenchmarkDealShareGate(b *testing.B) {
	events := append(plantedEvents(), ceilingEvents(480000)...)
	page := gatePage(b, "Order confirmed for $45.40 on card, refundable within 30 days.")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := dealShareGate(page, events, dealprofile.AudienceCounterparty); err != nil {
			b.Fatal(err)
		}
	}
}
