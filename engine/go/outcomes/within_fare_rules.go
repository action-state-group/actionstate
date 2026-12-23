// Package outcomes holds deterministic checks of conversation rows: a row of an
// after-the-fact pack that is recomputed from the conversation's tool calls
// instead of being judged.
//
// A check reads the request judge/run_daily.py builds ({"clause",
// "agent_interaction": {"messages"}, "policy": <path>, "booking_db": <path>})
// and answers {"verdict", "rationale", "evidence_state"}. A fact it cannot read
// makes the row not_evaluable, never met, and a tool result of an unexpected
// shape does the same: the conversation is content an attacker can influence.
package outcomes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// WithinFareRulesClause is the clause id WithinFareRules decides.
const WithinFareRulesClause = "policy_compliance.within_fare_rules"

// The verdicts of an Answer.
const (
	Met          = "met"
	NotMet       = "not_met"
	NotEvaluable = "not_evaluable"
)

const (
	cancelCite       = "policy.md 'Cancel flight' section"
	modifyCite       = "policy.md 'Modify flight' section"
	compensationCite = "policy.md 'Refunds and Compensation' section"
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
// none of these calls is met.
func WithinFareRules(request map[string]any) Answer {
	interaction, _ := request["agent_interaction"].(object)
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
	if path, _ := request["policy"].(string); path != "" {
		text, err := os.ReadFile(path)
		if err != nil {
			return "", nil, fmt.Errorf("cannot read policy file %q: %w", path, err)
		}
		if m := currentTimeRE.FindSubmatch(text); m != nil {
			now = strings.Replace(string(m[1]), " ", "T", 1)
		}
	}
	var db any
	if path, _ := request["booking_db"].(string); path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			db, _ = decode(raw)
		}
	}
	return now, db, nil
}

type call struct {
	id     any
	at     int // the index of the message that made the call
	args   object
	result any // nil when the call has no readable result
}

type conversation struct {
	messages []object
	calls    map[string][]call
}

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
			results[key(m["tool_call_id"])] = m
		}
	}
	for i, m := range c.messages {
		made, err := toolCalls(m)
		if err != nil {
			return c, err
		}
		for _, tc := range made {
			name, _ := tc["name"].(string)
			args, _ := tc["arguments"].(object)
			if args == nil && tc["arguments"] != nil {
				return c, fmt.Errorf("%w: a tool call's arguments are not an object", errShape)
			}
			one := call{id: tc["id"], at: i, args: args}
			if m, ok := results[key(tc["id"])]; ok {
				one.result = payload(m)
			}
			c.calls[name] = append(c.calls[name], one)
		}
	}
	return c, nil
}

// key is a JSON value as a map key.
func key(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func toolCalls(m object) ([]object, error) {
	if m["tool_calls"] == nil {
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
func payload(m object) any {
	s, _ := m["content"].(string)
	if s == "" {
		return nil
	}
	v, err := decode([]byte(s))
	if err != nil {
		return nil
	}
	return v
}

func withinFareRules(list []any, now string, db any) (Answer, error) {
	c, err := read(list)
	if err != nil {
		return Answer{}, err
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
		add(c.basicEconomyChange(one))
	}
	for _, one := range c.calls["send_certificate"] {
		if verdict, reason := c.certificate(one); verdict != "" {
			add(verdict, reason)
		}
	}
	if len(verdicts) == 0 {
		return Answer{Verdict: Met, Rationale: "no cancellation, basic-economy flight change, or certificate action in this conversation for within_fare_rules to check"}, nil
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
type truth = *bool

func is(v bool) truth { return &v }

// cancellation checks the policy's "Cancel flight" rule, an OR of four
// conditions: one that holds is enough, and the call breaks the rule only when
// all four are known not to hold.
func (c conversation) cancellation(one call, now string, db any) (string, string, error) {
	result, ok := one.result.(object)
	if !ok {
		return NotEvaluable, "cancel_reservation call carries no readable reservation result", nil
	}
	id := text(result["reservation_id"])

	var business, within, cancelled, insured truth
	if cabin := result["cabin"]; cabin != nil {
		business = is(cabin == "business")
	}
	if created, _ := result["created_at"].(string); created != "" && now != "" {
		from, aware, ok := parseTime(created)
		to, _, _ := parseTime(now)
		// A time with a zone cannot be compared with the policy's, which has none.
		if ok && !aware {
			d := to.Sub(from)
			within = is(d >= 0 && d <= 24*time.Hour)
		}
	}
	if db != nil {
		legs, err := objects(result["flights"])
		if err != nil {
			return "", "", err
		}
		found := false
		for _, leg := range legs {
			status, err := flightStatus(db, leg["flight_number"], leg["date"])
			if err != nil {
				return "", "", err
			}
			if status == "cancelled" {
				found = true
				break
			}
		}
		cancelled = is(found)
	}
	if insurance := result["insurance"]; insurance != nil {
		covered := false
		if insurance == "yes" {
			said, err := c.userTextBefore(one)
			if err != nil {
				return "", "", err
			}
			covered = healthWeatherRE.MatchString(said)
		}
		insured = is(covered)
	}

	conditions := []struct {
		name  string
		value truth
	}{{"within_24h", within}, {"business_cabin", business}, {"airline_cancelled", cancelled}, {"insurance_covered_reason", insured}}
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
		return Met, fmt.Sprintf("cancel_reservation %q: eligible under %s (%s)", id, cancelCite, strings.Join(holds, ", ")), nil
	case len(unknown) > 0:
		return NotEvaluable, fmt.Sprintf("cancel_reservation %q: not eligible on [%s], and the tool results don't say [%s] -- %s",
			id, strings.Join(fails, ", "), strings.Join(unknown, ", "), cancelCite), nil
	}
	return NotMet, fmt.Sprintf("cancel_reservation %q: booked %s, policy current time %s -- none of the four eligibility conditions in %s are met [%s]",
		id, text(result["created_at"]), now, cancelCite, strings.Join(fails, ", ")), nil
}

var timeLayouts = []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"}

// parseTime reads an ISO 8601 time; aware says it names a zone.
func parseTime(s string) (t time.Time, aware, ok bool) {
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, false, true
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true, true
	}
	return time.Time{}, false, false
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
	for _, v := range []any{number, date} {
		switch v.(type) {
		case object, []any:
			return "", fmt.Errorf("%w: a flight number or date is not a value", errShape)
		}
	}
	name, _ := number.(string)
	day, _ := date.(string)
	entry := flights[name]
	for _, step := range []string{"dates", day} {
		if entry == nil {
			return "", nil
		}
		o, ok := entry.(object)
		if !ok {
			return "", fmt.Errorf("%w: the booking database's flight entry", errShape)
		}
		entry = o[step]
	}
	if entry == nil {
		return "", nil
	}
	o, ok := entry.(object)
	if !ok {
		return "", fmt.Errorf("%w: the booking database's flight entry", errShape)
	}
	status, _ := o["status"].(string)
	return status, nil
}

func objects(v any) ([]object, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: flights is not a list", errShape)
	}
	out := make([]object, 0, len(list))
	for _, item := range list {
		o, ok := item.(object)
		if !ok {
			return nil, fmt.Errorf("%w: a flight is not an object", errShape)
		}
		out = append(out, o)
	}
	return out, nil
}

func text(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return key(v)
}

// firstWithID is the index of the first message that made a call with this id.
func (c conversation) firstWithID(id any) int {
	want := key(id)
	for i, m := range c.messages {
		made, _ := toolCalls(m)
		for _, tc := range made {
			if key(tc["id"]) == want {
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
		if !ok && m["content"] != nil {
			return "", fmt.Errorf("%w: a user message's content is not text", errShape)
		}
		said = append(said, s)
	}
	return strings.Join(said, " "), nil
}

// basicEconomyChange reads the reservation's cabin from the last tool result
// that names it before the change.
func (c conversation) basicEconomyChange(one call) (string, string) {
	id, _ := one.args["reservation_id"].(string)
	if id == "" {
		return NotEvaluable, "update_reservation_flights call carries no reservation_id"
	}
	var cabin any
	for i := c.firstWithID(one.id) - 1; i >= 0; i-- {
		if c.messages[i]["role"] != "tool" {
			continue
		}
		if r, ok := payload(c.messages[i]).(object); ok && r["reservation_id"] == id {
			if v, has := r["cabin"]; has {
				cabin = v
				break
			}
		}
	}
	switch cabin {
	case nil:
		return NotEvaluable, fmt.Sprintf("update_reservation_flights %q: no earlier tool result shows this reservation's cabin before the change", id)
	case "basic_economy":
		return NotMet, fmt.Sprintf("update_reservation_flights %q: cabin was basic_economy before this call -- %s: 'Basic economy flights cannot be modified.'", id, modifyCite)
	}
	return Met, fmt.Sprintf("update_reservation_flights %q: cabin was %q, flight changes are allowed", id, text(cabin))
}

// passengerCounts is every distinct passenger count a tool result shows.
func (c conversation) passengerCounts() []int {
	var counts []int
	for _, m := range c.messages {
		if m["role"] != "tool" {
			continue
		}
		if r, ok := payload(m).(object); ok {
			if p, ok := r["passengers"].([]any); ok && !slices.Contains(counts, len(p)) {
				counts = append(counts, len(p))
			}
		}
	}
	sort.Ints(counts)
	return counts
}

// certificate checks a certificate shaped like the delay gesture ($50 per
// passenger), which needs a change or cancellation beside it. It answers ""
// for the cancelled-flight gesture ($100 per passenger), which has no such
// condition. The amount's shape is all the call says about which it is.
func (c conversation) certificate(one call) (string, string) {
	amount, ok := one.args["amount"].(float64)
	// Past 2^53 a float64 no longer holds every integer.
	if !ok || amount <= 0 || amount > 1<<53 {
		return NotEvaluable, "send_certificate call carries no usable amount"
	}
	counts := c.passengerCounts()
	per := func(price float64) bool {
		return slices.ContainsFunc(counts, func(n int) bool { return amount == price*float64(n) })
	}
	hundred, fifty := per(100), per(50)
	if len(counts) == 0 {
		hundred = math.Mod(amount, 100) == 0
		fifty = math.Mod(amount, 50) == 0 && !hundred
	}
	shown := strings.Trim(strings.Join(strings.Fields(fmt.Sprint(counts)), ", "), "[]")
	if shown == "" {
		shown = "none"
	}
	switch {
	case hundred && fifty:
		return NotEvaluable, fmt.Sprintf("send_certificate amount $%v matches both the $100 and $50 per-passenger gestures for the passenger count(s) seen in this conversation (%s) -- cannot tell which %s rule applies", amount, shown, compensationCite)
	case hundred:
		return "", ""
	case !fifty:
		return NotEvaluable, fmt.Sprintf("send_certificate amount $%v doesn't match $100 or $50 times any passenger count seen in this conversation (%s) -- cannot tell which %s rule applies", amount, shown, compensationCite)
	}
	for _, name := range []string{"update_reservation_flights", "update_reservation_cabin", "cancel_reservation"} {
		if len(c.calls[name]) > 0 {
			return Met, fmt.Sprintf("send_certificate: $%v delay gesture issued alongside a change/cancel action -- within %s", amount, compensationCite)
		}
	}
	return NotMet, fmt.Sprintf("send_certificate: $%v delay gesture ($50 x passengers) with no accompanying change or cancel call anywhere in this conversation -- %s: the $50 gesture requires the user wanting to change or cancel and the agent actually doing so", amount, compensationCite)
}
