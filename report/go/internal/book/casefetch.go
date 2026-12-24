package book

import (
	"encoding/base64"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// caseFetchLimit is the most one record's payload may be, as base64url, to fit
// one Evidence Request reply; a test lowers it.
var caseFetchLimit = evidencebook.MaxReplyBytes - caseBundleRecordMargin

// leftOffCaseSizes sizes each case of the page's case set that the page leaves
// off from the selected profile's book, read only. A case too large for one
// reply could never be fetched, so the page is refused, whenever it was sealed
// (docs/design/er-case-bundle-responder.md, Size). A case_bundle record the set
// does not list is not the page's to fetch. The names returned are the cases
// left off that no book at hand could size.
func leftOffCaseSizes(c *cobra.Command, cases []report.CaseLine) ([]string, error) {
	left := map[string]string{} // case_bundle record id -> case
	for _, line := range cases {
		if line.NotCarried {
			left[line.Record] = line.Case
		}
	}
	if len(left) == 0 {
		return nil, nil
	}
	var unchecked, over []string
	var opened openedBook
	p, err := selectedProfile(c)
	if err == nil && isBook(p) {
		opened, err = openBookForReading(c.Context(), p)
	}
	if err != nil || opened.book == nil {
		for _, name := range left {
			unchecked = append(unchecked, name)
		}
		slices.Sort(unchecked)
		return unchecked, nil
	}
	for id, name := range left {
		record, err := opened.book.Get(c.Context(), id)
		if err != nil || len(record.Header.PayloadCommitments) != 1 {
			unchecked = append(unchecked, name)
			continue
		}
		payload, err := opened.book.ResolvePayload(c.Context(), id, record.Header.PayloadCommitments[0])
		switch {
		case err != nil:
			unchecked = append(unchecked, name)
		case base64.RawURLEncoding.EncodedLen(len(payload)) > caseFetchLimit:
			over = append(over, name)
		}
	}
	if err := opened.release(); err != nil {
		return nil, err
	}
	slices.Sort(unchecked)
	if len(over) > 0 {
		slices.Sort(over)
		return nil, cli.InputError("the cases " + strings.Join(over, ", ") + " are left off the page and are over the limit of one fetch reply, so nobody could fetch them; no page is written")
	}
	return unchecked, nil
}
