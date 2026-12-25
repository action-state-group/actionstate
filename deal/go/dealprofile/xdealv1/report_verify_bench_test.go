// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

var reportReadBenchSink ReportRead

func BenchmarkVerifyReport(b *testing.B) {
	raw, err := os.ReadFile(reportVerifyVectors)
	if err != nil {
		b.Fatal(err)
	}
	var f struct {
		Cases []verifyCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		b.Fatal(err)
	}
	var reportBytes, firstBytes []byte
	for _, c := range f.Cases {
		if c.Name == "ruled-against-seller" {
			if reportBytes, err = hex.DecodeString(c.Report); err != nil {
				b.Fatal(err)
			}
			if firstBytes, err = hex.DecodeString(c.First); err != nil {
				b.Fatal(err)
			}
			break
		}
	}
	if len(reportBytes) == 0 {
		b.Fatal("missing ruled-against-seller vector")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := VerifyReport(reportBytes, firstBytes)
		if err != nil {
			b.Fatal(err)
		}
		reportReadBenchSink = got
	}
}
