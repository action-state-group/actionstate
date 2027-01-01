package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal check --ask` answers how what a paper states compares with what was
// agreed (actionstate#4514). It seals, records and moves nothing, and it never says
// that a payment is allowed: the check before a payment still runs. A value is
// compared by the functions that check uses (evaluateDeal, orderTotal,
// fingerprintAccount), so the two cannot disagree.

const (
	askMatches     = "matches"
	askDiffers     = "differs"
	askNotAgreed   = "not_agreed"
	askNotCompared = "not_compared"
)

// askPaper is what the paper states.
type askPaper struct {
	Seller      string
	Amount      *int64
	amountText  string
	Currency    string
	Account     string
	OrderNumber string
	Date        string
	Quantity    int64
	// other are the members the record has no place for.
	other []string
}

type askValue struct {
	Field  string `json:"field"`
	Paper  string `json:"paper,omitempty"`
	Agreed string `json:"agreed,omitempty"`
	// Offered is the value of an offer not yet agreed, in Agreed's place.
	Offered string `json:"offered,omitempty"`
	Result  string `json:"result"`
}

type askDealRef struct {
	DealID string `json:"deal_id"`
	State  string `json:"state"`
	Seller string `json:"seller,omitempty"`
}

type askAnswer struct {
	Asked bool `json:"asked"`
	// SellerFits is "yes", "no", "other_deal" (the chosen deal is another
	// seller's) or "not_stated", or "unknown" (no record read is the seller's, and some
	// were not read).
	SellerFits string `json:"seller_fits"`
	DealID     string `json:"deal_id,omitempty"`
	DealState  string `json:"deal_state,omitempty"`
	// Agreed is false while the deal compared with is an offer only.
	Agreed bool `json:"agreed"`
	// Unread counts the records that could not be read.
	Unread   int          `json:"unread,omitempty"`
	AgreedOn string       `json:"agreed_on,omitempty"`
	Values   []askValue   `json:"values,omitempty"`
	Choose   []askDealRef `json:"choose,omitempty"`
	Next     string       `json:"next,omitempty"`
	// RecordChecked is false until the record itself is verified
	// (actionstate#4309).
	RecordChecked bool   `json:"record_checked"`
	Say           string `json:"say"`
}

type askDeal struct {
	askDealRef
	at     string
	events []sealedEvent
	state  dealState
	store  *dealSession
}

func (d askDeal) sellerNames() []string {
	var out []string
	for _, w := range []dealWho{d.state.who, d.state.legFirst, d.state.open.Who} {
		out = append(out, w.Name, w.Payee, w.Domain)
	}
	return out
}

// askName is a seller's name or domain as two papers may write it.
func askName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s = strings.TrimPrefix(strings.TrimSuffix(s, "/"), "www.")
	return strings.TrimRight(strings.Join(strings.Fields(s), " "), ".")
}

// readAskPaper reads the paper's values as papers write them, and names
// everything it cannot read at once.
func readAskPaper(raw []byte) (askPaper, error) {
	var p askPaper
	var in map[string]json.RawMessage
	if err := json.Unmarshal(raw, &in); err != nil || len(in) == 0 {
		return p, cli.InputError(`--input is a JSON object of what the paper states, for example {"seller":"shop.example","amount":"$40,000.00","currency":"USD","bank_account":"…","order_number":"…"}`)
	}
	var unread []string
	text := func(k string, to *string) {
		var n json.Number
		switch v := in[k]; {
		case json.Unmarshal(v, to) == nil:
		case json.Unmarshal(v, &n) == nil:
			*to = n.String()
		default:
			unread = append(unread, k+" (give it as text)")
		}
		*to = strings.TrimSpace(*to)
	}
	for _, k := range slices.Sorted(maps.Keys(in)) {
		switch k {
		case "seller":
			text(k, &p.Seller)
		case "amount":
			text(k, &p.amountText)
		case "amount_minor":
			var n int64
			if json.Unmarshal(in[k], &n) != nil || n < 0 {
				unread = append(unread, "amount_minor (a whole number of the smallest unit)")
				continue
			}
			p.Amount = &n
		case "currency":
			text(k, &p.Currency)
			p.Currency = strings.ToUpper(p.Currency)
		case "bank_account":
			text(k, &p.Account)
			if _, ok := accountText(p.Account); p.Account != "" && !ok {
				unread = append(unread, "bank_account (the account number alone)")
			}
		case "order_number":
			text(k, &p.OrderNumber)
		case "date", "dates", "when":
			text(k, &p.Date)
		case "quantity":
			var s string
			text(k, &s)
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil || n < 1 {
				unread = append(unread, "quantity (how many, one or more)")
				continue
			}
			p.Quantity = n
		default:
			p.other = append(p.other, k)
		}
	}
	if p.amountText != "" {
		// How many decimals it may have is known with the currency only.
		_, frac, code, other, ok := askParts(p.amountText, p.Currency)
		if code != "" && len(frac) > currencyDecimals(code) {
			ok = false
		}
		switch {
		case p.Amount != nil:
			unread = append(unread, "amount and amount_minor (give one of them)")
		case !ok || other:
			unread = append(unread, "amount (one number, for example \"$40,000.00\", with the thousands apart by commas and the decimals after a point)")
		}
	}
	if len(unread) > 0 {
		return p, cli.InputError("cannot read these values of the paper: " + strings.Join(unread, "; "))
	}
	return p, nil
}

// askAmount is an amount as a paper writes it: at most a currency mark, the
// number with its thousands apart or not, and at most a mark again.
var askAmount = regexp.MustCompile(`^([^0-9,.\-]*?)\s*(\d{1,3}(?:,\d{3})+|\d+)(\.\d+)?\s*([^0-9,.\-]*)$`)

// askMark reads a currency mark: a code or a symbol. code is empty for a
// symbol that is not currency's own nor another known one.
func askMark(mark, currency string) (code string, ok bool) {
	if mark == "" || currency != "" && strings.EqualFold(mark, currencySymbols[currency]) {
		return currency, true
	}
	if _, known := dealprofile.MinorUnits(mark); known {
		return mark, true
	}
	for code, symbol := range currencySymbols {
		if strings.EqualFold(mark, symbol) {
			return code, true
		}
	}
	return "", false
}

// askParts splits an amount as written into its number's digits and its
// currency. Any word that is no currency's mark makes it unreadable.
func askParts(written, currency string) (whole, frac, code string, other, ok bool) {
	m := askAmount.FindStringSubmatch(strings.TrimSpace(written))
	if m == nil {
		return "", "", "", false, false
	}
	code = currency
	for _, mark := range []string{m[1], m[4]} {
		marked, known := askMark(strings.ToUpper(strings.TrimSpace(mark)), currency)
		if !known {
			return "", "", "", false, false
		}
		// Its own mark sets its precision, whatever it is compared with.
		if marked != currency {
			other = other || currency != ""
			code = marked
		}
	}
	return strings.ReplaceAll(m[2], ",", ""), strings.TrimPrefix(m[3], "."), code, other, true
}

// askMinor reads written in its smallest unit, in currency or else in the one
// it is marked with. other says it carries another currency's mark, so its
// number is not one of currency's.
func askMinor(written, currency string) (minor int64, other, ok bool) {
	whole, frac, code, other, ok := askParts(written, currency)
	decimals := currencyDecimals(code)
	if !ok || len(frac) > decimals {
		return 0, other, false
	}
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", decimals-len(frac)), 10, 64)
	return n, other, err == nil
}

func runDealAsk(c *cobra.Command) (err error) {
	path, _ := c.Flags().GetString("input")
	raw, err := cli.ReadInput(path)
	if err != nil {
		return err
	}
	paper, err := readAskPaper(raw)
	if err != nil {
		return err
	}
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	s, err := openDealStoreRead(ctx, p)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.close()) }()
	s.askOnly = true
	deals, unread, err := s.askDeals(ctx, p)
	if err != nil {
		return err
	}
	chosen, _ := c.Flags().GetString("deal")
	answer := askAnswer{Asked: true, SellerFits: "not_stated"}
	var candidates []askDeal
	if paper.Seller != "" {
		answer.SellerFits = "no"
		for _, d := range deals {
			if slices.ContainsFunc(d.sellerNames(), func(n string) bool { return n != "" && askName(n) == askName(paper.Seller) }) {
				candidates = append(candidates, d)
			}
		}
		if len(candidates) > 0 {
			answer.SellerFits = "yes"
		}
	}
	if len(candidates) == 0 {
		for _, d := range deals {
			if d.State != "closed" {
				candidates = append(candidates, d)
			}
		}
	}
	if chosen != "" {
		i := slices.IndexFunc(deals, func(d askDeal) bool { return d.DealID == chosen })
		if i < 0 {
			return cli.InputError("there is no deal " + chosen + " here")
		}
		if answer.SellerFits == "yes" && !slices.ContainsFunc(candidates, func(d askDeal) bool { return d.DealID == chosen }) {
			answer.SellerFits = "other_deal"
		}
		candidates = []askDeal{deals[i]}
	}
	answer.Unread = len(unread)
	// A seller in no record read may be in one that was not.
	if answer.SellerFits == "no" && len(unread) > 0 {
		answer.SellerFits = "unknown"
	}
	switch {
	// With records unread, one deal found may not be the only one.
	case len(candidates) == 1 && (len(unread) == 0 || chosen != ""):
		d := candidates[0]
		answer.DealID, answer.DealState = d.DealID, d.State
		terms, at := d.state.agreed, d.at
		if v1, err := d.store.isV1Deal(ctx, d.DealID); err != nil {
			return err
		} else if v1 {
			var offer *xdealv1.ProposeBody
			_, at, _, offer = d.store.offerAgreedTo(ctx, d.DealID)
			// A counter-offer agreed to replaces what the deal opened with.
			if offer != nil && offer.CounterTo != nil {
				terms = overlayTerms(terms, *offerDealTerms(offer))
			}
			terms = withOfferRows(terms, offer)
		}
		answer.Agreed = at != ""
		answer.AgreedOn, _, _ = strings.Cut(at, "T")
		if answer.Values, err = d.store.askCompare(ctx, d, terms, paper); err != nil {
			return err
		}
		if !answer.Agreed {
			for i := range answer.Values {
				answer.Values[i].Offered, answer.Values[i].Agreed = answer.Values[i].Agreed, ""
			}
		}
		if slices.ContainsFunc(answer.Values, func(v askValue) bool { return v.Result == askDiffers }) {
			// The paper as it was read is filed: a closed deal takes it too.
			answer.Next = "capsulectl --profile " + p.Name + " deal note --deal " + d.DealID + " --kind evidence --object " + shellWord(path) + " --object-type invoice"
		}
	case len(candidates) > 0:
		for _, d := range candidates {
			answer.Choose = append(answer.Choose, d.askDealRef)
		}
		answer.Next = "capsulectl --profile " + p.Name + " deal check --ask --deal ID --input " + shellWord(path)
	}
	answer.Say = sayAsk(c, answer)
	return cli.Output(c, answer)
}

// askDeals reads every purchase of every store, finished ones too.
func (s *dealSession) askDeals(ctx context.Context, p cli.Profile) (_ []askDeal, unread []string, err error) {
	stores, unread, err := s.readableStores(ctx)
	if err != nil {
		return nil, nil, err
	}
	var out []askDeal
	for _, st := range stores {
		st.askOnly = true
		logs, err := st.dealLogs(ctx)
		var v1 []dealListing
		if err == nil {
			v1, err = st.v1Listings(ctx, p, nil, false)
		}
		if err != nil {
			unread = append(unread, err.Error())
			continue
		}
		listings := make([]dealListing, 0, len(logs))
		for _, l := range logs {
			listings = append(listings, dealListingOf(l.id, l.events))
		}
		for _, l := range mergeListings(listings, v1) {
			if l.Kind != "deal" {
				continue
			}
			events, err := st.accountSteps(ctx, l.DealID)
			// A deal with nothing sealed to compare against is left out.
			if err == nil && len(events) == 0 {
				continue
			}
			var state dealState
			if err == nil {
				state, err = foldDeal(events)
			}
			if err != nil {
				unread = append(unread, err.Error())
				continue
			}
			if dealRole(events) == dealRoleSeller {
				continue
			}
			ref := askDealRef{DealID: l.DealID, State: l.State, Seller: cli.FirstNonEmpty(state.who.Name, state.who.Payee, state.who.Domain)}
			out = append(out, askDeal{askDealRef: ref, at: events[0].Event.At, events: events, state: state, store: st})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].at < out[j].at })
	return out, unread, nil
}

// askCompare says of each value whether it is the one agreed, by the check's
// own comparison of terms (termFieldDiffs).
func (s *dealSession) askCompare(ctx context.Context, d askDeal, agreed dealTerms, paper askPaper) ([]askValue, error) {
	state := d.state
	state.agreed = agreed
	account := askAccountKnown
	stated := &dealTerms{Currency: paper.Currency, Quantity: paper.Quantity, When: paper.Date}
	if paper.Account != "" {
		stated.Conditions = map[string]string{bankAccountCondition: paper.Account}
	}
	// The accounts as the check compares them: by fingerprint. Where the key
	// of sealed fingerprints is gone, the account is not compared.
	err := s.fingerprintState(ctx, d.DealID, d.events, &state)
	if err == nil {
		err = s.fingerprintAccount(ctx, d.DealID, d.events, stated)
	}
	if err != nil {
		if !sealedAccountForm(d.events) {
			return nil, err
		}
		account = askAccountUnknown
		delete(stated.Conditions, bankAccountCondition)
	}
	agreed = state.agreed
	diffs := termFieldDiffs(agreed, overlayTerms(agreed, *stated))
	differs := func(field string) bool {
		return slices.ContainsFunc(diffs, func(d termField) bool { return d.key == field })
	}
	var values []askValue
	add := func(field, paperValue, agreedValue, outcome string) {
		if paperValue != "" || agreedValue != "" {
			values = append(values, askValue{Field: field, Paper: paperValue, Agreed: agreedValue, Result: outcome})
		}
	}
	term := func(field, paperValue, agreedValue string) {
		switch {
		case paperValue == "":
			add(field, "", agreedValue, askNotCompared)
		case agreedValue == "":
			add(field, paperValue, "", askNotAgreed)
		case differs(field):
			add(field, paperValue, agreedValue, askDiffers)
		default:
			add(field, paperValue, agreedValue, askMatches)
		}
	}

	currency := cli.FirstNonEmpty(paper.Currency, agreed.Currency)
	amount, otherMark := paper.Amount, false
	if amount == nil && paper.amountText != "" {
		n, other, ok := askMinor(paper.amountText, currency)
		if !ok {
			return nil, cli.InputError("cannot read these values of the paper: amount (" + paper.amountText + " is not an amount in " + currency + ")")
		}
		amount, otherMark = &n, other
	}
	total := statedTotal(agreed)
	paperTotal, agreedTotal := "", ""
	if amount != nil {
		paperTotal = formatMoney(*amount, currency)
	}
	if total != nil {
		agreedTotal = formatMoney(*total, agreed.Currency)
	}
	switch {
	case otherMark:
		add("amount", paper.amountText, agreedTotal, askDiffers)
	case amount == nil:
		add("amount", "", agreedTotal, askNotCompared)
	case total == nil:
		add("amount", paperTotal, "", askNotAgreed)
	case !strings.EqualFold(currency, cli.FirstNonEmpty(agreed.Currency, currency)):
		add("amount", paperTotal, agreedTotal, askNotCompared)
	case *amount == *total:
		add("amount", paperTotal, agreedTotal, askMatches)
	case otherAgreedAmount(agreed, *amount):
		add("amount", paperTotal, agreedTotal, askNotCompared)
	default:
		add("amount", paperTotal, agreedTotal, askDiffers)
	}
	term("currency", paper.Currency, strings.ToUpper(agreed.Currency))
	quantity := func(n int64) string {
		if n == 0 {
			return ""
		}
		return fmt.Sprint(n)
	}
	term("quantity", quantity(paper.Quantity), quantity(agreed.Quantity))
	term("when", paper.Date, agreed.When)
	s.askAccount(paper, stated, agreed, account, term, add)
	askOrderNumber(paper.OrderNumber, agreed, add)
	for _, k := range paper.other {
		add(k, "stated", "", askNotCompared)
	}
	return values, nil
}

const (
	askAccountKnown   = true
	askAccountUnknown = false
)

// askAccount says whether the paper's account is the one agreed, by its last
// four only, and never whose it is.
func (s *dealSession) askAccount(paper askPaper, stated *dealTerms, agreed dealTerms, known bool, term func(string, string, string), add func(string, string, string, string)) {
	const field = "conditions." + bankAccountCondition
	short := func(v string) string {
		if accountFingerprint.MatchString(v) {
			return v[:len("ending 0000")]
		}
		if v == "" {
			return ""
		}
		return "stated"
	}
	agreedAccount := agreed.Conditions[bankAccountCondition]
	switch {
	case !known:
		add(field, short(paper.Account), short(agreedAccount), askNotCompared)
	case unreadAccount(agreedAccount) && paper.Account != "" && agreedAccount != "":
		add(field, short(stated.Conditions[bankAccountCondition]), short(agreedAccount), askNotCompared)
	default:
		term(field, short(stated.Conditions[bankAccountCondition]), short(agreedAccount))
	}
}

// askOrderNumber compares the order number with the one agreed. A payment's
// reference is not one: it may be a payment hash or an authorization nonce.
func askOrderNumber(paper string, agreed dealTerms, add func(string, string, string, string)) {
	recorded := agreed.Conditions["order_number"]
	switch {
	case paper == "":
		add("order_number", "", recorded, askNotCompared)
	case recorded == "":
		add("order_number", paper, "", askNotAgreed)
	case strings.EqualFold(paper, recorded):
		add("order_number", paper, recorded, askMatches)
	default:
		add("order_number", paper, recorded, askDiffers)
	}
}

// sayAsk is the answer in plain words.
func sayAsk(c *cobra.Command, a askAnswer) string {
	n := cli.NarrateWith(c, func(w cli.Wording) cli.Narration {
		var lines []string
		line := func(key string, v cli.V) { lines = append(lines, w.Line("say.ask."+key, v)) }
		switch a.SellerFits {
		case "no":
			line("seller_differs", cli.V{})
		case "other_deal":
			line("seller_differs_chosen", cli.V{})
		case "unknown":
			line("seller_unknown", cli.V{})
		case "not_stated":
			line("seller_not_stated", cli.V{})
		}
		if a.Unread > 0 {
			line("unread", cli.V{})
		}
		switch {
		case len(a.Choose) > 0:
			if a.Unread > 0 {
				line("choose_read", cli.V{})
			} else {
				line("choose", cli.V{})
			}
			for _, d := range a.Choose {
				line("choice", cli.V{"deal": d.DealID, "seller": d.Seller, "state": d.State})
			}
		case a.DealID == "" && a.Unread > 0:
			line("no_deal_read", cli.V{})
		case a.DealID == "":
			line("no_deal", cli.V{})
		default:
			if a.Agreed {
				line("compared", cli.V{"deal": a.DealID, "state": a.DealState, "date": a.AgreedOn})
			} else {
				line("compared_offer", cli.V{"deal": a.DealID, "state": a.DealState})
			}
			for _, v := range a.Values {
				name := strings.ReplaceAll(strings.TrimPrefix(v.Field, "conditions."), "_", " ")
				key := v.Result
				if !a.Agreed && v.Result != askMatches {
					key += "_offer"
				}
				line(key, cli.V{"name": name, "paper": cli.FirstNonEmpty(v.Paper, "—"), "agreed": cli.FirstNonEmpty(v.Agreed, v.Offered, "—")})
			}
		}
		switch {
		case a.Next != "" && a.DealID == "":
			line("next_choose", cli.V{"command": a.Next})
		case a.Next != "":
			line("next", cli.V{"command": a.Next})
		}
		line("limits", cli.V{})
		return cli.Narration{Voice: cli.VoiceReport, Say: strings.Join(lines, "\n")}
	})
	return n.Say
}
