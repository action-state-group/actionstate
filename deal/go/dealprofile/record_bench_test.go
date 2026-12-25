// SPDX-License-Identifier: Apache-2.0

package dealprofile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

var dealProfileRecBenchSink Record

func BenchmarkDealProfileDecode(b *testing.B) {
	data, err := os.ReadFile(filepath.Join(fixturesDir, "positive", "01-baseline.json"))
	if err != nil {
		b.Fatal(err)
	}
	var fx struct {
		Record json.RawMessage `json:"record"`
	}
	if err := json.Unmarshal(data, &fx); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var rec Record
		if err := Decode(fx.Record, &rec); err != nil {
			b.Fatal(err)
		}
		dealProfileRecBenchSink = rec
	}
}
