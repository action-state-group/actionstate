package deal

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"encoding/base64"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

// `deal check --paper FILE --about-to pay|agree|ship` takes a paper the other
// side sent as it is (actionstate#4515): it keeps the file and says, field by
// field, "same as agreed", "differs" or "not compared". It never says a paper
// matches: a program cannot prove that from free text. "Same" is said only of
// a value it finds in the file itself, written plainly, with no second value
// of that kind there. What the agent read can only add a difference. The check
// before a payment still runs, and asks the person while the account or the
// amount is not "same".

const (
	paperFlag   = "paper"
	aboutToFlag = "about-to"
	readingFlag = "reading"

	paperNothing   = "nothing_found_that_differs"
	paperNoFigures = "states_no_account_or_amount"
	// paperArrived is sealed before a paper is read: if the reading ends the
	// program, the payment still asks.
	paperArrived      = "arrived_not_read"
	paperDiffers      = "differs"
	paperNotCompared  = "couldnt_compare"
	fieldSame         = "same_as_agreed"
	fieldNotCompared  = "not_compared"
	paperNotAllowed   = "not_allowed_yet"
	paperNotChecked   = "reading_fits_paper_not_checked"
	paperSource       = "paper"
	rulePaperDiffers  = "paper_differs"
	maxPaperOctets    = 4 << 20
	maxPaperAccounts  = 50
	paperAccountField = "conditions." + bankAccountCondition
)

// differingPapers are the names of the papers a check asks about.
func differingPapers(r dealCheckResult) []string {
	var names []string
	for _, d := range r.Differences {
		if d.Rule == rulePaperDiffers {
			names = append(names, d.Seen...)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// wholeDigits are the digits of an amount before its point.
var wholeDigits = regexp.MustCompile(`(^|[^0-9.])([0-9]+)([0-9]{3})($|[^0-9])`)

// grouped sets an amount's thousands apart, as a card writes them.
func grouped(amounts string) string {
	for wholeDigits.MatchString(amounts) {
		amounts = wholeDigits.ReplaceAllString(amounts, "${1}${2},${3}${4}")
	}
	return amounts
}

// foundDifference is a difference as a report says it of a filed paper: the
// figures where an amount of the paper is another, else the check's own words.
func foundDifference(field, why string, values paperField) string {
	if field == "amount" && values.Mail != "" {
		return "it states " + grouped(values.Mail) + " where you agreed " + grouped(values.Record)
	}
	if values.Read != "" && values.Mail == "" {
		// The values tell a wrong price from a wrong account.
		if values.Record == "" {
			return "what your agent read in it differs from what you agreed on the " + strings.ReplaceAll(field, "_", " ")
		}
		// Only an amount takes thousands commas: not an account, a date or
		// an order number.
		if field == "amount" {
			return "your agent read " + grouped(values.Read) + " in it where you agreed " + grouped(values.Record)
		}
		return "your agent read " + strings.ReplaceAll(field, "_", " ") + " " + values.Read + " in it where you agreed " + values.Record
	}
	return strings.Replace(why, "the paper itself names", "it names", 1)
}

// unreadPDF says a check asks about a paper whose PDF of that kind was not
// read.
func unreadPDF(r dealCheckResult, kind string) bool {
	return slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Rule == rulePaperDiffers && d.PDF == kind })
}

// canonicalJSON is raw with its members in one order; nothing stays nothing.
func canonicalJSON(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// dealPaper is one reading of a paper and its answer, kept on the evidence
// step that records it. The paper's octets stay on this device.
type dealPaper struct {
	Digest string `json:"digest"`
	// Name is the file's name, by which the card names the paper.
	Name    string          `json:"name"`
	AboutTo string          `json:"about_to"`
	Reading json.RawMessage `json:"reading,omitempty"`
	Answer  string          `json:"answer"`
	// Open are the fields the next payment asks the person about.
	Open []string `json:"open,omitempty"`
	// Says are the amounts the paper writes that are not the agreed one: the
	// card names them.
	Says string `json:"says,omitempty"`
	// Agreed is what was agreed where the paper says Says.
	Agreed string `json:"agreed,omitempty"`
	// Same are the fields compared and the same; Left says a field, or a part
	// of the paper, was not compared.
	Same []string `json:"same,omitempty"`
	Left bool     `json:"left,omitempty"`
	// Found are the differences in the words of the check that found each.
	Found []string `json:"found,omitempty"`
	// PDF says a PDF was not read: "file" for the paper itself, "mail" for
	// one a mail carries, whose own text was compared.
	PDF string `json:"pdf,omitempty"`
	// ReadAs is the agent's reading of a noted mail.
	ReadAs *noteReading `json:"read_as,omitempty"`
	Bytes  []byte       `json:"bytes,omitempty"`
	// Sender is the verified address of a mail with a line not sure of.
	Sender string `json:"sender,omitempty"`
	// Whole are the sentences of the line that are shown as written, no
	// account masked in them: a yes to one carries to a later mail.
	Whole []string `json:"whole,omitempty"`
	// step is the sealed step that holds an open record.
	step string
}

type paperAnswer struct {
	DealID string `json:"deal_id"`
	Paper  string `json:"paper"`
	Answer string `json:"answer"`
	// Line is the overall line: the counts, after what was not compared of the
	// account and the amount.
	Line string `json:"line"`
	// Reading is what the agent read, never a fact of the paper.
	Reading json.RawMessage `json:"reading,omitempty"`
	Why     []string        `json:"why"`
	// pdf is the record's PDF.
	pdf string
	// found is the record's Found.
	found          []string
	Fields         []paperField `json:"fields"`
	Next           []string     `json:"next"`
	FollowsDiffers bool         `json:"follows_differs,omitempty"`
	// amountUnsure is that the paper states an amount that could not be told
	// apart from the agreed total: the mail is asked about.
	amountUnsure bool
	// unread is that a mail was filed without the reading it waits for, the
	// first time: the filing is refused, and the next one is answered.
	unread   bool
	Recorded bool   `json:"recorded"`
	ReadBy   string `json:"change_to_terms,omitempty"`
}

// paperField is one field's result. A difference shows the record's value and
// the one the mail states, or the one the agent read, an account by its last
// four only.
type paperField struct {
	Field  string `json:"field"`
	Result string `json:"result"`
	Record string `json:"record,omitempty"`
	Mail   string `json:"mail,omitempty"`
	Read   string `json:"read,omitempty"`
}

// paperText is the paper as code reads it. text is empty for one it cannot
// read; from and replyTo are a mail's own headers.
type paperText struct {
	text          string
	readable      bool
	from, replyTo []string
	// senderUnread says a mail whose sender could not be read.
	senderUnread bool
	// partsDiffer says a mail's HTML part states other figures or accounts
	// than its plain part.
	partsDiffer bool
	// shownMore says the HTML part, the one a person is shown, states a
	// figure the plain part does not.
	shownMore bool
	// attached counts the attached files that are not text, so were not read.
	attached int
	// pdf says the paper is a PDF or carries one: its words are not read.
	pdf bool
	// pictures are the mail's pictures that are in it, unloaded those that are
	// elsewhere, both also counted in attached; words are the words of its
	// visible text.
	pictures, unloaded, words int
	// files counts the attached texts that were read.
	files int
}

func runDealPaper(c *cobra.Command) error {
	path, _ := c.Flags().GetString(paperFlag)
	aboutTo, _ := c.Flags().GetString(aboutToFlag)
	if !slices.Contains([]string{"pay", "agree", "ship"}, aboutTo) {
		return cli.InputError("--about-to is pay, agree or ship: what you are about to do")
	}
	raw, err := cli.ReadInput(path)
	if err != nil {
		return err
	}
	if len(raw) > maxPaperOctets {
		return cli.InputError(fmt.Sprintf("the paper is larger than %d bytes", maxPaperOctets))
	}
	var reading []byte
	var paper askPaper
	if file, _ := c.Flags().GetString(readingFlag); file != "" {
		if reading, err = cli.ReadInput(file); err != nil {
			return err
		}
		if paper, err = readAskPaper(reading); err != nil {
			return err
		}
		if reading, err = canonicalJSON(reading); err != nil {
			return err
		}
	}
	if chosen, _ := c.Flags().GetString("deal"); chosen == "" {
		id, err := paperDeal(c, paper)
		if err != nil {
			return err
		}
		if err := c.Flags().Set("deal", id); err != nil {
			return err
		}
	}
	return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
		if !s.v1 {
			return cli.InputError("--paper is for an x-deal-v1 deal; deal " + dealID + " is not one")
		}
		answer, _, err := s.recordPaper(ctx, c, dealID, events, aboutTo, filepath.Base(path), raw, reading, paper, nil, nil)
		if err != nil {
			return err
		}
		return json.NewEncoder(c.OutOrStdout()).Encode(answer)
	})
}

// recordPaper seals a paper as arrived, reads it, seals what it says and
// returns the answer, with the deal's events as they are after it. It is the
// one path for `deal check --paper` and a mail noted with `deal note --email`.
func (s *dealSession) recordPaper(ctx context.Context, c *cobra.Command, dealID string, events []sealedEvent, aboutTo, name string, raw, reading []byte, paper askPaper,
	noted *dealEvidence, readAs *noteReading) (paperAnswer, []sealedEvent, error) {
	none := paperAnswer{}
	reading = maskReading(reading)
	sum := sha256.Sum256(raw)
	answer := paperAnswer{DealID: dealID, Paper: "sha256:" + hex.EncodeToString(sum[:]), Reading: reading, Why: []string{}}
	// Written down before it is read, unless this paper was already read
	// for this step.
	if !slices.ContainsFunc(events, func(se sealedEvent) bool {
		e := se.Event.Evidence
		return e != nil && e.Paper != nil && e.Paper.Digest == answer.Paper && e.Paper.AboutTo == aboutTo && e.Paper.Answer != paperArrived
	}) {
		arrived := &dealPaper{Digest: answer.Paper, Name: name, AboutTo: aboutTo, Answer: paperArrived, Open: []string{"bank_account", "amount"}, Bytes: raw}
		if len(raw) > maxPaperOctets {
			arrived.Bytes = nil
		}
		if slices.ContainsFunc(events, func(se sealedEvent) bool {
			return se.Event.Evidence != nil && se.Event.Evidence.Paper != nil && se.Event.Evidence.Paper.Digest == answer.Paper
		}) {
			arrived.Bytes = nil // the deal holds them
		}
		note := &dealEvidence{About: "paper " + answer.Paper, Source: paperSource, Detail: paperArrived, Paper: arrived}
		se, err := s.seal(ctx, dealID, events, dealEvent{Kind: "evidence", Evidence: note})
		if err != nil {
			return none, nil, err
		}
		events = append(slices.Clip(events), se)
	}
	// A paper too large to read stays as it arrived: asked about.
	if len(raw) > maxPaperOctets {
		answer.Answer, answer.Fields, answer.Recorded = paperNotChecked, []paperField{}, true
		answer.Why = append(answer.Why, "the paper is too large to be read")
		return answer, events, nil
	}
	open, err := s.comparePaper(ctx, c, events, aboutTo, raw, paper, &answer)
	if err != nil {
		return none, nil, err
	}
	for _, se := range events {
		e := se.Event.Evidence
		answer.FollowsDiffers = answer.FollowsDiffers || se.Event.Kind == "evidence" && e != nil && e.Paper != nil && e.Paper.Digest == answer.Paper && e.Paper.Answer == paperDiffers
	}
	sender, whole := "", []string(nil)
	if noted != nil {
		text := readPaperText(name, raw)
		askedBefore := false
		// The reading recorded for these same bytes counts.
		given := readAs
		for _, se := range events {
			e := se.Event.Evidence
			if e == nil || e.Paper == nil || e.Paper.Digest != answer.Paper || !paperSealedAs(e) {
				continue
			}
			askedBefore = askedBefore || e.Paper.Answer == paperAwaitingReading
			if given == nil && e.Paper.ReadAs != nil {
				recorded := *e.Paper.ReadAs
				readAs = &recorded
			}
		}
		if given == nil && readAs != nil {
			answer.Why = append(answer.Why, "this mail was already read: the reading recorded for it counts, and none is asked for")
		}
		if text.pictures+text.unloaded > 0 {
			answer.Why = append(answer.Why, pictureLine(text))
		}
		if readAs != nil {
			answer.ReadBy = paperByAssistant
		}
		holds := confirmationHolds(events, *noted, text, answer)
		excused := ""
		if readAs != nil && readAs.Terms == termsNotSure {
			kept := *readAs
			// A reading recorded for these bytes holds the line as it was shown.
			quoted := quotedSentences(text.text, kept.Line, given == nil)
			// A blank line between two sentences keeps them apart when the
			// recorded line is read again.
			shown := make([]string, len(quoted))
			for i, q := range quoted {
				shown[i] = maskAccounts(q)
			}
			kept.Line = strings.Join(shown, "\n\n")
			for _, q := range quoted {
				if maskAccounts(q) == q {
					whole = append(whole, q)
				}
			}
			readAs = &kept
			switch {
			case len(quoted) == 0:
				answer.Why = append(answer.Why, "the line that was not sure could not be read in the mail's words")
			default:
				from := ""
				if m := noted.Email; m != nil && m.KeySource == "dns" && len(text.from) == 1 && signedByShop(m.DKIM, dealShop(events)) {
					from = strings.ToLower(text.from[0])
				}
				sender = from
				if holds && readAs.unsureOnly() {
					var err error
					if excused, err = s.excusedBy(ctx, c, dealID, from, quoted); err != nil {
						return none, nil, err
					}
				}
			}
		}
		switch {
		case holds && readAs == nil:
			// Asked about until it is read.
			answer.Answer, answer.Next = paperAwaitingReading, readingNext
			answer.unread = !askedBefore
			if askedBefore {
				answer.Next = askNext
			}
		case excused != "":
			answer.Why = append(answer.Why, "the line that was not sure needs no answer: "+excused)
			open = nil
			answer.Answer, answer.Next = paperConfirmed, confirmedNext
		case holds && readAs.quiet():
			open = nil
			answer.Answer, answer.Next = paperConfirmed, confirmedNext
		}
		// What did not pass is asked about, whatever the paper states.
		if len(open) == 0 && answer.Answer != paperConfirmed {
			open = []string{"bank_account", "amount"}
			// A difference found stays one.
			if answer.Answer != paperAwaitingReading && answer.Answer != paperDiffers {
				answer.Answer, answer.Next = paperNotCompared, askNext
			}
		}
	}
	says, agreed, left := "", "", answer.pdf != ""
	var matched []string
	for _, f := range answer.Fields {
		left = left || f.Result == fieldNotCompared
		// The sender is who filed it, not something written in it.
		if f.Result == fieldSame && f.Field != "sender" && f.Field != "order_number" {
			matched = append(matched, strings.ReplaceAll(strings.TrimPrefix(f.Field, "bank_"), "_", " "))
		}
		if f.Field == "amount" && f.Result != fieldSame {
			if f.Mail != "" {
				says, agreed = grouped(f.Mail), grouped(f.Record)
			}
		}
	}
	record := &dealPaper{Found: answer.found, Says: says, Agreed: agreed, Same: matched, Left: left, PDF: answer.pdf, Digest: answer.Paper, Name: name, AboutTo: aboutTo, Reading: reading, Answer: answer.Answer, Open: open, ReadAs: readAs, Sender: sender, Whole: whole}
	kept, known := false, false
	for _, se := range events {
		e := se.Event.Evidence
		if se.Event.Kind != "evidence" || e == nil || e.Paper == nil || e.Paper.Digest != answer.Paper {
			continue
		}
		kept = true
		stored, err := canonicalJSON(e.Paper.Reading)
		if err != nil {
			return none, nil, err
		}
		if e.Paper.AboutTo != aboutTo || e.Paper.Answer == paperArrived {
			continue
		}
		// The latest record of this paper for this step is the one repeated.
		known = e.Paper.Answer == record.Answer && slices.Equal(e.Paper.Open, record.Open) && bytes.Equal(stored, record.Reading) && (e.Paper.ReadAs == nil) == (record.ReadAs == nil) &&
			(record.ReadAs == nil || *e.Paper.ReadAs == *record.ReadAs)
	}
	answer.FollowsDiffers = answer.FollowsDiffers && answer.Answer != paperDiffers
	if answer.FollowsDiffers {
		answer.Why = append(answer.Why, "an earlier reading of this paper differed")
	}
	// The paper goes in once; a new reading or answer is kept under it.
	if !known {
		// The sealed step commits to the paper, the reading and the answer.
		committed, err := json.Marshal(record)
		if err != nil {
			return none, nil, err
		}
		of := sha256.Sum256(committed)
		if !kept {
			record.Bytes = raw
		}
		note := &dealEvidence{About: "paper " + answer.Paper, Source: paperSource, Detail: paperDetail(answer) + " sha256:" + hex.EncodeToString(of[:]), Paper: record}
		se, err := s.seal(ctx, dealID, events, dealEvent{Kind: "evidence", Evidence: note})
		if err != nil {
			return none, nil, err
		}
		events = append(slices.Clip(events), se)
		answer.Recorded = true
	}
	return answer, events, nil
}

// maskReading is the agent's reading as it is kept and said, in one canonical
// form: an account it states, under its own name or inside any other value, by
// its last four only. The paper itself is kept as it arrived.
func maskReading(raw []byte) []byte {
	var values map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if len(raw) == 0 || d.Decode(&values) != nil {
		return raw
	}
	account := oneSpaced(fmt.Sprint(cmp.Or(values[bankAccountCondition], any(""))))
	out, err := json.Marshal(values)
	if err != nil {
		return nil
	}
	return maskValue(out, account, false)
}

// maskValue is one value of a reading with every account in it by its last
// four: every string under a member named for the account, however deeply, and
// the accounts written in any other one.
func maskValue(raw json.RawMessage, account string, named bool) json.RawMessage {
	var out any
	var members map[string]json.RawMessage
	var items []json.RawMessage
	var text string
	switch {
	case len(raw) == 0 || raw[0] == 'n' || raw[0] == 't' || raw[0] == 'f':
		return raw
	case raw[0] == '{' && json.Unmarshal(raw, &members) == nil:
		for name, v := range members {
			members[name] = maskValue(v, account, named || name == bankAccountCondition)
		}
		out = members
	case raw[0] == '[' && json.Unmarshal(raw, &items) == nil:
		for i, v := range items {
			items[i] = maskValue(v, account, named)
		}
		out = items
	case raw[0] == '"' && json.Unmarshal(raw, &text) == nil:
		if named {
			out = paperLastFour(text)
			break
		}
		if account != "" && strings.Contains(oneSpaced(text), account) {
			text = strings.ReplaceAll(oneSpaced(text), account, paperLastFour(account))
		}
		out = maskAccounts(text)
	case named:
		out = paperLastFour(string(raw))
	default:
		return raw
	}
	masked, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return masked
}

// oneSpaced is text with each run of spaces as one.
func oneSpaced(text string) string { return strings.Join(strings.Fields(text), " ") }

// maskAccounts shows each account written in text by its last four only.
func maskAccounts(text string) string {
	accounts, _ := paperAccounts(text)
	if len(accounts) == 0 {
		return text
	}
	text = oneSpaced(text)
	accounts, _ = paperAccounts(text)
	for _, a := range accounts {
		text = strings.ReplaceAll(text, a, paperLastFour(a))
	}
	return text
}

// paperSealedAs reports that a paper's record is the one its step committed
// to: what was read and answered is not changed beside the step that says it.
func paperSealedAs(e *dealEvidence) bool {
	p := *e.Paper
	if e.About != "paper "+p.Digest {
		return false
	}
	if sum := sha256.Sum256(p.Bytes); len(p.Bytes) > 0 && p.Digest != "sha256:"+hex.EncodeToString(sum[:]) {
		return false
	}
	if e.Detail == paperArrived {
		return p.Answer == paperArrived && slices.Contains(p.Open, "bank_account") && slices.Contains(p.Open, "amount")
	}
	at := strings.LastIndex(e.Detail, " sha256:")
	if at < 0 {
		return false
	}
	digest := e.Detail[at+len(" sha256:"):]
	p.Bytes, p.step = nil, ""
	if len(p.Reading) > 0 {
		canonical, err := canonicalJSON(p.Reading)
		if err != nil {
			return false
		}
		p.Reading = canonical
	}
	committed, err := json.Marshal(p)
	sum := sha256.Sum256(committed)
	return err == nil && digest == hex.EncodeToString(sum[:])
}

// askNext is what follows an answer the person is asked about.
var askNext = []string{"ask the person, showing what differs or was not compared", "stop"}

// paperDetail is what a paper's step says of the answer.
func paperDetail(a paperAnswer) string {
	if a.ReadBy != "" {
		return a.Answer + " (a change to the terms: " + a.ReadBy + ")"
	}
	return a.Answer
}

// paperDeal is the deal a paper is about when --deal names none: the one deal
// with the seller the reading names, or the one unfinished deal.
func paperDeal(c *cobra.Command, paper askPaper) (_ string, err error) {
	p, err := cli.Selected(c)
	if err != nil {
		return "", err
	}
	ctx := c.Context()
	s, err := openDealStoreRead(ctx, p)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	s.askOnly = true
	deals, unread, err := s.askDeals(ctx, p)
	if err != nil {
		return "", err
	}
	var named, unfinished []string
	for _, d := range deals {
		if paper.Seller != "" && slices.ContainsFunc(d.sellerNames(), func(n string) bool { return n != "" && askName(n) == askName(paper.Seller) }) {
			named = append(named, d.DealID)
		}
		if d.State != "closed" {
			unfinished = append(unfinished, d.DealID)
		}
	}
	if len(named) == 0 {
		named = unfinished
	}
	if len(named) != 1 || len(unread) > 0 {
		return "", cli.InputError("which deal the paper is about cannot be told: give --deal (" + strings.Join(named, ", ") + ")")
	}
	return named[0], nil
}

// comparePaper fills the answer and returns the fields that stay open for the
// person.
func (s *dealSession) comparePaper(ctx context.Context, c *cobra.Command, events []sealedEvent, aboutTo string, raw []byte, paper askPaper, a *paperAnswer) ([]string, error) {
	state, err := foldDeal(events)
	if err != nil {
		return nil, err
	}
	_, agreedAt, _, offer := s.offerAgreedTo(ctx, a.DealID)
	terms := state.agreed
	if offer != nil && offer.CounterTo != nil {
		terms = overlayTerms(terms, *offerDealTerms(offer))
	}
	// A price stated in the offer's rows only is the amount agreed.
	if offer != nil && terms.PriceMinor == nil {
		if owed, currency, mixed := buyerRows(offer); owed != nil && !mixed {
			terms.PriceMinor, terms.Quantity, terms.Currency = owed, 0, cli.FirstNonEmpty(terms.Currency, currency)
		}
	}
	name, _ := c.Flags().GetString(paperFlag)
	text := readPaperText(name, raw)
	result := map[string]string{}
	order := []string{"bank_account", "amount", "order_number", "quantity", "currency", "when", "sender"}
	shown := map[string]paperField{}
	differ := func(field, why string, values paperField) {
		result[field] = paperDiffers
		a.Why = append(a.Why, why)
		was := shown[field]
		was.Record = cli.FirstNonEmpty(was.Record, values.Record)
		was.Mail = cli.FirstNonEmpty(was.Mail, values.Mail)
		was.Read = cli.FirstNonEmpty(was.Read, values.Read)
		shown[field] = was
		a.found = append(a.found, foundDifference(field, why, values))
	}
	terms = withOfferRows(terms, offer)
	view := askDeal{askDealRef: askDealRef{DealID: a.DealID}, events: events, state: state, store: s}
	// What the agent read can only add a difference.
	if a.Reading != nil {
		values, err := s.askCompare(ctx, view, terms, paper)
		if err != nil {
			return nil, err
		}
		for _, v := range values {
			field := strings.TrimPrefix(v.Field, "conditions.")
			if v.Result == askDiffers {
				differ(field, "what you read differs from what was agreed on the "+strings.ReplaceAll(field, "_", " "), paperField{Record: v.Agreed, Read: v.Paper})
			}
		}
	}
	same := func(field string) {
		if result[field] == "" {
			result[field] = fieldSame
		}
	}
	if text.readable {
		senderCheck(state.who, text, differ, a)
		if text.senderUnread {
			a.Why = append(a.Why, "this is a mail and who sent it could not be read")
		}
	}
	if text.pdf {
		a.pdf = "file"
		why := "Not compared: I can't read a PDF, so nothing written in it was checked. Read it yourself before you pay."
		if text.readable {
			a.pdf, why = "mail", "The mail's text was compared, the PDF was not: I can't read a PDF, so nothing written in it was checked. Read it yourself before you pay."
		}
		a.Why = append(a.Why, why)
	}
	// A file not wholly read, or a mail whose two versions disagree, shows
	// nothing to be the same.
	// Digits of another script are numbers this program does not read.
	whole := text.readable && text.attached == 0 && !text.partsDiffer &&
		!strings.ContainsFunc(plainForm(text.text), func(r rune) bool { return r > unicode.MaxASCII && unicode.IsNumber(r) })
	if text.readable {
		accounts, others := paperAccounts(text.text)
		agreedOne, another := false, false
		for _, account := range accounts {
			values, err := s.askCompare(ctx, view, terms, askPaper{Account: account})
			if err != nil {
				return nil, err
			}
			for _, v := range values {
				switch {
				case v.Field != paperAccountField:
				case v.Result == askMatches:
					agreedOne = true
				case v.Result == askDiffers:
					differ("bank_account", "the paper itself names another account than the agreed one", paperField{Record: v.Agreed, Mail: v.Paper})
				case v.Result == askNotAgreed:
					another = true
				}
			}
		}
		if another {
			seen, on, err := s.accountPaidBefore(ctx, c, a.DealID, state, askPaper{Account: accounts[0]})
			if err != nil {
				return nil, err
			}
			switch seen {
			case askDiffers:
				differ("bank_account", "the account is not the one of an earlier deal with this seller", paperField{Record: "an earlier deal's account", Mail: paperLastFour(accounts[0])})
				// The report names the deal it was compared with, by its date.
				said := "the account it names is not the one in your earlier deal with this seller"
				if on != "" {
					said += " (" + paperTime(on) + ")"
				}
				a.found[len(a.found)-1] = said
			case askMatches:
				a.Why = append(a.Why, "no account was agreed here; it is the account of an earlier deal with this seller")
			case earlierUnread:
				a.Why = append(a.Why, "no account was agreed here, and not every earlier deal could be read")
			default:
				a.Why = append(a.Why, "no account was agreed here: it is seen for the first time")
			}
		}
		if whole && agreedOne && len(accounts) == 1 && !others {
			same("bank_account")
		}
		total, unit := agreedAmounts(terms, offer)
		order := terms.Conditions["order_number"]
		if order != "" && textHasToken(text.text, order) && whole {
			same("order_number")
		}
		if total != nil {
			read := paperAmounts(text.text, *total, unit, terms.Currency, order)
			switch {
			case len(read.wrongUnit) > 0 && read.unitSeen:
				// The agreed unit price and another one: which is the item's
				// cannot be told.
				a.amountUnsure = true
				a.Why = append(a.Why, "the paper states the agreed unit price and another one beside it")
			case len(read.wrongUnit) > 0:
				differ("amount", "the paper itself states another unit price, or another currency, than agreed", paperField{Record: formatMoney(*unit, terms.Currency), Mail: strings.Join(read.wrongUnit, ", ")})
			case len(read.wrongTotal) > 0 && !read.equal:
				differ("amount", "the paper itself states another total, or another currency, than agreed", paperField{Record: formatMoney(*total, terms.Currency), Mail: strings.Join(read.wrongTotal, ", ")})
			case len(read.unsure) > 0 && !read.equal:
				// Which amount it is cannot be told: never called different,
				// and never passed without asking.
				a.amountUnsure = true
				a.Why = append(a.Why, "the paper states an amount that is not the agreed total, and does not say clearly what it is an amount of")
			case read.equal && (len(read.wrongTotal) > 0 || read.over || read.unplaced):
				a.amountUnsure = true
				a.Why = append(a.Why, "the paper states the agreed total and another amount beside it")
			case whole && read.equal && len(read.unsure) == 0 && !read.loose:
				same("amount")
			}
			// A total that differs too is said beside the unit price that
			// decided the answer.
			if len(read.wrongUnit) > 0 && !read.unitSeen && len(read.wrongTotal) > 0 && !read.equal {
				a.found = append(a.found, foundDifference("amount", "", paperField{Record: formatMoney(*total, terms.Currency), Mail: strings.Join(read.wrongTotal, ", ")}))
			}
			// Every amount of the paper that is not the agreed one is named,
			// whichever of them decided the answer.
			if others := slices.Concat(read.wrongUnit, read.wrongTotal, read.unsure); len(others) > 0 {
				was := shown["amount"]
				was.Mail = strings.Join(others, ", ")
				var agreed []string
				if len(read.wrongUnit) > 0 && unit != nil {
					agreed = append(agreed, formatMoney(*unit, terms.Currency))
				}
				if len(read.wrongTotal)+len(read.unsure) > 0 || len(agreed) == 0 {
					agreed = append(agreed, formatMoney(*total, terms.Currency))
				}
				was.Record = strings.Join(agreed, " and ")
				shown["amount"] = was
			}
		}
	}
	// A field is asked about only where the paper states it, as far as
	// anyone can tell.
	stated := statedFields(aboutTo, text, paper, terms.Item)
	a.Fields = []paperField{}
	var open []string
	for _, field := range order {
		got := result[field]
		asked := field == "bank_account" || field == "amount"
		if asked && got != paperDiffers && !stated[field] {
			continue
		}
		if got == "" {
			if !asked && !(field == "order_number" && terms.Conditions["order_number"] != "") {
				continue
			}
			got = fieldNotCompared
			a.Why = append(a.Why, "the "+strings.ReplaceAll(field, "_", " ")+" was not compared")
		}
		value := shown[field]
		value.Field, value.Result = field, got
		a.Fields = append(a.Fields, value)
		if asked && got != fieldSame {
			open = append(open, field)
		}
	}
	differs := slices.ContainsFunc(a.Fields, func(f paperField) bool { return f.Result == paperDiffers })
	switch {
	case differs:
		a.Answer = paperDiffers
	case (aboutTo == "pay" || aboutTo == "ship") && agreedAt == "":
		a.Answer = paperNotAllowed
		a.Why = append(a.Why, "no agreement is recorded for this deal")
	case len(stated) == 0:
		a.Answer = paperNoFigures
	case !text.readable || text.attached > 0:
		a.Answer = paperNotChecked
		a.Why = append(a.Why, "the program could not read all of this paper")
	case len(open) > 0:
		a.Answer = paperNotCompared
	default:
		a.Answer = paperNothing
	}
	if aboutTo == "ship" {
		a.Why = append(a.Why, "the paper claims a payment; it does not show that money arrived")
	}
	a.Next = askNext
	if a.Answer == paperNothing || a.Answer == paperNoFigures {
		a.Next = []string{"run the check before the step, as always"}
	}
	a.Line = paperLine(a.Fields)
	if a.Answer == paperNoFigures {
		a.Line = "States no account or amount. " + a.Line
	}
	slices.Sort(open)
	return open, nil
}

// accountPaidBefore compares the reading's account with the accounts agreed in
// the other deals with this deal's seller: askDiffers, askMatches, or "".
func (s *dealSession) accountPaidBefore(ctx context.Context, c *cobra.Command, dealID string, state dealState, paper askPaper) (string, string, error) {
	p, err := cli.Selected(c)
	if err != nil {
		return "", "", err
	}
	deals, unread, err := s.askDeals(ctx, p)
	s.askOnly = false
	if err != nil {
		return "", "", err
	}
	names := askDeal{state: state}.sellerNames()
	result := ""
	for _, d := range deals {
		same := slices.ContainsFunc(d.sellerNames(), func(n string) bool {
			return n != "" && slices.ContainsFunc(names, func(m string) bool { return askName(m) == askName(n) })
		})
		if d.DealID == dealID || !same {
			continue
		}
		agreed, on := d.state.agreed, ""
		if v1, err := d.store.isV1Deal(ctx, d.DealID); err != nil {
			return "", "", err
		} else if v1 {
			_, at, _, offer := d.store.offerAgreedTo(ctx, d.DealID)
			d.store.askOnly = false
			if at == "" {
				continue
			}
			on = at
			if offer != nil && offer.CounterTo != nil {
				agreed = overlayTerms(agreed, *offerDealTerms(offer))
			}
		}
		if agreed.Conditions[bankAccountCondition] == "" {
			continue
		}
		values, err := d.store.askCompare(ctx, d, agreed, askPaper{Account: paper.Account})
		d.store.askOnly = false
		if err != nil {
			return "", "", err
		}
		for _, v := range values {
			switch {
			case v.Field == paperAccountField && v.Result == askDiffers:
				return askDiffers, on, nil
			case v.Field == paperAccountField && v.Result == askMatches:
				result = askMatches
			case v.Field == paperAccountField && v.Result == askNotCompared:
				unread = append(unread, d.DealID)
			}
		}
	}
	if result == "" && len(unread) > 0 {
		result = earlierUnread
	}
	return result, "", nil
}

// earlierUnread is that no earlier account was found, with records unread.
const earlierUnread = "unread"

// senderCheck compares a mail's From and Reply-To, as the program reads them,
// with the address the deal knows the seller by.
func senderCheck(who dealWho, text paperText, differ func(string, string, paperField), a *paperAnswer) {
	if len(text.from) == 0 {
		return
	}
	domain := func(address string) string {
		_, d, _ := strings.Cut(strings.ToLower(address), "@")
		return d
	}
	known := askName(who.Domain)
	for _, from := range text.from {
		switch {
		case who.Email != "" && !strings.EqualFold(who.Email, from):
			differ("sender", "the mail is from "+from+", not the seller's known address", paperField{Record: who.Email, Mail: from})
		case who.Email == "" && known != "" && domain(from) != known && !strings.HasSuffix(domain(from), "."+known):
			differ("sender", "the mail is from "+from+", not the seller's domain "+known, paperField{Record: known, Mail: from})
		case who.Email == "" && known == "":
			a.Why = append(a.Why, "no address is known for this seller: the sender was compared with nothing")
		}
	}
	for _, reply := range text.replyTo {
		if domain(reply) != domain(text.from[0]) {
			differ("sender", "a reply would go to "+reply+", another domain than the sender's", paperField{Record: text.from[0], Mail: reply})
		}
	}
}

// mailHeader finds a From line in the header block a mail starts with.
var mailHeader = regexp.MustCompile(`(?i)\A(?:[!-9;-~]+:[^\n]*\n(?:[ \t][^\n]*\n)*)*(?:from|reply-to|subject|return-path|received|message-id)[ \t]*:`)

// pdfSigned says the bytes are a PDF's.
func pdfSigned(raw []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(raw, " \t\r\n\ufeff"), []byte("%PDF"))
}

// readPaperText reads a mail or a text file. Anything else (a PDF, a picture)
// is not readable here.
func readPaperText(name string, raw []byte) paperText {
	start := bytes.ToLower(bytes.TrimLeft(raw, " \t\r\n\ufeff"))
	// Markup and picture files draw what they say: not read as text.
	ext := strings.ToLower(filepath.Ext(name))
	if pdfSigned(raw) {
		return paperText{pdf: true}
	}
	if bytes.HasPrefix(start, []byte("<")) && !mailHeader.Match(raw) ||
		slices.Contains([]string{".pdf", ".svg", ".xml", ".html", ".htm"}, ext) ||
		!utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return paperText{}
	}
	isMail := strings.EqualFold(filepath.Ext(name), ".eml") || mailHeader.Match(raw)
	if !isMail {
		return paperText{text: string(raw), readable: true}
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return paperText{text: string(raw), readable: true, senderUnread: true}
	}
	out := paperText{}
	addresses := func(header string) []string {
		var found []string
		for _, value := range msg.Header[header] {
			list, err := mail.ParseAddressList(value)
			if err != nil {
				out.senderUnread = true
			}
			for _, a := range list {
				found = append(found, a.Address)
			}
		}
		return found
	}
	out.from, out.replyTo = addresses("From"), addresses("Reply-To")
	out.senderUnread = out.senderUnread || len(out.from) == 0
	var parts mailText
	if !parts.read(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), "", msg.Body, 0) {
		return out
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		subject = msg.Header.Get("Subject")
	}
	body, htmlText := strings.Join(parts.plain, "\n"), strings.Join(parts.marked, "\n")
	if body != "" && htmlText != "" {
		plain, shown := figures(body), figures(htmlText)
		out.partsDiffer = !slices.Equal(plain, shown)
		stated := moneyStated(body)
		out.shownMore = slices.ContainsFunc(moneyStated(htmlText), func(a string) bool { return !slices.Contains(stated, a) })
	}
	// Every version and every attached text is searched: one call.
	out.text = strings.Join(append([]string{subject, body, htmlText}, parts.files...), "\n\n")
	out.readable = body != "" || htmlText != ""
	out.pdf = parts.pdf
	out.pictures = parts.inside + parts.images
	out.unloaded = parts.away
	for id := range parts.named {
		attached, carried := parts.ids[id]
		switch {
		case !carried:
			out.unloaded++
		case attached: // shown in the text, though sent as a file
			out.pictures++
		}
	}
	out.attached = parts.unread + out.pictures + out.unloaded
	out.words = wordCount([]byte(body))
	out.files = len(parts.files)
	if parts.shown { // what a person is shown
		out.words = parts.words
	}
	return out
}

// mailText is a mail's text: its plain and HTML parts, its attached text
// files, and how many attached files are something else.
type mailText struct {
	plain, marked, files []string
	unread               int
	// pdf says one of those is a PDF.
	pdf bool
	// inside counts the pictures written into the markup, away those from
	// elsewhere, images the inline picture parts, words the words the markup
	// shows. named holds the parts the markup takes pictures from, each once,
	// and ids the picture parts that are in the mail, true for one sent as a
	// file.
	inside, away, images, words int
	named, ids                  map[string]bool
	// shown says the mail has an HTML part a person is shown.
	shown bool
}

func (t *mailText) read(contentType, encoding, disposition string, body io.Reader, depth int) bool {
	media, params, err := mime.ParseMediaType(cli.FirstNonEmpty(contentType, "text/plain"))
	if err != nil || depth > 5 {
		return false
	}
	if strings.HasPrefix(media, "multipart/") {
		r := multipart.NewReader(body, params["boundary"])
		for {
			part, err := r.NextRawPart()
			if err == io.EOF { // only the closing boundary: a wrapped one is a part cut off
				return true
			}
			if err == nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(part.Header.Get("Content-Type"))), "image/") {
				if id := strings.Trim(strings.ToLower(strings.TrimSpace(part.Header.Get("Content-ID"))), "<>"); id != "" {
					if t.ids == nil {
						t.ids = map[string]bool{}
					}
					disposed := strings.ToLower(strings.TrimSpace(part.Header.Get("Content-Disposition")))
					t.ids["cid:"+id] = strings.HasPrefix(disposed, "attachment")
				}
			}
			if err != nil || !t.read(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part.Header.Get("Content-Disposition"), part, depth+1) {
				return false
			}
		}
	}
	attached := strings.HasPrefix(strings.ToLower(strings.TrimSpace(disposition)), "attachment")
	isPDF := media == "application/pdf" || media == "application/octet-stream"
	if strings.HasPrefix(media, "image/") && !attached {
		t.images++
		return true
	}
	if media != "text/plain" && media != "text/html" && !isPDF {
		// A picture or a file may say what the text does not; a signature
		// says nothing of the order.
		if !strings.HasSuffix(media, "signature") {
			t.unread++
		}
		return true
	}
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	case "", "7bit", "8bit", "binary":
	default:
		t.unread++
	}
	octets, err := io.ReadAll(body)
	if err != nil {
		return false
	}
	// A PDF is known by its first bytes too: a part with no type, or a wrong
	// one, is not read as text.
	signed := pdfSigned(octets)
	if isPDF || signed {
		t.pdf = t.pdf || signed || media == "application/pdf"
		t.unread++
		return true
	}
	if media == "text/plain" {
		if attached {
			t.files = append(t.files, string(octets))
		} else {
			t.plain = append(t.plain, string(octets))
		}
		return true
	}
	var b strings.Builder
	z := html.NewTokenizer(bytes.NewReader(octets))
	// raw is inside an element whose text is not shown; veil names an element
	// styled away, depth deep.
	raw, veil, depth := "", "", 0
	t.shown = t.shown || !attached
	for {
		switch z.Next() {
		case html.ErrorToken:
			if attached {
				t.files = append(t.files, b.String())
			} else {
				t.marked = append(t.marked, b.String())
			}
			return true
		case html.TextToken:
			text := z.Text()
			b.Write(text)
			b.WriteByte(' ')
			switch {
			case raw == "style":
				if lower := bytes.ToLower(text); bytes.Contains(lower, []byte("url(")) || bytes.Contains(lower, []byte("@import")) {
					t.away++
				}
			case raw == "" && veil == "" && !attached:
				t.words += wordCount(text)
			}
		case html.EndTagToken:
			raw = ""
			if name, _ := z.TagName(); string(name) == veil {
				if depth--; depth == 0 {
					veil = ""
				}
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			attr := map[string]string{}
			for _, a := range token.Attr {
				attr[a.Key] = strings.ToLower(strings.TrimSpace(a.Val))
			}
			name := token.Data
			switch name {
			case "svg":
				t.inside++
			case "object", "embed", "iframe", "video":
				t.unread++
			case "style", "script", "title":
				raw = name
			case "link":
				if strings.Contains(attr["rel"], "stylesheet") {
					t.away++
				}
			}
			if token.Type == html.StartTagToken && !voidElements[name] {
				switch {
				case veil == "" && veiled.MatchString(strings.Join(strings.Fields(attr["style"]), "")):
					veil, depth = name, 1
				case name == veil:
					depth++
				}
			}
			if _, ok := attr["background"]; ok {
				t.away++
			}
			if strings.Contains(attr["style"], "url(") {
				t.away++
			}
			if name == "img" || name == "input" && attr["type"] == "image" {
				switch source := attr["src"]; {
				case strings.HasPrefix(source, "data:"):
					t.inside++
				case strings.HasPrefix(source, "cid:"):
					if t.named == nil {
						t.named = map[string]bool{}
					}
					// The reference is a URL: its escapes are the name's characters.
					if plain, err := url.PathUnescape(source); err == nil {
						source = strings.ToLower(plain)
					}
					t.named[source] = true
				default:
					t.away++
				}
			}
		}
	}
}

var (
	// veiled is an inline style that shows nothing.
	veiled       = regexp.MustCompile(`display:none|visibility:hidden|(?:opacity|max-height):0(?:px|em|pt|%)?(?:;|!|$)`)
	voidElements = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}
	// statedAmount is a figure written as money: after a currency sign, or
	// with two decimals; markBefore and markAfter add one beside a code.
	statedAmount = regexp.MustCompile(`\p{Sc}\s*\d(?:[\d.,]*\d)?|\d(?:[\d.,]*\d)?[.,]\d{2}\b`)
)

// moneyStated is the money figures a text states.
func moneyStated(text string) []string {
	form := plainForm(text)
	out := statedAmount.FindAllString(form, -1)
	// Three capitals are a currency only where they name one.
	for group, written := range []*regexp.Regexp{markBefore, markAfter} {
		for _, m := range written.FindAllStringSubmatch(form, -1) {
			mark := m[1]
			if group == 1 {
				mark = m[len(m)-1]
			}
			if _, known := askMark(mark, ""); known || utf8.RuneCountInString(mark) == 1 {
				out = append(out, m[0])
			}
		}
	}
	for i, a := range out {
		out[i] = strings.Join(strings.Fields(a), "")
	}
	return out
}

// wordCount counts the runs of text that hold a letter or a digit.
func wordCount(text []byte) (n int) {
	for _, f := range bytes.Fields(text) {
		if bytes.ContainsFunc(f, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			n++
		}
	}
	return n
}

// The plain formats a value is read in. Anything else is not compared.
var (
	// paperIBAN and paperNumber are an account: an IBAN, or digits after a
	// word that says account.
	paperIBAN   = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,3})?\b`)
	paperNumber = regexp.MustCompile(`(?i)(?:account|acct|a/c|iban)(?: number| no\.?)?[ :#|]{0,3}(\d(?:[ -]?\d){5,23})\b`)
	// paperDate is a date, which is no amount and no account.
	paperDate = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	// anyDigits is every run of digits, however it is broken up.
	anyDigits = regexp.MustCompile(`\d(?:[\d.,' -]*\d)?`)
)

// lookAlikes are letters of other scripts drawn like a Latin one.
var lookAlikes = strings.NewReplacer("А", "A", "В", "B", "Е", "E", "К", "K", "М", "M", "Н", "H", "О", "O", "Р", "P", "С", "C", "Т", "T", "Х", "X",
	"а", "a", "е", "e", "о", "o", "р", "p", "с", "c", "х", "x", "Α", "A", "Β", "B", "Ε", "E", "Ζ", "Z", "Η", "H", "Ι", "I", "Κ", "K", "Μ", "M", "Ν", "N", "Ο", "O", "Ρ", "P", "Τ", "T", "Χ", "X")

// plainForm writes look-alike letters as Latin ones and any run of blank space
// within a line as one space.
func plainForm(s string) string {
	return blankSpaces.ReplaceAllString(lookAlikes.Replace(norm.NFKC.String(s)), " ")
}

// searchForm is the letters and digits alone, upper case.
func searchForm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, plainForm(s))
}

// figures are the text's numbers in the order it states them.
func figures(s string) []string {
	var out []string
	for _, f := range anyDigits.FindAllString(plainForm(s), -1) {
		if digits := searchForm(f); digits != "" {
			out = append(out, digits)
		}
	}
	return out
}

// textHasToken finds value as a whole word or number.
func textHasToken(text, value string) bool {
	return regexp.MustCompile(`(?i)(?:^|[^0-9A-Za-z])` + regexp.QuoteMeta(plainForm(value)) + `(?:$|[^0-9A-Za-z])`).MatchString(plainForm(text))
}

// paperLastFour is an account as a card shows one.
func paperLastFour(account string) string {
	form := searchForm(account)
	return "ending " + form[max(0, len(form)-4):]
}

// A paper is said to state no account or amount only where that can be told:
// every word of it is one of a short list for thanking and delivering, or a
// word of the agreed item's name, and no number stands in it but a date. A
// word not listed, in any language, is asked about.
var (
	quietWords = wordSet(`a afternoon all an and are arrive arrived arrives arriving at
		be been best carefully cheers day days dear delighted delivered delivery
		dispatched enjoy enjoyed evening for friday from has have hello helping hi
		hope in is it its kind kindly left monday morning much of on order our
		package packed parcel pleasure regards saturday see sent shipment shipped
		shop sincerely soon sunday team thank thanks the thursday to today tomorrow
		tuesday very warmly was way we wednesday week weekend will wishes with you your`)
	wordRun = regexp.MustCompile(`[a-z]+`)
)

func wordSet(list string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(list) {
		set[w] = true
	}
	return set
}

// onlyQuietWords reports that text holds words, each of them listed or in
// item, and nothing else but spaces and the marks between words.
func onlyQuietWords(text, item string) bool {
	text = withoutDates(text)
	if strings.ContainsFunc(text, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && !strings.ContainsRune(" \t\r\n.,!?;:'\"()-\u00a0\u2018\u2019\u201c\u201d\u2013\u2014\u2026", r)
	}) {
		return false
	}
	named := wordSet(strings.ToLower(item))
	words := wordRun.FindAllString(strings.ToLower(text), -1)
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !quietWords[w] && !named[w] })
}

// withoutDates is text with each real date taken out.
func withoutDates(text string) string {
	return paperDate.ReplaceAllStringFunc(text, func(d string) string {
		if t, err := time.Parse(time.DateOnly, d); err != nil || t.Year() < 1900 || t.Year() > 2099 {
			return d
		}
		return " "
	})
}

// statedFields are the fields, of the account and the amount, a paper holds or
// may hold.
func statedFields(aboutTo string, text paperText, paper askPaper, item string) map[string]bool {
	stated := map[string]bool{}
	both := func() map[string]bool { return map[string]bool{"bank_account": true, "amount": true} }
	// The paper a payment is made against, one with a file nobody read, and
	// one the search below cannot be run on: a scan, a picture, a PDF.
	if aboutTo == "pay" || text.attached > 0 || !text.readable || len(paper.other) > 0 {
		return both()
	}
	if paper.Account != "" {
		stated["bank_account"] = true
	}
	if paper.Amount != nil || paper.amountText != "" || paper.Currency != "" {
		stated["amount"] = true
	}
	if !onlyQuietWords(text.text, item) {
		return both()
	}
	return stated
}

// paperLine is the overall line: it never says only that nothing differs.
func paperLine(fields []paperField) string {
	counts := map[string]int{}
	var unread []string
	for _, f := range fields {
		counts[f.Result]++
		if f.Result == fieldNotCompared && (f.Field == "bank_account" || f.Field == "amount") {
			unread = append(unread, strings.ReplaceAll(f.Field, "_", " "))
		}
	}
	line := fmt.Sprintf("%d same, %d differ, %d not compared", counts[fieldSame], counts[paperDiffers], counts[fieldNotCompared])
	if len(unread) > 0 {
		line = "Not compared: " + strings.Join(unread, " and ") + ". " + line
	}
	return line
}

// paperAccounts are the accounts the text writes plainly, each once, and
// whether it holds another long number that could be one.
func paperAccounts(text string) (accounts []string, others bool) {
	text = paperDate.ReplaceAllString(plainForm(text), " ")
	seen := map[string]bool{}
	var spans [][]int
	capped := false
	add := func(from, to int) {
		// Each account is searched for in the whole text afterwards: past the
		// cap a number only counts as another.
		if capped = capped || len(accounts) >= maxPaperAccounts; capped {
			return
		}
		if slices.ContainsFunc(spans, func(s []int) bool { return from < s[1] && s[0] < to }) {
			return
		}
		spans = append(spans, []int{from, to})
		if form := searchForm(text[from:to]); !seen[form] {
			seen[form] = true
			accounts = append(accounts, text[from:to])
		}
	}
	for _, at := range paperIBAN.FindAllStringIndex(text, -1) {
		add(at[0], at[1])
	}
	for _, at := range paperNumber.FindAllStringSubmatchIndex(text, -1) {
		add(at[2], at[3])
	}
	rest := []byte(text)
	for _, s := range spans {
		for i := s[0]; i < s[1]; i++ {
			rest[i] = ';'
		}
	}
	// An amount with its currency beside it is apart; every other number
	// counts, however it is broken up.
	for _, pattern := range []*regexp.Regexp{markBefore, markAfter} {
		for _, at := range pattern.FindAllStringSubmatchIndex(string(rest), -1) {
			mark := at[2:4]
			if pattern == markAfter {
				mark = at[4:6]
			}
			if _, known := askMark(string(rest[mark[0]:mark[1]]), ""); !known {
				continue
			}
			for i := at[0]; i < at[1]; i++ {
				rest[i] = ';'
			}
		}
	}
	for _, run := range anyDigits.FindAllString(string(rest), -1) {
		digits := 0
		for _, r := range run {
			if unicode.IsDigit(r) {
				digits++
			}
		}
		others = others || digits >= 6
	}
	return accounts, others || capped
}

// moneyFigure is a number as an amount is written, thousands apart or not.
const moneyFigure = `(\d{1,3}(?:[.,']\d{3})+(?:[.,]\d{2,3})?|\d+(?:[.,]\d{2,3})?)\b`

var (
	// Each side of a figure is read on its own: a word before it that is no
	// currency never hides the currency after it.
	markBefore  = regexp.MustCompile(`([$€£¥]|\b[A-Z]{3}\b) ?` + moneyFigure)
	markAfter   = regexp.MustCompile(moneyFigure + ` ?([$€£¥]|[A-Z]{3}\b)`)
	blankSpaces = regexp.MustCompile(`[^\S\n]+`)
)

// agreedAmounts are the order's total and, where the two can differ, its unit
// price. The total is what the offer states in its rows; only an offer with no
// such rows has its price times its quantity for one.
func agreedAmounts(terms dealTerms, offer *xdealv1.ProposeBody) (total, unit *int64) {
	total = statedTotal(withOfferRows(terms, offer))
	if terms.PriceMinor != nil && total != nil && *terms.PriceMinor != *total {
		unit = terms.PriceMinor
	}
	return total, unit
}

// statedTotal is what the order comes to: what the offer's rows owe where that
// is more than the listed price times quantity, as with tax or shipping in it;
// the listed total otherwise, since rows may owe a part only.
func statedTotal(terms dealTerms) *int64 {
	total, _ := orderTotal(terms.PriceMinor, terms.Quantity)
	if terms.owed != nil && (total == nil || *terms.owed > *total) {
		return terms.owed
	}
	return total
}

// otherAgreedAmount reports that n is the listed total or what the rows owe,
// where neither is the stated total: which of them a paper means is not told.
func otherAgreedAmount(terms dealTerms, n int64) bool {
	listed, _ := orderTotal(terms.PriceMinor, terms.Quantity)
	return listed != nil && *listed == n || terms.owed != nil && *terms.owed == n ||
		terms.PriceMinor != nil && *terms.PriceMinor == n
}

// withOfferRows adds to the terms the total the offer states in its rows.
func withOfferRows(terms dealTerms, offer *xdealv1.ProposeBody) dealTerms {
	if offer != nil {
		if owed, currency, mixed := buyerRows(offer); owed != nil && !mixed {
			terms.owed, terms.Currency = owed, cli.FirstNonEmpty(terms.Currency, currency)
		}
	}
	return terms
}

var (
	// Words that say an amount is for one of the things ordered.
	unitBefore = regexp.MustCompile(`(?i)(\bunit price\b|\bprice per\b|\bper (unit|item|piece)\b|\beach\b|@)[^0-9]*$`)
	unitAfter  = regexp.MustCompile(`(?i)^[ \t]*(each\b|per (unit|item|piece)\b|apiece\b|/ ?(unit|item|piece)\b)`)
	// An "each" or "per unit" right after an amount is that amount's, not the
	// next one's.
	eachOfAmount = regexp.MustCompile(`(?i)((?:(?-i:[$€£¥]|\b[A-Z]{3})\s?[0-9][0-9.,]*|[0-9][0-9.,]*\s?(?-i:[$€£¥]|[A-Z]{3}\b))\s*)(?:each\b|apiece\b|per (?:unit|item|piece)\b|/ ?(?:unit|item|piece)\b)`)
	// Words that say an amount is what the order comes to.
	totalBefore = regexp.MustCompile(`(?i)\b(pay|remit|transfer|send|total|amount due|balance due|balance|amount paid|paid|charged|you pay|to pay)\b[^0-9]*$`)
	// A total named after the unit word: "each laptop, total: $40,000".
	totalNamed = regexp.MustCompile(`(?i)\btotal\b[^0-9]*$`)
	// A deposit, a balance, an instalment or a tax is a part of what is paid,
	// never the total it is compared with; "total including tax" is the total.
	partBefore = regexp.MustCompile(`(?i)\b(deposit|balance|instal?lment|down ?payment|tax|vat|gst)\b(\s+of\b)?[^a-z]*((due|charged|paid|total|amount|payable)\b[^a-z]*)*$`)
	partAfter  = regexp.MustCompile(`(?i)^[ \t]*(deposit|down ?payment|instal?lment|tax|vat|gst)\b`)
	withTax    = regexp.MustCompile(`(?i)\b(incl\w*|with|plus|after)\.?\s+(the\s+)?(tax|vat|gst)\b[^a-z]*$`)
	// A price per unit of shipping, tax or a fee is not the item's.
	componentBefore = regexp.MustCompile(`(?i)\b(shipping|delivery|handling|tax|vat|gst|discount|deposit|fees?|surcharges?|savings?)\b( (cost|charge|fee))?\s*\(?\s*(per (unit|item|piece)|each)\b[^0-9]*$`)
	// The same, with the unit words after the amount: "Shipping: $10 per unit".
	componentLabel = regexp.MustCompile(`(?i)\b(shipping|delivery|handling|tax|vat|gst|discount|deposit|fees?|surcharges?|savings?)\b( (cost|charge|fee))?\s*:?\s*$`)
	// "price before tax", "unit price plus shipping": still the item's price.
	qualified = regexp.MustCompile(`(?i)\b(before|excl\w*|incl\w*|with|without|plus|after|ex)\.? (the )?(shipping|delivery|handling|tax|vat|gst|discounts?)\b`)
	// A word on the next line may belong to the amount or may not: either
	// way the amount is not placed.
	wrappedAfter = regexp.MustCompile(`(?i)^[ \t]*\r?\n\s*(each\b|per (unit|item|piece)\b|apiece\b|/ ?(unit|item|piece)\b|(deposit|down ?payment|instal?lment)\b)`)
	partTotal    = regexp.MustCompile(`(?i)(sub[ -]?total|total (tax|vat|discount|shipping|savings?)|\b(fees?|charges?|surcharges?)\b)[^0-9]*$`)
)

// amountsRead is what the amounts a paper writes with a currency say: whether
// one is the agreed total, those called a total or a unit price that are
// another, those whose kind the words do not say, and whether the text holds
// another number, which could be an amount too.
type amountsRead struct {
	equal                         bool
	wrongTotal, wrongUnit, unsure []string
	loose                         bool
	// unitSeen says the agreed unit price stands in the text as one.
	unitSeen bool
	// unplaced says an amount that could be another price or a payment could
	// not be placed: it is asked about even beside the agreed total.
	unplaced bool
	// over says an amount larger than the total, which no part of it is,
	// stands in the text.
	over bool
}

func paperAmounts(text string, total int64, unit *int64, agreedCurrency, orderNumber string) (read amountsRead) {
	currency := strings.ToUpper(agreedCurrency)
	text = paperDate.ReplaceAllString(plainForm(text), " ")
	accounts, _ := paperAccounts(text)
	for _, v := range append(accounts, plainForm(orderNumber)) {
		if v != "" {
			// As a whole word only: a part of an amount is not it.
			word := regexp.MustCompile(`(^|[^0-9A-Za-z.,])` + regexp.QuoteMeta(v) + `($|[^0-9A-Za-z])`)
			text = word.ReplaceAllString(text, "${1};${2}")
		}
	}
	rest := []byte(text)
	for i, pattern := range []*regexp.Regexp{markBefore, markAfter} {
		for _, at := range pattern.FindAllStringSubmatchIndex(text, -1) {
			mark, figure := text[at[2]:at[3]], at[4:6]
			if i == 1 {
				mark, figure = text[at[4]:at[5]], at[2:4]
			}
			code, known := askMark(mark, currency)
			if !known || code == "" {
				continue
			}
			// A minus or a bracket before it makes it another amount: it is
			// left for loose.
			if before := strings.TrimRight(text[:at[0]], " "); strings.HasSuffix(before, "-") || strings.HasSuffix(before, "−") || strings.HasSuffix(before, "(") {
				continue
			}
			n, ok := figureMinor(text[figure[0]:figure[1]], currencyDecimals(code))
			same := code == currency && ok
			// The words on the amount's own line say what it is.
			before := text[strings.LastIndexByte(text[:at[0]], '\n')+1 : at[0]]
			if end := strings.LastIndex(before, ". "); end >= 0 {
				before = before[end+2:]
			}
			// The amount a unit word was taken from: if it then fits neither
			// the total nor the unit price, it is asked about.
			labelled := unitBefore.MatchString(before)
			before = eachOfAmount.ReplaceAllString(before, "${1};")
			if labelled && !unitBefore.MatchString(before) && !(same && (n == total || unit != nil && n == *unit)) {
				read.unplaced = true
			}
			// In the money form the record is shown in, where the figure was read.
			written := strings.TrimSpace(mark + " " + text[figure[0]:figure[1]])
			if ok {
				written = formatMoney(n, code)
			}
			if same && n > total && !partTotal.MatchString(before) {
				read.over = true
			}
			switch {
			case unitLabelled(before) || unitAfter.MatchString(text[at[1]:]):
				if (componentBefore.MatchString(before) || componentLabel.MatchString(before)) && !qualified.MatchString(before) {
					read.unplaced = true
					read.unsure = append(read.unsure, written)
				} else if unit != nil && same && n == *unit {
					read.unitSeen = true
				} else if unit != nil {
					read.wrongUnit = append(read.wrongUnit, written)
				} else if unit == nil && !(same && n == total) {
					read.unsure = append(read.unsure, written)
				}
			case wrappedAfter.MatchString(text[at[1]:]):
				read.unplaced = true
				read.unsure = append(read.unsure, written)
			case same && n == total:
				read.equal = true
			case (partBefore.MatchString(before) && !withTax.MatchString(before)) || partAfter.MatchString(text[at[1]:]):
				read.unplaced = read.unplaced || totalBefore.MatchString(before)
				read.unsure = append(read.unsure, written)
			case totalBefore.MatchString(before) && !partTotal.MatchString(before):
				read.wrongTotal = append(read.wrongTotal, written)
			case unit != nil && same && n == *unit:
			default:
				read.unsure = append(read.unsure, written)
			}
			for j := figure[0]; j < figure[1]; j++ {
				rest[j] = ';'
			}
		}
	}
	read.loose = anyDigits.Match(rest)
	return read
}

// unitLabelled says the words before an amount call it a unit price: a total
// named after the unit word takes it, one named before it does not.
func unitLabelled(before string) bool {
	if at := totalNamed.FindStringIndex(before); at != nil && !unitBefore.MatchString(before[at[0]:]) {
		return false
	}
	return unitBefore.MatchString(before)
}

// figureMinor reads a figure written either way (1.234,56 and 1,234.56) in the
// currency's smallest unit: two places are a fraction, three a thousand.
func figureMinor(f string, decimals int) (int64, bool) {
	f = strings.ReplaceAll(f, "'", "")
	whole, frac := f, ""
	if i := strings.LastIndexAny(f, ".,"); i >= 0 && (len(f)-i-1 != 3 || decimals == 3 && f[i] == '.' && strings.Count(f, ".") == 1) {
		whole, frac = f[:i], f[i+1:]
	}
	if len(frac) > decimals {
		return 0, false
	}
	whole = strings.NewReplacer(".", "", ",", "").Replace(whole)
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", decimals-len(frac)), 10, 64)
	return n, err == nil
}
