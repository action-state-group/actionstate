package deal

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A deal receipt reaches the user by email: the one channel that reads the
// same on a phone, a messenger's mail view, a desktop and the web. capsulectl
// only writes the message; the agent host's own email tool sends it, so the
// receipt never passes through any service of this project. The message
// carries a short plain-text body, the same report as a static HTML body (no
// scripts, no remote content: mail apps run neither), the self-checking
// receipt page as an attachment, and the Evidence Bundle so anyone can check
// it with `capsulectl deal verify --bundle`.

// heldWitnessReceipt returns the checkpoint.witnesses entry for the witness
// receipt this device holds for the signed checkpoint statement, or nil when
// no witness is configured, none was received, or it does not verify under
// the profile's pinned witness key.
func (s *dealSession) heldWitnessReceipt(ctx context.Context, statement []byte) (map[string]interface{}, error) {
	service, err := cli.ServiceID(s.dp)
	if err != nil || service == "" {
		return nil, err
	}
	record, err := cli.VerifyCheckpoint(s.dp, statement)
	if err != nil {
		return nil, err
	}
	state, err := s.t.Log.GetWitness(ctx, service, record.MMRSize)
	if err != nil || state.Receipt == nil || cli.VerifyWitness(s.dp, state) != nil {
		return nil, nil
	}
	entry := map[string]interface{}{
		"ts_url":      strings.TrimRight(s.dp.Checkpoint.Endpoint, "/"),
		"entry_hash":  state.Receipt.EntryHash,
		"receipt_b64": base64.StdEncoding.EncodeToString(state.Receipt.Bytes),
	}
	if state.Receipt.LeafIndex != nil {
		entry["leaf_index"] = cli.Integer(uint64(*state.Receipt.LeafIndex))
	}
	if state.Receipt.TreeSize != nil {
		entry["tree_size"] = cli.Integer(uint64(*state.Receipt.TreeSize))
	}
	return entry, nil
}

// holderWitnessed is what the holder's own profile reports of a witnessed
// chain the copy does not carry: the witness, and for a chain over an
// earlier checkpoint the steps it covers.
func holderWitnessed(chain map[string]interface{}) map[string]any {
	out := map[string]any{"witness": chainWitnessHost(chain), "extent": chain["extent"]}
	if at, _ := chain["checkpoint_at"].(string); at != "" {
		out["at"] = at
	}
	if chain["extent"] == "part" {
		k, _ := JSONUint(chain["steps_witnessed"])
		n, _ := JSONUint(chain["steps"])
		out["steps_witnessed"], out["steps"] = k, n
	}
	return out
}

// holderWitnessedLine says, in attributed voice, that the holder's own
// profile reports the deal witnessed and that the copy does not carry it.
// For a chain over an earlier checkpoint it names the covered steps and
// never says this checkpoint is witnessed.
func holderWitnessedLine(chain map[string]interface{}) string {
	host := chainWitnessHost(chain)
	at, _ := chain["checkpoint_at"].(string)
	cut := func(what string) string {
		if at == "" {
			return what
		}
		return what + " cut at " + at
	}
	const notCarried = "This copy does not carry this witnessing (it would show your shelf's position and cadence), so whoever you send it to does not see it. "
	if chain["extent"] == "part" {
		k, _ := JSONUint(chain["steps_witnessed"])
		n, _ := JSONUint(chain["steps"])
		if k >= n {
			// Every step, through an earlier checkpoint: a sealed report
			// after it moved the checkpoint without adding a step.
			return fmt.Sprintf("Your own profile reports all %d steps witnessed by %s, through %s, as capsulectl reported from your own book. ", n, host, cut("an earlier checkpoint")) + notCarried
		}
		{
			rest := "the later steps are not witnessed yet"
			switch r, _ := chain["rest"].(map[string]interface{}); r["state"] {
			case "scheduled":
				rest = "the later steps go to the witness at the next tick of this profile's checkpoint cadence" + cadencePhrase(r)
			case "unverified":
				rest = "the later steps did not verify: the witness's signature for the current checkpoint is held, but the check against the witness this profile names now failed"
			}
			return fmt.Sprintf("Your own profile reports steps 1 to %d of %d witnessed by %s, through %s, as capsulectl reported from your own book; %s. ", k, n, host, cut("an earlier checkpoint"), rest) + notCarried
		}
	}
	return fmt.Sprintf("Your own profile reports this checkpoint witnessed by %s, on %s, as capsulectl reported from your own book. ", host, cut("a cadence checkpoint")) + notCarried
}

// chainWitnessHost is the host of the first witness receipt a chain holds.
func chainWitnessHost(chain map[string]interface{}) string {
	inner, _ := chain["cadence"].(map[string]interface{})
	witnesses, _ := inner["witnesses"].([]interface{})
	entry, _ := firstOf(witnesses).(map[string]interface{})
	host := fmt.Sprint(entry["ts_url"])
	if u, err := url.Parse(host); err == nil && u.Host != "" {
		host = u.Host
	}
	return host
}

func firstOf(list []interface{}) interface{} {
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// dealScopeLine is printed on the face of every receipt, report page and
// email: a receipt is about one deal, never about the agent's whole activity.
const dealScopeLine = "This receipt covers this one exchange. It is not a record of everything the agent did."

// dealDidLine says what kind of evidence the "did" part is. What was asked,
// proposed and approved happened in the conversation on the agent's device,
// so a seal there is the right record of it; what the agent did happened
// elsewhere, so the seal is the agent's own report unless an independent
// source is attached. A party's own email is that party's word, not an
// independent source. sources names the independent sources a deal recorded
// for what the agent did.
func dealDidLine(sources []string) string {
	const conversation = "What you asked, what was proposed and what you approved are sealed on the agent's device, where they happened. "
	if len(sources) == 0 {
		return conversation + "What the agent did is the agent's own report: no independent source is attached."
	}
	return conversation + "What the agent did is the agent's own report, with an independent source attached: " + strings.Join(sources, "; ") + "."
}

// dealDidSources lists the independent sources a deal recorded for what the
// agent did. A signed email is never one (merchantDidSources).
func dealDidSources(events []sealedEvent) []string { return merchantDidSources(events) }

// dealDidLineOf reads the did line the report bundle carries, so the page and
// the email say the same thing.
func dealDidLineOf(b map[string]interface{}) string {
	deal := dealReportOf(b)
	if line, ok := deal["did_line"].(string); ok && line != "" {
		return line
	}
	return dealDidLine(nil)
}

// dealEmailVerifyLine is what the email says about checking the receipt.
// It names no witness state of its own: the attached page's verification
// section is the one verdict, and the email does not give a second
// (capsule-cli#341; the report's JSON keeps the rung for the agent).
const dealEmailVerifyLine = "The attached page checks itself when it is opened. To check every seal and signature, run capsulectl deal verify --bundle bundle.json; to check the witness signature too, add --witness-directory with a witness directory you trust."

// dealAssurance names the rung the report stands on, from the bundle itself,
// and says the witness state truthfully. "witnessed" needs a receipt in the
// bundle: on the deal's own checkpoint, or (the default) on the cadence
// checkpoint the deal's checkpoint is anchored in. Otherwise the record is
// sealed by the agent's own device, and the text says whether it is still
// scheduled for the next tick or waiting for the witness.
func dealAssurance(b, producer map[string]interface{}) map[string]any {
	out := dealAssuranceRung(b, producer)
	if line := dealProducedByLine(b); line != "" {
		out["text"] = out["text"].(string) + " " + line
		out["produced_by"] = line
	}
	deal := dealReportOf(b)
	if line, _ := deal["instructions"].(string); line != "" {
		out["text"] = out["text"].(string) + " " + line
		out["instructions"] = line
	}
	return out
}

// dealProducedByLine is "Produced by capsulectl <version> (<commit>)." from
// the bundle's x-deal-v0 extension, or "" when it names none.
func dealProducedByLine(b map[string]interface{}) string {
	deal := dealReportOf(b)
	list, _ := deal["produced_by"].([]interface{})
	var names []string
	for _, v := range list {
		if s, ok := v.(string); ok && s != "" {
			names = append(names, s)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "Produced by " + strings.Join(names, ", then ") + "."
}

// The rung and the witness words of a copy come from what the copy carries:
// a witnessed chain (only copies written before u225 carry one) or a receipt
// on its own checkpoint (checkpoint.witnesses). A new copy carries no chain
// (u219, u225: it shows the holder's shelf position and cadence), so a
// witness that saw only the holder's shelf is never claimed for it. The
// words for every other state (scheduled, pending, the witness signature did
// not verify, and witnessed on the holder's own profile only) come from
// producer, the producer's own state when the report was made, for the
// holder's own output; nil for a bundle read from a file with no state.
func dealAssuranceRung(b, producer map[string]interface{}) map[string]any {
	cadence := CadenceChainOf(b)
	carried := len(cadence) > 0
	if !carried && producer != nil {
		cadence = producer
	}
	state, _ := cadence["state"].(string)
	cp, _ := b["checkpoint"].(map[string]interface{})
	witnesses, _ := cp["witnesses"].([]interface{})
	switch {
	case state == "witnessed" && carried:
		inner, _ := cadence["cadence"].(map[string]interface{})
		witnesses, _ = inner["witnesses"].([]interface{})
	case len(witnesses) > 0:
		// A receipt on the copy's own checkpoint: nothing from the holder's
		// shelf (its tick time, its covered steps) describes it.
		cadence = map[string]interface{}{}
	}
	// Of the receipts a copy carries, only those markCopyReceipts checked
	// count.
	if mark, marked := producer[copyReceiptsKey].(copyReceipts); marked {
		switch {
		case state == "witnessed" && carried && len(mark.chain) > 0:
			witnesses = mark.chain
		case len(mark.own) > 0:
			witnesses, cadence = mark.own, map[string]interface{}{}
		default:
			witnesses, cadence = nil, producer
			if state, _ = producer["state"].(string); state != "witnessed" && mark.state != "" {
				state = mark.state
			}
		}
	}
	sealed := "Sealed by my agent: tamper-evident against ourselves and the agent, not non-repudiation. The key that sealed it is on the agent's own device; it does not cover the agent host's own records. "
	if len(witnesses) == 0 {
		out := map[string]any{"rung": "self_attested", "witness_state": "not_configured"}
		switch state {
		case "witnessed":
			// Witnessed on the holder's own shelf, which the copy does not
			// carry: said to the holder in attributed voice, never as the
			// copy's rung (u219).
			out["witness_state"] = "not_carried"
			out["holder_witnessed"] = holderWitnessed(cadence)
			sealed += holderWitnessedLine(cadence)
		case "not_carried":
			out["witness_state"] = "not_carried"
			sealed += "This copy was written without a witnessed chain, and a file does not say whether the witness is pending or was never set up. "
		case "scheduled":
			out["witness_state"] = "scheduled"
			sealed += "Witness pending. A receipt is not witnessed at the moment it is made: its checkpoint goes to the witness at the next tick of this profile's checkpoint cadence" + cadencePhrase(cadence) + ", and only then can it be witnessed. Until then it is sealed on this device only. "
		case "unverified":
			out["witness_state"] = "unverified"
			sealed += "Witness signature did not verify: the witness's signature is held, but the check against the witness this profile names now failed, so the record is sealed on this device only and is not shown as witnessed. "
		case stateRegisteredOnly:
			out["witness_state"] = stateRegisteredOnly
			sealed += "Registered only: the witness did not check that this continues the earlier log, so this record is not shown as witnessed. "
		case "pending":
			out["witness_state"] = "pending"
			// The cadence's text says whether and why it is retried; a
			// delivery failed for good is not, so it is not called pending
			// (capsule-cli#335).
			text, ok := cadence["text"].(string)
			switch {
			case ok && strings.HasPrefix(text, cli.WitnessNotDelivered):
				sealed += "This checkpoint was sent at a cadence tick. Witness " + text + " "
			case ok:
				sealed += "This checkpoint was sent at a cadence tick, but no witness signature has come back yet. Witness " + text + " "
			default:
				sealed += "Witness pending. This checkpoint was sent at a cadence tick, but no witness signature has come back yet; it is retried at every tick. "
			}
			// A timeout is the witness being slow, never a consent ask (capsule-cli#644): its reason is passed on
			// so an agent can tell the two apart.
			if reason := cadence["reason"]; reason == "network_consent_needed" || reason == "refused" || reason == "witness_timeout" {
				out["witness_reason"] = reason
			}
		}
		out["text"] = sealed + dealDidLineOf(b)
		return out
	}
	entry, _ := witnesses[0].(map[string]interface{})
	host := fmt.Sprint(entry["ts_url"])
	if u, err := url.Parse(host); err == nil && u.Host != "" {
		host = u.Host
	}
	// When the checkpoint was cut: the tick's time, coarsened to the minute.
	// A receipt on the deal's own checkpoint (no tick) has no such time.
	when := "a checkpoint covering these steps, sent at a cadence tick after them"
	out := map[string]any{"rung": "witnessed", "witness_state": "witnessed", "witness": host}
	if at, _ := cadence["checkpoint_at"].(string); at != "" {
		when = "this receipt's checkpoint, cut at " + at + " at a cadence tick after its steps"
		out["checkpoint_at"] = at
	}
	// Witnessed in part: the receipt covers an earlier checkpoint of this
	// deal, which the bundle shows the current one extends (a consistency
	// proof, checked by capsulectl verify). The steps after it are sealed on
	// this device only until a later tick covers them.
	// (An earlier checkpoint that already held every step, with only sealed
	// reports after it, witnesses them all.)
	k, _ := JSONUint(cadence["steps_witnessed"])
	n, _ := JSONUint(cadence["steps"])
	if cadence["extent"] == "part" && k < n {
		out["rung"] = "witnessed_in_part"
		out["steps_witnessed"], out["steps"] = k, n
		rest := "Witness pending for the rest. "
		switch r, _ := cadence["rest"].(map[string]interface{}); r["state"] {
		case "scheduled":
			rest = "Witness pending for the rest: the current checkpoint goes to the witness at the next tick of this profile's checkpoint cadence" + cadencePhrase(r) + ". "
		case "unverified":
			rest = "The rest did not verify: the witness's signature for the current checkpoint is held, but the check against the witness this profile names now failed. "
		}
		out["text"] = fmt.Sprintf(
			"Witnessed in part: %s, an independent log, signed %s. That signature covers steps 1 to %d of %d: those existed, unchanged, by then. Steps %d to %d are sealed by my agent on this device only. %s%sIt does not confirm what the agent did. The witness signature is in the attached bundle; check it with capsulectl deal verify --bundle bundle.json --witness-directory DIRECTORY.json, using a witness directory you trust. %s",
			host, when, k, n, k+1, n, coverageSentence(b, k, n), rest, dealDidLineOf(b))
		return out
	}
	out["text"] = fmt.Sprintf(
		"Witnessed: %s, an independent log, signed %s: the record existed, unchanged, by then. It does not confirm what the agent did. The witness signature is in the attached bundle; check it with capsulectl deal verify --bundle bundle.json --witness-directory DIRECTORY.json, using a witness directory you trust. %s", host, when, dealDidLineOf(b))
	return out
}

// coverageSentence names what the witnessed steps and the witness-pending
// steps hold, from the deal extension's witness_coverage, or "" when the
// steps hold no act.
func coverageSentence(b map[string]interface{}, k, n uint64) string {
	deal := dealReportOf(b)
	c, _ := deal["witness_coverage"].(map[string]interface{})
	var out string
	if s, _ := c["witnessed_acts"].(string); s != "" {
		out += fmt.Sprintf("Witnessed, steps 1 to %d: %s. ", k, s)
	}
	if s, _ := c["pending_acts"].(string); s != "" {
		out += fmt.Sprintf("Witness pending, steps %d to %d: %s. ", k+1, n, s)
	}
	return out
}

type dealEmailView struct {
	Demo        bool
	Scope       string
	Asked       string
	Outcome     string
	Assurance   string
	Countersign string
	Did         []dealReportItem
	// Authority is the AUTHORITY block of each action of a typed deal.
	Authority      []dealAuthorityBlock
	AuthorityOrder string
	Anomalies      []dealReportItem
	Merchant       []dealMerchantRow
	Deadlines      []dealDeadline
	Cancellations  []dealCancellation
	Lifecycle      dealLifecycle
	// ComposedNote, for a report off the deal's log (capsule-cli#294), says
	// where the deal stood when capsulectl made this email, dated, apart
	// from the report, which is as of its checkpoint: a mail app runs no
	// script, so the email cannot say where it stands when it is read.
	ComposedNote string
	EmailScope   string
	Steps        int
	VerifyLine   string
	NotClaimed   []string
	CheckedNote  string
	// MerchantNote says what stands behind the merchant section, once.
	MerchantNote string
	DeadlineNote string
}

// DeadlinesHeading names the dates section: cancel-by dates, as before, unless
// a due date is among them.
func (view dealEmailView) DeadlinesHeading() string {
	for _, d := range view.Deadlines {
		if d.DueBy != "" {
			return "Cancel-by and due dates"
		}
	}
	return "Cancel-by dates"
}

const dealEmailMerchantNote = "Two different things stand behind each email. The signing domain's DKIM signature is checked against its key, saved when the email was sealed. If that key was read from the domain's DNS, a passing check shows what that domain signed, and it does not depend on the agent. Our seal shows this device held these exact bytes no later than the seal time; who signed them is checked by that DKIM signature, not by our seal. Amounts, dates and order numbers are read from the email by capsulectl and may be misread."

var dealEmailNotClaimed = []string{
	"Tamper-evident against ourselves and the agent, not non-repudiation: it shows the record was not changed after it was made, not who made it.",
	"It covers this skill's own records only, never the agent host's own store: a change there is not detected.",
	"It records what the agent reported doing; it does not prove what the merchant charged or shipped.",
	"Running capsulectl deal check is advisory: steps the agent never sealed are not in it.",
}

const dealEmailVerify = "capsulectl deal verify --bundle bundle.json"

var dealEmailHTML = template.Must(template.New("email").Parse(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Receipt</title></head>
<body style="margin:0;padding:16px;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;font-size:15px;line-height:1.5;color:#1a1a1a;background:#ffffff;">
<div style="max-width:640px;margin:0 auto;">
<h1 style="font-size:20px;margin:0 0 8px;">Receipt{{if .Demo}} <span style="font-size:13px;border:1px solid #b45309;color:#b45309;padding:0 6px;border-radius:4px;">DEMO</span>{{end}}</h1>
<p style="margin:0 0 8px;font-weight:600;">{{.Scope}}</p>
<h2 style="font-size:16px;margin:16px 0 4px;">What you asked</h2>
<p style="margin:0;">&ldquo;{{.Asked}}&rdquo;</p>
<h2 style="font-size:16px;margin:16px 0 4px;">What the agent did</h2>
<ul style="margin:0;padding-left:20px;">{{range .Did}}<li>{{if .At}}{{.At}} &middot; {{end}}{{.Text}}</li>{{else}}<li>Nothing yet.</li>{{end}}</ul>
{{if .Authority}}<h2 style="font-size:16px;margin:16px 0 4px;">Authority</h2>
<p style="margin:0;color:#444;">{{.AuthorityOrder}}</p>
{{range .Authority}}<p style="margin:8px 0 2px;font-weight:600;">{{if not .Covered}}&#9888;&#65039; {{end}}{{.Action}}</p>
<ul style="margin:0;padding-left:20px;">{{range .Layers}}<li>{{.At}} &middot; {{.Text}}{{if .Note}}<br><span style="color:#444;">{{.Note}}</span>{{end}}</li>{{end}}</ul>{{end}}{{end}}
<p style="margin:4px 0 0;color:#444;">Outcome: {{.Outcome}} &middot; {{.Steps}} sealed steps</p>
<p style="margin:12px 0 8px;color:#444;">{{.Assurance}}</p>
<p style="margin:0 0 16px;color:#444;">{{.Countersign}}</p>
<h2 style="font-size:16px;margin:16px 0 4px;">Anomalies</h2>
<ul style="margin:0;padding-left:20px;">{{range .Anomalies}}<li>{{if .Side}}{{.Side}} side: {{end}}{{.Text}}</li>{{else}}<li>None found.</li>{{end}}</ul>
<h2 style="font-size:16px;margin:16px 0 4px;">Where this receipt stands</h2>
<p style="margin:0 0 4px;">{{.Lifecycle.Text}}</p>
{{if .Lifecycle.Later}}<ul style="margin:0;padding-left:20px;">{{range .Lifecycle.Later}}<li>{{.At}} &middot; confirms the close: {{.Text}}</li>{{end}}</ul>{{end}}
<p style="margin:4px 0 0;color:#444;">{{.Lifecycle.MayChange}} (as of {{.Lifecycle.AsOf}})</p>
{{if .ComposedNote}}<p style="margin:4px 0 0;color:#444;">{{.ComposedNote}}</p>{{end}}
{{if .Deadlines}}<h2 style="font-size:16px;margin:16px 0 4px;">{{.DeadlinesHeading}}</h2>
<ul style="margin:0;padding-left:20px;">{{range .Deadlines}}<li>{{.Date}} &middot; {{.Marking}}: {{.Text}}. {{.Holds}}</li>{{end}}</ul>
<p style="margin:4px 0 0;color:#444;">{{.DeadlineNote}}</p>{{end}}
{{range .Cancellations}}<h2 style="font-size:16px;margin:16px 0 4px;">Your cancellation</h2>
<p style="margin:0 0 4px;font-weight:600;">What this shows</p>
<ul style="margin:0;padding-left:20px;">{{range .Proven}}<li>{{.}}</li>{{end}}</ul>
<p style="margin:8px 0 4px;font-weight:600;">What this does not show</p>
<ul style="margin:0;padding-left:20px;color:#444;">{{range .NotProven}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{if .Merchant}}<h2 style="font-size:16px;margin:16px 0 4px;">Emails kept with this receipt</h2>
<p style="margin:0 0 4px;font-weight:600;">{{.EmailScope}}</p>
<p style="margin:0 0 8px;color:#444;">{{.MerchantNote}}</p>
{{range .Merchant}}<div style="border:1px solid #d9d9e0;border-radius:6px;padding:8px 12px;margin:8px 0;">
<p style="margin:0 0 4px;font-weight:600;">{{if .OrderID}}Order {{.OrderID}}{{else}}Email{{end}}</p>
<p style="margin:0 0 4px;{{if .Verified}}color:#1d6b35;{{else}}color:#9a3b00;{{end}}">Email signature: {{.MerchantSays}}</p>
<p style="margin:0 0 4px;color:#444;">Our seal: {{.WeSay}}</p>
{{if eq .KeySource "supplied"}}<p style="margin:0 0 4px;color:#9a3b00;">The signing domain's key was supplied by hand, not read from its DNS.</p>{{end}}
<table style="border-collapse:collapse;width:100%;font-size:14px;">
{{if .Approved}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">You approved{{if .ApprovedBasis}} ({{.ApprovedBasis}}){{end}}</th><td>{{.Approved}}</td></tr>{{end}}
{{if .AgentReported}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">The agent reported paying</th><td>{{.AgentReported}}</td></tr>{{end}}
{{if .Charged}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">Amount read from the email</th><td>{{.Charged}}</td></tr>{{end}}
{{if .ChargedOn}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">Charged on (as the email states)</th><td>{{.ChargedOn}}</td></tr>{{end}}
{{if .EmailDated}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">Email dated</th><td>{{.EmailDated}}</td></tr>{{end}}
{{if .CancelBy}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">Cancel by (read from the email)</th><td>{{.CancelBy}}</td></tr>{{end}}
{{if .Domains}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">Signing domain</th><td>{{.Domains}}</td></tr>{{end}}
{{if .KeySize}}<tr><th style="text-align:left;padding:2px 8px 2px 0;color:#444;font-weight:600;">Signing domain's key</th><td>{{.KeySize}}, sealed when the email was sealed</td></tr>{{end}}
</table></div>{{end}}{{end}}
<h2 style="font-size:16px;margin:16px 0 4px;">Check it yourself</h2>
<p style="margin:0;">{{.CheckedNote}}</p>
<pre style="margin:8px 0 0;padding:8px;background:#f4f4f0;border-radius:4px;white-space:pre-wrap;word-break:break-all;">{{.VerifyLine}}</pre>
<h2 style="font-size:16px;margin:16px 0 4px;">What this does not claim</h2>
<ul style="margin:0;padding-left:20px;color:#444;">{{range .NotClaimed}}<li>{{.}}</li>{{end}}</ul>
</div></body></html>
`))

// dealEmail builds the receipt message. It has no From or To: the agent
// host's email tool addresses and sends it.
func dealEmail(view dealEmailView, page, bundle []byte, at time.Time) (eml []byte, subject, text, htmlBody string, err error) {
	view.Scope = dealScopeLine
	view.VerifyLine = dealEmailVerify
	view.NotClaimed = dealEmailNotClaimed
	view.EmailScope = emailScopeAnySender
	view.MerchantNote = dealEmailMerchantNote
	view.DeadlineNote = deadlineNotEnforced
	view.CheckedNote = "This copy cannot check itself: mail apps do not run scripts. Open the attached receipt.html in a browser, where it checks every sealed step offline, or save bundle.json and run:"
	asked := view.Asked
	if r := []rune(asked); len(r) > 60 {
		asked = string(r[:59]) + "…"
	}
	subject = "Receipt: " + asked
	if view.Demo {
		subject = "DEMO · " + subject
	}
	if view.Countersign == "" {
		view.Countersign = dealNotCountersignedText
	}
	var tb strings.Builder
	if view.Demo {
		tb.WriteString("DEMO\n\n")
	}
	fmt.Fprintf(&tb, "%s\n\nWhat you asked: \"%s\"\n\nWhat the agent did:\n", view.Scope, view.Asked)
	if len(view.Did) == 0 {
		tb.WriteString("- Nothing yet.\n")
	}
	for _, d := range view.Did {
		if d.At != "" {
			fmt.Fprintf(&tb, "- %s · %s\n", d.At, d.Text)
			continue
		}
		fmt.Fprintf(&tb, "- %s\n", d.Text)
	}
	if len(view.Authority) > 0 {
		tb.WriteString("\nAuthority:\n" + view.AuthorityOrder + "\n")
		for _, b := range view.Authority {
			mark := ""
			if !b.Covered {
				mark = "⚠️ "
			}
			fmt.Fprintf(&tb, "%s%s\n", mark, b.Action)
			for _, l := range b.Layers {
				fmt.Fprintf(&tb, "- %s · %s\n", l.At, l.Text)
				if l.Note != "" {
					fmt.Fprintf(&tb, "  %s\n", l.Note)
				}
			}
		}
	}
	fmt.Fprintf(&tb, "Outcome: %s · %d sealed steps\n\n%s\n\n%s\n\nAnomalies:\n", view.Outcome, view.Steps, view.Assurance, view.Countersign)
	if len(view.Anomalies) == 0 {
		tb.WriteString("- None found.\n")
	}
	for _, a := range view.Anomalies {
		side := ""
		if a.Side != "" {
			side = a.Side + " side: "
		}
		fmt.Fprintf(&tb, "- %s%s\n", side, a.Text)
	}
	fmt.Fprintf(&tb, "\nWhere this receipt stands:\n%s\n", view.Lifecycle.Text)
	for _, l := range view.Lifecycle.Later {
		fmt.Fprintf(&tb, "- %s · confirms the close: %s\n", l.At, l.Text)
	}
	fmt.Fprintf(&tb, "%s (as of %s)\n", view.Lifecycle.MayChange, view.Lifecycle.AsOf)
	if view.ComposedNote != "" {
		fmt.Fprintf(&tb, "%s\n", view.ComposedNote)
	}
	if len(view.Deadlines) > 0 {
		tb.WriteString("\n" + view.DeadlinesHeading() + ":\n")
		for _, d := range view.Deadlines {
			fmt.Fprintf(&tb, "- %s · %s: %s. %s\n", d.date(), d.Marking, d.Text, d.Holds)
		}
		fmt.Fprintf(&tb, "%s\n", view.DeadlineNote)
	}
	for _, c := range view.Cancellations {
		tb.WriteString("\nYour cancellation\nWhat this shows:\n")
		for _, p := range c.Proven {
			fmt.Fprintf(&tb, "- %s\n", p)
		}
		tb.WriteString("What this does not show:\n")
		for _, p := range c.NotProven {
			fmt.Fprintf(&tb, "- %s\n", p)
		}
	}
	if len(view.Merchant) > 0 {
		fmt.Fprintf(&tb, "\nEmails kept with this receipt:\n%s\n%s\n", view.EmailScope, view.MerchantNote)
		for _, m := range view.Merchant {
			title := "Email"
			if m.OrderID != "" {
				title = "Order " + m.OrderID
			}
			fmt.Fprintf(&tb, "\n%s\n- Email signature: %s\n- Our seal: %s\n", title, m.MerchantSays, m.WeSay)
			if m.KeySource == "supplied" {
				tb.WriteString("- The signing domain's key was supplied by hand, not read from its DNS.\n")
			}
			approved, key := "You approved", ""
			if m.ApprovedBasis != "" {
				approved += " (" + m.ApprovedBasis + ")"
			}
			if m.KeySize != "" {
				key = m.KeySize + ", sealed when the email was sealed"
			}
			for _, f := range []struct{ label, value string }{
				{approved, m.Approved},
				{"The agent reported paying", m.AgentReported},
				{"Amount read from the email", m.Charged},
				{"Charged on (as the email states)", m.ChargedOn},
				{"Email dated", m.EmailDated},
				{"Cancel by (read from the email)", m.CancelBy},
				{"Signing domain", m.Domains},
				{"Signing domain's key", key},
			} {
				if f.value != "" {
					fmt.Fprintf(&tb, "- %s: %s\n", f.label, f.value)
				}
			}
		}
	}
	fmt.Fprintf(&tb, "\nCheck it yourself: %s\n  %s\n\nWhat this does not claim:\n", view.CheckedNote, view.VerifyLine)
	for _, n := range view.NotClaimed {
		fmt.Fprintf(&tb, "- %s\n", n)
	}
	text = tb.String()
	var hb bytes.Buffer
	if err = dealEmailHTML.Execute(&hb, view); err != nil {
		return nil, "", "", "", err
	}
	htmlBody = hb.String()

	var msg bytes.Buffer
	mixed := multipart.NewWriter(&msg)
	fmt.Fprintf(&msg, "MIME-Version: 1.0\r\nDate: %s\r\nSubject: %s\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n",
		at.UTC().Format(time.RFC1123Z), mime.QEncoding.Encode("utf-8", subject), mixed.Boundary())
	var altBody bytes.Buffer
	alt := multipart.NewWriter(&altBody)
	for _, part := range []struct{ ctype, body string }{{"text/plain; charset=utf-8", text}, {"text/html; charset=utf-8", htmlBody}} {
		w, err := alt.CreatePart(textproto.MIMEHeader{"Content-Type": {part.ctype}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, "", "", "", err
		}
		qp := quotedprintable.NewWriter(w)
		if _, err = qp.Write([]byte(part.body)); err != nil {
			return nil, "", "", "", err
		}
		if err = qp.Close(); err != nil {
			return nil, "", "", "", err
		}
	}
	if err = alt.Close(); err != nil {
		return nil, "", "", "", err
	}
	w, err := mixed.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/alternative; boundary=" + alt.Boundary()}})
	if err != nil {
		return nil, "", "", "", err
	}
	if _, err = w.Write(altBody.Bytes()); err != nil {
		return nil, "", "", "", err
	}
	for _, a := range []struct {
		name, ctype string
		body        []byte
	}{{"receipt.html", "text/html; charset=utf-8", page}, {"bundle.json", "application/json", bundle}} {
		w, err := mixed.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {a.ctype + "; name=\"" + a.name + "\""},
			"Content-Disposition":       {"attachment; filename=\"" + a.name + "\""},
			"Content-Transfer-Encoding": {"base64"},
		})
		if err != nil {
			return nil, "", "", "", err
		}
		enc := base64.StdEncoding.EncodeToString(a.body)
		for len(enc) > 76 {
			if _, err = w.Write([]byte(enc[:76] + "\r\n")); err != nil {
				return nil, "", "", "", err
			}
			enc = enc[76:]
		}
		if _, err = w.Write([]byte(enc + "\r\n")); err != nil {
			return nil, "", "", "", err
		}
	}
	if err = mixed.Close(); err != nil {
		return nil, "", "", "", err
	}
	return msg.Bytes(), subject, text, htmlBody, nil
}

// cadencePhrase is how a receipt says when a pending checkpoint reaches the
// witness, from the cadence words the bundle carries ("every 1h, give or
// take 10m"): ", within about 1h10m (every 1h, give or take 10m)", the
// interval plus the jitter. Words it cannot read are shown as they are.
func cadencePhrase(cadence map[string]interface{}) string {
	words, _ := cadence["cadence"].(string)
	if words == "" {
		return ""
	}
	interval, jitter, ok := strings.Cut(strings.TrimPrefix(words, "every "), ", give or take ")
	longest, err := time.ParseDuration(interval)
	if ok {
		var j time.Duration
		if j, err = time.ParseDuration(jitter); err == nil {
			longest += j
		}
	}
	if !strings.HasPrefix(words, "every ") || err != nil {
		return " (" + words + ")"
	}
	return ", within about " + aboutDuration(longest) + " (" + words + ")"
}
