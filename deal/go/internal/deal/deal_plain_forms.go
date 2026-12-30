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
	return plainLines(say, prefixed("Note: ", f.text("guarantee")), f.text("kept_keys_note"),
		prefixed("The witness sees: ", f.text("witness_sees")), next)
}

func plainCheck(result []byte) string {
	f := fieldsOf(result)
	deal, check := f.text("deal_id"), f.text("check_id")
	// A pause or a deny is its card, which the generic form says.
	if f.text("verdict") != "pass" || deal == "" || check == "" {
		return ""
	}
	demo := ""
	if string(f["demo"]) == "true" {
		demo = "This is a demo."
	}
	lines := []string{demo,
		"The check passed. It has no question for you. It compared what your agent says it will do with what you asked for and agreed. It can't tell whether the agent then does exactly that.",
		// The first payment to a shop's address, and what a retail admission covers.
		f.text("say"), f.text("rules_notice"), f.text("rules_notice_unavailable"), f.text("note"),
	}
	var unverified []string
	if json.Unmarshal(f["unverified"], &unverified) == nil && len(unverified) > 0 {
		lines = append(lines, "Not compared: "+strings.Join(unverified, "; "))
	}
	if f.text("remote") == "unavailable" {
		lines = append(lines, "The remote check was not available.")
	}
	var deadlines []dealDeadline
	if json.Unmarshal(f["open_deadlines"], &deadlines) == nil {
		for _, d := range deadlines {
			date := prefixed("Cancel by ", d.CancelBy)
			if date == "" {
				date = prefixed("Due by ", d.DueBy)
			}
			if date != "" && d.Note != "" {
				date += ". " + d.Note
			}
			lines = append(lines, date)
		}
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
	return plainLines(append(lines, valid+"Deal "+deal+", check "+check+".")...)
}

func plainReport(result []byte) string {
	f := fieldsOf(result)
	file := f.text("file")
	for _, key := range []string{"html", "bundle"} {
		if file == "" {
			file = f.text(key)
		}
	}
	// What the report says of its own reach, which the file written does not
	// say here (scope and assurance on a receipt, what a countersignature
	// covers).
	countersign := f.object("countersign")
	limits := []string{f.text("scope"), f.object("assurance").text("text"), countersign.text("text"), countersign.text("covers"),
		countersign.text("note")}
	// A finding with no sentence of its own (self_countersigned,
	// unresolved_signer, unverified, unchecked, not_countersigned).
	if finding := countersign.text("finding"); finding != "" && countersign.text("text") == "" {
		limits = append(limits, "Countersignature: "+strings.ReplaceAll(finding, "_", " ")+".")
	}
	var entries []dealStoredCountersignature
	if json.Unmarshal(countersign["entries"], &entries) == nil {
		for _, e := range entries {
			limits = append(limits, prefixed("Countersignature not checked: ", e.UncheckedReason))
		}
	}
	// A result with a sentence of its own keeps it; one that wrote no file
	// is left whole.
	if say := f.text("say"); say != "" {
		return plainLines(append(append([]string{say}, limits...), prefixed("Written: ", file))...)
	}
	if file == "" {
		return ""
	}
	share := f.object("share")
	audience := f.text("audience")
	if audience == "" {
		audience = share.text("audience")
	}
	first := "Your report is written: " + file + "."
	if audience != "" && audience != dealprofile.AudienceKeep {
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
	lines := append([]string{first, share.text("item_name_notice"), f.text("reader_notice")}, limits...)
	if string(share["tracking_numbers_included"]) == "true" {
		lines = append(lines, "It includes tracking numbers.")
	}
	lines = append(lines, f.text("admitted_note"), f.text("rules_approval_note"), f.text("terms_pack_note"), f.text("settled_note"))
	var confirmation v1ConfirmationSection
	if json.Unmarshal(f["confirmation"], &confirmation) == nil {
		lines = append(lines, confirmation.Lines...)
	}
	var paid []string
	if json.Unmarshal(f["paid_account_notes"], &paid) == nil {
		lines = append(lines, paid...)
	}
	var notes map[string][]string
	if json.Unmarshal(f["row_notes"], &notes) == nil {
		for _, id := range slices.Sorted(maps.Keys(notes)) {
			lines = append(lines, notes[id]...)
		}
	}
	return plainLines(lines...)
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
