package emitter

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The Go copy of the pack is the TypeScript pack's file (capsule-viewer#846).
func TestPageNoticesPackIsTheViewersPack(t *testing.T) {
	ts, err := os.ReadFile("../../ts/src/wording/page-notices.en.json")
	require.NoError(t, err)
	require.Equal(t, string(ts), string(pageNoticesPack))
}

// The sentences are the ones evidencebook's report/check.go and caseset.go
// write on its main at 0088a022 (capsule-viewer#846: moved, not reworded): each expected page
// below is those functions' format strings spelled out.
const (
	wantDiagnostic = `<div class="aac-banner" data-state="failed" role="alert"><strong>Diagnostic page.</strong> This page was built from a file that did not verify. It is not a verified report. Do not rely on it, and do not publish or forward it as a report.</div>`
	checkedBy      = ` The page's builder checked this from the file this page was made from, under the holder checkpoint key the builder obtained, when the page was built; the page does not check it again when opened.`
)

func TestRenderNoticesDiagnostic(t *testing.T) {
	before, after := renderNotices(&Notices{Diagnostic: true})
	require.Equal(t, wantDiagnostic, before)
	require.Empty(t, after)
	require.Equal(t, "DIAGNOSTIC PAGE: not a verified report", noticeTitle(&Notices{Diagnostic: true}))
	require.Empty(t, noticeTitle(&Notices{}))
}

func TestRenderNoticesCoverage(t *testing.T) {
	before, _ := renderNotices(&Notices{Coverage: &CoverageNotice{
		From: "2026-01-01", To: "2026-02-01", Windows: 2, Witnessed: true, Limit: "A <limit> & more.",
		Deals: []string{"deal <a>", "deal b"},
	}})
	require.Equal(t, `<div class="aac-banner" data-state="verified" role="status"><strong>Covers 2026-01-01 to 2026-02-01.</strong>`+
		` Each of the 2 windows has its answer from the holder's book for that window, and the windows link with no gap.`+
		` Each of the 2 deals placed in these windows has its answer too, over its whole book.`+checkedBy+
		` Each window's final checkpoint carries a receipt from a witness the page's builder named, and it verified when this page was built.`+
		` A &lt;limit&gt; &amp; more.`+
		`<details><summary>The 2 deals and what each answer covers</summary><ul><li>deal &lt;a&gt;</li><li>deal b</li></ul></details></div>`, before)

	before, _ = renderNotices(&Notices{Coverage: &CoverageNotice{From: "a", To: "b", Windows: 1, Limit: "L.", Deals: []string{"d"}}})
	require.Equal(t, `<div class="aac-banner" data-state="verified" role="status"><strong>Covers a to b.</strong>`+
		` Each of the 1 window has its answer from the holder's book for that window, and the windows link with no gap.`+
		` The one deal placed in these windows has its answer too, over its whole book.`+checkedBy+
		` Without witness receipts the windows' continuity is as the holder signed it. L.`+
		`<details><summary>The deal and what its answer covers</summary><ul><li>d</li></ul></details></div>`, before)
}

func TestRenderNoticesCaseSet(t *testing.T) {
	_, after := renderNotices(&Notices{CaseSet: &CaseSetNotice{
		Cases: []CaseSetNoticeCase{{Line: "case <1>"}, {Line: "case 2", TextWithheld: true}},
		Limit: "Limit.", SourceBackfillOnly: true, Own: 1,
	}})
	const each = ` Each case carries every record of its own book, from record 1 to the count its line gives, at a tree the holder signed, and the Result cites it.`
	require.Equal(t, `<div class="aac-banner" data-state="verified" data-case-set="2" data-imported="source" role="status"><strong>Covers the 2 case books the holder's shelf held when the set was sealed.</strong>`+each+
		` The conversation text 1 of the 2 cases were judged on is not in this copy: those cases carry their records' Capsules and headers, with their payloads withheld by digest; their lines below say so.`+
		` Every case holds records the holder marks as added later from older logs, not recorded as they happened. The 1 other published Capsule is not marked that way; this page does not check what it is.`+checkedBy+
		` Limit. <details><summary>The 2 cases and what each carries</summary><ul><li>case &lt;1&gt;</li><li>case 2</li></ul></details></div>`, after)

	_, after = renderNotices(&Notices{CaseSet: &CaseSetNotice{
		Selection: "person", PeriodFrom: "2026-01-01", PeriodTo: "2026-01-31",
		Cases: []CaseSetNoticeCase{{Line: "c", TextWithheld: true}}, Limit: "L.", BackfillOnly: true,
	}})
	require.Equal(t, `<div class="aac-banner" data-state="verified" data-case-set="1" data-imported="all" role="status"><strong>Covers the 1 case book whose source names one person and first source row is on 2026-01-01 to 2026-01-31 (UTC, both days included).</strong>`+
		` The holder keeps who that person is; that each case is theirs is the holder's word.`+each+
		` The conversation text the cases were judged on is not in this copy: each case carries its records' Capsules and headers, with their payloads withheld by digest.`+
		` The holder marks every published Capsule of every case as added later from older logs, not recorded as it happened.`+checkedBy+
		` L. <details><summary>The case and what it carries</summary><ul><li>c</li></ul></details></div>`, after)

	_, after = renderNotices(&Notices{CaseSet: &CaseSetNotice{
		PeriodFrom: "2026-01-01", PeriodTo: "2026-01-31", Cases: []CaseSetNoticeCase{{Line: "c"}, {Line: "d"}}, Limit: "L.", SourceBackfillOnly: true, Own: 0,
	}})
	require.Contains(t, after, `<strong>Covers the 2 case books whose first source row is on 2026-01-01 to 2026-01-31 (UTC, both days included); the holder's shelf may hold others outside it.</strong>`)
	require.Contains(t, after, "The 0 other published Capsules are not marked that way; this page does not check what they are.")
}

func TestBuildOfflineHTMLPlacesNoticesAroundTheMountPoint(t *testing.T) {
	bundle := chartBundle(t)
	notices := &Notices{
		Diagnostic: true,
		Coverage:   &CoverageNotice{From: "a", To: "b", Windows: 1, Limit: "L."},
		CaseSet:    &CaseSetNotice{Cases: []CaseSetNoticeCase{{Line: "c"}}, Limit: "L."},
	}
	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Title: "Mine", Notices: notices})
	require.NoError(t, err)
	before, after := renderNotices(notices)
	require.Contains(t, got, before+`<div id="app"></div>`+after)
	require.Contains(t, got, "<title>DIAGNOSTIC PAGE: not a verified report</title>", "a diagnostic page's title wins over Title")
	require.Contains(t, got, DefaultBootstrap, "notices alone leave the default bootstrap")

	plain, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Title: "Mine"})
	require.NoError(t, err)
	require.Contains(t, plain, "<title>Mine</title>")
	require.NotContains(t, plain, "aac-banner\" data-state=\"failed\"")
}

func TestNoticesAreRefusedWhenTheyCannotBeDrawn(t *testing.T) {
	bundle := chartBundle(t)
	for name, n := range map[string]*Notices{
		"no windows":     {Coverage: &CoverageNotice{From: "a", To: "b", Limit: "L."}},
		"no limit":       {Coverage: &CoverageNotice{From: "a", To: "b", Windows: 1}},
		"no cases":       {CaseSet: &CaseSetNotice{Limit: "L."}},
		"one period end": {CaseSet: &CaseSetNotice{Cases: []CaseSetNoticeCase{{Line: "c"}}, Limit: "L.", PeriodFrom: "2026-01-01"}},
		"not a day":      {CaseSet: &CaseSetNotice{Cases: []CaseSetNoticeCase{{Line: "c"}}, Limit: "L.", PeriodFrom: "2026-02-30", PeriodTo: "2026-03-01"}},
		"not-carried count above the marked cases": {CaseSet: &CaseSetNotice{Cases: []CaseSetNoticeCase{{Line: "c"}}, Limit: "L.", NotCarried: 1}},
		"marked case with a zero count":            {CaseSet: &CaseSetNotice{Cases: []CaseSetNoticeCase{{Line: "c", NotCarried: true}}, Limit: "L."}},
		"unknown selection":                        {CaseSet: &CaseSetNotice{Cases: []CaseSetNoticeCase{{Line: "c"}}, Limit: "L.", Selection: "all"}},
	} {
		_, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Notices: n})
		require.Error(t, err, name)
		require.Contains(t, err.Error(), "no page is written", name)
	}
	_, err := BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Notices: &Notices{Diagnostic: true}})
	require.ErrorContains(t, err, "embedded snippet carries no notices")
}

// The shared vectors (testdata/notices-vectors.json), generated by the
// TypeScript twin (ts/test/page-notices.test.ts): the same notices give the
// same bytes in both builders.
func TestNoticesMatchTheSharedVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/notices-vectors.json")
	require.NoError(t, err)
	var doc struct {
		Cases []struct {
			Name    string `json:"name"`
			Notices struct {
				Diagnostic bool `json:"diagnostic"`
				Coverage   *struct {
					From      string   `json:"from"`
					To        string   `json:"to"`
					Windows   int      `json:"windows"`
					Witnessed bool     `json:"witnessed"`
					Limit     string   `json:"limit"`
					Deals     []string `json:"deals"`
				} `json:"coverage"`
				CaseSet *struct {
					Selection  string `json:"selection"`
					PeriodFrom string `json:"periodFrom"`
					PeriodTo   string `json:"periodTo"`
					Cases      []struct {
						Line         string `json:"line"`
						TextWithheld bool   `json:"textWithheld"`
						NotCarried   bool   `json:"notCarried"`
					} `json:"cases"`
					BackfillOnly       bool     `json:"backfillOnly"`
					SourceBackfillOnly bool     `json:"sourceBackfillOnly"`
					Own                int      `json:"own"`
					NotCarried         int      `json:"notCarried"`
					NoExampleFailed    []string `json:"noExampleFailed"`
					NoExamplePassed    []string `json:"noExamplePassed"`
					FetchEndpoint      string   `json:"fetchEndpoint"`
					Limit              string   `json:"limit"`
				} `json:"caseSet"`
			} `json:"notices"`
			Title  string `json:"title"`
			Before string `json:"before"`
			After  string `json:"after"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.NotEmpty(t, doc.Cases)
	for _, c := range doc.Cases {
		n := &Notices{Diagnostic: c.Notices.Diagnostic}
		if v := c.Notices.Coverage; v != nil {
			n.Coverage = &CoverageNotice{From: v.From, To: v.To, Windows: v.Windows, Witnessed: v.Witnessed, Limit: v.Limit, Deals: v.Deals}
		}
		if v := c.Notices.CaseSet; v != nil {
			s := &CaseSetNotice{Selection: v.Selection, PeriodFrom: v.PeriodFrom, PeriodTo: v.PeriodTo,
				BackfillOnly: v.BackfillOnly, SourceBackfillOnly: v.SourceBackfillOnly, Own: v.Own, NotCarried: v.NotCarried, NoExampleFailed: v.NoExampleFailed, NoExamplePassed: v.NoExamplePassed, FetchEndpoint: v.FetchEndpoint, Limit: v.Limit}
			for _, line := range v.Cases {
				s.Cases = append(s.Cases, CaseSetNoticeCase{Line: line.Line, TextWithheld: line.TextWithheld, NotCarried: line.NotCarried})
			}
			n.CaseSet = s
		}
		require.NoError(t, checkNotices(n), c.Name)
		before, after := renderNotices(n)
		require.Equal(t, c.Before, before, c.Name)
		require.Equal(t, c.After, after, c.Name)
		require.Equal(t, c.Title, noticeTitle(n), c.Name)
	}
}

// A period of one day reads as one day (evidencebook#1683), and a person set
// without a period has its own lead.
func TestRenderNoticesCaseSetOneDayAndPersonWithoutPeriod(t *testing.T) {
	_, after := renderNotices(&Notices{CaseSet: &CaseSetNotice{
		PeriodFrom: "2026-01-05", PeriodTo: "2026-01-05", Cases: []CaseSetNoticeCase{{Line: "c"}}, Limit: "L.",
	}})
	require.Contains(t, after, `<strong>Covers the 1 case book whose first source row is on 2026-01-05 (UTC); the holder's shelf may hold others outside it.</strong>`)
	_, after = renderNotices(&Notices{CaseSet: &CaseSetNotice{
		Selection: "person", PeriodFrom: "2026-01-05", PeriodTo: "2026-01-05", Cases: []CaseSetNoticeCase{{Line: "c"}}, Limit: "L.",
	}})
	require.Contains(t, after, `<strong>Covers the 1 case book whose source names one person and first source row is on 2026-01-05 (UTC).</strong>`)
	_, after = renderNotices(&Notices{CaseSet: &CaseSetNotice{Selection: "person", Cases: []CaseSetNoticeCase{{Line: "c"}, {Line: "d", TextWithheld: true}}, Limit: "L."}})
	require.Contains(t, after, `<strong>Covers the 2 case books whose source names one person.</strong> The holder keeps who that person is; that each case is theirs is the holder's word.`)
}

// Caller data is never read for slots: text that looks like one stays as written.
func TestNoticeDataIsNotReadAsASlot(t *testing.T) {
	before, _ := renderNotices(&Notices{Coverage: &CoverageNotice{From: "{to}", To: "B", Windows: 1, Limit: "{n} {from}"}})
	require.Contains(t, before, "<strong>Covers {to} to B.</strong>")
	require.Contains(t, before, " {n} {from}")
}

// A literal of the mount point in a theme or module is not mistaken for it, and
// notice text that looks like an emitter placeholder is data, placed last.
func TestNoticesAreSplicedIntoTheShellNotTheFinishedPage(t *testing.T) {
	bundle := chartBundle(t)
	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{
		Audience: "*", ThemeCSS: `/* <div id="app"></div> */`, Notices: &Notices{Diagnostic: true},
	})
	require.NoError(t, err)
	before, _ := renderNotices(&Notices{Diagnostic: true})
	require.Equal(t, 1, strings.Count(got, before))
	require.Equal(t, 1, strings.Count(got, before+`<div id="app"></div>`), "the notice sits at the shell's own mount point")
	for _, slot := range slots {
		page, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*",
			Notices: &Notices{Coverage: &CoverageNotice{From: slot, To: "b", Windows: 1, Limit: "L."}}})
		require.NoError(t, err, slot)
		require.Contains(t, page, "<strong>Covers "+slot+" to b.</strong>", slot)
	}
}

// Words that were never reserved still build, with or without notices.
func TestEmitterReservesNoNewWords(t *testing.T) {
	bundle := chartBundle(t)
	for _, word := range []string{"__NOTICES_BEFORE_SLOT__", "__NOTICES_AFTER_SLOT__", `<div id="app"></div>`} {
		for _, n := range []*Notices{nil, {Diagnostic: true}} {
			page, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Title: word, ThemeCSS: "/*" + word + "*/", Notices: n})
			require.NoError(t, err, word)
			require.Contains(t, page, "/*"+word+"*/")
		}
	}
}

func TestFragmentRefusesNoticesAndVerifierReportRefusesProto(t *testing.T) {
	bundle := chartBundle(t)
	_, err := BuildPresentationFragment(bundle, []byte(marker), FragmentOptions{OfflineOptions: OfflineOptions{Audience: "*", Notices: &Notices{Diagnostic: true}}})
	require.ErrorContains(t, err, "fragment permalink carries no notices")
	for _, report := range []string{`{"__proto__":{"x":1}}`, `{"a":[{"b":{"__proto__":1}}]}`} {
		_, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifierReport: report})
		require.ErrorContains(t, err, "__proto__", report)
	}
	_, err = BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifierReport: `{"a":{"proto":1}}`})
	require.NoError(t, err)
}

// Counts are written as the report tiles write them (capsule-viewer#1492).
func TestFormatCount(t *testing.T) {
	for n, want := range map[int]string{
		0: "0", 7: "7", 999: "999", 1000: "1,000", 1800: "1,800",
		12345: "12,345", 1234567: "1,234,567", -1800: "-1,800",
	} {
		require.Equal(t, want, formatCount(n))
	}
}

func TestRenderNoticesCountsOfAThousandOrMoreHaveSeparators(t *testing.T) {
	cases := make([]CaseSetNoticeCase, 1800)
	for i := range cases {
		cases[i] = CaseSetNoticeCase{Line: "c", TextWithheld: i < 1200}
	}
	before, after := renderNotices(&Notices{
		Coverage: &CoverageNotice{From: "a", To: "b", Windows: 1800, Limit: "L."},
		CaseSet:  &CaseSetNotice{Cases: cases, Limit: "L.", SourceBackfillOnly: true, Own: 1800},
	})
	require.Contains(t, before, "1,800")
	require.NotContains(t, before, "1800")
	require.Contains(t, after, "1,800")
	require.Contains(t, after, "1,200")
	require.Contains(t, after, `data-case-set="1800"`)
}

// A page over a set with cases whose book is not in the copy says so
// (capsule-viewer#1627); a set with none keeps the sentence it always had.
func TestRenderNoticesCaseSetNotCarried(t *testing.T) {
	render := func(cases ...CaseSetNoticeCase) string {
		k := 0
		for _, c := range cases {
			if c.NotCarried {
				k++
			}
		}
		n := &Notices{CaseSet: &CaseSetNotice{Cases: cases, Limit: "L.", NotCarried: k}}
		require.NoError(t, checkNotices(n))
		_, after := renderNotices(n)
		return after
	}
	all := render(CaseSetNoticeCase{Line: "a"}, CaseSetNoticeCase{Line: "b"})
	require.Contains(t, all, "Each case carries every record of its own book")
	require.NotContains(t, all, "not in this copy")

	some := render(CaseSetNoticeCase{Line: "a", TextWithheld: true}, CaseSetNoticeCase{Line: "b", NotCarried: true, TextWithheld: true}, CaseSetNoticeCase{Line: "c", NotCarried: true})
	require.Contains(t, some, " 1 of the 3 cases carries every record of its own book, from record 1 to the count its line gives, at a tree the holder signed, and the Result cites it. The other 2 are not in this copy, so this page does not check their records: only the payload commitment of each is here. Ask the holder for them with an Evidence Request, and check each against its commitment.")
	require.Contains(t, some, "The conversation text 2 of the 3 cases were judged on is not in this copy: each carried case among them has")
	require.NotContains(t, some, "Each case carries")
	require.Contains(t, some, "<li>b</li>")

	one := render(CaseSetNoticeCase{Line: "a"}, CaseSetNoticeCase{Line: "b"}, CaseSetNoticeCase{Line: "c", NotCarried: true})
	require.Contains(t, one, " 2 of the 3 cases carry every record of their own book")
	require.Contains(t, one, " The other case is not in this copy, so this page does not check its records: only its payload commitment is here. Ask the holder for it with an Evidence Request, and check it against that commitment.")
	require.NotContains(t, one, "conversation text")

	mixed := render(CaseSetNoticeCase{Line: "a", TextWithheld: true}, CaseSetNoticeCase{Line: "b"}, CaseSetNoticeCase{Line: "c", NotCarried: true})
	require.Contains(t, mixed, "The conversation text 1 of the 3 cases were judged on is not in this copy")

	allText := render(CaseSetNoticeCase{Line: "a", TextWithheld: true}, CaseSetNoticeCase{Line: "b", NotCarried: true, TextWithheld: true})
	require.Contains(t, allText, "The conversation text the cases were judged on is not in this copy: each carried case has")

	onlyUncarried := render(CaseSetNoticeCase{Line: "a"}, CaseSetNoticeCase{Line: "b", NotCarried: true, TextWithheld: true})
	require.NotContains(t, onlyUncarried, "conversation text")

	none := render(CaseSetNoticeCase{Line: "a", NotCarried: true, TextWithheld: true}, CaseSetNoticeCase{Line: "b", NotCarried: true, TextWithheld: true})
	require.Contains(t, none, " None of the 2 cases is in this copy, so this page does not check their records: only the payload commitment of each is here. Ask the holder for them with an Evidence Request, and check each against its commitment.")
	require.NotContains(t, none, "The other")
	require.NotContains(t, none, "conversation text")

	single := render(CaseSetNoticeCase{Line: "a", NotCarried: true})
	require.Contains(t, single, " The case is not in this copy, so this page does not check its records: only its payload commitment is here. Ask the holder for it with an Evidence Request, and check it against that commitment.")
	require.NotContains(t, single, "The other")
}

// Rules with no carried example are named only on a page that leaves cases out of
// the copy, and each name is escaped.
func TestCheckNoticesRulesWithNoCarriedExample(t *testing.T) {
	cases := []CaseSetNoticeCase{{Line: "a"}, {Line: "b", NotCarried: true}}
	require.NoError(t, checkNotices(&Notices{CaseSet: &CaseSetNotice{Cases: cases, NotCarried: 1, NoExampleFailed: []string{"r"}, Limit: "L."}}))
	require.ErrorContains(t, checkNotices(&Notices{CaseSet: &CaseSetNotice{Cases: cases[:1], NoExampleFailed: []string{"r"}, Limit: "L."}}), "carries every case")
	require.ErrorContains(t, checkNotices(&Notices{CaseSet: &CaseSetNotice{Cases: cases, NotCarried: 1, NoExamplePassed: []string{""}, Limit: "L."}}), "no name")
	_, after := renderNotices(&Notices{CaseSet: &CaseSetNotice{Cases: cases, NotCarried: 1, NoExampleFailed: []string{"<x>", "y"}, Limit: "L."}})
	require.Contains(t, after, "No case in this copy shows a failure of &lt;x&gt;, y.")
	require.NotContains(t, after, "shows a pass of")
}
