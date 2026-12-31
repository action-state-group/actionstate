package deal

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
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

// registerDealPlainForms gives deal's subcommands their forms.
func registerDealPlainForms(deal *cobra.Command) {
	forms := map[string]func([]byte, string) string{
		"init": plainInit, "check": plainCheck, "report": plainReport, "offer": plainOffer, "doctor": plainDoctor,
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

// restLine is where the fields a short form leaves out are read.
const restLine = "For every field, add --result-json to the command."

// plainWidth is where a sentence is broken, at a space: a terminal breaks a
// longer line in the middle of a word.
const plainWidth = 60

// wrapPlain breaks long lines at spaces, keeping their indent. A command to
// type is left whole.
func wrapPlain(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		rest := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(rest)]
		if strings.HasPrefix(rest, "capsulectl ") {
			continue
		}
		var out []string
		at := ""
		for _, word := range strings.Fields(rest) {
			switch {
			case at == "":
				at = indent + word
			case utf8.RuneCountInString(at)+1+utf8.RuneCountInString(word) > plainWidth:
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
	next := "Next: your agent starts a deal with `" + run + " offer`."
	if f.text("witness") == "scheduled" {
		next = "Next: set up a schedule on this computer that runs `capsulectl --profile " + profile +
			" cll checkpoint cadence --wait-up-to 5m` every 5 minutes. It gets your records a time from the witness."
	}
	var kept []string
	_ = json.Unmarshal(f["kept_keys"], &kept)
	return plainLines("Your deal profile "+profile+" is set up.", prefixed("Its records are kept in ", f.text("store")),
		say, prefixed("Note: ", inPlainWords(f.text("guarantee"))), strings.Join(kept, "\n"), f.text("kept_keys_note"),
		prefixed("The witness sees: ", f.text("witness_sees")), next)
}

// inPlainWords says the seal's limit, init's and a report's, without its
// term of art.
func inPlainWords(text string) string {
	return strings.NewReplacer(
		"tamper-evident against ourselves and the agent, not non-repudiation: the signing seed is on this machine",
		"these records show whether anyone changed them later. They do not prove to someone else that you made them: the key that signs them is on this computer",
		"tamper-evident against ourselves and the agent, not non-repudiation.",
		"these records show whether anyone changed them later. They do not prove to someone else that you made them.",
	).Replace(text)
}

// A passing check and a report carry far more than their sentences say
// (nested limits, and more as fields are added), so whatever the sentences do
// not say is listed after them: every field, nothing picked.
func withListing(f plainFields, said []string, known ...string) string {
	extra := slices.ContainsFunc(slices.Collect(maps.Keys(f)), func(k string) bool {
		return !slices.Contains(known, k)
	})
	if extra {
		var b strings.Builder
		listFields(&b, "", f)
		said = append(said, "", "Everything the result says:", strings.TrimRight(b.String(), "\n"))
	}
	return strings.Join(said, "\n")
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
	deal, check, verdict := f.text("deal_id"), f.text("check_id"), f.text("verdict")
	if deal == "" || check == "" {
		return ""
	}
	card := f.text("say")
	if card == "" {
		card = f.text("card")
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
		said = append(said, card)
		// cli.PlainForm appends the checker's findings, numbers and all.
		if f.object("rules")["findings"] != nil {
			said = append(said, "The figures under \"rules findings\" are as your rules checker gave them.")
		}
	default:
		return ""
	}
	said = append(said, f.text("rules_notice"), f.text("rules_notice_unavailable"), f.text("note"))
	said = append(said, texts(f["differences"], "text", card)...)
	said = append(said, named("Your agent chose this, not you", f["picked_by_agent"])...)
	said = append(said, named("No record that you named", f["picked_unattributed"])...)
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
	said = append(said, valid+"Deal "+deal+", check "+check+".")
	switch verdict {
	case "pause":
		said = append(said, "Nothing happens until you answer. Record your answer with your own words:")
		var options []struct{ ID, Label string }
		_ = json.Unmarshal(f["options"], &options)
		for _, o := range options {
			said = append(said, "  "+o.Label+":", "    "+run+" note --deal "+deal+" --kind approval --check "+check+" --choice "+o.ID+` --said "YOUR WORDS"`)
		}
		if len(options) == 0 {
			said = append(said, "  "+run+" note --deal "+deal+" --kind approval --check "+check+` --choice YOUR_CHOICE --said "YOUR WORDS"`)
		}
		said = append(said, "If the check is older than that, run the check again.")
	case "deny":
		said = append(said, "Next: do not do this. If your rule is wrong, change your rules and run the check again.")
	}
	return plainLines(append(said, restLine)...)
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
	if file != "" {
		// The older readers' notice is already on the screen, from stderr.
		// "View details" is a button's label, not words for a terminal.
		said = append(said, strings.ReplaceAll(f.text("say"), "\nView details", ""), share.text("item_name_notice"))
		said = append(said, texts(f["anomalies"], "text", "")...)
		said = append(said, listed("Held orders", f["held_orders"]))
		if tracking := share["tracking_numbers_included"]; string(tracking) == "true" {
			said = append(said, "This copy includes tracking numbers.")
		}
	}
	return plainLines(append(said, restLine)...)
}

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
	said := []string{"You asked for: " + asked}
	said = append(said, texts(f["did"], "text", "")...)
	for _, problem := range texts(f["anomalies"], "text", "") {
		said = append(said, "Problem: "+problem)
	}
	report := f.object("report")
	var rows []plainFields
	_ = json.Unmarshal(report["rows"], &rows)
	for _, row := range rows {
		line := strings.ReplaceAll(row.text("id"), "_", " ") + ": " + strings.ReplaceAll(row.text("status"), "_", " ")
		owed := row.object("owed")
		var minor int64
		if json.Unmarshal(owed["amount_minor"], &minor) == nil && owed.text("currency") != "" {
			line += ", " + row.text("owed_by") + " owes " + formatMoney(minor, owed.text("currency"))
		}
		if due, err := time.Parse(time.RFC3339, row.text("due")); err == nil {
			line += ", due " + due.UTC().Format("2006-01-02")
		}
		said = append(said, line, listed("Ruling", row["ruling"]), listed("Later disputes and statements", row.object("late")["disputes"]), listed("Later statements", row.object("late")["statements"]))
	}
	switch string(report["settled"]) {
	case "true":
		said = append(said, "Settled.")
	case "false":
		said = append(said, "Not settled yet.")
	}
	said = append(said, f.text("settled_note"), f.text("say"), f.text("reader_notice"))
	var confirmation []string
	_ = json.Unmarshal(f.object("confirmation")["lines"], &confirmation)
	said = append(said, confirmation...)
	said = append(said, listed("Held orders", f["held_orders"]), listed("Open cancel-by and due dates", f["deadlines"]), listed("Cancellations", f["cancellations"]))
	said = append(said, inPlainWords(f.object("assurance").text("text")))
	countersign := f.object("countersign")
	switch {
	case countersign.text("text") != "":
		said = append(said, countersign.text("text"))
	case countersign.text("finding") == "not_countersigned":
		said = append(said, "Not countersigned: no other party has signed this record.")
	default:
		said = append(said, listed("Countersignature", f["countersign"]))
	}
	said = append(said, listed("Countersignature not checked", countersign["unchecked_reason"]))
	said = append(said, f.object("lifecycle").object("open").text("text"))
	said = append(said, "This is read from the records on this computer.",
		"Next: write the page to read it:", "    "+run+" report --deal "+deal+" --html report.html")
	return said
}

func plainOffer(result []byte, _ string) string {
	f := fieldsOf(result)
	file := f.text("file")
	if f.text("offer") == "" || file == "" {
		return ""
	}
	// A note is set only for an offer that names no key.
	if f.text("note") != "" {
		return "The offer is written to " + file + ". It stays with you: the other side keeps no signed records of its own. " +
			"Agree to it yourself with `capsulectl deal agree` once your admission decision and intent are sealed."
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
