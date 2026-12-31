package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal check --ask` answers "this paper says this; what did we agree?"
// (actionstate#4514). It seals, records and moves nothing, and it never says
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
	Result string `json:"result"`
}

type askDealRef struct {
	DealID string `json:"deal_id"`
	State  string `json:"state"`
	Seller string `json:"seller,omitempty"`
}

type askAnswer struct {
	Asked bool `json:"asked"`
	// SellerFits is "yes", "no" or "not_stated".
	SellerFits string       `json:"seller_fits"`
	DealID     string       `json:"deal_id,omitempty"`
	DealState  string       `json:"deal_state,omitempty"`
	AgreedOn   string       `json:"agreed_on,omitempty"`
	Values     []askValue   `json:"values,omitempty"`
	Choose     []askDealRef `json:"choose,omitempty"`
	Next       string       `json:"next,omitempty"`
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
				unread = append(unread, "bank_account (the account number alone, or \"ending\" and its last four digits)")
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
	if len(unread) > 0 {
		return p, cli.InputError("cannot read these values of the paper: " + strings.Join(unread, "; "))
	}
	return p, nil
}

// askMinor reads an amount as a paper writes it ("$40,000.00", "USD 40000").
func askMinor(written, currency string) (int64, bool) {
	s := strings.ToUpper(strings.TrimSpace(written))
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, currency), currency))
	for _, sym := range currencySymbols {
		s = strings.TrimPrefix(s, strings.ToUpper(sym))
	}
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	whole, frac, _ := strings.Cut(s, ".")
	decimals := currencyDecimals(currency)
	if whole == "" || len(frac) > decimals {
		return 0, false
	}
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", decimals-len(frac)), 10, 64)
	return n, err == nil && n >= 0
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
	deals, err := s.askDeals(ctx, p)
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
			answer.SellerFits = "no"
		}
		candidates = []askDeal{deals[i]}
	}
	var compared *askDeal
	switch len(candidates) {
	case 0:
	case 1:
		compared = &candidates[0]
		answer.DealID, answer.DealState = compared.DealID, compared.State
		answer.AgreedOn, _, _ = strings.Cut(compared.at, "T")
		if answer.Values, err = compared.store.askCompare(ctx, p, *compared, paper); err != nil {
			return err
		}
		if slices.ContainsFunc(answer.Values, func(v askValue) bool { return v.Result == askDiffers }) {
			answer.Next = "capsulectl --profile " + p.Name + " deal check --deal " + compared.DealID + " --input pay.json"
		}
	default:
		for _, d := range candidates {
			answer.Choose = append(answer.Choose, d.askDealRef)
		}
		answer.Next = "capsulectl --profile " + p.Name + " deal check --ask --deal ID --input FILE"
	}
	answer.Say = sayAsk(c, answer)
	return json.NewEncoder(c.OutOrStdout()).Encode(answer)
}

// askDeals reads every purchase of every store, finished ones too.
func (s *dealSession) askDeals(ctx context.Context, p cli.Profile) ([]askDeal, error) {
	stores, _, err := s.readableStores(ctx)
	if err != nil {
		return nil, err
	}
	var out []askDeal
	for _, st := range stores {
		st.askOnly = true
		logs, err := st.dealLogs(ctx)
		if err != nil {
			return nil, err
		}
		v1, err := st.v1Listings(ctx, p, nil, false)
		if err != nil {
			return nil, err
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
			if err != nil {
				return nil, err
			}
			// A deal with nothing sealed to compare against is left out.
			state, err := foldDeal(events)
			if err != nil || dealRole(events) == dealRoleSeller {
				continue
			}
			ref := askDealRef{DealID: l.DealID, State: l.State, Seller: cli.FirstNonEmpty(state.who.Name, state.who.Payee, state.who.Domain)}
			out = append(out, askDeal{askDealRef: ref, at: events[0].Event.At, events: events, state: state, store: st})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].at < out[j].at })
	return out, nil
}

// askCompare says of each value whether it is the one agreed.
func (s *dealSession) askCompare(ctx context.Context, p cli.Profile, d askDeal, paper askPaper) ([]askValue, error) {
	state := d.state
	predicate, err := dealcheck.PinnedMateriality(p)
	if err != nil {
		return nil, err
	}
	state.materiality = predicate
	account := askAccountKnown
	stated := &dealTerms{Currency: paper.Currency, Quantity: paper.Quantity, When: paper.Date}
	if paper.Account != "" {
		stated.Conditions = map[string]string{bankAccountCondition: paper.Account}
	}
	// The accounts as the check compares them: by fingerprint. Where the key
	// of sealed fingerprints is gone, the account is not compared.
	err = s.fingerprintState(ctx, d.DealID, d.events, &state)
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
	result := evaluateDeal(state, dealSnapshot{Action: "pay", AmountMinor: paper.Amount, Terms: stated})
	agreed := state.agreed
	// differs is what the check's own comparison found for a field.
	differs := func(field string) (found, uncompared bool) {
		for _, diff := range result.Differences {
			if diff.Field == field && diff.Rule != "account_not_agreed" {
				return true, diff.Rule == ruleTermsNotCompared
			}
		}
		return false, false
	}
	var values []askValue
	add := func(field, paperValue, agreedValue, outcome string) {
		if paperValue != "" || agreedValue != "" {
			values = append(values, askValue{field, paperValue, agreedValue, outcome})
		}
	}
	term := func(field, paperValue, agreedValue string) {
		switch {
		case paperValue == "":
			add(field, "", agreedValue, askNotCompared)
		case agreedValue == "":
			add(field, paperValue, "", askNotAgreed)
		default:
			outcome := askMatches
			if found, uncompared := differs(field); uncompared {
				outcome = askNotCompared
			} else if found {
				outcome = askDiffers
			}
			add(field, paperValue, agreedValue, outcome)
		}
	}

	currency := cli.FirstNonEmpty(paper.Currency, agreed.Currency)
	amount := paper.Amount
	if amount == nil && paper.amountText != "" {
		n, ok := askMinor(paper.amountText, currency)
		if !ok {
			return nil, cli.InputError("cannot read these values of the paper: amount (" + paper.amountText + " is not an amount in " + currency + ")")
		}
		amount = &n
	}
	total, _ := orderTotal(agreed.PriceMinor, agreed.Quantity)
	paperTotal, agreedTotal := "", ""
	if amount != nil {
		paperTotal = formatMoney(*amount, currency)
	}
	if total != nil {
		agreedTotal = formatMoney(*total, agreed.Currency)
	}
	switch {
	case amount == nil:
		add("amount", "", agreedTotal, askNotCompared)
	case total == nil:
		add("amount", paperTotal, "", askNotAgreed)
	case !strings.EqualFold(currency, cli.FirstNonEmpty(agreed.Currency, currency)):
		add("amount", paperTotal, agreedTotal, askNotCompared)
	case *amount == *total:
		add("amount", paperTotal, agreedTotal, askMatches)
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
	askOrderNumber(d.events, paper.OrderNumber, agreed, add)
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
	case unreadAccount(agreedAccount) && paper.Account != "":
		add(field, short(stated.Conditions[bankAccountCondition]), short(agreedAccount), askNotCompared)
	default:
		term(field, short(stated.Conditions[bankAccountCondition]), short(agreedAccount))
	}
}

// askOrderNumber compares the order number with the one agreed, or else with the
// reference an earlier check of the deal recorded.
func askOrderNumber(events []sealedEvent, paper string, agreed dealTerms, add func(string, string, string, string)) {
	recorded := agreed.Conditions["order_number"]
	for _, se := range events {
		if sn := se.Event.Snapshot; recorded == "" && sn != nil {
			recorded = sn.PaymentRef
		}
	}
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
		case "not_stated":
			line("seller_not_stated", cli.V{})
		}
		switch {
		case len(a.Choose) > 0:
			line("choose", cli.V{})
			for _, d := range a.Choose {
				line("choice", cli.V{"deal": d.DealID, "seller": d.Seller, "state": d.State})
			}
		case a.DealID == "":
			line("no_deal", cli.V{})
		default:
			line("compared", cli.V{"deal": a.DealID, "state": a.DealState, "date": a.AgreedOn})
			for _, v := range a.Values {
				name := strings.ReplaceAll(strings.TrimPrefix(v.Field, "conditions."), "_", " ")
				line(v.Result, cli.V{"name": name, "paper": cli.FirstNonEmpty(v.Paper, "—"), "agreed": cli.FirstNonEmpty(v.Agreed, "—")})
			}
		}
		line("limits", cli.V{})
		return cli.Narration{Voice: cli.VoiceReport, Say: strings.Join(lines, "\n")}
	})
	return n.Say
}
