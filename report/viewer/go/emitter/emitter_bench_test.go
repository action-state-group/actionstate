// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

var emitterHTMLBenchSink string

func BenchmarkEmitEvidenceGraphHTML(b *testing.B) {
	input, err := os.ReadFile(filepath.Join("..", "..", "ts", "test", "testdata", "week-bundle.json"))
	if err != nil {
		b.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.UseNumber()
	var bundle map[string]interface{}
	if err := decoder.Decode(&bundle); err != nil {
		b.Fatal(err)
	}
	iife := []byte("/*IIFE_MARKER*/")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		html, err := EmitEvidenceGraphHTML(bundle, iife)
		if err != nil {
			b.Fatal(err)
		}
		emitterHTMLBenchSink = html
	}
}
