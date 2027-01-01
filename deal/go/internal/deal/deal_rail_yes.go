// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"golang.org/x/net/idna"
)

// The way to pay stands in a deal as the shop's page or the person said it. A
// payment goes out with no question only on a way the person named, in their own
// words or by a yes to a card that named it (actionstate#4657). The same way
// then holds for a later purchase at the same website.

// Who said the way to pay, recourse.rail_by. It stays on this device; "" is not
// known which, as in every step recorded before it was asked for.
const (
	railByShop   = "shop"
	railByPerson = "person"
)

// ruleWayNotNamed asks about a payment on a way to pay the person hasn't named.
const ruleWayNotNamed = "way_to_pay_not_named"

// wayYes is a way to pay a card named for one shop's website, and the person's
// yes to that card.
type wayYes struct {
	rail, host, check, at, step string
	no                          bool // the last answer to its card
}

// wayAgain is the decision of a check that asked nothing of the way to pay: the
// yes, given in an earlier deal, that it relied on. It stays on this device.
type wayAgain struct {
	Deal  string `json:"deal"`
	Check string `json:"check"`
	Say   string `json:"say"`
}

// railByRefused refuses a source of the way to pay that is no source.
func railByRefused(r *dealRecourse) error {
	switch {
	case r == nil || r.RailBy == "":
		return nil
	case r.RailBy != railByShop && r.RailBy != railByPerson:
		return cli.InputError(`recourse.rail_by is who said how it is paid: "shop" (its page or checkout) or "person" (the user's own words), and is left out when it isn't known`)
	case strings.TrimSpace(r.Rail) == "":
		return cli.InputError("recourse.rail_by goes only with recourse.rail, the way to pay it is about")
	}
	return nil
}

// railByOver is who said top's way to pay, laid over base's: what the person
// named stays theirs when the shop's page says the same, and another way takes
// nobody's word along.
func railByOver(base, top dealRecourse) string {
	if normRail(base.Rail) == normRail(top.Rail) && (base.RailBy == railByPerson || top.RailBy == "") {
		return base.RailBy
	}
	return top.RailBy
}

// wayOf is the way to pay a check is about.
func (s dealState) wayOf(snap dealSnapshot) dealRecourse {
	if snap.Recourse == nil {
		return s.wayToPay()
	}
	return overlayRecourse(s.wayToPay(), *snap.Recourse)
}

// wayMoved drops a yes to another way to pay than the one now recorded.
func (s *dealState) wayMoved(r *dealRecourse) {
	if r != nil && r.Rail != "" && normRail(r.Rail) != s.wayYes.rail {
		s.wayYes = wayYes{}
	}
}

// noteWay reads one check for the way to pay its card named.
func (s *dealState) noteWay(se sealedEvent, snap *dealSnapshot) {
	if se.Event.Check == nil || snap == nil {
		return
	}
	s.wayMoved(snap.Recourse)
	if rail := normRail(s.wayOf(*snap).Rail); cardNamesWay(se.Event.Check.Card, rail) {
		if s.waysAsked == nil {
			s.waysAsked = map[string]wayYes{}
		}
		s.waysAsked[se.CapsuleID] = wayYes{rail: rail, host: websiteOf(payingParty(*s, *snap), s.open.Channel), check: se.CapsuleID}
	}
}

// noteWayYes reads the person's answer to a card: a yes covers the way to pay it
// named, and a no to a card that named that way takes the yes back. A no said
// again to the same card is no new word.
func (s *dealState) noteWayYes(se sealedEvent) {
	a := *se.Event.Approval
	way, named := s.waysAsked[a.Check]
	switch {
	case !named:
	case a.Proceed && a.Reason == "" && a.Approver == "user":
		way.at, way.step = se.Event.At, se.CapsuleID
		s.wayYes = way
	case !a.Proceed && !way.no && way.rail == s.wayYes.rail:
		s.wayYes = wayYes{}
	}
	if named {
		way.no = !a.Proceed
		s.waysAsked[a.Check] = way
	}
}

// wayYesBetween notes a yes that a later no to the same card takes back: that no
// is a new word.
func (s *dealState) wayYesBetween(check string) {
	if way, named := s.waysAsked[check]; named {
		way.no = false
		s.waysAsked[check] = way
	}
}

// cardNamesWay is whether a card says that a yes pays this way.
func cardNamesWay(card, rail string) bool {
	if rail == "" || rail == "simulated" {
		return false
	}
	name := strings.ReplaceAll(regexp.QuoteMeta(railName(rail)), "_", "[ _]")
	return regexp.MustCompile(`(?i)\b(on the ` + name + ` rail\b|a yes pays by ` + name + `\.)`).MatchString(card)
}

// payingParty is who a check is about.
func payingParty(s dealState, snap dealSnapshot) dealWho {
	if snap.Who == nil {
		return s.who
	}
	return overlayWho(s.who, *snap.Who)
}

// websiteOf is the whole host name of a shop's website, www. aside: another
// subdomain can be another shop. "" on a marketplace, whose website is no one
// seller's, and where no website is recorded.
func websiteOf(w dealWho, channel string) string {
	site := strings.ToLower(strings.TrimSpace(w.Domain))
	if site == "" || onMarketplace(w, channel) {
		return ""
	}
	if !strings.Contains(site, "://") {
		site = "https://" + site
	}
	u, err := url.Parse(site)
	if err != nil {
		return ""
	}
	host, err := idna.Lookup.ToASCII(strings.TrimSuffix(u.Hostname(), "."))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(host, "www.")
}

// wayAsked is what a buyer's order or payment says of the way to pay: the line
// of a question, where the person hasn't named it; or the earlier yes it rests
// on. Neither for a way they named in this deal and for a test, which pays
// nothing. An order asks no such question: its card names the way.
func (s *dealSession) wayAsked(ctx context.Context, w cli.Wording, dealID string, state dealState, snap dealSnapshot) (ask string, again *wayAgain) {
	way := state.wayOf(snap)
	rail := normRail(way.Rail)
	if !s.v1 || snap.Action != "pay" && snap.Action != "commit" || rail == "" || rail == "simulated" ||
		way.RailBy == railByPerson || state.wayYes.rail == rail || s.shopSaysTest(ctx, dealID) {
		return "", nil
	}
	if again = s.wayAsLastTime(ctx, state, snap, rail); again != nil {
		again.Say = w.Line("say.way.again", cli.V{"rail": railName(rail), "seller": cli.FirstNonEmpty(payingParty(state, snap).Name, websiteOf(payingParty(state, snap), ""))})
		return "", again
	}
	key := "card.why.way.unknown"
	if way.RailBy == railByShop {
		key = "card.why.way.shop"
	}
	if snap.Action == "pay" {
		ask = w.Line(key, cli.V{"rail": railName(rail)})
	}
	return ask, nil
}

// wayAsLastTime is the yes to this way to pay that the last settled purchase at
// this website rests on, found again in that deal's sealed records; nil where
// any part of it isn't known, so the person is asked. Only the newest purchase
// counts, and only while the shop offers this one way.
func (s *dealSession) wayAsLastTime(ctx context.Context, state dealState, snap dealSnapshot, rail string) *wayAgain {
	shop := payingParty(state, snap)
	host := websiteOf(shop, state.open.Channel)
	if host == "" || len(snap.RailsOffered) == 0 || slices.ContainsFunc(snap.RailsOffered, func(r string) bool { return normRail(r) != rail }) {
		return nil
	}
	stores, unread, err := s.readableStores(ctx)
	if err != nil || len(unread) > 0 {
		return nil
	}
	defer forgetReads(stores)
	type leg struct {
		store           *dealSession
		deal, check, at string
	}
	var legs []leg
	for _, store := range stores {
		deals, err := store.settledDeals(ctx)
		if err != nil {
			return nil
		}
		for deal, checks := range deals {
			for check, paid := range checks {
				legs = append(legs, leg{store, deal, check, paid.at})
			}
		}
	}
	slices.SortFunc(legs, func(a, b leg) int { return strings.Compare(b.at, a.at) })
	var relied, again *wayAgain
	var last leg
	for _, l := range legs {
		if again != nil && l.at != last.at {
			break
		}
		paid, then, err := l.store.paidOn(ctx, l.deal, l.check)
		if err != nil {
			return nil
		}
		if paid.host != host {
			continue
		}
		if l.at == last.at && l.deal != last.deal {
			return nil // which of two that settled in one second is newer isn't known
		}
		last = l
		if paid.rail != rail || differentContacts(shop, paid.who) {
			return nil
		}
		yes := then.wayYes
		if yes.rail == "" && paid.again != nil {
			// That purchase asked nothing either: the one before it has to qualify
			// too, down to the one that holds the yes its note names.
			if relied != nil && relied.Check != paid.again.Check {
				return nil
			}
			relied = paid.again
			continue
		}
		if yes.rail != rail || yes.host != host || relied != nil && relied.Check != yes.check || wayEnded(ctx, stores, rail, laterThan{at: yes.at, deal: l.deal, step: yes.step}) {
			return nil
		}
		if again == nil {
			again = &wayAgain{Deal: l.deal, Check: yes.check}
		}
	}
	return again
}

// paidWay is how and where a settled payment went, as its check stands.
type paidWay struct {
	rail, host string
	who        dealWho
	again      *wayAgain
}

// paidOn reads the check of a settled payment, and its deal as it stands now,
// from records that verify.
func (s *dealSession) paidOn(ctx context.Context, dealID, check string) (paid paidWay, now dealState, err error) {
	events, err := s.earlierEvents(ctx, dealID)
	if err != nil {
		return paid, now, err
	}
	i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == check && se.Event.Snapshot != nil })
	if i < 0 {
		return paid, now, cli.ErrConflict
	}
	then, err := foldDeal(events[:i])
	if err != nil {
		return paid, now, err
	}
	snap := *events[i].Event.Snapshot
	who := payingParty(then, snap)
	paid = paidWay{rail: normRail(then.wayOf(snap).Rail), host: websiteOf(who, then.open.Channel), who: who}
	for _, se := range events[i:] {
		if c := se.Event.Check; c != nil && c.Snapshot == events[i].CapsuleID {
			paid.again = c.WayAgain
		}
	}
	now, err = foldDeal(events)
	return paid, now, err
}

// differentContacts is whether both orders record contact details of the shop
// and share none.
func differentContacts(a, b dealWho) bool {
	pa, pb := perParty(counterpartyKeys(a, "")), perParty(counterpartyKeys(b, ""))
	return len(pa) > 0 && len(pb) > 0 && !sharesKey(pa, pb)
}

// laterThan is what came after a moment: in deal, after its step; in any other
// deal, unless here is set, at that second or later.
type laterThan struct {
	at, deal, step string
	here           bool
}

// wayEnded is whether the person, since then, named another way to pay or said
// no to a card that named this one. What can't be read ends it.
func wayEnded(ctx context.Context, stores []*dealSession, rail string, since laterThan) bool {
	for _, store := range stores {
		steps, err := store.v1MemorySteps(ctx, []string{"open", "change", "snapshot", "check", "approval"})
		if err != nil {
			return true
		}
		cards, saidNo, passed := map[string]string{}, map[string]bool{}, false
		for _, step := range steps {
			if since.here && step.DealID != since.deal {
				continue
			}
			var e dealEvent
			if json.Unmarshal([]byte(step.Local), &e) != nil {
				return true
			}
			if e.Check != nil {
				cards[v1EventID(step.DealID, step.N)] = e.Check.Card
			}
			newNo := false // one said again to the same card is no new word
			if a := e.Approval; a != nil {
				newNo = !a.Proceed && !saidNo[a.Check]
				saidNo[a.Check] = !a.Proceed
			}
			if step.DealID == since.deal {
				if !passed {
					passed = v1EventID(step.DealID, step.N) == since.step
					continue
				}
			} else if e.At < since.at {
				continue
			}
			for _, r := range recoursesOf(e) {
				if other := normRail(r.Rail); r.RailBy == railByPerson && other != rail && other != "simulated" {
					return true
				}
			}
			if newNo && cardNamesWay(cards[e.Approval.Check], rail) {
				return true
			}
		}
	}
	return false
}

// recoursesOf are the ways to pay a step records.
func recoursesOf(e dealEvent) (out []dealRecourse) {
	if e.Open != nil {
		out = append(out, e.Open.Recourse)
	}
	if e.Change != nil && e.Change.Recourse != nil {
		out = append(out, *e.Change.Recourse)
	}
	if e.Snapshot != nil && e.Snapshot.Recourse != nil {
		out = append(out, *e.Snapshot.Recourse)
	}
	return out
}

// wayEndedSince is why a payment no longer holds because the person, since its
// check, named another way to pay or said no to this one; "" while it holds, for
// a check sealed before this rule too. A word in this deal always counts, until a
// yes after it. One in another deal counts only where neither the person's own
// words for this deal nor a yes in it cover the way. state is the deal as the
// check read it, now as it stands.
func (s *dealSession) wayEndedSince(ctx context.Context, dealID string, state, now dealState, snap dealSnapshot, check sealedEvent) (string, error) {
	way := state.wayOf(snap)
	rail := normRail(way.Rail)
	// A yes that stands in this deal has no later word against it there (foldDeal).
	if snap.Action != "pay" || rail == "" || rail == "simulated" || now.wayYes.rail == rail || s.shopSaysTest(ctx, dealID) {
		return "", nil
	}
	here := way.RailBy == railByPerson
	stores, unread, err := s.readableStores(ctx)
	if err != nil {
		return "", err
	}
	if (len(unread) == 0 || here) && !wayEnded(ctx, stores, rail, laterThan{at: check.Event.At, deal: dealID, step: check.CapsuleID, here: here}) {
		return "", nil
	}
	return "Since this check, you named another way to pay or said no to paying by " + railName(rail) + ", or whether you did can't be read", nil
}
