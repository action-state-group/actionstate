package canon_test

import (
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
	"gopkg.in/yaml.v3"
)

var (
	canonValueBenchSink  canon.Value
	canonDigestBenchSink string
)

const canonBenchJSON = `{"b": [1, true, null, "é"], "a": {"z": -3, "y": "x", "nested": {"k1": 100, "k2": [10, 20, 30]}}}`

const canonBenchYAML = `
pack_id: example/bench/0.1.0
pack_version: "0.1.0"
rules:
  - id: cap
    params:
      limit: 10000
      window_days: 7
      tags: [a, b, c]
      enabled: true
  - id: allow
    params:
      entries:
        - kind: payee
          value: "merchant-1"
        - kind: payee
          value: "merchant-2"
`

func BenchmarkCanonFromJSON(b *testing.B) {
	raw := []byte(canonBenchJSON)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := canon.FromJSON(raw)
		if err != nil {
			b.Fatal(err)
		}
		canonValueBenchSink = v
	}
}

func BenchmarkCanonDigest(b *testing.B) {
	v, err := canon.FromJSON([]byte(canonBenchJSON))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, err := canon.Digest(v)
		if err != nil {
			b.Fatal(err)
		}
		canonDigestBenchSink = d
	}
}

func BenchmarkCanonFromYAML(b *testing.B) {
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(canonBenchYAML), &n); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := canon.FromYAML(&n)
		if err != nil {
			b.Fatal(err)
		}
		canonValueBenchSink = v
	}
}
