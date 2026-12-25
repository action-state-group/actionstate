package admission

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

var admissionDecisionBenchSink Decision

func BenchmarkAdmissionEvaluate(b *testing.B) {
	raw, err := os.ReadFile(filepath.Join(vectorDir, "cases.json"))
	if err != nil {
		b.Fatal(err)
	}
	var set vectorSet
	if err := json.Unmarshal(raw, &set); err != nil {
		b.Fatal(err)
	}
	c := set.Cases[0]
	src, err := os.ReadFile(filepath.Join(vectorDir, filepath.FromSlash(c.Pack)))
	if err != nil {
		b.Fatal(err)
	}
	p, err := Load(src)
	if err != nil {
		b.Fatal(err)
	}
	in, err := DecodeInputs(c.Input)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		admissionDecisionBenchSink = Evaluate(p, in)
	}
}
