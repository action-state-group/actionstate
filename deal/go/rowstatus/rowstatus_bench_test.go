// SPDX-License-Identifier: Apache-2.0

package rowstatus

import (
	"encoding/json"
	"os"
	"testing"
)

var rowStatusBenchSink Result

func BenchmarkRowStatusCompute(b *testing.B) {
	raw, err := os.ReadFile("../../../testdata/row-status/vectors.json")
	if err != nil {
		b.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		b.Fatal(err)
	}
	inputs := make([]Input, 0, len(v.Cases))
	for _, c := range v.Cases {
		in, err := ParseInput(c.Input)
		if err != nil {
			b.Fatal(err)
		}
		inputs = append(inputs, in)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, in := range inputs {
			res, err := Compute(in)
			if err != nil {
				b.Fatal(err)
			}
			rowStatusBenchSink = res
		}
	}
}
