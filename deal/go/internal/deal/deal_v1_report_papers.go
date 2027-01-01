// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"mime"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// What the holder's own report lists beside the signed report: what was
// written, filed, given out and made for the deal, each from its own record
// (actionstate#4586). Nothing here is in the sealed payload, a bundle or a copy
// for anyone else. A line says what a record says and claims no more: that a
// note was made, not that a message was sent, nor what it answers.

// v1Paper is one such record.
type v1Paper struct {
	Kind string `json:"kind"`
	At   string `json:"at,omitempty"`
	Say  string `json:"say"`
	// warns is a line that says what isn't confirmed, approved or known.
	warns bool
}

// paperTime is a record's time as a line says it.
func paperTime(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

// v1Papers are the deal's papers, oldest first, as the holder's report lists them.
func (s *dealSession) v1Papers(ctx context.Context, w cli.Wording, d *v1Deal, role string, events []sealedEvent) ([]v1Paper, error) {
	other := w.Line("papers.who.seller", nil)
	if role == xdealv1.RoleSeller {
		other = w.Line("papers.who.buyer", nil)
	}
	short, err := s.accountsShortened(ctx, d.DealID, events)
	if err != nil {
		return nil, err
	}
	papers, err := s.ownOffers(ctx, w, d, other)
	if err != nil {
		return nil, err
	}
	add := func(kind, at, say string) { papers = append(papers, v1Paper{Kind: kind, At: at, Say: say}) }
	rested := usedAuthorizations(events)
	answered := map[string]bool{} // by the disclosure an answer names; "" for an older version's, which names none
	opened := map[string]string{} // when a checkout was opened with it, the agent's own notes among them
	for _, se := range events {
		if e := se.Event.Evidence; e != nil && (e.Gave != "" || orderAnswer(e)) {
			answered[e.Gave] = true
			if !orderAnswer(e) {
				// When the answer came: a stopped run's is sealed later.
				_, opened[e.Gave], _ = strings.Cut(e.About, ", received ")
			}
		}
	}
	shopAnswers, ordered := map[string]int{}, len(answered) > 0
	// A filed paper is one row, whatever was sealed of it: the row of its
	// mail where the mail was kept too.
	filed, order := filedPapers(events)
	for i, se := range events {
		ev := se.Event
		v := cli.V{"at": paperTime(ev.At), "who": other}
		switch {
		case ev.Kind == "message" && ev.Message != nil:
			m := ev.Message
			switch m.From {
			case "user":
				v["who"] = w.Line("papers.who.you", nil)
			case "agent":
				v["who"] = w.Line("papers.who.agent", nil)
			}
			v["how"], v["text"] = paperChannel(m.Channel), short(m.Text)
			if m.SentAt != "" {
				v["how"] += " (" + paperTime(m.SentAt) + ")"
			}
			add("message", ev.At, w.Line("papers.message", v))
		case ev.Kind == "evidence" && ev.Evidence != nil:
			e := ev.Evidence
			switch {
			case e.Email != nil:
				add("email", ev.At, emailPaper(w, v, e.Email, short))
				papers[len(papers)-1].warns = e.Email.DKIM.signer() == ""
				digest := sha256.Sum256(e.Email.Raw)
				if f, ok := filed["sha256:"+hex.EncodeToString(digest[:])]; ok {
					last := &papers[len(papers)-1]
					last.Say += " " + w.Line("papers.filed.mail", cli.V{"outcome": paperOutcome(w, f.record)})
					last.warns = last.warns || paperWarns(f.record)
					f.said = true
				}
			case e.Paper != nil:
				// Said once, below.
			case e.Wrapped != nil && shopAbout.MatchString(e.About):
				shopAnswers[answerHost(e.About)]++
				if orderAnswer(e) && e.Gave == "" {
					add("shop_order", ev.At, w.Line("papers.order.unlinked", v))
				}
			case slices.Contains([]string{shopCompareSource, reviewYesSource, noOrderSource}, e.Source), strings.HasSuffix(e.Detail, paymentDataNote):
				// What deal shop itself noted of an order is said with the order.
			default:
				v["source"], v["about"] = short(strings.ReplaceAll(e.Source, "_", " ")), short(e.About)
				key := "papers.evidence"
				if v["detail"] = short(e.Detail); v["detail"] != "" {
					key = "papers.evidence.detail"
				}
				add("evidence", ev.At, w.Line(key, v))
			}
		case ev.Kind == "disclosure" && ev.Disclosure != nil:
			d := ev.Disclosure
			if namedRecipient(d.To) {
				v["who"] = short(d.recipient(dealWho{}))
			}
			classes := make([]string, len(d.Fields))
			for i, f := range d.Fields {
				classes[i] = f.Class
			}
			words, checkout := w, d.Order == toldCheckout || opened[se.CapsuleID] != ""
			if checkout {
				words = deliveryWords(w)
			}
			v["kinds"] = disclosureWords(words, classes)
			key, at := "papers.given.noted", ev.At
			if sent := opened[se.CapsuleID]; sent != "" {
				// The note says when it was written, which can be long before.
				at = sent
				v["at"] = paperTime(at)
			}
			switch {
			case checkout && answered[se.CapsuleID]:
				key = "papers.given.checkout"
			case checkout:
				key = "papers.given.checkout.open"
			case answered[se.CapsuleID]:
				key = "papers.given.order"
			case d.Order != "":
				key = "papers.given.order.open"
			default:
				v["how"] = paperChannel(d.Channel)
			}
			ordered = ordered || d.Order != ""
			say := w.Line(key, v)
			if key == "papers.given.order.open" && !answered[""] {
				say += " " + w.Line("papers.given.order.unanswered", nil)
			}
			if d.AuthorizedBy == "" {
				say += " " + w.Line("papers.given.unapproved", nil)
			}
			add("disclosure", at, say)
			papers[len(papers)-1].warns = strings.HasSuffix(key, ".open") || d.AuthorizedBy == ""
		case ev.Check != nil && ev.Check.WayAgain != nil && ev.Check.Action == "pay":
			v["say"] = ev.Check.WayAgain.Say
			add("way_to_pay", ev.At, w.Line("papers.way_to_pay", v))
		case ev.Kind == "approval" && ev.Approval != nil && ev.Approval.Approver == "user" && ev.Approval.Proceed && ev.Approval.Reason == "":
			// A yes to giving details, apart from what was given: it can cover more.
			asked, ok := actSnapshot(events[:i+1], se.CapsuleID)
			// A card that also asked for the payment has a yes for each; the
			// payment's gives nothing.
			if !ok || asked.Event.Snapshot.Action == "pay" || len(asked.Event.Snapshot.Disclosing) == 0 {
				continue
			}
			snap := asked.Event.Snapshot
			then := events[:slices.IndexFunc(events, func(e sealedEvent) bool { return e.CapsuleID == asked.CapsuleID })]
			if namedRecipient(snap.DisclosingTo) && snap.Recipient != nil {
				v["who"] = short(dealDisclosure{To: snap.DisclosingTo, Who: snap.Recipient}.recipient(dealWho{}))
			}
			v["kinds"] = disclosureWords(askedWords(w, then, *snap), snap.Disclosing)
			say := w.Line("papers.allowed", v)
			if !rested[se.CapsuleID] {
				say += " " + w.Line("papers.allowed.ungiven", nil)
			}
			add("allowed", ev.At, say)
		}
	}
	for _, digest := range order {
		if f := filed[digest]; !f.said {
			add("paper", f.at, w.Line(filedKey(f.record), cli.V{"at": paperTime(f.at), "who": other, "name": short(f.record.Name), "outcome": paperOutcome(w, f.record)}))
			papers[len(papers)-1].warns = paperWarns(f.record)
		}
	}
	for _, host := range slices.Sorted(maps.Keys(shopAnswers)) {
		add("shop_answers", "", w.Line("papers.shop_answers", cli.V{"host": host, "n": strconv.Itoa(shopAnswers[host])}))
	}
	cards, err := s.cardPapers(ctx, w, d.DealID)
	if err != nil {
		return nil, err
	}
	unread, err := s.unreadPapers(ctx, w, d.DealID)
	if err != nil {
		return nil, err
	}
	papers = slices.Concat(papers, cards, unread)
	slices.SortStableFunc(papers, func(a, b v1Paper) int {
		if a.At == "" || b.At == "" {
			return len(b.At) - len(a.At) // one without a time comes last
		}
		return strings.Compare(a.At, b.At)
	})
	if !ordered {
		add("outside", "", w.Line("papers.outside", cli.V{"who": other}))
	}
	return papers, nil
}

// filedPaper is what is known of one paper: its first filing's time, and the
// record that says what came of it.
type filedPaper struct {
	at     string
	record dealPaper
	said   bool
}

// filedPapers are the deal's filed papers by digest, and their order of
// filing. A later record never replaces one that says more is amiss.
func filedPapers(events []sealedEvent) (map[string]*filedPaper, []string) {
	filed, order := map[string]*filedPaper{}, []string{}
	for _, se := range events {
		e := se.Event.Evidence
		if se.Event.Kind != "evidence" || e == nil || e.Paper == nil {
			continue
		}
		p := *e.Paper
		// A record changed beside its step settles nothing.
		if !paperSealedAs(e) {
			p.Answer = paperNotCompared
		}
		f, ok := filed[p.Digest]
		if !ok {
			filed[p.Digest], order = &filedPaper{at: se.Event.At, record: p}, append(order, p.Digest)
		} else if p.Answer != paperArrived && (f.record.Answer == paperArrived || paperAmiss(p) >= paperAmiss(f.record)) {
			f.record = p
		}
	}
	return filed, order
}

// filedKey names who a paper is from only where its mail's sender was checked.
func filedKey(p dealPaper) string {
	if p.Sender != "" {
		return "papers.filed.from"
	}
	return "papers.filed"
}

// paperOutcome says what came of comparing a paper.
func paperOutcome(w cli.Wording, p dealPaper) string {
	key := "papers.filed.not_compared"
	// A difference is said in the words of the check that found it, which
	// claim no more than it compared.
	switch {
	case p.PDF == "file":
		key = "papers.filed.pdf"
	case p.Answer == paperDiffers && len(p.Found) > 0:
		said := strings.Join(p.Found, "; ")
		if p.Left {
			said += "; " + w.Line("papers.filed.left", nil)
		}
		return said
	case p.PDF == "mail":
		key = "papers.filed.pdf.mail"
	case p.Answer == paperArrived || p.Answer == paperNotChecked:
		key = "papers.filed.unread"
	case p.Answer == paperNothing && len(p.Same) == 1:
		key = "papers.filed.same.one"
	case p.Answer == paperNothing && len(p.Same) > 1:
		key = "papers.filed.same"
	case p.Answer == paperNoFigures:
		key = "papers.filed.no_figures"
	}
	return w.Line(key, cli.V{"says": p.Says, "agreed": p.Agreed, "fields": listWords(p.Same, "and")})
}

// paperAmiss ranks what a record says of its paper: a difference, then
// something not settled, then nothing.
func paperAmiss(p dealPaper) int {
	switch {
	case p.Answer == paperDiffers:
		return 2
	case p.Answer != paperNothing && p.Answer != paperNoFigures:
		return 1
	}
	return 0
}

// paperWarns reports a paper the person should still look at.
func paperWarns(p dealPaper) bool {
	return paperAmiss(p) > 0
}

// pagePapers is how many papers the page shows, under its title; the report
// has them all.
const pagePapers = 3

// paperLines are the papers' lines for the page: those that warn first, then
// what of the person's went to whom, then what can't be read, then emails, then
// the rest, the newest of each first taken, in their own order.
func paperLines(w cli.Wording, papers []v1Paper) (lines []string) {
	rank := func(p v1Paper) int {
		if p.warns {
			return -1
		}
		switch p.Kind {
		case "disclosure", "card", "shop_order":
			return 0
		case "unread":
			return 1
		case "email":
			return 2
		case "outside":
			return 4
		}
		return 3
	}
	byRank := make([]int, len(papers))
	for i := range papers {
		byRank[i] = len(papers) - 1 - i
	}
	slices.SortStableFunc(byRank, func(a, b int) int { return rank(papers[a]) - rank(papers[b]) })
	shown := byRank[:min(pagePapers, len(byRank))]
	slices.Sort(shown)
	for _, i := range shown {
		lines = append(lines, papers[i].Say)
	}
	switch more := len(papers) - len(shown); more {
	case 0:
	case 1:
		lines = append(lines, w.Line("papers.more.one", nil))
	default:
		lines = append(lines, w.Line("papers.more", cli.V{"n": strconv.Itoa(more)}))
	}
	return lines
}

func paperChannel(channel string) string {
	if channel == "" {
		return ""
	}
	return ", " + strings.ReplaceAll(channel, "_", " ")
}

// emailPaper is the line of a kept email: its own sender, subject and date,
// and whether its signature was checked.
func emailPaper(w cli.Wording, v cli.V, e *merchantEmail, short func(string) string) string {
	v["from"], v["subject"], v["sent"] = "?", "", "?"
	if msg, err := mail.ReadMessage(bytes.NewReader(e.Raw)); err == nil {
		if from, err := (&mail.AddressParser{WordDecoder: new(mime.WordDecoder)}).Parse(msg.Header.Get("From")); err == nil {
			v["from"] = from.Address
		}
		subject := msg.Header.Get("Subject")
		if plain, err := new(mime.WordDecoder).DecodeHeader(subject); err == nil {
			subject = plain
		}
		v["subject"] = short(strings.Join(strings.Fields(subject), " "))
	}
	if e.Parsed.SentAt != "" {
		v["sent"] = paperTime(e.Parsed.SentAt)
	}
	line := w.Line("papers.email", v)
	signer, from := e.DKIM.signer(), e.DKIM.FromDomain
	signed := cli.V{"domain": signer, "other": from}
	switch other := !dmarcAligned(from, signer, false); {
	case signer == "":
		return line + " " + w.Line("papers.email.unchecked", nil)
	case e.KeySource == "supplied" && other:
		return line + " " + w.Line("papers.email.supplied.other", signed)
	case e.KeySource == "supplied":
		return line + " " + w.Line("papers.email.supplied", signed)
	case other:
		return line + " " + w.Line("papers.email.signed.other", signed)
	}
	return line + " " + w.Line("papers.email.signed", signed)
}

// answerHost is the host an answer deal shop kept came from.
func answerHost(about string) string {
	for _, word := range strings.Fields(about) {
		if u, err := url.Parse(strings.TrimSuffix(word, ",")); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return "?"
}

// ownOffers are the offers the holder made in the deal, back from the one the
// deal stands on: a counter of the other side is never given as the holder's.
func (s *dealSession) ownOffers(ctx context.Context, w cli.Wording, d *v1Deal, other string) (papers []v1Paper, err error) {
	digest := d.OfferDigest
	if ag, _, _, _ := s.offerAgreedTo(ctx, d.DealID); ag != nil {
		digest = ag.Offer.Digest
	}
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	alone, err := st.NoLayer(ctx, d)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for digest != "" && !seen[digest] {
		seen[digest] = true
		held, err := s.offerByDigest(ctx, digest)
		if err != nil { // an earlier offer no report read until now
			return append(papers, unreadPaper(w, "offer")), nil
		}
		if held == nil {
			break
		}
		offer, ok := proposeOf(held.Record)
		if !ok {
			break
		}
		if held.Own {
			at := held.Record.Block.At
			v := cli.V{"at": paperTime(at), "who": other, "item": offer.Terms.Item}
			key := "papers.offer"
			if offer.Terms.PriceMinor != nil {
				key, v["price"] = "papers.offer.price", shownMoney(*offer.Terms.PriceMinor, offer.Terms.Currency)
			}
			say := w.Line(key, v)
			if alone {
				say += " " + w.Line("papers.offer.unsent", nil)
			}
			papers = append(papers, v1Paper{Kind: "offer", At: at, Say: say})
		}
		digest = ""
		if offer.CounterTo != nil {
			digest = offer.CounterTo.Digest
		}
	}
	return papers, nil
}

// cardPapers are the History cards recorded as made for the deal.
func (s *dealSession) cardPapers(ctx context.Context, w cli.Wording, dealID string) (papers []v1Paper, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT record FROM deal_disclosures WHERE deal_id=? AND cll_sequence>0 ORDER BY n`, dealID)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var rec struct {
			Kind      string `json:"kind"`
			At        string `json:"at"`
			Recipient string `json:"recipient"`
		}
		if err := json.Unmarshal([]byte(raw), &rec); err != nil {
			papers = append(papers, unreadPaper(w, "copy"))
			continue
		}
		if rec.Kind == shareKindCard {
			papers = append(papers, v1Paper{Kind: "card", At: rec.At, Say: w.Line("papers.card", cli.V{"at": paperTime(rec.At), "who": rec.Recipient})})
		}
	}
	return papers, rows.Err()
}

// unreadPaper names a record that is held and can't be read: what this section
// reads beyond the report never stops it.
func unreadPaper(w cli.Wording, kind string) v1Paper {
	return v1Paper{Kind: "unread", Say: w.Line("papers.unread", cli.V{"kind": kind})}
}

// unreadPapers are the notes that hold no local form here, which the report's
// own reader leaves out: one a library caller sealed.
func (s *dealSession) unreadPapers(ctx context.Context, w cli.Wording, dealID string) (papers []v1Paper, err error) {
	st, err := s.dealStore(ctx)
	if err != nil {
		return nil, err
	}
	steps, err := st.StoredSteps(ctx, dealID)
	if err != nil {
		return nil, libErr(err)
	}
	steps = slices.DeleteFunc(steps, func(step dealapi.Step) bool {
		return string(step.Local) != "null" || !slices.Contains([]string{"message", "evidence", "disclosure"}, step.Kind)
	})
	if len(steps) == 0 {
		return nil, nil
	}
	// A journal that can't be read costs the notes their date, not the report.
	journal, _ := s.v1JournalRecords(ctx)
	for _, step := range steps {
		p := unreadPaper(w, step.Kind)
		for _, jr := range journal {
			if jr.digest == step.Digest {
				p.At = jr.rec.Block.At
				p.Say = w.Line("papers.unread.at", cli.V{"kind": step.Kind, "at": paperTime(p.At)})
			}
		}
		papers = append(papers, p)
	}
	return papers, nil
}

// accountsShortened gives a text with the deal's own account numbers, and any
// whole IBAN, as their endings.
func (s *dealSession) accountsShortened(ctx context.Context, dealID string, events []sealedEvent) (func(string) string, error) {
	gate, err := s.accountGateFrom(ctx, dealID, events)
	if err != nil {
		return nil, err
	}
	account := func(text string) bool {
		if wholeIBAN(text) {
			return true
		}
		if gate == nil || len(gate.key) != 32 {
			return false
		}
		raw, err := json.Marshal(text)
		return err == nil && gate.check(raw) != nil
	}
	return func(text string) string { return shortenAccounts(text, account) }, nil
}

// An account number is looked for in up to accountParts runs of letters and
// digits, accountLength bytes at most, with nothing between them but what
// referenceForm leaves out of a number.
const (
	accountParts  = 9
	accountLength = 96
)

var accountPart = regexp.MustCompile(`[\p{L}\p{N}]+`)

// shortenAccounts writes each account number in text as its ending. The rest
// stays as written, its spaces included.
func shortenAccounts(text string, account func(string) bool) string {
	parts := accountPart.FindAllStringIndex(text, -1)
	var out strings.Builder
	done := 0
	for i := 0; i < len(parts); i++ {
		// The shortest run that is an account, so that no word after it goes.
		for j := i; j < min(len(parts), i+accountParts); j++ {
			from, to := parts[i][0], parts[j][1]
			if to-from > accountLength || j > i && referenceForm(text[parts[j-1][1]:parts[j][0]]) != "" {
				break
			}
			digits := nonDigit.ReplaceAllString(text[from:to], "")
			if len(digits) < 6 || !account(text[from:to]) {
				continue
			}
			out.WriteString(text[done:from] + "ending " + digits[len(digits)-4:])
			done, i = to, j
			break
		}
	}
	return out.String() + text[done:]
}
