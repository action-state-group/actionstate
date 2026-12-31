package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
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
	readingShape      = `{"account":"…","total":"…","currency":"…","quantity":"…","delivery_date":"…","terms":"…","words":"…","line":"…"}`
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
	// Line is the mail's own words the reader is not sure of.
	Line string `json:"line,omitempty"`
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
	if r.Terms != termsNotSure {
		r.Line = ""
	}
	return &r, nil
}

// quiet reports a reading that finds nothing to ask about.
func (r noteReading) quiet() bool {
	return r.Terms == termsUnchanged && !slices.Contains([]string{r.Account, r.Total, r.Currency, r.Quantity, r.DeliveryDate}, readDiffers)
}

var confirmedNext = []string{"run the check before the step, as always"}

var readingNext = []string{
	"read the mail and its pictures, then note the same mail again with --read-as " + readingShape,
	"each field is " + readingFieldWords + "; terms is " + readingTermsWords + "; with not sure, line is the sentence of the mail you are not sure of, word for word, and it is left out when that sentence is only in a picture",
	"until then the next payment asks the person",
}

// pictureLine names what was and was not loaded.
func pictureLine(text paperText) string {
	return fmt.Sprintf("pictures: %d inside the mail, %d elsewhere and not loaded", text.pictures, text.unloaded)
}

// unsureOnly reports a reading that finds nothing differing and is not sure of
// the terms.
func (r noteReading) unsureOnly() bool {
	return r.Terms == termsNotSure && !slices.Contains([]string{r.Account, r.Total, r.Currency, r.Quantity, r.DeliveryDate}, readDiffers)
}

// sentenceEnd ends a sentence; blankLine ends a paragraph.
var (
	sentenceEnd = regexp.MustCompile(`[.!?] `)
	blankLine   = regexp.MustCompile(`\n[^\S\n]*\n`)
)

// sentences are the text's sentences, each with its line breaks and spaces
// evened out.
func sentences(text string) (out []string) {
	for _, paragraph := range blankLine.Split(text, -1) {
		rest := strings.Join(strings.Fields(paragraph), " ")
		for rest != "" {
			end := len(rest)
			if at := sentenceEnd.FindStringIndex(rest); at != nil {
				end = at[0] + 1
			}
			out = append(out, rest[:end])
			rest = strings.TrimSpace(rest[end:])
		}
	}
	return out
}

// quotedSentences are the whole sentences of the text that the quoted line
// stands in, none where it is not in the text: a word changed anywhere in one
// makes it another sentence.
func quotedSentences(text, line string, shown bool) (out []string) {
	all := sentences(text)
	// A line as it was shown is found among the sentences as they are shown.
	search := slices.Clone(all)
	quote := oneSpaced(line)
	if shown {
		for i := range search {
			search[i] = maskAccounts(search[i])
		}
	}
	joined := strings.Join(search, " ")
	if quote == "" {
		return nil
	}
	from := 0
	for i, s := range search {
		to := from + len(s)
		for at := strings.Index(joined, quote); at >= 0; {
			if at < to && at+len(quote) > from {
				out = append(out, all[i])
				break
			}
			next := strings.Index(joined[at+1:], quote)
			if next < 0 {
				break
			}
			at += 1 + next
		}
		from = to + 1
	}
	return out
}

var maskedAccount = regexp.MustCompile(`\bending [0-9A-Z]{4}\b`)

// saidYes is one sentence the person was shown from a paper of this sender and
// said yes to.
type saidYes struct{ Sender, Line, Paper string }

// excusedBy says why the quoted sentences need no answer, "" where they do:
// each is in the signed offer of this deal, or the person said yes to it on an
// earlier mail of the same verified sender.
func (s *dealSession) excusedBy(ctx context.Context, c *cobra.Command, dealID, sender string, quoted []string) (string, error) {
	if len(quoted) == 0 {
		return "", nil
	}
	known := map[string]string{}
	if _, _, _, offer := s.offerAgreedTo(ctx, dealID); offer != nil {
		raw, err := json.Marshal(offer)
		if err != nil {
			return "", err
		}
		for _, text := range stringsIn(raw) {
			for _, line := range sentences(text) {
				known[line] = "it is in the signed offer of this deal"
			}
		}
	}
	if slices.ContainsFunc(quoted, func(q string) bool { return known[q] == "" }) {
		p, err := cli.Selected(c)
		if err != nil {
			return "", err
		}
		deals, _, err := s.askDeals(ctx, p)
		s.askOnly = false
		if err != nil {
			return "", err
		}
		for _, d := range deals {
			for _, y := range d.state.saidYes {
				if y.Sender == sender && known[y.Line] == "" {
					known[y.Line] = "you said yes to it on the paper " + y.Paper + " of deal " + d.DealID
				}
			}
		}
	}
	var why []string
	for _, q := range quoted {
		if known[q] == "" {
			return "", nil
		}
		if !slices.Contains(why, known[q]) {
			why = append(why, known[q])
		}
	}
	return strings.Join(why, "; "), nil
}

// stringsIn are the strings of a JSON value.
func stringsIn(raw []byte) (out []string) {
	d := json.NewDecoder(bytes.NewReader(raw))
	for {
		token, err := d.Token()
		if err != nil {
			return out
		}
		if text, ok := token.(string); ok {
			out = append(out, text)
		}
	}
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
