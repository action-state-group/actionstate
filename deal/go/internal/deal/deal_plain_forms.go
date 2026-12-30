package deal

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// What a person at a terminal reads for the five commands met most
// (actionstate#3964). A form says nothing the result does not, and a warning
// or limit the result carries is said in it. "" leaves the generic form.
// Captured output is the JSON as it was; cli.PlainForm sees to that, and adds
// every refusal's reason.

// registerDealPlainForms gives deal's subcommands their forms.
func registerDealPlainForms(deal *cobra.Command) {
	forms := map[string]func([]byte) string{
		"init": plainInit, "check": plainCheck, "report": plainReport, "offer": plainOffer, "doctor": plainDoctor,
	}
	for _, c := range deal.Commands() {
		if form := forms[c.Name()]; form != nil {
			cli.PlainForm(c, form)
		}
	}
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

func plainInit(result []byte) string {
	f := fieldsOf(result)
	profile, say := f.text("profile"), f.text("say")
	if profile == "" || say == "" {
		return ""
	}
	next := ""
	if f.text("witness") == "scheduled" {
		next = "Next: set up a schedule on this computer that runs `capsulectl --profile " + profile +
			" cll checkpoint cadence --wait-up-to 5m` every 5 minutes. It gets your records a time from the witness."
	}
	var kept []string
	_ = json.Unmarshal(f["kept_keys"], &kept)
	return plainLines(say, prefixed("Note: ", f.text("guarantee")), strings.Join(kept, "\n"), f.text("kept_keys_note"),
		prefixed("The witness sees: ", f.text("witness_sees")), next)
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

func plainCheck(result []byte) string {
	f := fieldsOf(result)
	deal, check := f.text("deal_id"), f.text("check_id")
	if f.text("verdict") != "pass" || deal == "" || check == "" {
		// A pause or a deny is its card, which the generic form says. A rules
		// offer or change is said once, so with one the card is followed by
		// every field.
		if f["rules_offer"] == nil && f["rules_now"] == nil {
			return ""
		}
		card := f.text("say")
		if card == "" {
			card = f.text("approval_text")
		}
		return withListing(f, []string{card}, "say", "card", "approval_text")
	}
	demo := ""
	if string(f["demo"]) == "true" {
		demo = "This is a demo."
	}
	said := []string{demo,
		"The check passed. It has no question for you. It compared what your agent says it will do with what you asked for and agreed. It can't tell whether the agent then does exactly that.",
		// The first payment to a shop's address, and what a retail admission covers.
		f.text("say"), f.text("rules_notice"), f.text("rules_notice_unavailable"), f.text("note"),
	}
	var unverified []string
	if json.Unmarshal(f["unverified"], &unverified) == nil && len(unverified) > 0 {
		said = append(said, "Not compared: "+strings.Join(unverified, "; "))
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
	said = slices.DeleteFunc(append(said, valid+"Deal "+deal+", check "+check+"."), func(l string) bool { return l == "" })
	return withListing(f, said, "verdict", "deal_id", "check_id", "say", "rules_notice", "rules_notice_unavailable", "note", "unverified", "demo", "stale_after_minutes")
}

func plainReport(result []byte) string {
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
	first := ""
	switch {
	case file == "":
	case audience == "" || audience == dealprofile.AudienceKeep:
		first = "Your report is written: " + file + "."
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
		first = "A copy for " + name + " is written: " + file + ". It has not been sent. Look at it, then send it yourself."
	}
	said := slices.DeleteFunc([]string{first, f.text("say"), share.text("item_name_notice"), f.text("reader_notice")}, func(l string) bool { return l == "" })
	// Neither a file nor a sentence: the generic form lists the result.
	if file == "" && f.text("say") == "" {
		return ""
	}
	known := []string{"deal_id", "audience", "say", "reader_notice", "file", "html", "bundle"}
	// A share record is said only where it holds nothing but these.
	if !slices.ContainsFunc(slices.Collect(maps.Keys(share)), func(k string) bool {
		return k != "audience" && k != "recipient" && k != "item_name_notice"
	}) {
		known = append(known, "share")
	}
	return withListing(f, said, known...)
}

func plainOffer(result []byte) string {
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

func plainDoctor(result []byte) string {
	f := fieldsOf(result)
	materiality := f.object("materiality")
	if materiality == nil {
		return ""
	}
	var problems, checked []string
	unset := ""
	switch {
	case materiality.text("notice") != "":
		unset = "No materiality rule is set, so your agent asks you about every choice it makes itself."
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
