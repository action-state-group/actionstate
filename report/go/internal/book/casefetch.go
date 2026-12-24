package book

import (
	"encoding/base64"
	"encoding/json"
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

// leftOffCaseSizes sizes each case the bundle leaves off the page from the
// selected profile's book, read only. A case too large for one reply could
// never be fetched, so the page is refused, whenever it was sealed
// (docs/design/er-case-bundle-responder.md, Size). The names returned are the
// cases left off that no book at hand could size.
func leftOffCaseSizes(c *cobra.Command, bundle []byte) ([]string, error) {
	verified, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		return nil, nil
	}
	var doc struct {
		Extensions struct {
			Payloads map[string]json.RawMessage `json:"evidencebook/payloads"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(bundle, &doc); err != nil {
		return nil, nil
	}
	left := map[string]string{} // case_bundle record id -> case
	for _, r := range verified.Records {
		if r.Header == nil || !r.HeaderVerified || r.Header.RecordType != report.RecordTypeCaseBundle || len(r.Header.PayloadCommitments) != 1 {
			continue
		}
		if _, carried := doc.Extensions.Payloads[r.Header.PayloadCommitments[0]]; carried {
			continue
		}
		var st struct {
			Case string `json:"case"`
		}
		if json.Unmarshal(r.Header.Statement, &st) != nil || st.Case == "" {
			st.Case = r.RecordID
		}
		left[r.RecordID] = st.Case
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
