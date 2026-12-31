package deal

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A paper the agent files itself passes without a question (actionstate#4515)
// unless the program knows a reason: the sender check, a part it could not
// read, a difference from the agreement, or the agent's reading. The program
// stops for what it can know, and the agent reads the rest; no list of words,
// domains or endings decides anything. The paper a payment is made against is
// never passed this way.
const (
	paperConfirmed       = "passed_program_checks"
	paperAwaitingReading = "no_reading"
	paperByAssistant     = "read by the assistant, not checked by the program"
	// A mail with fewer words than this beside a picture, which the program
	// does not read, may have its message in the picture.
	minWordsBesidePictures = 20
)

const (
	readAsAgreed      = "as agreed"
	readDiffers       = "differs"
	readAbsent        = "not in this paper"
	termsUnchanged    = "nothing changes"
	termsChanged      = "changes something"
	termsNotSure      = "not sure"
	readingShape      = `{"account":"…","total":"…","currency":"…","quantity":"…","delivery_date":"…","terms":"…","words":"…"}`
	readingFieldWords = `"as agreed", "differs" or "not in this paper"`
	readingTermsWords = `"nothing changes", "changes something" or "not sure"`
)

// noteReading is the agent's reading of a noted mail: the fields the program
// holds, whether anything agreed changes, and its own words.
type noteReading struct {
	Account      string `json:"account"`
	Total        string `json:"total"`
	Currency     string `json:"currency"`
	Quantity     string `json:"quantity"`
	DeliveryDate string `json:"delivery_date"`
	Terms        string `json:"terms"`
	Words        string `json:"words"`
}

// parseNoteReading reads the --read-as value; empty is no reading.
func parseNoteReading(value string) (*noteReading, error) {
	if value == "" {
		return nil, nil
	}
	var r noteReading
	d := json.NewDecoder(strings.NewReader(value))
	d.DisallowUnknownFields()
	ok := d.Decode(&r) == nil && !d.More() &&
		!slices.ContainsFunc([]string{r.Account, r.Total, r.Currency, r.Quantity, r.DeliveryDate}, func(v string) bool {
			return v != readAsAgreed && v != readDiffers && v != readAbsent
		}) && (r.Terms == termsUnchanged || r.Terms == termsChanged || r.Terms == termsNotSure) && strings.TrimSpace(r.Words) != ""
	if !ok {
		return nil, cli.InputError("--read-as is not a reading: it is " + readingShape + "; each field is " + readingFieldWords + ", terms is " + readingTermsWords + ", and words is your own")
	}
	r.Words = maskAccounts(r.Words)
	return &r, nil
}

// quiet reports a reading that finds nothing to ask about.
func (r noteReading) quiet() bool {
	return r.Terms == termsUnchanged && !slices.Contains([]string{r.Account, r.Total, r.Currency, r.Quantity, r.DeliveryDate}, readDiffers)
}

var confirmedNext = []string{"run the check before the step, as always"}

var readingNext = []string{
	"read the mail and its pictures, then note the same mail again with --read-as " + readingShape,
	"each field is " + readingFieldWords + "; terms is " + readingTermsWords + "; until then the next payment asks the person",
}

// pictureLine names what was and was not loaded.
func pictureLine(text paperText) string {
	return fmt.Sprintf("pictures: %d inside the mail, %d elsewhere and not loaded", text.pictures, text.unloaded)
}

// confirmationHolds reports that the program itself knows no reason to ask
// about a noted mail.
func confirmationHolds(events []sealedEvent, e dealEvidence, text paperText, a paperAnswer) bool {
	m := e.Email
	if m == nil || m.KeySource != "dns" || a.Answer == paperDiffers || a.FollowsDiffers || a.amountUnsure || !signedByShop(m.DKIM, dealShop(events)) {
		return false
	}
	if !text.readable || text.layer || text.attached > text.pictures+text.unloaded || text.senderUnread || text.shownMore || text.files > 0 || text.pictures+text.unloaded > 0 && text.words < minWordsBesidePictures {
		return false
	}
	return !slices.ContainsFunc(confirmationCompared(events, e), func(v comparedValue) bool { return v.Result == "differs" })
}
