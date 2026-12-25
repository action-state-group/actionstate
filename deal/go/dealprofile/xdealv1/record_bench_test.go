// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"testing"
)

var xdealv1RecordBenchSink Record

func BenchmarkDecodeRecord(b *testing.B) {
	raw, err := json.Marshal(record(blk(TypePropose), offerBody()))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rec, err := Decode(raw)
		if err != nil {
			b.Fatal(err)
		}
		xdealv1RecordBenchSink = rec
	}
}
