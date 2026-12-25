package external

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/guard"
	"github.com/action-state-group/actionstate/engine/go/pack"
)

var (
	extResultBenchSink Result
	extPackBenchSink   pack.Pack
)

func loadARDHold(b *testing.B) (in, limits []byte) {
	b.Helper()
	var err error
	if in, err = os.ReadFile(filepath.Join("testdata", "ard-hold", "input.json")); err != nil {
		b.Fatal(err)
	}
	if limits, err = os.ReadFile(filepath.Join("testdata", "ard-hold", "limits.json")); err != nil {
		b.Fatal(err)
	}
	return in, limits
}

func BenchmarkGuardExternalCheck(b *testing.B) {
	in, limits := loadARDHold(b)
	unchecked := []string{PeriodWindow}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := Check(in, "", limits, unchecked)
		if err != nil {
			b.Fatal(err)
		}
		extResultBenchSink = res
	}
}

func BenchmarkValidateAgainst(b *testing.B) {
	in, _ := loadARDHold(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := validateAgainst("external-check-input-v0.schema.json", in); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPackFor(b *testing.B) {
	in, _ := loadARDHold(b)
	a, _, err := guard.DecodeCheckInput(in)
	if err != nil {
		b.Fatal(err)
	}
	pin, err := rulesPinOf(in)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := packFor("", a, pin)
		if err != nil {
			b.Fatal(err)
		}
		extPackBenchSink = p
	}
}
