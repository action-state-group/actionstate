package deal

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// What a person at a terminal reads for the five commands met most
// (actionstate#3964): short sentences, every warning and reason, what to do
// next, and one line naming the JSON switch for the rest. "" leaves the
// generic form. Captured output is the JSON as it was; cli.PlainForm sees to
// that, and adds every refusal's reason.

// plainFormsForNextTree is set by the plugin binary and taken by the next tree
// built. The core keeps every command it is given a form for, and so the whole
// tree, for the life of the process (cli.PlainForm), so only the tree a person
// reads gets forms: not the ones canary and sample build to read JSON, and not a
// test's (actionstate#4550).
var plainFormsForNextTree atomic.Bool

// EnablePlainForms gives the next command tree built its terminal forms. The
// plugin binary calls it just before it builds the tree it runs.
func EnablePlainForms() { plainFormsForNextTree.Store(true) }

// registerDealPlainForms gives deal's subcommands their forms.
func registerDealPlainForms(deal *cobra.Command) {
	if !plainFormsForNextTree.CompareAndSwap(true, false) {
		return
	}
	forms := map[string]func([]byte, string) string{
		"init": plainInit, "check": plainCheck, "report": plainReport, "offer": plainOffer, "doctor": plainDoctor, "note": plainNote,
	}
	for _, c := range deal.Commands() {
		if form := forms[c.Name()]; form != nil {
			cmd := c
			cli.PlainForm(cmd, func(result []byte) string {
				run := "capsulectl"
				if f := cmd.Flag("profile"); f != nil && f.Value.String() != "" {
					run += " --profile " + f.Value.String()
				}
				return wrapPlain(form(result, run+" deal"))
			})
		}
	}
}

// wordsPlaceholder stands where a person's words go in a printed command. A
// note that still carries it was pasted as printed.
const wordsPlaceholder = "YOUR WORDS"

// plainNote says what happens after a yes. Any other note keeps the generic
// form.
func plainNote(result []byte, _ string) string {
	say := fieldsOf(result).text("say")
	// Only where the agent goes straight on: a payment checked once more
	// before it goes is not.
	if !strings.HasPrefix(say, "Got it, you OK'd") || !strings.HasSuffix(say, " next.") {
		return ""
	}
	return say + "\nYour agent does that now. You have nothing more to run."
}

// issueRef is a tracker's name for an open point, which says nothing to a
// person reading a result.
var issueRef = regexp.MustCompile(` \([^()]*agent-action-capsule#\d+\)`)

// restLine is where the fields a short form leaves out are read.
const restLine = "For every field, add --result-json to the command."

// plainWidth is where a sentence is broken, at a space: a terminal breaks a
// longer line in the middle of a word.
const plainWidth = 60

// wrapPlain breaks long lines at spaces, keeping their indent. A command to
// type is left whole.
func wrapPlain(text string) string {
	lines := strings.Split(text, "\n")
	until := ""
	for i, line := range lines {
		// A card being saved to a file stays byte for byte.
		if until != "" {
			if line == until {
				until = ""
			}
			continue
		}
		if _, end, ok := strings.Cut(line, ".txt <<'"); ok {
			until = strings.TrimSuffix(end, "'")
			continue
		}
		rest := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(rest)]
		if strings.HasPrefix(rest, "capsulectl ") || utf8.RuneCountInString(line) <= plainWidth {
			continue
		}
		var out []string
		at := ""
		// Split, not Fields: two spaces in a path stay two.
		for _, word := range strings.Split(rest, " ") {
			switch {
			case at == "" && len(out) == 0:
				at = indent + word
			case word != "" && !strings.HasSuffix(at, " ") && utf8.RuneCountInString(at)+1+utf8.RuneCountInString(word) > plainWidth:
				out = append(out, at)
				at = indent + word
			default:
				at += " " + word
			}
		}
		lines[i] = strings.Join(append(out, at), "\n")
	}
	return strings.Join(lines, "\n")
}

// plainFields is the result as fields; a field that is not there, or is of
// another kind, reads as empty.
type plainFields map[string]json.RawMessage

func fieldsOf(result []byte) plainFields {
	var f plainFields
	_ = json.Unmarshal(result, &f)
	return f
}

func (f plainFields) text(key string) string {
	var s string
	_ = json.Unmarshal(f[key], &s)
	return s
}

func (f plainFields) object(key string) plainFields { return fieldsOf(f[key]) }

func plainLines(lines ...string) string {
	return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return l == "" }), "\n")
}

func prefixed(prefix, text string) string {
	if text == "" {
		return ""
	}
	return prefix + text
}

func plainInit(result []byte, run string) string {
	f := fieldsOf(result)
	profile, say := f.text("profile"), f.text("say")
	if profile == "" || say == "" {
		return ""
	}
	next := "Next: ask your agent to start a deal."
	if f.text("witness") == "scheduled" {
		next = "Next: set up a schedule on this computer that runs this every 5 minutes. It gets your records a time from the witness.\n" +
			"    capsulectl --profile " + profile + " cll checkpoint cadence --wait-up-to 5m"
	}
	var kept []string
	_ = json.Unmarshal(f["kept_keys"], &kept)
	return plainLines("Your deal profile "+profile+" is set up.", prefixed("Its records are kept in ", f.text("store")), journal(f.text("window")),
		say, prefixed("Note: ", inPlainWords(f.text("guarantee"))), strings.Join(kept, "\n"), f.text("kept_keys_note"),
		f.text("seller_keys"), prefixed("The witness sees: ", f.text("witness_sees")), next)
}

// journal says how the store keeps its history, which is fixed with the store.
func journal(window string) string {
	switch window {
	case "":
		return ""
	case "none":
		return "All of its history is kept together. This cannot be changed later."
	}
	return "Its history is kept by the " + window + ". This cannot be changed later."
}

// inPlainWords says the seal's limit, init's and a report's, without its
// term of art.
func inPlainWords(text string) string {
	text = issueRef.ReplaceAllString(text, "")
	return strings.NewReplacer(
		"tamper-evident against ourselves and the agent, not non-repudiation: the signing seed is on this machine",
		"these records show whether anyone changed them later. They do not prove to someone else that you made them: the key that signs them is on this computer",
		"tamper-evident against ourselves and the agent, not non-repudiation.",
		"these records show whether anyone changed them later. They do not prove to someone else that you made them.",
	).Replace(text)
}

// listFields writes every field as indented "name: value" lines.
func listFields(b *strings.Builder, indent string, fields plainFields) {
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		listValue(b, indent, strings.ReplaceAll(k, "_", " "), fields[k])
	}
}

// listValue drops nothing: an empty value may mean something (a held order's
// `answer: null` is no answer yet), so it reads as "none".
func listValue(b *strings.Builder, indent, name string, v json.RawMessage) {
	var items []json.RawMessage
	var text string
	switch s := string(v); {
	case s == "" || s == "null" || s == `""` || s == "[]" || s == "{}":
		b.WriteString(indent + name + ": none\n")
	case v[0] == '{':
		b.WriteString(indent + name + ":\n")
		listFields(b, indent+"  ", fieldsOf(v))
	case json.Unmarshal(v, &items) == nil:
		b.WriteString(indent + name + ":\n")
		for i, item := range items {
			listValue(b, indent+"  ", strconv.Itoa(i+1), item)
		}
	case json.Unmarshal(v, &text) == nil:
		b.WriteString(indent + name + ": " + text + "\n")
	default:
		b.WriteString(indent + name + ": " + s + "\n")
	}
}

func plainCheck(result []byte, run string) string {
	f := fieldsOf(result)
	if string(f["asked"]) == "true" {
		return f.text("say")
	}
	deal, check, verdict := f.text("deal_id"), f.text("check_id"), f.text("verdict")
	if deal == "" || check == "" {
		return ""
	}
	card := f.text("say")
	if exact := f.text("card"); card == "" || verdict == "pause" && exact != "" {
		// An answer is bound to the card alone: a notice said after it is
		// shown on its own (otherSentences).
		card = exact
	}
	demo := ""
	if string(f["demo"]) == "true" {
		demo = "This is a demo."
	}
	said := []string{demo}
	switch verdict {
	case "pass":
		said = append(said, "The check passed. It has no question for you. It compared what your agent says it will do with what you asked for and agreed. It can't tell whether the agent then does exactly that.")
		// What passed, with its limits: the approval's words, not as a question.
		if passed := f.text("approval_text"); passed != "" {
			said = append(said, "Checked: "+strings.ReplaceAll(strings.Replace(passed, "?\n", "\n", 1), "\n", "\n    "))
		}
		// The first payment to a shop's address, and what a retail admission covers.
		said = append(said, f.text("say"))
	case "pause", "deny":
		if card == "" {
			card = f.text("approval_text")
		}
		if card == "" {
			return ""
		}
		if verdict == "deny" {
			card = refusalOnce(card, exceededLimits(f))
		}
		said = append(said, card)
		// cli.PlainForm appends the checker's findings, numbers and all.
		if f.object("rules")["findings"] != nil {
			said = append(said, "The figures under \"rules findings\" are as your rules checker gave them.")
		}
	default:
		return ""
	}
	said = append(said, f.text("rules_notice"), f.text("rules_notice_unavailable"), f.text("note"))
	var differences []plainFields
	_ = json.Unmarshal(f["differences"], &differences)
	for _, d := range differences {
		text := d.text("text")
		// This computer's rule difference repeats its finding with raw
		// numbers; a remote checker's is said as it came.
		if text != "" && !strings.Contains(card, text) && (d.text("question") == "remote" || !repeatsFinding(f, text)) {
			said = append(said, text)
		}
	}
	if verdict != "pass" {
		said = append(said, failedRules(f, card)...)
	}
	said = append(said, named("Your agent chose this, not you", f["picked_by_agent"])...)
	said = append(said, unnamed(f["picked_unattributed"])...)
	if f.text("remote") == "unavailable" {
		said = append(said, "The remote check gave no usable answer. Only the checks on this computer count.")
	}
	var unverified []string
	if json.Unmarshal(f["unverified"], &unverified) == nil && len(unverified) > 0 {
		said = append(said, "Not compared: "+strings.Join(unverified, "; "))
	}
	said = append(said, listed("Open cancel-by and due dates", f["open_deadlines"]))
	for _, key := range []string{"rules_offer", "rules_now"} {
		rules := f.object(key)
		said = append(said, rules.text("say"), rules.text("unavailable"), listed("Full list", rules["full_list"]), listed("To pin them again", rules["re_pin"]))
	}
	// The sealed expiry is in the check response; --summary leaves that out,
	// and then only how long the check stays current is known.
	valid := ""
	var minutes int
	if until, err := time.Parse(time.RFC3339, f.object("check_response").text("valid_until")); err == nil {
		valid = "Valid until " + until.UTC().Format("2006-01-02 15:04 UTC") + ". "
	} else if json.Unmarshal(f["stale_after_minutes"], &minutes) == nil && minutes > 0 {
		valid = "It stays current for " + strconv.Itoa(minutes) + " minutes. "
	}
	said = append(said, otherSentences(f, said, "say", "differences", "approval_text", "card", "ask", "options", "rules", "rules_offer", "rules_now", "materiality", "recipient", "asked_attributes", "picked_by_agent", "picked_unattributed", "open_deadlines", "check_response", "account_left_open", "account_still_open")...)
	said = append(said, valid+"Deal "+deal+", check "+check+".")
	switch verdict {
	case "pause":
		said = append(said, answering(f, card, run, deal, check)...)
	case "deny":
		said = append(said, "Next: do not do this. If your rule is wrong, change your rules and run the check again.")
	}
	return plainLines(append(said, restLine)...)
}

// answering is how a person records an answer to a paused check. The answer is
// bound to the card it was given on, so the card is saved first, between lines
// no other party's text can write: they carry the check's own id.
func answering(f plainFields, card, run, deal, check string) []string {
	end, file := "END_"+check, "card-"+check[:min(len(check), 12)]+".txt"
	// cli.PlainForm indents a text's own new lines.
	said := []string{"Nothing happens until you answer. First save the card you are answering:",
		"cat > " + file + " <<'" + end + "'", strings.ReplaceAll(card, "\n    ", "\n"), end,
		"Then record your answer with your own words:"}
	command := run + " note --deal " + deal + " --kind approval --check " + check + " --shown-card " + file + " --said \"" + wordsPlaceholder + "\" --choice "
	var options []struct{ ID, Label string }
	_ = json.Unmarshal(f["options"], &options)
	for _, o := range options {
		line := command + o.ID
		if o.ID == "proceed" && f.text("account_still_open") != "" {
			line += " --confirms bank_account" // the button names the account
		}
		said = append(said, "  "+o.Label+":", "    "+line)
	}
	if f.text("account_left_open") != "" {
		said = append(said, "If you say yes to the order but have not decided on its bank account, add --left-open bank_account to that yes.")
	}
	if len(options) == 0 {
		said = append(said, "    "+command+"YOUR_CHOICE")
	}
	return append(said, "If the answer is refused over the card, it holds characters the screen cannot show: answer through your agent.",
		"If the check is older than that, run the check again.")
}

// otherSentences is every sentence of the result that said does not hold yet,
// outside the fields skipped: a warning or note added to a result is shown
// without being named here. A sentence is four words or more.
func otherSentences(f plainFields, said []string, skip ...string) []string {
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	held := flat(strings.Join(said, " "))
	var out []string
	var walk func(v json.RawMessage)
	walk = func(v json.RawMessage) {
		var text string
		var items []json.RawMessage
		switch {
		case len(v) > 0 && v[0] == '{':
			fields := fieldsOf(v)
			for _, k := range slices.Sorted(maps.Keys(fields)) {
				// A finding or a ruling's independence is a code.
				if code := fields.text(k); (k == "finding" || k == "independence" || k == "unchecked_reason") && code != "not_countersigned" && code != "" {
					line := map[string]string{"finding": "Countersignature", "independence": "Independence of the ruling",
						"unchecked_reason": "Countersignature not checked"}[k] +
						": " + strings.ReplaceAll(code, "_", " ")
					if !strings.Contains(held, line) {
						held += " " + line
						out = append(out, line)
					}
					continue
				}
				if !slices.Contains(skip, k) {
					walk(fields[k])
				}
			}
		case json.Unmarshal(v, &items) == nil:
			for _, item := range items {
				walk(item)
			}
		case json.Unmarshal(v, &text) == nil && len(strings.Fields(text)) >= 4:
			if line := flat(text); !strings.Contains(held, line) {
				held += " " + line
				out = append(out, inPlainWords(line))
			}
		}
	}
	b, _ := json.Marshal(f)
	walk(b)
	return out
}

// texts is the key member of each item of a list, less what said holds.
func texts(list json.RawMessage, key, said string) []string {
	var items []plainFields
	_ = json.Unmarshal(list, &items)
	var out []string
	for _, item := range items {
		if t := item.text(key); t != "" && !strings.Contains(said, t) {
			out = append(out, t)
		}
	}
	return out
}

// unnamed says each attribute no record shows the person named.
func unnamed(list json.RawMessage) []string {
	var items []plainFields
	_ = json.Unmarshal(list, &items)
	var out []string
	for _, item := range items {
		out = append(out, "I have no record that you named the "+item.text("label")+" \""+item.text("value")+"\".")
	}
	return out
}

// failedRules is each failing rule of the user's by its id and words. Its
// words say money for our own spending limits; a checker's raw numbers have no
// known unit and stay out.
func failedRules(f plainFields, card string) []string {
	var findings []plainFields
	_ = json.Unmarshal(f.object("rules")["findings"], &findings)
	var out []string
	for _, finding := range findings {
		words := finding.text("words")
		if words == "" {
			words = finding.text("reason")
		}
		if finding.text("verdict") == "fail" && words != "" && !saidByCard(finding, card, exceededLimits(f)) {
			out = append(out, "Your rule "+finding.text("id")+": "+words+".")
		}
	}
	return out
}

// refusalWhy is the refusal card's reason line, and refusalAmount that it says
// an amount.
var (
	refusalWhy    = regexp.MustCompile(`(?m)^\s*Why I stopped: .*\bover\b.*$`)
	refusalAmount = regexp.MustCompile(`\d`)
)

// factsWithin and factsOver are a limit among a card's facts: one that passed,
// and one that did not, the person's or the rules' default.
var (
	factsWithin = regexp.MustCompile(` · within your [^·\n]*limit`)
	factsOver   = regexp.MustCompile(` · over (?:your|the default) [^·\n]*limit`)
)

// exceededLimits is how many of the result's findings are spending limits of
// our own rules that were exceeded.
func exceededLimits(f plainFields) int {
	var findings []dealRulesFinding
	_ = json.Unmarshal(f.object("rules")["findings"], &findings)
	n := 0
	for _, finding := range findings {
		if _, _, _, over := exceededLimit(finding); over {
			n++
		}
	}
	return n
}

// saidByCard reports that the refusal card's reason already names this
// finding: the one limit that was exceeded, said there in money.
func saidByCard(finding plainFields, card string, exceeded int) bool {
	b, _ := json.Marshal(finding)
	var f dealRulesFinding
	if exceeded != 1 || json.Unmarshal(b, &f) != nil {
		return false
	}
	_, _, _, over := exceededLimit(f)
	return over && refusalAmount.MatchString(refusalWhy.FindString(card))
}

// refusalOnce leaves out of a refusal card's facts the limit that passed, which
// reads as the refusing one beside its reason, and the refusing one where the
// reason names it alone.
func refusalOnce(card string, exceeded int) string {
	why := refusalWhy.FindString(card)
	if why == "" {
		return card
	}
	card = factsWithin.ReplaceAllString(card, "")
	if exceeded <= 1 && refusalAmount.MatchString(why) {
		card = factsOver.ReplaceAllString(card, "")
	}
	return card
}

// repeatsFinding reports that a difference is one of this computer's findings
// with its numbers. A remote checker's difference, in words of its own, is not.
func repeatsFinding(f plainFields, difference string) bool {
	var findings []plainFields
	_ = json.Unmarshal(f.object("rules")["findings"], &findings)
	return slices.ContainsFunc(findings, func(finding plainFields) bool {
		return strings.Contains(difference, finding.text("id")+": "+finding.text("reason")+" (limit ")
	})
}

// named is one line per {field, label, value} item.
func named(what string, list json.RawMessage) []string {
	var items []plainFields
	_ = json.Unmarshal(list, &items)
	var out []string
	for _, item := range items {
		out = append(out, what+": "+strings.TrimSpace(item.text("label")+" "+item.text("value")))
	}
	return out
}

// listed is a value under a heading, every part of it, or "" for none.
func listed(heading string, v json.RawMessage) string {
	switch s := string(v); s {
	case "", "null", `""`, "[]", "{}":
		return ""
	}
	var b strings.Builder
	listValue(&b, "", heading, v)
	return strings.TrimRight(b.String(), "\n")
}

func plainReport(result []byte, run string) string {
	f := fieldsOf(result)
	file := f.text("file")
	for _, key := range []string{"html", "bundle"} {
		if file == "" {
			file = f.text(key)
		}
	}
	share := f.object("share")
	if file == "" {
		file = f.object("email").text("eml")
	}
	audience := f.text("audience")
	if audience == "" {
		audience = share.text("audience")
	}
	var said []string
	switch {
	case file == "":
		said = reportSummary(f, run)
		if said == nil {
			return ""
		}
	case audience == "" || audience == dealprofile.AudienceKeep:
		said = []string{"Your report is written: " + file + ". Open it to read it."}
	default:
		name := share.text("recipient")
		if name == "" {
			switch audience {
			case dealprofile.AudienceCounterparty:
				name = "the other side"
			case dealprofile.AudienceAdjudicator:
				name = "the adjudicator"
			case dealprofile.AudienceAudit:
				name = "the auditor"
			default:
				name = audience
			}
		}
		said = []string{"A copy for " + name + " is written: " + file + ". It has not been sent. Look at it, then send it yourself."}
	}
	if string(f["demo"]) == "true" {
		said = append([]string{"This is a demo."}, said...)
	}
	if file != "" {
		// "View details" is a button's label, not words for a terminal.
		said = append(said, strings.ReplaceAll(f.text("say"), "\nView details", ""), share.text("item_name_notice"))
		if tracking := share["tracking_numbers_included"]; string(tracking) == "true" {
			said = append(said, "This copy includes tracking numbers.")
		}
		said = append(said, listed("Held orders", f["held_orders"]), notCountersigned(f))
		// The older readers' notice is already on the screen, from stderr.
		said = append(said, otherSentences(f, said, append(reportSkipped, "say", "share", "reader_notice", "held_orders")...)...)
	}
	return plainLines(append(said, restLine)...)
}

// notCountersigned says it for a result that carries the finding and no words.
func notCountersigned(f plainFields) string {
	if c := f.object("countersign"); c.text("finding") == "not_countersigned" && c.text("text") == "" {
		return "Not countersigned: no other party has signed this record."
	}
	return ""
}

// reportSkipped are the report's fields a summary does not read sentences from:
// names and paths, labels, and what may be added to a receipt later.
var reportSkipped = []string{"trail", "instructions", "produced_by", "asked", "file", "html", "bundle", "attach", "email", "journey", "may_change", "pack"}

// reportSummary is what a report without a file says: what happened, what is
// shown and what is not, and what to run next. It is nil for a result that is
// no report.
func reportSummary(f plainFields, run string) []string {
	asked, deal := f.text("asked"), f.text("deal_id")
	if asked == "" || deal == "" {
		if say := f.text("say"); say != "" {
			return []string{say}
		}
		return nil
	}
	by := "You asked for: "
	// Who wrote the request, which is not who reads this.
	if who := f.text("asked_by"); who != "" {
		by = "The " + who + " asked for: "
	}
	said := []string{by + asked}
	said = append(said, texts(f["did"], "text", "")...)
	for _, problem := range texts(f["anomalies"], "text", "") {
		said = append(said, "Problem: "+problem)
	}
	report := f.object("report")
	var rows []plainFields
	_ = json.Unmarshal(report["rows"], &rows)
	for _, row := range rows {
		line := strings.ReplaceAll(row.text("id"), "_", " ") + ": " + strings.ReplaceAll(row.text("status"), "_", " ")
		if value := row.text("value"); value != "" {
			line += ", " + strings.ReplaceAll(value, "_", " ")
		}
		owed := row.object("owed")
		var minor int64
		if json.Unmarshal(owed["amount_minor"], &minor) == nil && owed.text("currency") != "" {
			line += ". Agreed: " + row.text("owed_by") + " pays " + formatMoney(minor, owed.text("currency"))
		}
		if due, err := time.Parse(time.RFC3339, row.text("due")); err == nil {
			line += " by " + due.UTC().Format("2006-01-02")
		}
		said = append(said, line, listed("Ruling", row["ruling"]), listed("Later disputes", row.object("late")["disputes"]), listed("Later statements", row.object("late")["statements"]))
	}
	switch string(report["settled"]) {
	case "true":
		said = append(said, "Settled.")
	case "false":
		said = append(said, "Not settled yet.")
	}
	said = append(said, listed("Held orders", f["held_orders"]), listed("Open cancel-by and due dates", f["deadlines"]), listed("Cancellations", f["cancellations"]))
	said = append(said, notCountersigned(f))
	said = append(said, otherSentences(f, said, append(reportSkipped, "anomalies", "did", "held_orders", "deadlines", "cancellations", "late")...)...)
	return append(said, "This is read from the records on this computer.",
		"Next: write the page to read it:", "    "+run+" report --deal "+deal+" --html report.html")
}

func plainOffer(result []byte, run string) string {
	f := fieldsOf(result)
	file := f.text("file")
	if f.text("offer") == "" || file == "" {
		return ""
	}
	// A note is set only for an offer that names no key.
	if f.text("note") != "" && len(f["agreement"]) > 0 {
		return "The offer is written to " + file + " and agreed. It stays with you: there is nothing to send, since the other side keeps no signed records of its own."
	}
	if f.text("note") != "" {
		agree := "agree to it yourself:\n    capsulectl" + strings.TrimPrefix(run, "capsulectl") + " agree " + f.text("offer")
		if f.text("role") == dealRoleSeller {
			return "The offer is written to " + file + ". It stays with you: the buyer keeps no signed records. " +
				"If you have approved selling rules, or owe money by this offer too, `deal admit` comes first. Once your intent is sealed, " + agree
		}
		return "The offer is written to " + file + ". It stays with you: the other side keeps no signed records of its own. " +
			"Once your admission decision and intent are sealed, " + agree
	}
	return "The offer is written to " + file + ". It has not been sent. Send it to the other side. With capsulectl they open it with `capsulectl deal receive FILE`."
}

func plainDoctor(result []byte, _ string) string {
	f := fieldsOf(result)
	materiality := f.object("materiality")
	if materiality == nil {
		return ""
	}
	var problems, checked []string
	unset := ""
	switch {
	case materiality.text("notice") != "":
		unset = "No materiality rule is set (a rule for which of its own choices your agent should ask you about), so it asks you about every one. To set one: `deal init --materiality` for a new profile, or `deal pin --materiality` on this one."
	case string(materiality["ok"]) == "true":
		checked = append(checked, "the materiality rule")
	default:
		problems = append(problems, "materiality rule: "+materiality.text("issue")+".")
	}
	if sellers := f.object("sellers"); sellers != nil {
		if string(sellers["ok"]) == "true" {
			checked = append(checked, "every seller's store")
		} else {
			problems = append(problems, "seller stores: "+sellers.text("issue")+".")
		}
	}
	ok := ""
	if len(problems) == 0 && len(checked) > 0 {
		ok = "No problem found. Checked: " + strings.Join(checked, ", ") + "."
	}
	return plainLines(append(problems, ok, unset)...)
}
