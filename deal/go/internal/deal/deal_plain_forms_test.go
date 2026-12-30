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

func TestAPassingChecksPlainFormKeepsEveryWarning(t *testing.T) {
	got := plainCheck([]byte(`{"verdict":"pass","deal_id":"deal-1","check_id":"c1","demo":true,
		"say":"First payment to this address.","rules_notice":"The rules checker's line.",
		"rules_notice_unavailable":"The cards were not read.","note":"Told them your email before.",
		"unverified":["payee","price"],"open_deadlines":[{"cancel_by":"2026-10-05","note":"Nothing cancels it for you."},{"due_by":"2026-10-06"}],"remote":"unavailable",
		"check_response":{"valid_until":"2026-10-03T12:15:00Z"},"stale_after_minutes":15}`))
	assert.Equal(t, strings.Join([]string{
		"This is a demo.",
		"The check passed. It has no question for you. It compared what your agent says it will do with what you asked for and agreed. It can't tell whether the agent then does exactly that.",
		"First payment to this address.",
		"The rules checker's line.",
		"The cards were not read.",
		"Told them your email before.",
		"Not compared: payee; price",
		"The remote check was not available.",
		"Cancel by 2026-10-05. Nothing cancels it for you.",
		"Due by 2026-10-06",
		"Valid until 2026-10-03 12:15 UTC. Deal deal-1, check c1.",
	}, "\n"), got)
	assert.Contains(t, plainCheck([]byte(`{"verdict":"pass","deal_id":"d","check_id":"c","stale_after_minutes":15}`)), "It stays current for 15 minutes. Deal d, check c.")
	for _, verdict := range []string{"pause", "deny", ""} {
		assert.Empty(t, plainCheck([]byte(`{"verdict":"`+verdict+`","deal_id":"d","check_id":"c"}`)), verdict)
	}
}

func TestAReportsPlainFormSaysWhatWasWrittenAndItsNotices(t *testing.T) {
	assert.Equal(t, "Your report is written: r.json.\nOlder readers cannot open it.",
		plainReport([]byte(`{"file":"r.json","reader_notice":"Older readers cannot open it."}`)))
	assert.Equal(t, "A copy for Ann is written: c.html. It has not been sent. Look at it, then send it yourself.\n"+
		"It names the item.\nIt includes tracking numbers.\nSettled by the agent's records.\nPaid another account.\nRow a.\nRow b.",
		plainReport([]byte(`{"html":"c.html","settled_note":"Settled by the agent's records.","row_notes":{"b":["Row b."],"a":["Row a."]},"paid_account_notes":["Paid another account."],
			"share":{"audience":"counterparty","recipient":"Ann","item_name_notice":"It names the item.","tracking_numbers_included":true}}`)))
	assert.Contains(t, plainReport([]byte(`{"html":"p.html","audience":"counterparty"}`)), "A copy for the other side is written: p.html.")
	assert.Contains(t, plainReport([]byte(`{"file":"r.json","countersign":{"finding":"self_countersigned"}}`)), "Countersignature: self countersigned.")
	assert.Empty(t, plainReport([]byte(`{"report":{}}`)), "no file written")
	assert.Equal(t, "Already said.\nOne exchange only.\nSealed here.\nNot countersigned.\nCountersignature not checked: directory_unreadable\nWritten: r.json",
		plainReport([]byte(`{"file":"r.json","say":"Already said.","scope":"One exchange only.","assurance":{"text":"Sealed here."},"countersign":{"text":"Not countersigned.","entries":[{"state":"unchecked","unchecked_reason":"directory_unreadable"}]}}`)))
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
	with := plainInit([]byte(`{"profile":"deal","say":"Sellers can tell.","guarantee":"g","witness":"scheduled","kept_keys_note":"Keys are copied.","witness_sees":"hashes only"}`))
	assert.Equal(t, "Sellers can tell.\nNote: g\nKeys are copied.\nThe witness sees: hashes only\nNext: set up a schedule on this computer that runs `capsulectl --profile deal cll checkpoint cadence --wait-up-to 5m` every 5 minutes. It gets your records a time from the witness.", with)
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
