package deal

import "testing"

var dealCheckBenchSink dealCheckResult

func BenchmarkEvaluateDeal(b *testing.B) {
	s := limitState("USD", minorPtr(10000), minorPtr(500))
	snap := dealSnapshot{
		Action:      "pay",
		AmountMinor: minorPtr(4540),
		Terms:       &dealTerms{Currency: "USD"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dealCheckBenchSink = evaluateDeal(s, snap)
	}
}
