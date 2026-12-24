package deal

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"golang.org/x/net/publicsuffix"
)

// The counterparty memory: who the user has dealt with before, across
// deals, and what the agent has told each of them. It is read from the local
// store's own steps (every deal's opening and every sealed disclosure), so
// it never drifts from them, and it never leaves the device: a check seals
// only rule tokens from it, never a name or a value.
//
// A counterparty is known by mechanical identities only: an email address,
// a phone number, a marketplace profile id, a relay address, and the
// merchant's registrable domain. A name is not an identity: two sellers can
// share one, and one seller can write it many ways. See sameParty for how
// two sets of identities are read as one party.
type dealCounterpartyMemory struct {
	// holds are the payments held on another website, and paidOn the yeses to a payment on a
	// website, in every deal (#2789): a new order on a held website asks until a later yes.
	holds  []siteEvent
	paidOn []siteEvent
	// dealt lists the other deals, each with its counterparty's identities.
	dealt []dealPartyDeal
	// received are the addresses of x402 payments that went ahead, oldest first, across deals.
	received []siteAddress
	// shops are the payments that went ahead, oldest first, across deals.
	shops []paidShop
	// told lists every disclosure given with authority: the recipient's
	// identities, the class and when.
	told []dealPartyTold
	// leaked lists every disclosure sealed with no authority (authority
	// none): never told, but a later card must not call it a first time.
	leaked []dealPartyTold
	// newProfileNoted: a paused check already said this profile had no
	// earlier counterparties.
	newProfileNoted bool
}

// newProfile reports a profile with no counterparty history at all: no other
// deal and nothing told to anyone. Every counterparty is then first-time,
// after a reinstall as much as on a first install.
func (m *dealCounterpartyMemory) newProfile() bool {
	return len(m.dealt) == 0 && len(m.told) == 0
}

type dealPartyDeal struct {
	keys []string
	deal string
}

type dealPartyTold struct {
	keys      []string
	class, at string
}

// perPartyKinds identify one party. A domain does not when the party is one
// seller among many on a platform: every marketplace stranger shares
// facebook.com.
var perPartyKinds = []string{"email", "phone", "profile_id", "relay_address"}

func perParty(keys []string) []string {
	var out []string
	for _, k := range keys {
		if slices.Contains(perPartyKinds, k[:strings.Index(k, ":")]) {
			out = append(out, k)
		}
	}
	return out
}

func sharesKey(a, b []string) bool {
	return slices.ContainsFunc(a, func(k string) bool { return slices.Contains(b, k) })
}

// shopMatches is whether a shop is the one a deny entry or an earlier deal
// names, for the retail rules: any one identity they share is a match, a
// domain included (counterpartyKeys never yields a marketplace's). A shop
// cannot get past the person's deny list or own records by naming one more
// identity in its opening; sameParty's stricter reading stays for the payee
// at checkout.
func shopMatches(a, b []string) bool { return sharesKey(a, b) }

// sameParty reads two sets of identities as one party. When either side has
// a per-party identity (an email, a phone, a profile id, a relay address),
// only those count: a stranger on the same platform is a stranger. The
// registrable domain counts only when it is the sole identity on both sides,
// as for a merchant known by its website.
func sameParty(a, b []string) bool {
	pa, pb := perParty(a), perParty(b)
	if len(pa) > 0 || len(pb) > 0 {
		return sharesKey(pa, pb)
	}
	return sharesKey(a, b)
}

// marketplaceHosts are sites where many independent sellers share one
// domain: there the domain never identifies a party, and only a per-party
// identity (a profile id, an email, a phone) does.
var marketplaceHosts = map[string]bool{
	"facebook.com": true, "craigslist.org": true, "ebay.com": true, "etsy.com": true,
	"offerup.com": true, "mercari.com": true, "poshmark.com": true, "depop.com": true,
	"vinted.com": true, "gumtree.com": true, "kijiji.ca": true, "nextdoor.com": true,
}

// counterpartyKeys are a counterparty's mechanical identities. On a
// marketplace (the deal's channel, or a known marketplace host) the domain is
// not one of them.
func counterpartyKeys(w dealWho, channel string) []string {
	var keys []string
	add := func(kind, v string) {
		if strings.TrimSpace(v) == "" {
			return
		}
		n, err := dealprofile.Normalize(kind, v)
		if err != nil {
			return
		}
		if kind == "domain" {
			if apex, err := publicsuffix.EffectiveTLDPlusOne(n); err == nil {
				n = apex
			}
			if channel == "marketplace" || marketplaceHosts[n] {
				return
			}
		}
		keys = append(keys, kind+":"+n)
	}
	add("domain", w.Domain)
	add("email", w.Email)
	add("phone", w.Phone)
	add("profile_id", w.ProfileID)
	add("relay_address", w.RelayAddress)
	return keys
}

// platformKeys are a platform's identities. A platform is known by its
// registrable domain whenever it has one, alone, so every telling to it
// (its site, its mail relay) is one party; unlike a seller on it, a
// marketplace host's domain names the platform itself. With no domain, its
// other identities.
func platformKeys(w dealWho) []string {
	if n, err := dealprofile.Normalize("domain", w.Domain); err == nil && strings.TrimSpace(w.Domain) != "" {
		if apex, err := publicsuffix.EffectiveTLDPlusOne(n); err == nil {
			n = apex
		}
		return []string{"domain:" + n}
	}
	return counterpartyKeys(w, "")
}

// recipientKeys are the identities of a share's recipient: a platform's
// own (platformKeys), else a party's on the deal's channel.
func recipientKeys(to string, w dealWho, channel string) []string {
	if to == "platform" {
		return platformKeys(w)
	}
	return counterpartyKeys(w, channel)
}

// siteEvent is a website, the deal it was seen in and when.
type siteEvent struct{ site, deal, at string }

// siteAddress is an x402 receiving address a payment on a website went to, and when.
type siteAddress struct{ site, address, at string }

// checkedPayment is what a pay check was about: the shop's name, its website and, on x402, the
// receiving address.
type checkedPayment struct {
	names                      []string
	shop, payee, site, address string
}

// stepNames are what another step may cite this one by: its Capsule id or record digest, and on
// an x-deal-v1 deal its local event id.
func stepNames(st indexedStep) []string {
	return []string{cli.FirstNonEmpty(st.CapsuleID, st.Digest), v1EventID(st.DealID, st.N)}
}

// paidShop is a shop's name and website on a payment that went ahead.
type paidShop struct{ shop, site, at string }

// firstPaidElsewhere reports whether the first payment to this shop name was on another website.
// A payment with no recorded website counts as the same shop.
func (m *dealCounterpartyMemory) firstPaidElsewhere(shop, site string) bool {
	for _, p := range m.shops {
		if sameID("payee", p.shop, shop) {
			return p.site != "" && !sameSite(p.site, site)
		}
	}
	return false
}

var receivingAddressForm = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// isReceivingAddress reports whether a payee is an x402 receiving address rather than a name.
func isReceivingAddress(payee string) bool { return receivingAddressForm.MatchString(payee) }

// paidTo is the addresses payments on site went to, oldest first.
func (m *dealCounterpartyMemory) paidTo(site string) []string {
	var out []string
	for _, r := range m.received {
		if sameSite(r.site, site) {
			out = append(out, r.address)
		}
	}
	return out
}

// heldOn is the deal whose card held a payment on site with no yes to that website since, else "".
func (m *dealCounterpartyMemory) heldOn(site string) string {
	var held siteEvent
	for _, h := range m.holds {
		if sameSite(h.site, site) && h.at >= held.at {
			held = h
		}
	}
	for _, y := range m.paidOn {
		if held.deal != "" && sameSite(y.site, site) && y.at >= held.at {
			return ""
		}
	}
	return held.deal
}

// counterpartyMemory reads the memory from every deal in the local store.
// dealID is the deal being checked: its own opening is not an earlier
// dealing, but its own earlier disclosures are earlier tellings.
func (s *dealSession) counterpartyMemory(ctx context.Context, dealID string) (_ *dealCounterpartyMemory, err error) {
	kinds := []string{"open", "disclosure", "snapshot", "check", "intent", "agent_move", "approval", "act", "message", "evidence", "change"}
	steps, err := s.index.steps(ctx, stepFilter{Kinds: kinds})
	if err != nil {
		return nil, err
	}
	// x-deal-v1 deals keep their plain steps in their local event list
	// (deal_v1_events.go): read them too, so an earlier v1 dealing or telling
	// counts as a v0 one does (xdealv1-write-path §12 item 4).
	v1, err := s.v1MemorySteps(ctx, kinds)
	if err != nil {
		return nil, err
	}
	steps = append(steps, v1...)
	// A v1 offer its writer cancelled and declared never sent is not a
	// dealing: nothing was sent and nothing paid (evidencebook#1331). Only
	// its opening and leg steps are dropped from the dealings; a telling made
	// in it still counts. A cancel without the declaration counts as before.
	unsent, err := s.v1UnsentDeals(ctx)
	if err != nil {
		return nil, err
	}
	m := &dealCounterpartyMemory{}
	opened := map[string]*dealOpen{}
	// Each deal's leg in force as its steps are read: a telling to the
	// counterparty is to that leg's, and every leg of another deal is a
	// dealing with its counterparty (deal_journey.go).
	leg := map[string]dealWho{}
	// The website each held or asked check was about, by the check's id.
	checked := map[string]string{}
	// Who each deal holds now, as its records moved it: what an older check, which recorded
	// no shop of its own, was about.
	held := map[string]dealWho{}
	dealtWith := func(id string, w dealWho) {
		leg[id], held[id] = w, w
		if id != dealID && w != (dealWho{}) && !unsent[id] {
			m.dealt = append(m.dealt, dealPartyDeal{keys: counterpartyKeys(w, opened[id].Channel), deal: id})
		}
	}
	// The checks answered no at any time: a yes taken back is none
	// (actionstate#2969).
	saidNo := map[string]bool{}
	// The x402 payments checked, and what shows one went ahead: the user's own yes to the check,
	// or the payment recorded under it. A held or refused check's address does not become known.
	checkOf := map[string]string{}
	// Saying no afterwards takes back a yes, never a payment made.
	saidYes, paid := map[string]string{}, map[string]string{}
	var asked []checkedPayment
	// Each deal's latest snapshot, which the check after it is about.
	seen := map[string]*dealSnapshot{}
	for _, st := range steps {
		var ev dealEvent
		if err = json.Unmarshal([]byte(st.Local), &ev); err != nil {
			return nil, err
		}
		switch a := ev.Approval; {
		case st.Kind != "approval" || a == nil:
		case !a.Proceed:
			saidNo[a.Check] = true
		case a.Reason == "":
			for _, name := range stepNames(st) {
				checkOf[name] = a.Check
			}
			if a.Approver == "user" {
				saidYes[a.Check] = ev.At
			}
		}
	}
	for _, st := range steps {
		id, kind := st.DealID, st.Kind
		var ev dealEvent
		if err = json.Unmarshal([]byte(st.Local), &ev); err != nil {
			return nil, err
		}
		switch {
		case kind == "approval" && ev.Approval != nil:
			// The user's own yes only: a standing authority's is none.
			if on := checked[ev.Approval.Check]; on != "" && !saidNo[ev.Approval.Check] && ev.Approval.Proceed && ev.Approval.Reason == "" && ev.Approval.Approver != "standing_intent" {
				m.paidOn = append(m.paidOn, siteEvent{site: on, deal: id, at: ev.At})
			}
		case kind == "open" && ev.Open != nil:
			opened[id] = ev.Open
			dealtWith(id, ev.Open.Who)
		case opened[id] != nil && legStartOf(ev):
			if ev.Intent != nil && ev.Intent.Who != nil {
				dealtWith(id, *ev.Intent.Who)
			} else {
				dealtWith(id, *ev.AgentMove.Who)
			}
		case kind == "message" && ev.Message != nil && ev.Message.Who != nil:
			held[id] = overlayWho(held[id], *ev.Message.Who)
		case kind == "evidence" && ev.Evidence != nil && ev.Evidence.Who != nil:
			held[id] = overlayWho(held[id], *ev.Evidence.Who)
		case kind == "change" && ev.Change != nil && ev.Change.Who != nil:
			held[id] = overlayWho(held[id], *ev.Change.Who)
		case kind == "snapshot":
			seen[id] = ev.Snapshot
		case kind == "act" && ev.Act != nil && ev.Act.Action == "pay" && ev.Act.AuthorizedBy != "":
			// Under an approval, or under the passing check itself.
			paid[cli.FirstNonEmpty(checkOf[ev.Act.AuthorizedBy], ev.Act.AuthorizedBy)] = ev.At
		case kind == "check" && ev.Check != nil:
			if snap := seen[id]; snap != nil && snap.Action == "pay" {
				who := held[id]
				if snap.Who != nil {
					who = overlayWho(who, *snap.Who)
				}
				p := checkedPayment{names: stepNames(st), shop: who.Name, site: who.Domain}
				rail := ""
				if o := opened[id]; o != nil {
					rail = o.Recourse.Rail
				}
				if snap.Recourse != nil && snap.Recourse.Rail != "" {
					rail = snap.Recourse.Rail
				}
				if to := ev.Check.Receiving; to != nil {
					p.shop, p.site, p.address = to.Shop, to.Site, to.Address
				} else if isReceivingAddress(boundPayee(*snap)) && normRail(rail) == "x402" {
					// A check sealed before the address was read apart.
					p.address = boundPayee(*snap)
				}
				if snap.Who != nil && !isReceivingAddress(snap.Who.Payee) {
					p.payee = snap.Who.Payee
				}
				asked = append(asked, p)
			}
			if on := ev.Check.Site; on != "" {
				// A yes names its check by Capsule id, or by record digest where there is none.
				checked[cli.FirstNonEmpty(st.CapsuleID, st.Digest)] = on
				if slices.ContainsFunc(ev.Check.Differences, func(d dealDifference) bool { return d.Rule == "payee_or_contact_changed" && d.Field == "domain" }) {
					m.holds = append(m.holds, siteEvent{site: on, deal: id, at: ev.At})
				}
			}
			if rc := ev.Check.Recipient; rc != nil && rc.NewProfile && ev.Check.Verdict == "pause" {
				m.newProfileNoted = true
			}
		// Only what was given with the user's rules or approval is told: a
		// disclosure sealed with no authority (authority none) is not, so it
		// never turns a later telling into a repeat. A share the user refused
		// seals no disclosure at all.
		case kind == "disclosure" && ev.Disclosure != nil && opened[id] != nil:
			keys := disclosureRecipientKeys(*ev.Disclosure, leg[id], opened[id].Channel)
			for _, f := range ev.Disclosure.Fields {
				t := dealPartyTold{keys: keys, class: f.Class, at: ev.At}
				if ev.Disclosure.AuthorizedBy == "" {
					m.leaked = append(m.leaked, t)
				} else {
					m.told = append(m.told, t)
				}
			}
		}
	}
	for _, c := range asked {
		var at, yes string
		for _, name := range c.names {
			at, yes = cli.FirstNonEmpty(at, paid[name]), cli.FirstNonEmpty(yes, saidYes[name])
		}
		if !slices.ContainsFunc(c.names, func(name string) bool { return saidNo[name] }) {
			at = cli.FirstNonEmpty(at, yes)
		}
		if at == "" {
			continue
		}
		for _, shop := range []string{c.shop, c.payee} {
			if shop != "" {
				m.shops = append(m.shops, paidShop{shop: shop, site: c.site, at: at})
			}
		}
		if c.address != "" {
			m.received = append(m.received, siteAddress{site: c.site, address: c.address, at: at})
		}
	}
	slices.SortStableFunc(m.shops, func(a, b paidShop) int { return strings.Compare(a.at, b.at) })
	slices.SortStableFunc(m.received, func(a, b siteAddress) int { return strings.Compare(a.at, b.at) })
	return m, nil
}

// disclosureRecipientKeys are the identities of whoever a disclosure went
// to: the named recipient (a platform, or anyone else), else the
// counterparty of the leg it was made in. A platform is keyed on itself,
// never on the counterparty it stands between, so its first telling and its
// approval are its own.
func disclosureRecipientKeys(d dealDisclosure, leg dealWho, channel string) []string {
	var keys []string
	if d.Who != nil {
		keys = recipientKeys(d.To, *d.Who, channel)
	}
	if namedRecipient(d.To) {
		return keys
	}
	return append(keys, counterpartyKeys(leg, channel)...)
}

// checkRecipient is who a check is about, and their identities: a share's
// named recipient (a platform by its own keys), else the counterparty as the
// check states it.
func checkRecipient(snap dealSnapshot, who dealWho, channel string) (dealWho, []string) {
	receiver := who
	if namedRecipient(snap.DisclosingTo) && snap.Recipient != nil {
		receiver = *snap.Recipient
	}
	keys := counterpartyKeys(receiver, channel)
	if snap.DisclosingTo == "platform" && snap.Recipient != nil {
		keys = platformKeys(receiver)
	}
	return receiver, keys
}

// dealTelling is what the telling memory says about a share's recipient, as
// a rules checker reads it (capsule-engine#188): the classes of the share
// already told to this party, and whether this party was told any class
// before, in this deal or another. Set by `deal check` from the memory, never
// from the input file; nil when there is no memory or the recipient has no
// identity to remember them by.
type dealTelling struct {
	Repeat     []string `json:"repeat"`
	ToldBefore bool     `json:"told_before"`
}

// telling reads the memory for a share check about this party. A repeat is
// measured per class (toldBefore); told before is over every class the
// memory holds, never whether the user dealt with them (firstTime counts
// dealings, not tellings, and leaves out the deal being checked).
func (m *dealCounterpartyMemory) telling(keys []string, disclosing []string) *dealTelling {
	if m == nil || len(keys) == 0 {
		return nil
	}
	t := &dealTelling{Repeat: []string{}}
	for _, class := range sortedClasses(disclosing) {
		if m.toldBefore(keys, class) != "" {
			t.Repeat = append(t.Repeat, class)
		}
	}
	t.ToldBefore = slices.ContainsFunc(m.told, func(told dealPartyTold) bool { return sameParty(keys, told.keys) })
	return t
}

// firstTime reports whether no other deal was opened with this party.
func (m *dealCounterpartyMemory) firstTime(keys []string) bool {
	return len(keys) == 0 || !slices.ContainsFunc(m.dealt, func(d dealPartyDeal) bool { return sameParty(keys, d.keys) })
}

// toldBefore returns when class was first disclosed to this party with
// authority, or "".
func (m *dealCounterpartyMemory) toldBefore(keys []string, class string) string {
	first := ""
	if len(keys) == 0 {
		return first
	}
	for _, t := range m.told {
		if t.class == class && sameParty(keys, t.keys) && (first == "" || t.at < first) {
			first = t.at
		}
	}
	return first
}

// leakedBefore reports whether class went to this party before with no
// authority: not told, and not a first time either.
func (m *dealCounterpartyMemory) leakedBefore(keys []string, class string) bool {
	return len(keys) > 0 && slices.ContainsFunc(m.leaked, func(t dealPartyTold) bool {
		return t.class == class && sameParty(keys, t.keys)
	})
}

// dealRecipient is what the counterparty memory says about the party a
// check is about: whether the user has dealt with them before, and, for a
// share, which classes are told to them for the first time and which again.
type dealRecipient struct {
	Name      string   `json:"name"`
	FirstTime bool     `json:"first_time"`
	First     []string `json:"first_disclosures,omitempty"`
	// Unapproved are the classes not told to them with authority that went
	// to them before without it (authority none): a pause, never called a
	// first time.
	Unapproved []string `json:"unapproved_disclosures,omitempty"`
	Repeat     []string `json:"repeat_disclosures,omitempty"`
	// NewProfile: this profile has no counterparty history yet, said once,
	// on its first pause.
	NewProfile bool `json:"new_profile,omitempty"`
}

// recipientName is how the card names them: their name, else their first
// identifier.
func recipientName(w dealWho) string {
	if strings.TrimSpace(w.Name) != "" {
		return w.Name
	}
	for _, f := range whoFields(w) {
		if strings.TrimSpace(f.value) != "" {
			return f.value
		}
	}
	return "them"
}

// disclosureAction is the point of no return that covers telling classes, or
// an error naming the class that does not fit.
func disclosureAction(classes []string) (string, error) {
	action := ""
	for _, c := range classes {
		a, ok := disclosureClasses[c]
		if !ok {
			return "", cli.InputError("disclosing names a class that is not one of name, phone, email, home_address, address, pickup_location, pickup_area, other_contact, credential, verification_code, payment_card, id_document: " + c)
		}
		if action != "" && a != action {
			return "", cli.InputError("disclosing mixes contact details and credentials: check each with its own action")
		}
		action = a
	}
	return action, nil
}

func sortedClasses(classes []string) []string {
	out := slices.Clone(classes)
	sort.Strings(out)
	return slices.Compact(out)
}

// uncheckedClass returns a class a disclosure gave that the check behind its
// approval did not name, when that check named what it was about to give.
func uncheckedClass(events []sealedEvent, approval string, fields []dealDisclosureField) string {
	snap := approvingSnapshot(events, approval)
	if snap == nil || len(snap.Disclosing) == 0 {
		return ""
	}
	for _, f := range fields {
		if !slices.Contains(snap.Disclosing, f.Class) {
			return f.Class
		}
	}
	return ""
}

// firstTellings are the classes of a disclosure that go to this recipient
// for the first time and that no approved check named: the user has not
// nodded to them, so the disclosure must not be made.
func firstTellings(events []sealedEvent, approval string, fields []dealDisclosureField, memory *dealCounterpartyMemory, keys []string) []string {
	var named []string
	if snap := approvingSnapshot(events, approval); approval != "" && snap != nil {
		named = snap.Disclosing
	}
	var out []string
	for _, f := range fields {
		if memory.toldBefore(keys, f.Class) == "" && !slices.Contains(named, f.Class) && !slices.Contains(out, f.Class) {
			out = append(out, f.Class)
		}
	}
	return out
}

// approvingSnapshot is the snapshot of the check behind an authorization:
// the check an approval answered or, in typed records, the passing check
// whose evaluation authorized the step itself (actSnapshot).
func approvingSnapshot(events []sealedEvent, approval string) *dealSnapshot {
	if approval == "" {
		return nil
	}
	if se, ok := actSnapshot(events, approval); ok {
		return se.Event.Snapshot
	}
	return nil
}

// sameRecipient reports whether the check behind approval was about the same
// party as disclosure d. A telling to the deal's counterparty matches a check
// about the counterparty (whatever identifiers the deal has); a telling to a
// platform, or to anyone else, matches only a check naming that same party
// in the same role.
func sameRecipient(events []sealedEvent, approval string, d dealDisclosure, open dealOpen) bool {
	snap := approvingSnapshot(events, approval)
	if snap == nil {
		return false
	}
	checkNamed := namedRecipient(snap.DisclosingTo) && snap.Recipient != nil
	if !namedRecipient(d.To) {
		return !checkNamed
	}
	if !checkNamed || d.Who == nil || snap.DisclosingTo != d.To {
		return false
	}
	return sameParty(recipientKeys(d.To, *d.Who, open.Channel), recipientKeys(snap.DisclosingTo, *snap.Recipient, open.Channel))
}
