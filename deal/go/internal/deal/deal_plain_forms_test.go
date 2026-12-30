package deal

import (
	"context"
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

func TestAPassingCheckSaysItsSentencesThenEveryFieldItDoesNotKnow(t *testing.T) {
	plain := `"verdict":"pass","deal_id":"deal-1","check_id":"c1","demo":true,"say":"First payment to this address.",
		"rules_notice":"The rules line.","note":"Told them before.","unverified":["payee","price"],"stale_after_minutes":15`
	sentences := strings.Join([]string{"This is a demo.", passed, "First payment to this address.", "The rules line.",
		"Told them before.", "Not compared: payee; price", "It stays current for 15 minutes. Deal deal-1, check c1."}, "\n")
	assert.Equal(t, sentences, plainCheck([]byte("{"+plain+"}")), "nothing beyond the plain fields: no listing")

	got := plainCheck([]byte("{" + plain + `,"a_field_added_later":{"limit":["not enforced",4]},"check_response":{"valid_until":"2026-10-03T12:15:00Z"}}`))
	assert.Contains(t, got, "Valid until 2026-10-03 12:15 UTC. Deal deal-1, check c1.")
	assert.Contains(t, got, "Everything the result says:\n")
	assert.Contains(t, got, "a field added later:\n  limit:\n    1: not enforced\n    2: 4")
	assert.Contains(t, got, "valid until: 2026-10-03T12:15:00Z")

	for _, verdict := range []string{"pause", "deny", ""} {
		assert.Empty(t, plainCheck([]byte(`{"verdict":"`+verdict+`","deal_id":"d","check_id":"c"}`)), verdict)
	}
}

// A rules offer or change is said once, so a paused check that carries one
// prints its card and then every field.
func TestAPausedCheckKeepsTheRulesWordsSaidOnce(t *testing.T) {
	for _, key := range []string{"rules_offer", "rules_now"} {
		got := plainCheck([]byte(`{"verdict":"pause","deal_id":"d","check_id":"c","say":"The card.","` + key + `":{"say":"Newer rules are ready."}}`))
		assert.True(t, strings.HasPrefix(got, "The card.\n\nEverything the result says:\n"), got)
		assert.Contains(t, got, "Newer rules are ready.", key)
	}
}

func TestAReportSaysWhatWasWrittenThenEveryFieldItDoesNotKnow(t *testing.T) {
	assert.Equal(t, "Your report is written: r.json.\nOlder readers cannot open it.",
		plainReport([]byte(`{"file":"r.json","reader_notice":"Older readers cannot open it."}`)))
	assert.Equal(t, "A copy for Ann is written: c.html. It has not been sent. Look at it, then send it yourself.\nIt names the item.",
		plainReport([]byte(`{"html":"c.html","share":{"audience":"counterparty","recipient":"Ann","item_name_notice":"It names the item."}}`)))
	got := plainReport([]byte(`{"html":"p.html","audience":"counterparty","held_orders":[{"reasons":["over your limit"],"answer":null}],
		"share":{"tracking_numbers_included":true}}`))
	assert.True(t, strings.HasPrefix(got, "A copy for the other side is written: p.html."), got)
	assert.Contains(t, got, "1: over your limit")
	assert.Contains(t, got, "answer: none")
	assert.Contains(t, got, "tracking numbers included: true")
	receipt := plainReport([]byte(`{"say":"Already said.","anomalies":["a code was asked for"]}`))
	assert.True(t, strings.HasPrefix(receipt, "Already said."), receipt)
	assert.Contains(t, receipt, "1: a code was asked for")
	assert.Empty(t, plainReport([]byte(`{"report":{}}`)), "no file and no sentence: the generic form")
}

func TestAnOffersPlainForm(t *testing.T) {
	assert.Equal(t, "The offer is written to o.json. It has not been sent. Send it to the other side. With capsulectl they open it with `capsulectl deal receive FILE`.",
		plainOffer([]byte(`{"offer":"d","file":"o.json"}`)))
	assert.Equal(t, "The offer is written to o.json. It stays with you: the other side keeps no signed records of its own. Agree to it yourself with `capsulectl deal agree` once your admission decision and intent are sealed.",
		plainOffer([]byte(`{"offer":"d","file":"o.json","note":"this offer names no key"}`)))
}

func TestADoctorsPlainForm(t *testing.T) {
	assert.Equal(t, "No problem found. Checked: the materiality rule, every seller's store.",
		plainDoctor([]byte(`{"materiality":{"ok":true},"sellers":{"ok":true}}`)))
	assert.Equal(t, "No materiality rule is set, so your agent asks you about every choice it makes itself.",
		plainDoctor([]byte(`{"materiality":{"configured":false,"notice":"no materiality predicate"}}`)))
	assert.Equal(t, "materiality rule: digest mismatch.\nseller stores: unreadable.",
		plainDoctor([]byte(`{"materiality":{"ok":false,"issue":"digest mismatch"},"sellers":{"ok":false,"issue":"unreadable"}}`)))
}

func TestInitsPlainFormNamesTheScheduleOnlyWithAWitness(t *testing.T) {
	with := plainInit([]byte(`{"profile":"deal","say":"Sellers can tell.","guarantee":"g","witness":"scheduled","kept_keys":["a -> b"],"kept_keys_note":"Keys are copied.","witness_sees":"hashes only"}`))
	assert.Equal(t, "Sellers can tell.\nNote: g\na -> b\nKeys are copied.\nThe witness sees: hashes only\nNext: set up a schedule on this computer that runs `capsulectl --profile deal cll checkpoint cadence --wait-up-to 5m` every 5 minutes. It gets your records a time from the witness.", with)
	assert.Equal(t, "Sellers can tell.\nNote: g", plainInit([]byte(`{"profile":"deal","say":"Sellers can tell.","guarantee":"g","witness":"not_configured"}`)))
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
	assert.Contains(t, terminal, "Note: tamper-evident")
	assert.NotContains(t, terminal, "spec_version")
}
