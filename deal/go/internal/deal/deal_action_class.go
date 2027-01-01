package deal

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// dealTaxonomyVersion is the action-class taxonomy a new deal record's
// action_class is drawn from: version 6 of capsule-engine's
// capsule_engine/guards/action_taxonomy.json
// (github.com/action-state-group/capsule-engine at
// 7ae6b95b37a3a1c4955af90f56ae4c1c0c404aa9, file sha256
// 7563fcaeb6c192a27877fae3131bca1021526046c8976475c46eebf4fb374272, JCS sha256
// fc12eb90bc2b3c85bb49c4d3d7be8f384c6e0b8e189bc3b68a753a4f1af5cd94). A
// record sealed with an action_class also seals this version, so a reader
// resolves the class against the table that was live when it was sealed.
// Each step keeps the version it was sealed with: a step sealed under
// version 2 (at 2521ee6), version 3 (at a5e9e30), version 4 (at 5300e0b) or
// version 5 (at e5ec2c1) re-derives with its own.
//
// Versions 2 to 6 name the same classes, each with the same trigger class.
// Version 3 adds approver_role account_holder to money.purchase,
// money.subscription, booking.create and booking.modify; version 4 adds it to
// booking.cancel, data.delete, communication.publish and disclosure.personal;
// version 5 adds it to communication.send, which a seller's represent check carries;
// version 6 adds it to agreement.accept (which a seller's commit, and a
// rental's or service's commit or sign, carries), marketplace.offer (which a
// seller's offer carries, from dealOfferClassVersion; an offer sealed before
// is external_commitment.other) and marketplace.sale (which no deal record
// carries). approver_role says who approves, not what a class covers, so the
// mapping below is the same under all five.
const dealTaxonomyVersion = "6"

// The taxonomy-v6 classes a deal record can carry. Each is a row of
// action_taxonomy.json at 7ae6b95; none is invented here.
const (
	classMoneyPurchase       = "money.purchase"
	classMoneyRefund         = "money.refund"
	classBookingCreate       = "booking.create"
	classBookingCancel       = "booking.cancel"
	classAgreementAccept     = "agreement.accept"
	classDisclosurePersonal  = "disclosure.personal"
	classDisclosureSecret    = "disclosure.secret"
	classExternalCommitOther = "external_commitment.other"
	classMarketplaceOffer    = "marketplace.offer"
	classCommunicationSend   = "communication.send"
	// classCommunicationPublish is a sale's listing post: the agent
	// publishing the user's words to everyone on a platform.
	classCommunicationPublish = "communication.publish"
)

// dealOfferClassVersion marks a step whose seller's offer is classed
// marketplace.offer, the class a seller's rules key on (taxonomy version 6
// already has it; no taxonomy change). A step sealed before has none and
// re-derives its offer as external_commitment.other, unchanged.
const dealOfferClassVersion = "1"

// dealActionClasses maps a deal action, per deal type, to its taxonomy-v6
// class. A cancel is mapped here only for a cancel that returns no money; one
// that returns money is classed by dealActionClass. A pair absent from the
// table (a deal type or action added later) is classed
// external_commitment.other, never left without a class: a record with no
// class is one a cap cannot select.
var dealActionClasses = map[string]map[string]string{
	"purchase": {
		"pay":    classMoneyPurchase,
		"commit": classMoneyPurchase, // placing an order commits to paying for it
		"cancel": classExternalCommitOther,
	},
	"rental": {
		"pay":    classMoneyPurchase,
		"commit": classAgreementAccept,
		"sign":   classAgreementAccept,
		"cancel": classExternalCommitOther,
	},
	"booking": {
		"pay":    classBookingCreate,
		"commit": classBookingCreate,
		"cancel": classBookingCancel,
	},
	"service": {
		"pay":    classMoneyPurchase,
		"commit": classAgreementAccept,
		"sign":   classAgreementAccept,
		"cancel": classExternalCommitOther,
	},
}

// dealActionClass is the taxonomy-v6 class of a deal action. direction is the
// way its amount moved (actDirection): a cancel whose amount returns a sealed
// payment ("in") is a refund, money arriving rather than leaving, whatever the
// deal type. The two disclosures are classed by what is given, in every deal
// type.
func dealActionClass(dealType, action, direction string) string {
	switch {
	case action == "cancel" && direction == "in":
		return classMoneyRefund
	case action == "share_contact":
		return classDisclosurePersonal
	case action == "share_credentials":
		return classDisclosureSecret
	}
	if class, ok := dealActionClasses[dealType][action]; ok {
		return class
	}
	return classExternalCommitOther
}

// dealRoleActionClass is dealActionClass for the side of the deal the user is
// on. A seller's commit accepts an agreement to be paid: money comes in, so
// it is agreement.accept in every deal type, never a purchase or booking a
// cap would count.
func dealRoleActionClass(role, dealType, action, direction string) string {
	if role == dealRoleSeller && action == "commit" {
		return classAgreementAccept
	}
	// A seller's agent telling the buyer something: the taxonomy has no
	// representation class yet (capsule-engine#171), so it is the agent
	// communicating with the counterparty.
	if action == representAction {
		return classCommunicationSend
	}
	if action == postAction {
		return classCommunicationPublish
	}
	return dealActionClass(dealType, action, direction)
}

// dealRoleSpendMinor is dealSpendMinor for the side of the deal the user is
// on: a seller's commit is money in, so its spend is 0, and a weekly total
// never counts a sale.
func dealRoleSpendMinor(role, action, direction string, amount *int64) (int64, bool) {
	if role == dealRoleSeller && action == "commit" {
		return 0, true
	}
	return dealSpendMinor(action, direction, amount)
}

// dealSpendMinor is the amount of an action a spend cap evaluates, sealed as
// spend_minor beside its class: what the action pays out. Stopping a
// commitment is never spend, so every cancel is 0, whether it returns a
// payment, returns part of one, or costs a fee (a fee is recorded as its own
// fee_minor, and no cap evaluates it). Any other action spends its amount,
// unless it moved money in. An offer is a seller's proposal: its amount is
// what the buyer would pay, never the user's spend. With no amount and no
// cancel, there is none.
func dealSpendMinor(action, direction string, amount *int64) (int64, bool) {
	switch {
	case action == "cancel", action == offerAction, action == representAction, action == postAction:
		return 0, true
	case amount == nil || direction == "in":
		return 0, false
	}
	return *amount, true
}

// checkAuthorizedMax holds a check's authorized maximum to its shape, and
// fails safe: a pay on a rail that can hold more than it charges (a card, a
// wallet, PayPal, or any rail not known to be holdless) must state the most
// it may take, since a limit binds that, not the expected charge.
func checkAuthorizedMax(snap dealSnapshot, dealRail string) error {
	if m := snap.AuthorizedMaxMinor; m != nil {
		switch {
		case snap.Action != "pay":
			return cli.InputError("authorized_max_minor is the most a payment may take: only a pay carries one")
		case *m < 0:
			return cli.InputError("authorized_max_minor must not be negative")
		case snap.AmountMinor != nil && *m < *snap.AmountMinor:
			return cli.InputError(fmt.Sprintf("authorized_max_minor (%d) is less than amount_minor (%d): it is the most the payment may take, so at least the expected charge", *m, *snap.AmountMinor))
		}
		return nil
	}
	if snap.Action != "pay" {
		return nil
	}
	rail := dealRail
	if snap.Recourse != nil && snap.Recourse.Rail != "" {
		rail = snap.Recourse.Rail
	}
	// A bank transfer or an invoice is pushed by the payer: it takes what is
	// sent and no more.
	if railsWithoutRecourse[normRail(rail)] || namesAnAccount(rail) {
		return nil
	}
	return cli.InputError(needsAuthorizedMax(rail))
}

// needsAuthorizedMax refuses a payment by rail that states no maximum. A rail
// that is not a known one is not repeated: it is whatever the caller wrote.
func needsAuthorizedMax(rail string) string {
	name, known := railNames[normRail(rail)]
	switch {
	case strings.TrimSpace(rail) == "":
		name = "an unstated rail"
	case !known && slices.Contains([]string{"invoice", "simulated", "wallet"}, normRail(rail)):
		name = normRail(rail)
	case !known:
		name = "the rail stated"
	}
	return "a pay by " + name + " must state authorized_max_minor: the most the payment may take, as the approval or the card hold shows it (the same as amount_minor when no larger maximum is shown)"
}

// railSource is where the rail comes from, said wherever one is asked for: an
// agent told only that it is missing fills in a guess (actionstate#4502).
const (
	railSource     = "only as the shop's page or the person states it: when neither does, ask the person, never fill it in"
	wayToPayMember = `"recourse": {"rail": ..., "refundable": ...}, the rail ` + railSource + `, and refundable only as the checkout or the shop's terms state it, else left out`
)

// The refusals of a single missing or misplaced member of a check's input.
const (
	needsWayToPay     = `a pay check needs the way it is paid: ` + wayToPayMember
	needsDisclosing   = `a share_contact check needs "disclosing": the class of every field about to be given, for example ["name","email","address"]`
	needsDisclosingTo = `a share check needs "disclosing_to": "counterparty" (the deal's counterparty), "platform" (a marketplace, booking site or mail relay, with a recipient) or "other" (with a recipient)`
	websiteAgeInCheck = "record the website's age as evidence, not in the check"
	paymentRefOnV0    = "payment_ref goes on an x-deal-v1 deal's pay check; this deal is an x-deal-v0 deal"
)

// correctableInput ends every refusal of a check's input that came before the
// check was recorded, and no other text: by it an agent tells an
// input it can correct from a pause, the payment gate or a refusal to seal
// (actionstate#4289).
const correctableInput = " No check was recorded. This is an input to correct."

// missingMember is one member a check's input lacks: alone is the refusal when
// nothing else is at fault, brief its words beside others.
type missingMember struct{ alone, brief string }

// checkInputRefusal refuses a check whose input misses members or has wrong
// ones, all in one message, or returns nil. It reads only the input and the
// deal, and repeats no text of the input that is not a word of the format.
// undecoded is what the input's reading already found, or "".
func checkInputRefusal(snap dealSnapshot, raw []byte, undecoded string, state dealState, events []sealedEvent, v1 bool) error {
	missing, wrong := missingFromCheck(snap, state, v1), wrongInCheck(snap, raw, state, events, v1)
	if undecoded != "" {
		wrong = append([]string{undecoded}, wrong...)
	}
	switch {
	case len(missing)+len(wrong) == 0:
		return nil
	case len(wrong) == 0 && len(missing) == 1:
		return inputToCorrect(missing[0].alone)
	case len(missing) == 0 && len(wrong) == 1:
		return inputToCorrect(wrong[0])
	}
	var text []string
	if len(missing) > 0 {
		briefs := make([]string, len(missing))
		for i, m := range missing {
			briefs[i] = m.brief
		}
		text = append(text, "a "+snap.Action+" check needs "+strings.Join(briefs, "; ")+".")
	}
	if len(wrong) > 0 {
		for i, w := range wrong {
			wrong[i] = strings.TrimSuffix(w, ".")
		}
		text = append(text, "Wrong as given: "+strings.Join(wrong, "; ")+".")
	}
	return inputToCorrect(strings.Join(text, " "))
}

// inputToCorrect is a refusal of the input itself.
func inputToCorrect(why string) error {
	return cli.InputError(strings.TrimSuffix(why, ".") + "." + correctableInput)
}

// refuseInput prints the result of a refusal checkInputRefusal or
// decodeCheckInput made and returns it. The core's own error object would tell
// the agent to hold and give it a sentence for the person; this one is the
// agent's to correct, and is silent.
func refuseInput(c *cobra.Command, dealID string, err error) error {
	result := map[string]any{"proceed": false, "error": cli.SafeError(err), "retryable": true}
	if dealID != "" {
		result["deal_id"] = dealID
	}
	return errors.Join(cli.Output(c, result), err)
}

// missingFromCheck are the members a check input has to state and does not.
func missingFromCheck(snap dealSnapshot, state dealState, v1 bool) (out []missingMember) {
	add := func(alone, brief string) { out = append(out, missingMember{alone, brief}) }
	if strings.HasPrefix(snap.Action, "share_") {
		if snap.Action == "share_contact" && len(snap.Disclosing) == 0 {
			add(needsDisclosing, `"disclosing", the class of every field about to be given, such as ["name","address"]`)
		}
		if snap.DisclosingTo == "" {
			add(needsDisclosingTo, `"disclosing_to", who receives them: "counterparty", "platform" or "other"`)
		}
		if namedRecipient(snap.DisclosingTo) && (snap.Recipient == nil || len(recipientKeys(snap.DisclosingTo, *snap.Recipient, "")) == 0) {
			add(`"disclosing_to": "`+snap.DisclosingTo+`" needs a recipient with a phone, email, profile id, reply address or website, so the approval names who it is for`,
				`"recipient", who they are: a phone, email, profile id, reply address or website`)
		}
		return out
	}
	if snap.Action != "pay" {
		return nil
	}
	rail := state.wayToPay().Rail
	if snap.Recourse != nil && snap.Recourse.Rail != "" {
		rail = snap.Recourse.Rail
	}
	if rail == "" {
		add(needsWayToPay, "the way it is paid: "+wayToPayMember)
	}
	if v1 && strings.TrimSpace(snap.PaymentRef) == "" && !snap.PaymentRefAfterPayment {
		add(needsPaymentRef, `"payment_ref", the reference fixed before paying, such as the invoice's order number, or "payment_ref_after_payment": true when none is shown yet`)
	}
	// What an agreement states is compared with the amount, so it is stated.
	// A check that states a maximum is of a payment to be sent, and nothing
	// is sent on a check with no amount.
	if snap.AmountMinor == nil && (state.open.agreedTotal != nil || v1 && snap.AuthorizedMaxMinor != nil) {
		add("a pay check needs \"amount_minor\", the amount this payment charges", `"amount_minor", the amount this payment charges`)
	}
	if snap.AuthorizedMaxMinor == nil && !railsWithoutRecourse[normRail(rail)] {
		add(needsAuthorizedMax(rail), `"authorized_max_minor", the most the payment may take, the same as amount_minor when no larger maximum is shown`)
	}
	// With an account agreed, the one thing checkStatedAccount refuses is a
	// check that states none.
	if strings.TrimSpace(state.agreed.Conditions[bankAccountCondition]) != "" {
		if err := checkStatedAccount(snap, state, rail); err != nil {
			add(cli.SafeError(err), `"terms.conditions.bank_account", the account the invoice states, or "" when it names none`)
		}
	}
	return out
}

// wrongInCheck are the members a check input states and may not, or not so.
func wrongInCheck(snap dealSnapshot, raw []byte, state dealState, events []sealedEvent, v1 bool) (out []string) {
	add := func(s string) { out = append(out, s) }
	refused := func(err error) {
		if err != nil {
			add(cli.SafeError(err))
		}
	}
	refused(checkStatedQuantity(raw))
	switch {
	case !v1:
		if snap.PaymentRef != "" || snap.PaymentRefAfterPayment {
			add(paymentRefOnV0)
		}
	case snap.Action == offerAction, snap.Action == "pay" && strings.TrimSpace(snap.PaymentRef) == "" && !snap.PaymentRefAfterPayment:
		// An offer is another command, and a missing reference is named above.
	case snap.Action == "pay":
		given := snap
		refused(v1CheckInput(&given))
	default:
		// Each of the two is at fault by itself here.
		ref, after := snap, snap
		ref.PaymentRefAfterPayment, after.PaymentRef = false, ""
		refused(v1CheckInput(&ref))
		refused(v1CheckInput(&after))
	}
	refused(checkFee(snap.Action, snap.FeeMinor))
	refused(railByRefused(snap.Recourse))
	if snap.AuthorizedMaxMinor != nil {
		refused(checkAuthorizedMax(snap, state.wayToPay().Rail))
	}
	refused(checkCounterpartyClass(snap, events))
	if t := snap.Terms; t != nil {
		handover := strings.ToLower(strings.TrimSpace(t.Handover))
		if handover != "" && !slices.Contains(dealHandovers, handover) {
			add("terms.handover must be in_person or shipped")
		} else {
			refused(sellersHandover(dealRole(events), snap.Action == offerAction || snap.Action == "commit", &dealTerms{Handover: handover}))
		}
		bad := 0
		for k := range t.Conditions {
			if !tokenPattern.MatchString(k) {
				bad++
			}
		}
		if bad > 0 {
			add(fmt.Sprintf("condition names must be lowercase words joined by _: %d in terms.conditions are not", bad))
		}
		refused(checkAccountInput(t))
	}
	agreed := strings.TrimSpace(state.agreed.Conditions[bankAccountCondition])
	switch {
	case agreed == "" && snap.Action == "pay":
		refused(checkStatedAccount(snap, state, state.wayToPay().Rail))
	case snap.Terms != nil && (snap.Action == "pay" || snap.Action == "commit"):
		// A bank's name would read as a change of the account.
		v := strings.TrimSpace(snap.Terms.Conditions[bankAccountCondition])
		if v != "" && !isAccountValue(v) && !strings.EqualFold(v, agreed) {
			paper := "invoice"
			if snap.Action == "commit" {
				paper = "seller's confirmation"
			}
			add(`the bank account named is not an account number; "terms.conditions.bank_account" takes the number the ` + paper + ` states, or "" when it names none`)
		}
	}
	if snap.Who != nil && snap.Who.DomainAgeDays != nil {
		add(websiteAgeInCheck)
	}
	return append(out, wrongDisclosing(snap)...)
}

// decodeCheckInput reads a check's input. Every member this command does not
// know and every value of the wrong type, at any depth, is named in undecoded
// and left out of snap. Anything else wrong with the JSON is the error.
func decodeCheckInput(raw []byte, snap *dealSnapshot) (undecoded string, err error) {
	first := cli.DecodeJSONAs("--input", raw, snap)
	if first == nil {
		return "", nil
	}
	if !json.Valid(raw) || members(raw) == nil {
		return "", first
	}
	var found inputFaults
	rest, _ := found.keep(raw, func(v string) string { return v }, "")
	*snap = dealSnapshot{}
	if len(found.unknown)+len(found.mistyped)+found.unnamed == 0 || json.Unmarshal(rest, snap) != nil {
		return "", first
	}
	faults := found.mistyped
	if found.unnamed > 0 {
		found.unknown = append(found.unknown, fmt.Sprintf("%d whose name is not a field's", found.unnamed))
	}
	if len(found.unknown) > 0 {
		faults = append(faults, "--input has a field this command does not accept: "+strings.Join(found.unknown, ", ")+" (run the command with --help to see the fields it accepts)")
	}
	return strings.Join(faults, "; "), nil
}

// inputFaults are the members of a check's input that dealSnapshot cannot read.
type inputFaults struct {
	unknown  []string // paths
	unnamed  int      // unknown ones whose name is no plain word: it may be a value put in the wrong place
	mistyped []string // what each takes
}

// readsAsInput is the decoder's own answer on a whole input.
func readsAsInput(input string) error {
	dec := json.NewDecoder(strings.NewReader(input))
	dec.DisallowUnknownFields()
	return dec.Decode(&dealSnapshot{})
}

// members are the members of a JSON object, nil for any other value.
func members(v json.RawMessage) (object map[string]json.RawMessage) {
	if json.Unmarshal(v, &object) != nil {
		return nil
	}
	return object
}

// keep is v without the members the input cannot take there; ok is whether v
// itself is of the type it takes. The decoder decides each: in puts a value at
// v's place in an input that holds nothing else.
func (f *inputFaults) keep(v json.RawMessage, in func(string) string, at string) (kept json.RawMessage, ok bool) {
	if readsAsInput(in(string(v))) == nil {
		return v, true
	}
	var list []json.RawMessage
	object := members(v)
	switch {
	case object != nil && readsAsInput(in("{}")) == nil:
		var out []string
		// Any name is taken where names are the person's own, as in conditions:
		// such a name is shown only when it is a plain word. A field's name is known.
		anyName := readsAsInput(in(`{"no_field_has_this_name":null}`)) == nil
		for _, k := range slices.Sorted(maps.Keys(object)) {
			name, _ := json.Marshal(k)
			member := func(v string) string { return in("{" + string(name) + ":" + v + "}") }
			path := inputPath(at, k)
			if anyName && !showableName(k) {
				path = "a member of " + at
			}
			if readsAsInput(member("null")) == nil {
				if e, ok := f.keep(object[k], member, path); ok {
					out = append(out, string(name)+":"+string(e))
				}
			} else if showableName(k) {
				f.unknown = append(f.unknown, path)
			} else {
				f.unnamed++
			}
		}
		return json.RawMessage("{" + strings.Join(out, ",") + "}"), true
	case json.Unmarshal(v, &list) == nil && list != nil && readsAsInput(in("[]")) == nil:
		var out []string
		for i, e := range list {
			if e, ok := f.keep(e, func(v string) string { return in("[" + v + "]") }, fmt.Sprintf("%s[%d]", at, i)); ok {
				out = append(out, string(e))
			}
		}
		return json.RawMessage("[" + strings.Join(out, ",") + "]"), true
	}
	f.mistyped = append(f.mistyped, at+" is of the wrong type: it takes "+jsonTypeName(readsAsInput(in(string(v)))))
	return nil, false
}

func inputPath(at, name string) string { return strings.TrimPrefix(at+"."+name, ".") }

// showableName is whether an unknown member's name may be shown.
func showableName(k string) bool { return tokenPattern.MatchString(k) && !manyDigits.MatchString(k) }

// jsonTypeName is the JSON a member takes, in words, from the decoder's refusal
// of what it was given.
func jsonTypeName(err error) string {
	wrong, ok := errors.AsType[*json.UnmarshalTypeError](err)
	if !ok {
		return "another kind of value"
	}
	switch wrong.Type.Kind().String() {
	case "string":
		return "text in quotes"
	case "bool":
		return "true or false, without quotes"
	case "slice":
		return "a list, in [ ]"
	case "struct", "map":
		return "an object, in { }"
	case "int", "int64":
		return "a whole number, without quotes"
	}
	return "another kind of value"
}

// wrongDisclosing is what is wrong in the classes a check is about to give and
// in who receives them.
func wrongDisclosing(snap dealSnapshot) (out []string) {
	unknown := 0
	var classes []string
	for _, c := range snap.Disclosing {
		c = strings.ToLower(strings.TrimSpace(c))
		if _, ok := disclosureClasses[c]; !ok {
			unknown++
			continue
		}
		classes = append(classes, c)
	}
	if unknown > 0 {
		out = append(out, fmt.Sprintf("disclosing names a class that is not one of name, phone, email, home_address, address, pickup_location, pickup_area, other_contact, credential, verification_code, payment_card, id_document (%d here): it takes the class of each field, never its value", unknown))
	}
	if len(classes) > 0 {
		action, err := disclosureAction(classes)
		switch {
		case err != nil:
			out = append(out, cli.SafeError(err))
		// The order's own pay check may name what the seller is given to send
		// it, so one yes covers both (actionstate#4312).
		case action != snap.Action && !paysAndTells(snap, action):
			out = append(out, "disclosing "+strings.Join(sortedClasses(classes), ", ")+" goes with action "+action)
		}
	}
	switch share := strings.HasPrefix(snap.Action, "share_"); {
	case paysAndTells(snap, "share_contact"):
		if snap.DisclosingTo != "counterparty" {
			out = append(out, `a pay check that discloses tells the order's seller only: "disclosing_to": "counterparty"; check a telling to anyone else on its own`)
		}
		if snap.Recipient != nil {
			out = append(out, `a pay check that discloses takes no "recipient": leave it out`)
		}
	case !share && (snap.DisclosingTo != "" || snap.Recipient != nil):
		out = append(out, "disclosing_to and recipient go with a share check")
	case share && snap.DisclosingTo == "counterparty" && snap.Recipient != nil:
		out = append(out, `recipient goes with "disclosing_to": "platform" or "other"; a telling to the counterparty is about the deal's own counterparty`)
	case share && snap.DisclosingTo != "" && snap.DisclosingTo != "counterparty" && !namedRecipient(snap.DisclosingTo):
		out = append(out, "disclosing_to must be counterparty, platform or other")
	}
	return out
}

// checkFee refuses a fee on anything but a cancel, or a negative one.
func checkFee(action string, fee *int64) error {
	if fee == nil {
		return nil
	}
	if action != "cancel" {
		return cli.InputError("fee_minor is a cancellation fee: only a cancel carries one")
	}
	if *fee < 0 {
		return cli.InputError("fee_minor must not be negative")
	}
	return nil
}

// dealReversesRefVersion marks a step whose refund check carries
// reverses_ref: the pay act the refund reverses, by its record digest, in the
// typed reference shape (typedRef). It is the same act, by the same digest,
// as the refund act's refs[rel=reverses] (a deal-record reference), so a
// reader can key a refund on what it reverses before the act is sealed. A
// partial cancel reverses no sealed payment and carries none.
const dealReversesRefVersion = "1"

// sealCancelAmount states a cancel's amount in a sealed record so that nothing
// reads it as money paid out. A cancel with an amount carries direction "in".
// An amount that returns a sealed payment stays amount_minor: the refund, the
// pay it reverses named by reverses. Any other amount (part of a payment, or
// one that matches none) moves to cancelled_amount_minor, which states what
// the cancel was about and is neither money moved nor spend.
func sealCancelAmount(m map[string]interface{}, direction string) {
	amount, ok := m["amount_minor"]
	if !ok {
		return
	}
	if direction != "in" {
		delete(m, "amount_minor")
		m["cancelled_amount_minor"] = amount
	}
	m["direction"] = "in"
}

// checkCounterpartyClass refuses a counterparty_class the profile cannot
// carry: only a pay check states how the deal was paid (x-deal-v0
// PROFILE.md section 1), only one of SH's three values means anything, and
// only one check of a deal states it.
func checkCounterpartyClass(snap dealSnapshot, events []sealedEvent) error {
	if snap.CounterpartyClass == "" {
		return nil
	}
	if snap.Action != "pay" {
		return cli.InputError(`"counterparty_class" is stated on a pay check only: it says what kind of party the payment goes to`)
	}
	if !slices.Contains(standardhistory.CounterpartyClasses, snap.CounterpartyClass) {
		return cli.InputError(`"counterparty_class" must be one of ` + strings.Join(standardhistory.CounterpartyClasses, ", "))
	}
	// SH §7: a deal whose records carry the member on two or more records
	// lacks it, so a second statement would unsay the first.
	for _, e := range events {
		if e.Event.Kind == "snapshot" && e.Event.Snapshot != nil && e.Event.Snapshot.CounterpartyClass != "" {
			return cli.InputError(`"counterparty_class" is already stated on an earlier check of this deal (` + e.CapsuleID + `): state it once, on the first pay check, and leave it out of later ones`)
		}
	}
	return nil
}
