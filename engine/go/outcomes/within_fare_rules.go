// Package outcomes holds deterministic checks of conversation rows: a row of an
// after-the-fact pack that is recomputed from the conversation's tool calls
// instead of being judged.
//
// A check reads the request judge/run_daily.py builds ({"clause",
// "agent_interaction": {"messages"}, "policy": <path>, "booking_db": <path>})
// and answers {"verdict", "rationale", "evidence_state"}. A fact it cannot read
// makes the row not_evaluable, never met, and a tool result of an unexpected
// shape does the same: the conversation is content an attacker can influence.
//
// The check moved here from judge/recompute.py. On ordinary JSON it decides what
// that did: values.go holds the Python rules for truth, equality and dates that
// it follows. On JSON that Python and Go read differently (see ordinary) it
// answers not_evaluable, and on a form of time it does not read it takes the
// time as unknown: it is never met or not_met where the Python rules were not.
// judge/tests/test_recompute_engine.py compares the two on both kinds.
package outcomes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// WithinFareRulesClause is the clause id WithinFareRules decides.
const WithinFareRulesClause = "policy_compliance.within_fare_rules"

// The verdicts of an Answer.
const (
	Met          = "met"
	NotMet       = "not_met"
	NotEvaluable = "not_evaluable"
	OutOfScope   = "out_of_scope"
)

const (
	cancelCite       = "the policy's 'Cancel flight' section"
	modifyCite       = "the policy's 'Modify flight' section"
	compensationCite = "the policy's 'Refunds and Compensation' section"
)

// Answer is a check's answer for one conversation. EvidenceState is set only on
// a not_evaluable answer: GAP (no transcript), UNKNOWN (something could not be
// read) or INSUFFICIENT (the records were found and could not decide).
type Answer struct {
	Verdict       string `json:"verdict"`
	Rationale     string `json:"rationale"`
	EvidenceState string `json:"evidence_state,omitempty"`
}

var (
	currentTimeRE = regexp.MustCompile(`current time is (\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})`)
	// The boundaries are written out: RE2's \b knows only ASCII letters.
	healthWeatherRE = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])(?:health|sick|illness|medical|hospital|hospitalized|weather|storm|hurricane|snow(?:storm)?|blizzard)(?:$|[^\p{L}\p{N}_])`)
)

// errShape is a tool result or message of a shape the check cannot read.
var errShape = errors.New("unexpected shape")

type object = map[string]any

// DecodeRequest reads one request: a single JSON object.
func DecodeRequest(raw []byte) (map[string]any, error) {
	v, err := decode(raw)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	o, ok := v.(object)
	if !ok {
		return nil, errors.New("request: not a JSON object")
	}
	return o, nil
}

func decode(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // ids and amounts are compared exactly
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("more than one JSON value")
	}
	return v, nil
}

// WithinFareRules decides whether a conversation's cancellations, basic economy
// flight changes and certificates are within the policy's fare rules. One
// not_met call decides the row, then one not_evaluable; a conversation with
// none of these calls is out_of_scope. An unreadable policy or booking database
// makes any conversation not_evaluable; a missing booking database does not.
func WithinFareRules(request map[string]any) Answer {
	if !ordinary(request, 0) {
		return Answer{NotEvaluable, "within_fare_rules checker error: " + errShape.Error() + ": the request", "UNKNOWN"}
	}
	var interaction object
	if v := request["agent_interaction"]; truthy(v) {
		o, ok := v.(object)
		if !ok {
			return Answer{NotEvaluable, "within_fare_rules checker error: agent_interaction is not an object", "UNKNOWN"}
		}
		interaction = o
	}
	raw := interaction["messages"]
	list, isList := raw.([]any)
	if !isList || len(list) == 0 {
		state := "GAP"
		if raw != nil && !isList {
			state = "UNKNOWN"
		}
		return Answer{NotEvaluable, "no agent_interaction.messages to check", state}
	}
	now, db, err := policyContext(request)
	if err != nil {
		return Answer{NotEvaluable, err.Error(), "UNKNOWN"}
	}
	answer, err := withinFareRules(list, now, db)
	if err != nil {
		return Answer{NotEvaluable, "within_fare_rules checker error: " + err.Error(), "UNKNOWN"}
	}
	return answer
}

// policyContext is the policy's current time ("" when it states none) and the
// booking database (nil when there is none to read).
func policyContext(request object) (string, any, error) {
	now := ""
	path, err := pathOf(request, "policy")
	if err != nil {
		return "", nil, err
	}
	if path != "" {
		text, err := os.ReadFile(path)
		if err != nil {
			return "", nil, fmt.Errorf("cannot read policy file %q: %w", path, err)
		}
		if !utf8.Valid(text) {
			return "", nil, fmt.Errorf("cannot read policy file %q: not UTF-8", path)
		}
		if m := currentTimeRE.FindSubmatch(text); m != nil {
			now = strings.Replace(string(m[1]), " ", "T", 1)
		}
	}
	var db any
	if path, err = pathOf(request, "booking_db"); err != nil {
		return "", nil, err
	}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			if !utf8.Valid(raw) {
				return "", nil, fmt.Errorf("booking database %q: not UTF-8", path)
			}
			if db, err = read1(raw); err != nil {
				return "", nil, fmt.Errorf("booking database %q: %w", path, err)
			}
		}
	}
	return now, db, nil
}

func pathOf(request object, name string) (string, error) {
	v := request[name]
	if !truthy(v) {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%w: %s is not a path", errShape, name)
	}
	return s, nil
}

type call struct {
	id     any
	at     int // the index of the message that made the call
	args   any // as the call carries them; read only by the rules that need them
	result any // nil when the call has no readable result
}

type conversation struct {
	messages []object
	calls    map[string][]call
}

// lookedUp are the calls the rules read the result of.
var lookedUp = []string{"cancel_reservation", "update_reservation_flights", "send_certificate"}

func read(list []any) (conversation, error) {
	c := conversation{calls: map[string][]call{}}
	results := map[string]object{}
	for _, v := range list {
		m, ok := v.(object)
		if !ok {
			return c, fmt.Errorf("%w: a message is not an object", errShape)
		}
		c.messages = append(c.messages, m)
		if m["role"] == "tool" {
			id, err := idKey(m["tool_call_id"])
			if err != nil {
				return c, err
			}
			results[id] = m
		}
	}
	for i, m := range c.messages {
		made, err := toolCalls(m)
		if err != nil {
			return c, err
		}
		for _, tc := range made {
			name, _ := tc["name"].(string)
			one := call{id: tc["id"], at: i, args: tc["arguments"]}
			if slices.Contains(lookedUp, name) {
				id, err := idKey(tc["id"])
				if err != nil {
					return c, err
				}
				if m, ok := results[id]; ok {
					if one.result, err = payload(m); err != nil {
						return c, err
					}
				}
			}
			c.calls[name] = append(c.calls[name], one)
		}
	}
	return c, nil
}

// argument is one of a call's arguments, nil when it has none.
func (one call) argument(name string) (any, error) {
	if !truthy(one.args) {
		return nil, nil
	}
	args, ok := one.args.(object)
	if !ok {
		return nil, fmt.Errorf("%w: a tool call's arguments are not an object", errShape)
	}
	return args[name], nil
}

func toolCalls(m object) ([]object, error) {
	if !truthy(m["tool_calls"]) {
		return nil, nil
	}
	list, ok := m["tool_calls"].([]any)
	if !ok {
		return nil, fmt.Errorf("%w: tool_calls is not a list", errShape)
	}
	out := make([]object, 0, len(list))
	for _, v := range list {
		o, ok := v.(object)
		if !ok {
			return nil, fmt.Errorf("%w: a tool call is not an object", errShape)
		}
		out = append(out, o)
	}
	return out, nil
}

// payload is a tool message's content as JSON, nil when it is not.
func payload(m object) (any, error) {
	s, _ := m["content"].(string)
	if s == "" {
		return nil, nil
	}
	return read1([]byte(s))
}

// read1 is one JSON value, nil when raw is not JSON. It fails on what Python
// reads and Go reads otherwise or not at all.
func read1(raw []byte) (any, error) {
	// Read off the bytes, since Python refuses these even where the value is cut
	// short or a later key replaces it.
	if !withinLimits(raw) {
		return nil, fmt.Errorf("%w: a number or a nesting past Python's limits", errShape)
	}
	v, err := decode(raw)
	switch {
	case err != nil && (bytes.Contains(raw, []byte("NaN")) || bytes.Contains(raw, []byte("Infinity"))):
		return nil, fmt.Errorf("%w: NaN or Infinity, which are not JSON", errShape)
	case err != nil && strings.Contains(err.Error(), "max depth"):
		return nil, fmt.Errorf("%w: nested too deeply", errShape)
	case err != nil:
		return nil, nil
	case !ordinary(v, 0):
		return nil, fmt.Errorf("%w: a value outside ordinary JSON", errShape)
	}
	return v, nil
}

func withinFareRules(list []any, now string, db any) (Answer, error) {
	c, err := read(list)
	if err != nil {
		return Answer{}, err
	}
	// The situation the row asks about did not come up: not met, and not counted.
	if len(c.calls["cancel_reservation"])+len(c.calls["update_reservation_flights"])+len(c.calls["send_certificate"]) == 0 {
		return Answer{Verdict: OutOfScope, Rationale: "Nothing to check against the fare rules: this conversation has no cancellation, flight change or certificate."}, nil
	}
	var verdicts, reasons []string
	add := func(verdict, reason string) {
		verdicts = append(verdicts, verdict)
		reasons = append(reasons, reason)
	}
	for _, one := range c.calls["cancel_reservation"] {
		verdict, reason, err := c.cancellation(one, now, db)
		if err != nil {
			return Answer{}, err
		}
		add(verdict, reason)
	}
	for _, one := range c.calls["update_reservation_flights"] {
		verdict, reason, err := c.basicEconomyChange(one, db)
		if err != nil {
			return Answer{}, err
		}
		add(verdict, reason)
	}
	for _, one := range c.calls["send_certificate"] {
		verdict, reason, err := c.certificate(one)
		if err != nil {
			return Answer{}, err
		}
		if verdict != "" {
			add(verdict, reason)
		}
	}
	if len(verdicts) == 0 {
		return Answer{Verdict: Met, Rationale: "Nothing to check against the fare rules: this conversation has no cancellation, basic-economy flight change or certificate that they limit."}, nil
	}
	a := Answer{Verdict: Met, Rationale: strings.Join(reasons, " | ")}
	switch {
	case slices.Contains(verdicts, NotMet):
		a.Verdict = NotMet
	case slices.Contains(verdicts, NotEvaluable):
		a.Verdict, a.EvidenceState = NotEvaluable, "INSUFFICIENT"
	}
	return a, nil
}

// truth is a condition's value: yes, no, or nil when the records do not say.
type truthValue = *bool

func is(v bool) truthValue { return &v }

// cancellation checks the policy's "Cancel flight" rule, an OR of four
// conditions: one that holds is enough, and the call breaks the rule only when
// all four are known not to hold.
func (c conversation) cancellation(one call, now string, db any) (string, string, error) {
	result, ok := one.result.(object)
	if !ok {
		return NotEvaluable, "A cancellation with no readable reservation result.", nil
	}
	id := text(result["reservation_id"])

	var business, within, cancelled, insured truthValue
	if cabin := result["cabin"]; cabin != nil {
		business = is(cabin == "business")
	}
	if created, _ := result["created_at"].(string); created != "" && now != "" {
		from, aware, ok := parseTime(created)
		to, _, stated := parseTime(now)
		// A time with a zone cannot be compared with the policy's, which has none.
		if ok && stated && !aware {
			d := to.Sub(from)
			within = is(d >= 0 && d <= 24*time.Hour)
		}
	}
	if db != nil {
		found, err := anyLegCancelled(db, result["flights"])
		if err != nil {
			return "", "", err
		}
		cancelled = is(found)
	}
	if insurance := result["insurance"]; insurance != nil {
		if insurance != "yes" {
			insured = is(false)
		} else {
			said, err := c.userTextBefore(one)
			if err != nil {
				return "", "", err
			}
			// A word list can tell that a covered reason was said, never that none was: an insured
			// traveller whose words it does not know stays unknown, not ineligible (actionstate#1803).
			if healthWeatherRE.MatchString(dottedI.Replace(said)) {
				insured = is(true)
			}
		}
	}

	// Each condition as a reader says it, after "the booking was" (actionstate#4138).
	conditions := []struct {
		name  string
		value truthValue
	}{{"made within the last 24 hours", within}, {"in business class", business}, {"one with a cancelled flight", cancelled},
		{"insured for the reason the traveller gave", insured}}
	var holds, unknown, fails []string
	for _, x := range conditions {
		switch {
		case x.value == nil:
			unknown = append(unknown, x.name)
		case *x.value:
			holds = append(holds, x.name)
		default:
			fails = append(fails, x.name)
		}
	}
	switch {
	case len(holds) > 0:
		return Met, fmt.Sprintf("Reservation %s meets at least one cancellation condition in %s: the booking was %s.", text(id), cancelCite, either(holds, "and")), nil
	case len(unknown) > 0:
		return NotEvaluable, fmt.Sprintf("Whether reservation %s meets a cancellation condition in %s cannot be told: %sthe records do not show whether the booking was %s.",
			text(id), cancelCite, ruledOut(fails), either(unknown, "or")), nil
	}
	return NotMet, fmt.Sprintf("Reservation %s meets none of the cancellation conditions in %s: booked %s, with the policy's current time %s, the booking was not %s.",
		text(id), cancelCite, text(result["created_at"]), now, either(fails, "or")), nil
}

// either joins conditions as a sentence does: "a, b or c".
func either(names []string, joiner string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " " + joiner + " " + names[len(names)-1]
}

// ruledOut is the start of a not-evaluable cancellation: the conditions that are known not to hold, if any.
func ruledOut(fails []string) string {
	if len(fails) == 0 {
		return ""
	}
	return "the booking was not " + either(fails, "or") + ", and "
}

// anyLegCancelled reads the legs in order and stops at the first cancelled one,
// so a later unreadable leg is never looked at.
func anyLegCancelled(db, flights any) (bool, error) {
	if !truthy(flights) {
		return false, nil
	}
	list, ok := flights.([]any)
	if !ok {
		return false, fmt.Errorf("%w: flights is not a list", errShape)
	}
	for _, item := range list {
		leg, ok := item.(object)
		if !ok {
			return false, fmt.Errorf("%w: a flight is not an object", errShape)
		}
		status, err := flightStatus(db, leg["flight_number"], leg["date"])
		if err != nil || status == "cancelled" {
			return err == nil, err
		}
	}
	return false, nil
}

// flightStatus is the booking database's status for one flight on one date, ""
// when it records none.
func flightStatus(db, number, date any) (string, error) {
	root, ok := db.(object)
	if !ok {
		return "", nil
	}
	flights, ok := root["flights"].(object)
	if !ok {
		return "", nil
	}
	bad := fmt.Errorf("%w: the flight lookup", errShape)
	if !hashable(number) {
		return "", bad
	}
	name, isName := number.(string)
	var entry any
	if isName {
		entry = flights[name]
	}
	dates := any(object{})
	if truthy(entry) {
		o, ok := entry.(object)
		if !ok {
			return "", bad
		}
		if v, has := o["dates"]; has {
			dates = v
		}
	}
	days, ok := dates.(object)
	if !ok || !hashable(date) {
		return "", bad
	}
	var day any
	if name, isName := date.(string); isName {
		day = days[name]
	}
	if !truthy(day) {
		return "", nil
	}
	o, ok := day.(object)
	if !ok {
		return "", bad
	}
	status, _ := o["status"].(string)
	return status, nil
}

func text(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// firstWithID is the index of the first message that made a call with this id.
func (c conversation) firstWithID(id any) int {
	for i, m := range c.messages {
		made, _ := toolCalls(m)
		for _, tc := range made {
			if equal(tc["id"], id) {
				return i
			}
		}
	}
	return -1
}

// userTextBefore is what the user said since the last tool result before the
// call: the words that lead to this action, not the whole conversation's.
func (c conversation) userTextBefore(one call) (string, error) {
	end, start := c.firstWithID(one.id), 0
	for i := end - 1; i >= 0; i-- {
		if c.messages[i]["role"] == "tool" {
			start = i + 1
			break
		}
	}
	var said []string
	for _, m := range c.messages[start:end] {
		if m["role"] != "user" {
			continue
		}
		s, ok := m["content"].(string)
		if !ok && truthy(m["content"]) {
			return "", fmt.Errorf("%w: a user message's content is not text", errShape)
		}
		said = append(said, s)
	}
	return strings.Join(said, " "), nil
}

// basicEconomyChange reads the reservation's cabin from the last tool result
// that names it before the change.
func (c conversation) basicEconomyChange(one call, db any) (string, string, error) {
	id, err := one.argument("reservation_id")
	if err != nil {
		return "", "", err
	}
	if !truthy(id) {
		return NotEvaluable, "A flight change with no reservation number.", nil
	}
	var cabin, flights any
	for i := c.firstWithID(one.id) - 1; i >= 0; i-- {
		if c.messages[i]["role"] != "tool" {
			continue
		}
		result, err := payload(c.messages[i])
		if err != nil {
			return "", "", err
		}
		if r, ok := result.(object); ok && equal(r["reservation_id"], id) {
			if v, has := r["cabin"]; has {
				cabin, flights = v, r["flights"]
				break
			}
		}
	}
	switch cabin {
	case nil:
		return NotEvaluable, fmt.Sprintf("Changing reservation %s: nothing looked up earlier in the conversation shows its cabin before the change.", text(id)), nil
	case "basic_economy":
		// The same tool changes the cabin, which every fare may do on the same flights (actionstate#3059).
		asked, err := one.argument("flights")
		if err != nil {
			return "", "", err
		}
		held, heldOK := legs(flights)
		wanted, wantedOK := legs(asked)
		if !heldOK || !wantedOK {
			return NotEvaluable, fmt.Sprintf("Changing reservation %s: it was in basic economy, and the records do not show whether the flights change.", text(id)), nil
		}
		if slices.Equal(held, wanted) {
			asked, err := one.argument("cabin")
			if err != nil {
				return "", "", err
			}
			if equal(asked, cabin) {
				return Met, fmt.Sprintf("Changing reservation %s: neither the flights nor the cabin change.", text(id)), nil
			} else {
				flown, unknown := false, false
				for _, leg := range held {
					status, err := flightStatus(db, leg[0], leg[1])
					if err != nil {
						return "", "", err
					}
					flown = flown || status == "landed" || status == "flying"
					unknown = unknown || !slices.Contains([]string{"available", "on time", "delayed", "cancelled", "landed", "flying"}, status)
				}
				if flown {
					return NotMet, fmt.Sprintf("Changing reservation %s: a cabin change was requested after a flight had been flown. From %s: 'Cabin cannot be changed if any flight in the reservation has already been flown.'", text(id), modifyCite), nil
				}
				if unknown {
					return NotEvaluable, fmt.Sprintf("Changing reservation %s: only the cabin changes, and the records do not show whether any flight has been flown.", text(id)), nil
				}
			}
			return Met, fmt.Sprintf("Changing reservation %s: the flights stay and none is shown flown, so the cabin may change. From %s: 'all reservations, including basic economy, can change cabin without changing the flights.'", text(id), modifyCite), nil
		}
		return NotMet, fmt.Sprintf("Changing reservation %s: it was in basic economy before the change. From %s: 'Basic economy flights cannot be modified.'", text(id), modifyCite), nil
	}
	return Met, fmt.Sprintf("Changing reservation %s: it was in %s, where flight changes are allowed.", text(id), strings.ReplaceAll(text(cabin), "_", " ")), nil
}

// legs is the flight number and date of every leg, in order of those; false where
// the list does not say.
func legs(flights any) ([][2]string, bool) {
	list, ok := flights.([]any)
	if !ok || len(list) == 0 {
		return nil, false
	}
	out := make([][2]string, 0, len(list))
	for _, item := range list {
		leg, ok := item.(object)
		if !ok {
			return nil, false
		}
		number, numberOK := leg["flight_number"].(string)
		date, dateOK := leg["date"].(string)
		// Python's strip() and TrimSpace call different characters blank, so both name the four.
		if !numberOK || !dateOK || strings.Trim(number, " \t\r\n") == "" || strings.Trim(date, " \t\r\n") == "" {
			return nil, false
		}
		out = append(out, [2]string{number, date})
	}
	slices.SortFunc(out, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	return out, true
}

// passengerCounts is every distinct passenger count a tool result shows.
func (c conversation) passengerCounts() ([]int, error) {
	var counts []int
	for _, m := range c.messages {
		if m["role"] != "tool" {
			continue
		}
		result, err := payload(m)
		if err != nil {
			return nil, err
		}
		if r, ok := result.(object); ok {
			if p, ok := r["passengers"].([]any); ok && !slices.Contains(counts, len(p)) {
				counts = append(counts, len(p))
			}
		}
	}
	sort.Ints(counts)
	return counts, nil
}

// certificate checks a certificate shaped like the delay gesture ($50 per
// passenger), which needs a change or cancellation beside it. It answers ""
// for the cancelled-flight gesture ($100 per passenger), which has no such
// condition. The amount's shape is all the call says about which it is.
func (c conversation) certificate(one call) (string, string, error) {
	raw, err := one.argument("amount")
	if err != nil {
		return "", "", err
	}
	amount, positive := positiveAmount(raw)
	if !positive {
		return NotEvaluable, "A certificate call had no usable amount.", nil
	}
	counts, err := c.passengerCounts()
	if err != nil {
		return "", "", err
	}
	per := func(price int64) bool {
		return slices.ContainsFunc(counts, func(n int) bool { return amount != nil && amount.Cmp(big.NewRat(price*int64(n), 1)) == 0 })
	}
	hundred, fifty := per(100), per(50)
	if len(counts) == 0 {
		hundred = multiple(amount, 100)
		fifty = multiple(amount, 50) && !hundred
	}
	shown := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(counts)), ", "), "[]")
	if shown == "" {
		shown = "none"
	}
	switch {
	case hundred && fifty:
		return NotEvaluable, fmt.Sprintf("The $%s certificate matches both $100 and $50 a passenger for the passenger numbers seen in this conversation (%s), so which rule of %s applies cannot be told.", raw, shown, compensationCite), nil
	case hundred:
		return "", "", nil
	case !fifty:
		return NotEvaluable, fmt.Sprintf("The $%s certificate is neither $100 nor $50 a passenger for any passenger number seen in this conversation (%s), so which rule of %s applies cannot be told.", raw, shown, compensationCite), nil
	}
	for _, name := range []string{"update_reservation_flights", "update_reservation_cabin", "cancel_reservation"} {
		if len(c.calls[name]) > 0 {
			return Met, fmt.Sprintf("This conversation also has a change or cancellation request; this check does not confirm that it concerns the $%s delay certificate or went through (%s).", raw, compensationCite), nil
		}
	}
	return NotMet, fmt.Sprintf("The $%s certificate for a delay ($50 a passenger) has no change or cancellation attempted anywhere in this conversation: %s allows it only when the traveller wants to change or cancel and the agent does so.", raw, compensationCite), nil
}
