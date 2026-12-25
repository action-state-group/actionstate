// SPDX-License-Identifier: Apache-2.0

package report

import (
	"os"
	"testing"
)

var (
	reportPageBenchSink *Page
	reportPresBenchSink Presentation
)

func BenchmarkReportBuild(b *testing.B) {
	raw, err := os.ReadFile(bookFormBundle)
	if err != nil {
		b.Fatal(err)
	}
	view := View{
		Card:         "obligation",
		Presentation: &Presentation{ProducerDisplayName: "Demo Co", Title: "Week 38"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page, err := Build(raw, view)
		if err != nil {
			b.Fatal(err)
		}
		reportPageBenchSink = page
	}
}

func BenchmarkReportDecodePresentation(b *testing.B) {
	raw := []byte(`{"producer_display_name":"Demo Co","logo_data_url":"data:image/png;base64,AAAA","title":"Week 38"}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, err := DecodePresentation(raw)
		if err != nil {
			b.Fatal(err)
		}
		reportPresBenchSink = p
	}
}
