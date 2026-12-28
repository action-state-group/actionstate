package deal

import (
	"fmt"
	"strings"
)

// The plain text a person at a terminal reads in place of a command's JSON
// (#3964). Each form reads only members of that JSON, so it says nothing more,
// and keeps a refusal's reason. Nothing calls these yet: capsulectl's output
// function registers them when it has the terminal check (capsule-evidence#1503).

var dealPlainForms = map[string]func(map[string]any) []string{
	"init":      plainInit,
	"doctor":    plainDoctor,
	"check":     plainCheck,
	"note":      plainStep("Noted."),
	"report":    plainReport,
	"offer":     plainFile("Offer written", "offer"),
	"receive":   plainStep("Received."),
	"agree":     plainFile("Agreement written", "agreement"),
	"admit":     plainStep("Your rules were read on the offer."),
	"held":      plainHeld,
	"decline":   plainFile("Declined", "declined"),
	"refuse":    plainRefuse,
	"deadlines": plainDeadlines,
	"pin":       plainPin,
	"pack":      plainStep("Recorded."),
}

// dealPlain is the plain form of command's result, ending with a newline.
// What the result says in words is used as it is; a result with no form of
// its own says its outcome.
func dealPlain(command string, result map[string]any) string {
	var lines []string
	if say := plainText(result, "say"); say != "" {
		lines = []string{say}
	} else if form := dealPlainForms[command]; form != nil {
		lines = form(result)
	} else if outcome := plainText(result, "outcome"); outcome != "" {
		lines = []string{"Outcome: " + outcome + "."}
	} else {
		lines = []string{"Done."}
	}
	for _, key := range []string{"reason", "note", "next"} {
		label := map[string]string{"reason": "Reason: ", "note": "", "next": "Next: "}[key]
		if v := plainText(result, key); v != "" && !strings.Contains(strings.Join(lines, "\n"), v) {
			lines = append(lines, label+v)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// plainText is a string member of the result, or "".
func plainText(result map[string]any, key string) string {
	v, _ := result[key].(string)
	return v
}

// plainList is a list member of the result.
func plainList(result map[string]any, key string) []any {
	v, _ := result[key].([]any)
	return v
}

func plainStep(done string) func(map[string]any) []string {
	return func(r map[string]any) []string {
		if id := plainText(r, "deal_id"); id != "" {
			return []string{done, "Deal: " + id}
		}
		return []string{done}
	}
}

// plainFile is a step that writes a file the other side is to get.
func plainFile(done, id string) func(map[string]any) []string {
	return func(r map[string]any) []string {
		lines := plainStep(done + ".")(r)
		if v := plainText(r, id); v != "" {
			lines = append(lines, "Id: "+v)
		}
		if file := plainText(r, "file"); file != "" {
			lines = append(lines, "File to send the other side: "+file)
		}
		return lines
	}
}

func plainInit(r map[string]any) []string {
	lines := []string{"Set up."}
	for _, m := range []struct{ key, label string }{{"profile", "Profile: "}, {"store", "Records are kept in "}, {"witness", "Witness: "}} {
		if v := plainText(r, m.key); v != "" {
			lines = append(lines, m.label+v)
		}
	}
	if v := plainText(r, "notice"); v != "" {
		lines = append(lines, v)
	}
	return lines
}

func plainDoctor(r map[string]any) []string {
	ok, has := r["ok"].(bool)
	switch {
	case has && ok:
		return []string{"Nothing wrong found."}
	case has:
		return []string{"Something needs fixing. Run it again with CAPSULECTL_JSON=1 for the details."}
	}
	return []string{"Done."}
}

func plainCheck(r map[string]any) []string {
	verdict := plainText(r, "verdict")
	lines := []string{"Check: " + verdict + "."}
	if proceed, ok := r["proceed"].(bool); ok && proceed {
		lines = append(lines, "You may go ahead.")
	} else if ok {
		lines = append(lines, "Do not go ahead without the person's answer.")
	}
	if v := plainText(r, "approval_text"); v != "" {
		lines = append(lines, v)
	}
	if v := plainText(r, "rules_notice"); v != "" {
		lines = append(lines, v)
	}
	return lines
}

func plainReport(r map[string]any) []string {
	lines := plainStep("Report made.")(r)
	for _, m := range []struct{ key, label string }{{"html", "Page: "}, {"bundle", "File: "}, {"eml", "Email: "}} {
		if v := plainText(r, m.key); v != "" {
			lines = append(lines, m.label+v)
		}
	}
	return lines
}

func plainHeld(r map[string]any) []string {
	items := plainList(r, "held")
	if len(items) == 0 {
		return []string{"No request is held."}
	}
	lines := []string{fmt.Sprintf("Requests held: %d.", len(items))}
	for _, item := range items {
		m, _ := item.(map[string]any)
		lines = append(lines, strings.TrimSpace(plainText(m, "request_digest")+" "+plainText(m, "state")))
	}
	return lines
}

func plainRefuse(r map[string]any) []string {
	lines := []string{"Refused."}
	if v := plainText(r, "output"); v != "" {
		lines = append(lines, "File to send the other side: "+v)
	}
	return lines
}

func plainDeadlines(r map[string]any) []string {
	deadlines := plainList(r, "deadlines")
	lines := []string{fmt.Sprintf("Deadlines: %d.", len(deadlines))}
	for _, item := range deadlines {
		m, _ := item.(map[string]any)
		due := plainText(m, "due_by")
		if due == "" {
			due = plainText(m, "cancel_by")
		}
		lines = append(lines, strings.TrimSpace(due+" "+plainText(m, "kind")+" "+plainText(m, "deal_id")+" ("+plainText(m, "marking")+")"))
	}
	if unread := plainList(r, "deals_not_read"); len(unread) > 0 {
		lines = append(lines, fmt.Sprintf("Deals that could not be read: %d.", len(unread)))
	}
	return lines
}

func plainPin(r map[string]any) []string {
	lines := []string{"Pinned."}
	if v := plainText(r, "profile"); v != "" {
		lines = append(lines, "Profile: "+v)
	}
	if pinned, ok := r["rules_checker"].(bool); ok && pinned {
		lines = append(lines, "A rules checker is pinned.")
	} else if ok {
		lines = append(lines, "No rules checker is pinned.")
	}
	return lines
}
