package deal

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const passed = "The check passed. It has no question for you. It compared what your agent says it will do with what you asked for and agreed. It can't tell whether the agent then does exactly that."

const run = "capsulectl --profile p deal"

// onScreen is a form's text with its wrapping undone.
func onScreen(form string) string { return strings.Join(strings.Fields(wrapPlain(form)), " ") }

func holds(t *testing.T, form string, want ...string) {
	t.Helper()
	for _, w := range want {
		assert.Contains(t, onScreen(form), strings.Join(strings.Fields(w), " "))
	}
}

func TestAPassingCheckIsShortAndKeepsEveryWarning(t *testing.T) {
	got := plainCheck([]byte(`{"verdict":"pass","deal_id":"deal-1","check_id":"c1","demo":true,"say":"First payment to this address.",
		"approval_text":"Pay $4.54 to Shop: sticker?\n$4.54 · within your $5 per-order limit","approval_id":"abc",
		"rules_notice":"The rules line.","note":"Told them before.","unverified":["payee","price"],"stale_after_minutes":15,
		"differences":[{"text":"The price changed."}],"picked_by_agent":[{"label":"colour","value":"red"}],
		"picked_unattributed":[{"label":"item","value":"otter"}],"open_deadlines":[{"cancel_by":"2026-10-03"}],
		"rules_offer":{"say":"Newer rules are ready."},"snapshot_id":"s","sequence":4}`), run)
	holds(t, got, "This is a demo.", passed, "Checked: Pay $4.54 to Shop: sticker", "within your $5 per-order limit", "First payment to this address.",
		"The rules line.", "Told them before.", "The price changed.", "Your agent chose this, not you: colour red", "I have no record that you named the item \"otter\".",
		"Not compared: payee; price", "2026-10-03", "Newer rules are ready.", "It stays current for 15 minutes. Deal deal-1, check c1.", restLine)
	assert.NotContains(t, got, "sticker?", "a pass asks no question")
	assert.NotContains(t, got, "snapshot")
	assert.Less(t, len(strings.Split(wrapPlain(got), "\n")), 30)

	valid := plainCheck([]byte(`{"verdict":"pass","deal_id":"d","check_id":"c","check_response":{"valid_until":"2026-10-03T12:15:00Z"}}`), run)
	assert.Contains(t, valid, "Valid until 2026-10-03 12:15 UTC. Deal d, check c.")
}

func TestAPausedCheckShowsItsChoicesAndTheCommandThatAnswers(t *testing.T) {
	got := plainCheck([]byte(`{"verdict":"pause","deal_id":"d","check_id":"c","say":"PAUSED FOR YOU\nPay $9.54?","stale_after_minutes":15,
		"options":[{"id":"hold","label":"Hold"},{"id":"proceed","label":"Pay $9.54 anyway"}],"rules_now":{"say":"Newer rules are ready."}}`), run)
	holds(t, got, "PAUSED FOR YOU", "Newer rules are ready.", "It stays current for 15 minutes. Deal d, check c.", "Hold:", "Pay $9.54 anyway:")
	for _, choice := range []string{"hold", "proceed"} {
		assert.Contains(t, wrapPlain(got), "\n    "+run+` note --deal d --kind approval --check c --shown-card card-c.txt --said "YOUR WORDS" --choice `+choice+"\n", "the command is left whole")
	}
	assert.Contains(t, wrapPlain(got), "\ncat > card-c.txt <<'END_c'\nPAUSED FOR YOU\nPay $9.54?\nEND_c\n", "the card is saved byte for byte")
}

func TestADeniedCheckSaysWhatToDoNext(t *testing.T) {
	got := plainCheck([]byte(`{"verdict":"deny","deal_id":"d","check_id":"c","say":"NOT ALLOWED BY YOUR RULES\nI won't pay."}`), run)
	holds(t, got, "NOT ALLOWED BY YOUR RULES", "Next: do not do this.", "Deal d, check c.")
	assert.Empty(t, plainCheck([]byte(`{"verdict":"","deal_id":"d","check_id":"c"}`), run))
}

func TestAReportSaysWhatHappenedWhatIsShownAndWhatToRunNext(t *testing.T) {
	old := plainReport([]byte(`{"asked":"a sticker","deal_id":"d","did":[{"text":"Checked before paying: flagged"}],
		"anomalies":[{"text":"Tried paying: over your limit"}],"countersign":{"finding":"not_countersigned","text":"Not countersigned: nobody signed."},
		"assurance":{"text":"Sealed by my agent: tamper-evident against ourselves and the agent, not non-repudiation: the signing seed is on this machine."},
		"lifecycle":{"open":{"text":"Open: waiting for the confirmation."}},"report":{}}`), run)
	holds(t, old, "You asked for: a sticker", "Checked before paying: flagged", "Problem: Tried paying: over your limit", "Not countersigned: nobody signed.",
		"do not prove to someone else", "Open: waiting for the confirmation.", "Next: write the page to read it:", run+" report --deal d --html report.html")
	assert.NotContains(t, old, "repudiation")

	findings := plainCheck([]byte(`{"verdict":"deny","deal_id":"d","check_id":"c","say":"Not allowed.","rules":{"findings":[{"limit":25}]}}`), run)
	holds(t, findings, "as your rules checker gave them.")

	v1 := plainReport([]byte(`{"asked":"lamp","deal_id":"d","confirmation":{"lines":["No confirmation email is recorded."]},
		"countersign":{"finding":"not_countersigned"},"settled_note":"Not signed by you.","reader_notice":"Old readers refuse it.",
		"report":{"settled":false,"rows":[{"id":"paid_as_agreed","status":"not_due","owed_by":"buyer","due":"2026-11-01T23:59:59Z","owed":{"amount_minor":6000,"currency":"USD"}}]}}`), run)
	holds(t, v1, "You asked for: lamp", "paid as agreed: not due. Agreed: buyer pays $60.00 by 2026-11-01", "Not settled yet.", "Not signed by you.",
		"No confirmation email is recorded.", "Old readers refuse it.", "Not countersigned: no other party has signed this record.", "records on this computer")
	assert.Less(t, len(strings.Split(wrapPlain(v1), "\n")), 25)
}

func TestAWrittenReportKeepsItsWarningsOnce(t *testing.T) {
	assert.Equal(t, "Your report is written: r.json. Open it to read it.\n"+restLine,
		plainReport([]byte(`{"file":"r.json","reader_notice":"Older readers cannot open it."}`), run), "stderr has said the readers' notice")
	got := plainReport([]byte(`{"html":"p.html","share":{"audience":"counterparty","recipient":"Ann","item_name_notice":"It names the item.","tracking_numbers_included":true},
		"held_orders":[{"reasons":["over your limit"],"answer":null}],"anomalies":[{"text":"A code was asked for."}]}`), run)
	holds(t, got, "A copy for Ann is written: p.html.", "It has not been sent.", "It names the item.", "A code was asked for.", "over your limit", "answer: none", "tracking numbers")
	receipt := plainReport([]byte(`{"say":"Already said."}`), run)
	assert.True(t, strings.HasPrefix(receipt, "Already said."), receipt)
	assert.Empty(t, plainReport([]byte(`{"report":{}}`), run), "no file and no sentence: the generic form")
}

func TestAnOffersPlainForm(t *testing.T) {
	assert.Equal(t, "The offer is written to o.json. It has not been sent. Send it to the other side. With capsulectl they open it with `capsulectl deal receive FILE`.",
		plainOffer([]byte(`{"offer":"d","file":"o.json"}`), run))
	assert.Equal(t, "The offer is written to o.json. It stays with you: the other side keeps no signed records of its own. Once your admission decision and intent are sealed, agree to it yourself:\n    "+run+" agree d",
		plainOffer([]byte(`{"offer":"d","file":"o.json","note":"this offer names no key"}`), run))
	assert.Equal(t, "The offer is written to o.json. It stays with you: the buyer keeps no signed records. If you have approved selling rules, or owe money by this offer too, `deal admit` comes first. Once your intent is sealed, agree to it yourself:\n    "+run+" agree d",
		plainOffer([]byte(`{"offer":"d","file":"o.json","role":"seller","note":"this offer names no key"}`), run))
}

func TestADoctorsPlainForm(t *testing.T) {
	assert.Equal(t, "No problem found. Checked: the materiality rule, every seller's store.",
		plainDoctor([]byte(`{"materiality":{"ok":true},"sellers":{"ok":true}}`), run))
	holds(t, plainDoctor([]byte(`{"materiality":{"configured":false,"notice":"no materiality predicate"}}`), run),
		"No materiality rule is set", "deal init --materiality", "deal pin --materiality")
	assert.Equal(t, "materiality rule: digest mismatch.\nseller stores: unreadable.",
		plainDoctor([]byte(`{"materiality":{"ok":false,"issue":"digest mismatch"},"sellers":{"ok":false,"issue":"unreadable"}}`), run))
}

func TestInitsPlainFormSaysWhereTheStoreIsAndWhatIsNext(t *testing.T) {
	with := plainInit([]byte(`{"profile":"deal","store":"/s/db","say":"Sellers can tell.","guarantee":"g","witness":"scheduled","kept_keys":["a -> b"],"kept_keys_note":"Keys are copied.","witness_sees":"hashes only"}`), run)
	holds(t, with, "Your deal profile deal is set up.", "Its records are kept in /s/db", "Sellers can tell.", "Note: g", "a -> b", "Keys are copied.",
		"The witness sees: hashes only", "Next: set up a schedule", "--wait-up-to 5m")
	without := plainInit([]byte(`{"profile":"deal","say":"Sellers can tell.","witness":"not_configured"}`), run)
	holds(t, without, "Next: ask your agent to start a deal.")
}

// A warning or note is shown though no line of the forms names it.
func TestAWarningNoFormNamesIsStillOnTheScreen(t *testing.T) {
	result := `"asked":"a lamp please","deal_id":"d","asked_by":"seller","demo":true,
		"paid_account_notes":["Paid to a different account than agreed."],"admitted_note":"Paid without a passing check.",
		"rules_approval_note":"Your approval is recorded in chat only.","terms_pack_note":"Disputes close in two days.",
		"row_notes":["This row was not recomputed here."],"scope":"Only what this agent did itself.",
		"countersign":{"finding":"not_countersigned"},"grade":{"countersign":{"finding":"unchecked","entries":[{"unchecked_reason":"directory_unreadable"}]}},
		"report":{"rows":[{"id":"paid_as_agreed","status":"agreed","value":"met","ruling":{"independence":"shared_operator"}}]}`
	for name, form := range map[string]string{
		"summary": plainReport([]byte("{"+result+"}"), run),
		"written": plainReport([]byte("{"+result+`,"file":"r.html"}`), run),
	} {
		t.Run(name, func(t *testing.T) {
			holds(t, form, "Paid to a different account than agreed.", "Paid without a passing check.", "Your approval is recorded in chat only.",
				"Disputes close in two days.", "This row was not recomputed here.", "Only what this agent did itself.",
				"Countersignature: unchecked", "Countersignature not checked: directory unreadable", "Not countersigned: no other party", "Independence of the ruling: shared operator", "This is a demo.")
		})
	}
	holds(t, plainReport([]byte("{"+result+"}"), run), "The seller asked for: a lamp please", "paid as agreed: agreed, met")
	holds(t, plainCheck([]byte(`{"verdict":"pass","deal_id":"d","check_id":"c","remote":"unavailable"}`), run), "The remote check gave no usable answer.")
	holds(t, plainReport([]byte(`{"email":{"eml":"report.eml"}}`), run), "Your report is written: report.eml.")
}

// A notice said after the card is shown, and not saved as the card.
func TestTheSavedCardHoldsNoNotice(t *testing.T) {
	form := plainCheck([]byte(`{"verdict":"pause","deal_id":"d","check_id":"c","card":"the card","say":"the card\n\nYou never paid this account.",
		"differences":[{"text":"The price changed from $5 to $6."}],
		"account_notice":"You never paid this account.","options":[{"id":"proceed","label":"Pay"}]}`), run)
	holds(t, form, "You never paid this account.", "The price changed from $5 to $6.")
	assert.Equal(t, 1, strings.Count(form, "You never paid this account."))
	_, saved, _ := strings.Cut(form, "<<'END_c'")
	saved, _, _ = strings.Cut(saved, "END_c")
	assert.Equal(t, "the card", strings.TrimSpace(saved))
}

// The command printed for a yes is one that is taken: it confirms an account
// left open, and says how to leave one open.
func TestThePrintedYesCarriesTheAccountsAnswer(t *testing.T) {
	check := `{"verdict":"pause","deal_id":"d","check_id":"c","card":"the card","options":[{"id":"hold","label":"Not now"},{"id":"proceed","label":"Pay"}]`
	open := plainCheck([]byte(check+`,"account_still_open":"words for the agent alone, not here"}`), run)
	holds(t, open, "--choice proceed --confirms bank_account")
	assert.NotContains(t, open, "--choice hold --confirms")
	assert.NotContains(t, open, "words for the agent")
	order := plainCheck([]byte(check+`,"account_left_open":"words for the agent alone, not here"}`), run)
	holds(t, order, "add --left-open bank_account to that yes")
	assert.NotContains(t, order, "--confirms")
	assert.NotContains(t, plainCheck([]byte(check+"}"), run), "bank_account")
}

func TestWrappingKeepsTwoSpacesAsTwo(t *testing.T) {
	path := "/tmp/a  folder/" + strings.Repeat("x", 70)
	assert.Contains(t, wrapPlain("Your report is written: "+path+"."), path)
}

// The printed command's placeholder is not the person's words; a rule's raw
// numbers, the tracker's names and the answer's next step read as words.
func TestWhatTheSecondHandRunAskedFor(t *testing.T) {
	id := stickerDeal(t, "card", false)
	paused := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, payCheck("card", 954, 954)))
	note := []string{"note", "--deal", id, "--kind", "approval", "--check", paused["check_id"].(string), "--choice", "hold", "--said"}
	assert.Contains(t, v1Err(t, append(note, wordsPlaceholder)...), "put your own words where --said says YOUR WORDS")
	dealRun(t, append(note, "your words are these")...)

	deny := plainCheck([]byte(`{"verdict":"deny","deal_id":"d","check_id":"c","say":"Not allowed.",
		"differences":[{"text":"Not allowed by your rules: per-purchase: over the limit (limit 25; value 50)"},{"question":"remote","text":"Refused: per-purchase: over the limit (limit 25; and a warning of its own)"}],
		"rules":{"findings":[{"id":"per-purchase","reason":"over the limit","verdict":"fail","words":"over the per-purchase limit you set","limit":25},{"id":"other","verdict":"pass","words":"fine"}]}}`), run)
	holds(t, deny, "Your rule per-purchase: over the per-purchase limit you set.")
	assert.NotContains(t, deny, "(limit 25; value 50)")
	assert.NotContains(t, deny, "fine")
	holds(t, deny, "a warning of its own")
	assert.Empty(t, plainNote([]byte(`{"say":"Got it, you OK'd paying $1. I'll check it once more before paying."}`), run))
	holds(t, plainInit([]byte(`{"profile":"deal","say":"Sellers can tell.","window":"none"}`), run), "cannot be changed later")

	assert.Equal(t, "Not signed. \"Settled\" is computed.", inPlainWords("Not signed (the format is still being defined: agent-action-capsule#627). \"Settled\" is computed."))
	assert.Contains(t, plainNote([]byte(`{"say":"Got it, you OK'd paying $0.50. I'll make the payment next."}`), run), "Your agent does that now.")
	assert.Empty(t, plainNote([]byte(`{"say":"OK, I've held off."}`), run))
}

// A refusal names the limit that refused, once, and not the one that passed
// (actionstate#3964).
func TestADeniedCheckNamesTheRefusingLimitOnce(t *testing.T) {
	refused := func(finding string) string {
		id := stickerDeal(t, "card", false)
		pinChecker(t, map[string]any{"command": []string{stubChecker(t, "rules", checkerPrints("deny", finding))}})
		got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, payCheck("card", 454, 454)))
		b, err := json.Marshal(got)
		require.NoError(t, err)
		return onScreen(plainCheck(b, run))
	}
	ours := refused(`{"id":"spend#per_purchase","check":"caps/1","verdict":"fail","disposition":"deny","reason":"the amount is over the per-purchase limit you set","limit":300,"value":454}`)
	assert.Contains(t, ours, "Why I stopped: it's over the $3 per purchase in your rules.")
	assert.Equal(t, 1, strings.Count(ours, "$3"), ours)
	assert.NotContains(t, ours, "$5 per-order limit")

	// Two limits of one amount: the card says the amount once, so each rule
	// is still named.
	two := refused(`{"id":"spend#per_purchase","check":"caps/1","verdict":"fail","disposition":"deny","reason":"the amount is over the per-purchase limit you set","limit":300,"value":454},
		{"id":"spend#7d","check":"caps/1","verdict":"fail","disposition":"deny","reason":"the 7-day total with this purchase is over the 7-day limit you set","limit":300,"value":454}`)
	assert.Contains(t, two, "Your rule spend#per_purchase:")
	assert.Contains(t, two, "Your rule spend#7d:")

	week := refused(`{"id":"spend#7d","check":"caps/1","verdict":"fail","disposition":"deny","reason":"the 7-day total with this purchase is over the 7-day limit","limit":300,"value":454}`)
	assert.Contains(t, week, "Why I stopped: it takes you over $3")
	assert.NotContains(t, week, "over the default $3")
	assert.NotContains(t, week, "Your rule spend#7d:")

	foreign := refused(`{"id":"per-purchase","check":"caps/1","verdict":"fail","reason":"over the per-purchase limit you set","limit":25,"value":50}`)
	assert.NotContains(t, foreign, "within your $5 per-order limit")
	assert.Contains(t, foreign, "Your rule per-purchase: over the per-purchase limit you set.")
}

// Over real results: what the JSON warns of, refuses for or offers next is on
// the screen, and the printed command records the answer.
func TestTheScreenKeepsWhatARealResultWarnsOf(t *testing.T) {
	bytesOf := func(result map[string]any) []byte {
		b, err := json.Marshal(result)
		require.NoError(t, err)
		return b
	}
	textsOf := func(list any) []string {
		var out []string
		items, _ := list.([]any)
		for _, item := range items {
			if text, ok := item.(map[string]any)["text"].(string); ok {
				out = append(out, text)
			}
		}
		return out
	}
	id := stickerDeal(t, "card", false)
	paused := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, payCheck("card", 954, 954)))
	require.Equal(t, "pause", paused["verdict"])
	screen := plainCheck(bytesOf(paused), run)
	holds(t, screen, paused["say"].(string))
	holds(t, screen, textsOf(paused["differences"])...)
	options := paused["options"].([]any)
	require.NotEmpty(t, options)
	for _, o := range options {
		o := o.(map[string]any)
		holds(t, screen, o["label"].(string)+":", "--check "+paused["check_id"].(string)+" --shown-card card-", "--choice "+o["id"].(string))
	}
	report := dealRun(t, "report", "--deal", id)
	summary := plainReport(bytesOf(report), run)
	require.NotEmpty(t, textsOf(report["anomalies"]))
	holds(t, summary, textsOf(report["anomalies"])...)
	holds(t, summary, report["asked"].(string), report["countersign"].(map[string]any)["text"].(string))
	typed := stickerDeal(t, "card", true)
	asked := dealRun(t, "check", "--deal", typed, "--input", writeJSON(t, payCheck("card", 954, 954)))
	require.Equal(t, "pause", asked["verdict"])
	// What the form is given: cli.PlainForm indents a text's own new lines.
	indented := maps.Clone(asked)
	for _, key := range []string{"say", "card"} {
		if text, ok := asked[key].(string); ok {
			indented[key] = strings.ReplaceAll(text, "\n", "\n    ")
		}
	}
	printed := wrapPlain(plainCheck(bytesOf(indented), run))
	end := "END_" + asked["check_id"].(string)
	_, saved, ok := strings.Cut(printed, ".txt <<'"+end+"'\n")
	require.True(t, ok, printed)
	saved, _, ok = strings.Cut(saved, "\n"+end+"\n")
	require.True(t, ok, printed)
	card := filepath.Join(t.TempDir(), "card.txt")
	require.NoError(t, os.WriteFile(card, []byte(saved+"\n"), 0o600))
	dealRun(t, "note", "--deal", typed, "--kind", "approval", "--check", asked["check_id"].(string), "--choice", "hold", "--said", "no, hold it", "--shown-card", card)

	h := agreedBoth(t, oneForum)
	h.buyer.act(t)
	v1 := dealRun(t, "report", "--deal", h.dealID)
	screen = plainReport(bytesOf(v1), run)
	holds(t, screen, inPlainWords(v1["settled_note"].(string)))
	for _, line := range v1["confirmation"].(map[string]any)["lines"].([]any) {
		holds(t, screen, line.(string))
	}
}

// Under a real terminal the plugin answers in words; a pipe gets the JSON.
func TestADealCommandUnderATerminalAnswersInWords(t *testing.T) {
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("no script(1) to make a terminal with")
	}
	plugin, err := builtPluginVerify()
	require.NoError(t, err)
	init := func(run func(ctx context.Context, args []string) *exec.Cmd) string {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		args := []string{"init", "--profile", "deal", "--dir", filepath.Join(t.TempDir(), "store"), "--no-witness"}
		cmd := run(ctx, args)
		cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "XDG_CONFIG_HOME="+t.TempDir(), "CAPSULECTL_JSON=")
		out, err := cmd.Output()
		require.NoError(t, err, string(out))
		return string(out)
	}
	piped := init(func(ctx context.Context, args []string) *exec.Cmd { return exec.CommandContext(ctx, plugin, args...) })
	assert.Contains(t, piped, `"spec_version":"capsule-cli-result/v1"`)
	terminal := init(func(ctx context.Context, args []string) *exec.Cmd {
		if runtime.GOOS == "darwin" {
			return exec.CommandContext(ctx, script, append([]string{"-q", "/dev/null", plugin}, args...)...)
		}
		return exec.CommandContext(ctx, script, "-qec", "'"+strings.Join(append([]string{plugin}, args...), "' '")+"'", "/dev/null")
	})
	assert.Contains(t, terminal, "Note: these records show whether")
	assert.NotContains(t, terminal, "spec_version")
}
