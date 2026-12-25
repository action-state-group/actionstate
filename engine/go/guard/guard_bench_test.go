package guard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

var guardDecisionBenchSink Decision

func BenchmarkGuardEvaluate(b *testing.B) {
	raw, err := os.ReadFile(filepath.Join("testdata", "emit", "pay-second-in-week.json"))
	if err != nil {
		b.Fatal(err)
	}
	a, h, err := DecodeCheckInput(raw)
	if err != nil {
		b.Fatal(err)
	}
	p, err := pack.LoadEveryday0311()
	if err != nil {
		b.Fatal(err)
	}
	e, err := NewEngine(p)
	if err != nil {
		b.Fatal(err)
	}
	e.WithoutApprovalRecords()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, err := e.CheckWithHistory(a, h)
		if err != nil {
			b.Fatal(err)
		}
		guardDecisionBenchSink = d
	}
}
