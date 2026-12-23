// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	_ "embed"
	"encoding/json"
	"fmt"
	htmlstd "html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Page notices (capsule-viewer#846): the three banners a host adds around the
// viewer's mount point, drawn here with the host's data escaped and the
// sentences from the viewer's wording pack (page-notices.en.json, the same
// file as ts/src/wording/page-notices.en.json, which a test keeps equal), so
// no host string-inserts HTML into the shell. A host passes raw facts, never
// words or markup.

//go:embed page-notices.en.json
var pageNoticesPack []byte

// appElement is the shell's mount point, which a page has exactly once.
const appElement = `<div id="app"></div>`

// pageNotices is the pack's entries, read once.
var pageNotices = func() map[string]string {
	var pack struct {
		Entries map[string]string `json:"entries"`
	}
	if err := json.Unmarshal(pageNoticesPack, &pack); err != nil {
		panic("emitter: page-notices.en.json is not a wording pack: " + err.Error())
	}
	return pack.Entries
}()

// Notices are the notices a built page carries. They are for the html page
// packaging; an embedded snippet carries none.
type Notices struct {
	// Diagnostic marks the page as built from a bundle that did not verify:
	// a banner before the mount point, and the tab title DIAGNOSTIC PAGE
	// (which wins over Title, so the page cannot be taken for a verified
	// report from outside it).
	Diagnostic bool
	// Coverage is a report's coverage over windows, a banner before the
	// mount point.
	Coverage *CoverageNotice
	// CaseSet is a checked case set, a banner after the mount point.
	CaseSet *CaseSetNotice
}

// CoverageNotice states what a report covers. The builder checked it from the
// page's bundle; the page does not check it again.
type CoverageNotice struct {
	// From and To are the covered period, as the builder states them.
	From, To string
	// Windows is how many windows the report holds (at least one).
	Windows int
	// Witnessed is set when every window's final checkpoint carried a receipt
	// that verified under the witness directory the build was given.
	Witnessed bool
	// Limit is the report's limit, one sentence, kept next to the coverage.
	Limit string
	// Deals are the lines of the deals placed in the windows, in order, each
	// caller data (escaped here).
	Deals []string
}

// fetchOrigin is the endpoint a notice may print inside a command: an https
// origin with nothing a shell expands or splits.
var fetchOrigin = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?/?$`)

// CaseSetNotice states a checked case set.
type CaseSetNotice struct {
	// Selection is "" (the holder's shelf as sealed) or "person" (cases whose
	// source names one person).
	Selection string
	// PeriodFrom and PeriodTo, both or neither, are the UTC days (YYYY-MM-DD)
	// the set states.
	PeriodFrom, PeriodTo string
	// Cases are the case lines in order (at least one), each caller data.
	Cases []CaseSetNoticeCase
	// BackfillOnly is true when every case is imported after the fact;
	// SourceBackfillOnly when every case holds at least one such record, and
	// Own is then the number of published records no case marks as imported.
	BackfillOnly, SourceBackfillOnly bool
	Own                              int
	// NotCarried is the number of cases whose book is not in this copy (only
	// the payload commitment of each is); it must equal the number of cases
	// with NotCarried set, which checkNotices enforces.
	NotCarried int
	// NoExampleFailed and NoExamplePassed name the rules (caller data) no
	// carried case shows failed, or shows met. They are for a page whose set
	// leaves cases out of the copy, so each is empty when NotCarried is 0.
	NoExampleFailed, NoExamplePassed []string
	// FetchEndpoint is the holder's origin a reader fetches a left-out case
	// from, caller data; empty when the page names none. It is only for a page
	// whose set leaves cases out.
	FetchEndpoint string
	// Limit is the report's limit, one sentence.
	Limit string
}

// CaseSetNoticeCase is one case of a case set.
type CaseSetNoticeCase struct {
	// Line is what the case carries, caller data.
	Line string
	// TextWithheld is true when the case's payloads are withheld by digest.
	TextWithheld bool
	// NotCarried is true when the case's book is not in this copy: only the
	// signed payload commitment is carried, the rest is fetched by Evidence
	// Request.
	NotCarried bool
}

// noticeWord returns a pack sentence with its {name} slots filled.
func noticeWord(key string, slots ...string) string {
	text, ok := pageNotices[key]
	if !ok {
		panic("emitter: page notice " + key + " is not in the pack")
	}
	// One pass over the sentence: a value put into one slot is never read for
	// slots again, so caller data that looks like {to} stays as written.
	pairs := make([]string, 0, len(slots))
	for i := 0; i+1 < len(slots); i += 2 {
		pairs = append(pairs, "{"+slots[i]+"}", slots[i+1])
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// formatCount writes n with comma thousands separators, as the report tiles
// do (ts/src/core-strip.ts fmt, toLocaleString("en-US")); the shared vectors
// pin the two together.
func formatCount(n int) string {
	digits := strconv.Itoa(n)
	sign := ""
	if n < 0 {
		sign, digits = "-", digits[1:]
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return sign + b.String()
}

// noticePlural picks key.one for 1 and key.other for any other number.
func noticePlural(key string, n int, slots ...string) string {
	slots = append(slots, "n", formatCount(n))
	if n == 1 {
		return noticeWord(key+".one", slots...)
	}
	return noticeWord(key+".other", slots...)
}

// checkNotices refuses a notice that cannot be drawn, before any page is written.
func checkNotices(n *Notices) error {
	if n == nil {
		return nil
	}
	if c := n.Coverage; c != nil {
		if c.From == "" || c.To == "" || c.Windows < 1 || c.Limit == "" {
			return fmt.Errorf("coverage notice needs a period, at least one window and a limit; no page is written")
		}
	}
	if c := n.CaseSet; c != nil {
		switch c.Selection {
		case "", "person":
		default:
			return fmt.Errorf("case set notice selection is not \"\" or person; no page is written")
		}
		if (c.PeriodFrom == "") != (c.PeriodTo == "") {
			return fmt.Errorf("case set notice gives one end of its period; no page is written")
		}
		for _, day := range []string{c.PeriodFrom, c.PeriodTo} {
			if day == "" {
				continue
			}
			if parsed, err := time.Parse("2006-01-02", day); err != nil || parsed.Format("2006-01-02") != day {
				return fmt.Errorf("case set notice day %q is not a YYYY-MM-DD date; no page is written", day)
			}
		}
		if len(c.Cases) < 1 || c.Limit == "" || c.Own < 0 {
			return fmt.Errorf("case set notice needs at least one case, a limit and a count of 0 or more; no page is written")
		}
		flagged := 0
		for _, line := range c.Cases {
			if line.NotCarried {
				flagged++
			}
		}
		if c.NotCarried != flagged {
			return fmt.Errorf("case set notice counts %d cases not carried but marks %d; no page is written", c.NotCarried, flagged)
		}
		if c.FetchEndpoint != "" && c.NotCarried == 0 {
			return fmt.Errorf("case set notice names a fetch endpoint but carries every case; no page is written")
		}
		if c.FetchEndpoint != "" && !fetchOrigin.MatchString(c.FetchEndpoint) {
			return fmt.Errorf("case set notice's fetch endpoint is not an https origin a shell reads as one word; no page is written")
		}
		for _, rules := range [][]string{c.NoExampleFailed, c.NoExamplePassed} {
			if len(rules) > 0 && c.NotCarried == 0 {
				return fmt.Errorf("case set notice names rules with no carried example but carries every case; no page is written")
			}
			for _, rule := range rules {
				if rule == "" {
					return fmt.Errorf("case set notice names a rule with no name; no page is written")
				}
			}
		}
	}
	return nil
}

// noticeTitle is the tab title a diagnostic page carries, "" when none.
func noticeTitle(n *Notices) string {
	if n != nil && n.Diagnostic {
		return noticeWord("notice.diagnostic.title")
	}
	return ""
}

// renderNotices is the HTML placed before the mount point and the HTML placed
// after it. The fixed sentences are the pack's; every caller string is
// escaped. The banners use the shell's own classes, so they need no style of
// their own under the page's CSP.
func renderNotices(n *Notices) (before, after string) {
	if n == nil {
		return "", ""
	}
	esc := htmlstd.EscapeString
	if n.Diagnostic {
		before += `<div class="aac-banner" data-state="failed" role="alert"><strong>` +
			noticeWord("notice.diagnostic.lead") + `</strong>` + noticeWord("notice.diagnostic.body") + `</div>`
	}
	if c := n.Coverage; c != nil {
		deals, list := "", ""
		if len(c.Deals) > 0 {
			deals = noticePlural("notice.coverage.deals", len(c.Deals))
			var items strings.Builder
			for _, line := range c.Deals {
				items.WriteString("<li>" + esc(line) + "</li>")
			}
			list = `<details><summary>` + noticePlural("notice.coverage.deal-list", len(c.Deals)) +
				`</summary><ul>` + items.String() + `</ul></details>`
		}
		continuity := noticeWord("notice.coverage.continuity.unwitnessed")
		if c.Witnessed {
			continuity = noticeWord("notice.coverage.continuity.witnessed")
		}
		before += `<div class="aac-banner" data-state="verified" role="status"><strong>` +
			noticeWord("notice.coverage.lead", "from", esc(c.From), "to", esc(c.To)) + `</strong>` +
			noticePlural("notice.coverage.windows", c.Windows) + deals +
			noticeWord("notice.checked-by-builder") + " " + continuity + " " + esc(c.Limit) + list + `</div>`
	}
	if c := n.CaseSet; c != nil {
		books := noticePlural("notice.case-set.books", len(c.Cases))
		lead, tail := noticeWord("notice.case-set.lead.shelf", "books", books), ""
		person := c.Selection == "person"
		if person {
			lead = noticeWord("notice.case-set.lead.person", "books", books)
			tail = noticeWord("notice.case-set.after.person")
		}
		if c.PeriodFrom != "" {
			from, to := esc(c.PeriodFrom), esc(c.PeriodTo)
			// One day reads as one day, not "to" itself (evidencebook#1683).
			period, personPeriod := "notice.case-set.period", "notice.case-set.period.person"
			if c.PeriodFrom == c.PeriodTo {
				period, personPeriod = period+".day", personPeriod+".day"
			}
			if person {
				lead = noticeWord("notice.case-set.lead.person-period", "books", books,
					"when", noticeWord(personPeriod, "from", from, "to", to))
			} else {
				lead = noticeWord("notice.case-set.lead.period", "books", books,
					"when", noticeWord(period, "from", from, "to", to))
			}
		}
		notCarried, withheld, carriedWithheld := 0, 0, 0
		for _, line := range c.Cases {
			if line.NotCarried {
				notCarried++
			}
			if line.TextWithheld {
				withheld++
				if !line.NotCarried {
					carriedWithheld++
				}
			}
		}
		carried := len(c.Cases) - notCarried
		total := formatCount(len(c.Cases))
		// With no case left out of the copy the sentences are the ones every
		// earlier page carried, word for word.
		eachCase := noticeWord("notice.case-set.each-case")
		text := ""
		if notCarried == 0 {
			switch {
			case withheld == len(c.Cases):
				text = noticeWord("notice.case-set.text.all")
			case withheld > 0:
				text = noticeWord("notice.case-set.text.some", "withheld", formatCount(withheld), "n", total)
			}
		} else {
			// Only the carried cases have records to speak of; the not-carried
			// sentence says what the others hold.
			eachCase = ""
			if carried > 0 {
				eachCase = noticePlural("notice.case-set.each-case.carried", carried, "total", total) +
					noticePlural("notice.case-set.each-case.not-carried", notCarried)
			} else {
				eachCase = noticePlural("notice.case-set.each-case.none", len(c.Cases))
			}
			switch {
			case carriedWithheld == 0:
				// No carried case has withheld text; the not-carried sentence
				// already says only the payload commitments of the others are
				// here.
			case withheld == len(c.Cases):
				text = noticeWord("notice.case-set.text.carried.all")
			case withheld > 0:
				text = noticeWord("notice.case-set.text.carried.some", "withheld", formatCount(withheld), "n", total)
			}
		}
		if notCarried > 0 {
			if c.FetchEndpoint != "" {
				eachCase += noticeWord("notice.case-set.fetch", "endpoint", esc(c.FetchEndpoint))
			} else {
				eachCase += noticeWord("notice.case-set.no-endpoint")
			}
		}
		for _, entry := range []struct {
			key   string
			rules []string
		}{{"notice.case-set.no-example.failed", c.NoExampleFailed}, {"notice.case-set.no-example.passed", c.NoExamplePassed}} {
			if len(entry.rules) > 0 {
				names := make([]string, len(entry.rules))
				for i, rule := range entry.rules {
					names[i] = esc(rule)
				}
				text += noticeWord(entry.key, "rules", strings.Join(names, ", "))
			}
		}
		imported, importedMark := "", ""
		switch {
		case c.BackfillOnly:
			imported = noticeWord("notice.case-set.imported.all")
			importedMark = ` data-imported="all"`
		case c.SourceBackfillOnly:
			imported = noticePlural("notice.case-set.imported.source", c.Own, "own", formatCount(c.Own))
			importedMark = ` data-imported="source"`
		}
		var items strings.Builder
		for _, line := range c.Cases {
			items.WriteString("<li>" + esc(line.Line) + "</li>")
		}
		list := `<details><summary>` + noticePlural("notice.case-set.list", len(c.Cases)) +
			`</summary><ul>` + items.String() + `</ul></details>`
		after += `<div class="aac-banner" data-state="verified" data-case-set="` + strconv.Itoa(len(c.Cases)) + `"` + importedMark + ` role="status"><strong>` +
			lead + `</strong>` + tail + eachCase + text + imported +
			noticeWord("notice.checked-by-builder") + " " + esc(c.Limit) + " " + list + `</div>`
	}
	return before, after
}
