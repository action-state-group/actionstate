package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const newerFormatNotice = "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid. It is not: they need to update."

func statedLeaf(leaf string) map[string]any {
	return map[string]any{"completeness_certificate": map[string]any{"leaf": leaf}}
}

// A bundle of the older format can hold newer ones, and the notice is about
// those too.
func TestOlderReaderNoticeAsksEveryBundleInside(t *testing.T) {
	newer := statedLeaf("mmr-profile-01")
	raw, err := json.Marshal(newer)
	require.NoError(t, err)
	outer := func(inside any) map[string]any {
		b := statedLeaf("cll-02")
		b["extensions"] = map[string]any{"x": []any{inside}}
		return b
	}
	assert.Equal(t, newerFormatNotice, olderReaderNotice(newer))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(outer(newer)))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(outer(base64.RawURLEncoding.EncodeToString(raw))), "a record's payload")
	assert.Empty(t, olderReaderNotice(outer(statedLeaf("cll-02"))))
	assert.Empty(t, olderReaderNotice(map[string]any{"completeness_certificate": map[string]any{}}), "a bundle that states no format")
	assert.Empty(t, olderReaderNotice(outer("eyJ not base64")))
}

// noticeOf runs a deal command and returns how often it said the notice, and
// the notice in its result.
func noticeOf(t *testing.T, args ...string) (int, any) {
	t.Helper()
	stdout, stderr := invokeSplit(t, append([]string{"--profile", "deal"}, args...)...)
	var result map[string]any
	if strings.TrimSpace(stdout) != "" {
		require.NoError(t, json.Unmarshal([]byte(stdout), &result), stdout)
	}
	return strings.Count(stderr, newerFormatNotice), result["reader_notice"]
}

// A new deal's log is in the newer format; a History's and a composition's own
// logs are in the older one and hold the deals' bundles.
func TestDealFilesWarnAboutOlderReaders(t *testing.T) {
	at := func(name string) string { return filepath.Join(t.TempDir(), name) }
	says := func(t *testing.T, args ...string) {
		t.Helper()
		times, stated := noticeOf(t, args...)
		assert.Equal(t, 1, times, args)
		assert.Equal(t, newerFormatNotice, stated, args)
	}

	t.Run("an x-deal-v0 deal", func(t *testing.T) {
		dealFixture(t)
		id := openPrivateDeal(t)
		says(t, "deal", "report", "--deal", id, "--html", at("r.html"), "--bundle", at("r.json"), "--email", at("r.eml"))
		says(t, "deal", "report", "--deal", id, "--email", at("alone.eml"))
		says(t, "deal", "report", "--deal", id, "--html", at("s.html"), "--share", "counterparty", "--to", "a reader")
		says(t, "disclose", "--deal", id, "--share", "counterparty", "--to", "a reader", "--out", at("d.json"))
		says(t, "deal", "history", "--deal", id, "--to", "a reader", "--out", at("h.json"), "--html", at("h.html"))

		// `bundle` prints no result object.
		times, stated := noticeOf(t, "bundle", "--deal", id, "--out", at("b.json"))
		assert.Equal(t, 1, times)
		assert.Nil(t, stated)
		stdout, stderr := invokeSplit(t, "--profile", "deal", "bundle", "--deal", id)
		assert.Equal(t, newerFormatNotice+"\n", stderr)
		assert.NotContains(t, stdout, newerFormatNotice, "the file itself does not say it")
		_, stderr = invokeSplit(t, "--profile", "deal", "deal", "report", "--deal", id)
		assert.NotContains(t, stderr, newerFormatNotice, "no file, no notice")
	})
	t.Run("an x-deal-v1 deal", func(t *testing.T) {
		h := newHandshakeV1(t)
		says(t, "deal", "report", "--deal", h.dealID, "--bundle", at("w.json"), "--withheld")
		sent := at("sent.json")
		says(t, "deal", "report", "--deal", h.dealID, "--bundle", at("own.json"))
		says(t, "deal", "report", "--deal", h.dealID, "--html", at("own.html"))
		says(t, "deal", "report", "--deal", h.dealID, "--bundle", sent, "--share", "counterparty", "--to", "a reader")
		says(t, "deal", "report", "--copy", sent, "--html", at("copy.html"))
		times, stated := noticeOf(t, "deal", "report", "--deal", h.dealID, "--out", at("signed.json"))
		assert.Zero(t, times, "the signed report alone holds no bundle")
		assert.Nil(t, stated)
		says(t, "deal", "history", "--deal", h.dealID, "--to", "a reader", "--out", at("h.json"), "--html", at("h.html"))
	})
}

func TestATermsResultCopyWarnsAboutOlderReaders(t *testing.T) {
	pair := closedPair(t, received, received)
	_, _, _, err := runTermsResult(t, pair.id, pair.response, "--openings", pair.sellerFile)
	require.NoError(t, err)
	times, stated := noticeOf(t, "deal", "terms-result", "--deal", pair.id, "--share", "counterparty", "--recipient", "the seller", "--out", filepath.Join(t.TempDir(), "result.json"))
	assert.Equal(t, 1, times)
	assert.Equal(t, newerFormatNotice, stated)
}

// A copy an earlier release wrote is one every release reads.
func TestAnOlderCopyGetsNoNotice(t *testing.T) {
	copies, err := filepath.Glob("testdata/v0-old-copies/*.json")
	require.NoError(t, err)
	require.NotEmpty(t, copies)
	for _, path := range copies {
		c, stderr, result := &cobra.Command{}, &bytes.Buffer{}, map[string]any{}
		c.SetErr(stderr)
		addReaderNotice(c, result, mustRead(t, path))
		assert.Empty(t, stderr.String(), path)
		assert.Empty(t, result, path)
	}
}

// fileWritersWithoutNotice are the functions that write a file or print bytes
// and say no notice, each with its reason. A new writer fails the test below
// until it says the notice or is listed here.
var fileWritersWithoutNotice = map[string]string{
	"deal_admission_evaluate.go dealAdmissionCommand":         "the admission decision on stdout, no bundle",
	"canary.go canaryRunCommand":                              "temporary: only this process reads it",
	"canary.go writeCanaryState":                              "the canary's own state",
	"check_plugin.go checkAdapterCommand":                     "a check's answer on stdout",
	"deal.go dealExportCommand":                               "the deal's records, no bundle",
	"deal_evidence.go dealAsk":                                "a request, no bundle",
	"deal_evidence.go writeReply":                             "a reply: who asks under evidence-interop/3 has a reader that knows the format",
	"deal_host.go dealHostCommands":                           "a key file",
	"deal_narration.go writeReceiptPage":                      "the holder's own page, written again by a deal step; `deal report` makes the one to hand on",
	"deal_node_request.go dealNodeRequestCommand":             "a request, no bundle",
	"deal_node_request.go dealNodeRespondCommand":             "a reply: who asks under evidence-interop/3 has a reader that knows the format",
	"deal_obligation.go dealDeadlinesCommand":                 "a calendar file",
	"deal_pad_notice.go noteUnusedPadBucket":                  "an empty mark file, no bundle",
	"deal_order_checks.go sendOrderStatement":                 "a signed record, no bundle",
	"deal_refuse.go dealRefuseCommand":                        "a refusal, no bundle",
	"deal_report.go dealReportHTML":                           "temporary: only this process reads it",
	"deal_sample.go copyCheckerTo":                            "a program",
	"deal_sample.go file":                                     "the sample's own input",
	"deal_sellers.go sellerProfile":                           "a key file",
	"deal_sellers.go sellerStore":                             "a marker",
	"deal_sellers.go writeSellerKeys":                         "a key list",
	"deal_settings_owner.go shOwnerDir":                       "a setting",
	"deal_settings_owner.go takeSHOwner":                      "a setting",
	"deal_standard_history.go putSetting":                     "a setting",
	"deal_standard_history.go writeCardBundle":                "a card's own log is in the older format and holds no other bundle",
	"deal_standard_history_respond.go respondStandardHistory": "a reply: who asks under evidence-interop/3 has a reader that knows the format",
	"deal_terms_result.go writeTermsResult":                   "a Result document, no bundle",
	"deal_v1_agree.go writeAgreement":                         "a signed record, no bundle",
	"deal_v1_answer.go respondAdjudicatorCopy":                "a reply: who asks under evidence-interop/3 has a reader that knows the format",
	"deal_v1_dispute.go writePush":                            "a signed record, no bundle",
	"deal_v1_page.go selfVerifyReport":                        "temporary: only this process reads it",
	"deal_v1_proof.go writeProofFile":                         "a proof, no bundle, for both its callers (v0CheckpointProof, checkpointProof)",
	"deal_v1_receive.go writeNaming":                          "a signed record, no bundle",
	"deal_v1_report.go writeNewFile":                          "its callers say the notice",
	"deal_v1_ruling.go rule":                                  "a signed record, no bundle",
	"deal_v1_store.go writeSent":                              "a signed record, no bundle",
	"deal_v1_witnessed.go v1PagePinnedWitness":                "temporary: only this process reads it",
	"deal_verifier_statement.go dealVerifierStatementCommand": "a statement, no bundle",
	"deal_window.go dealWindowChainCommand":                   "a window chain, no bundle",
	"deal_window.go respondResult":                            "a reply: who asks under evidence-interop/3 has a reader that knows the format",
	"found_later.go dealFoundLaterShowCommand":                "the user's own page, no bundle",
	"deal_witnessed_row.go snapshotWitnessDirectory":          "temporary: only this process reads it",
}

// Every function that writes bytes out says the older reader notice or states
// why its file needs none, so a new command cannot write a bundle silently.
func TestEveryFileWriterSaysTheNoticeOrWhyNot(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	excused := map[string]bool{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			writes, says := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch calledName(call.Fun) {
				case "AtomicFile", "WriteFile", "writeNewFile", "writeNewFileAfter", "OutOrStdout().Write":
					writes = true
				case "sayOlderReaders", "addReaderNotice", "olderReaderNotice", "addStatementNotice":
					says = true
				}
				return true
			})
			name := path + " " + fn.Name.Name
			reason, listed := fileWritersWithoutNotice[name]
			excused[name] = listed && writes && !says
			if writes && !says {
				assert.NotEmpty(t, reason, "%s writes a file: say the older reader notice when it can hold a bundle, or list why not", name)
			}
		}
	}
	for name := range fileWritersWithoutNotice {
		assert.True(t, excused[name], "%s is listed and needs no excuse any more", name)
	}
}

// calledName is the function a call names, without its package or receiver;
// a Write is named only on the command's output.
func calledName(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		if on, ok := f.X.(*ast.CallExpr); ok && f.Sel.Name == "Write" {
			return calledName(on.Fun) + "().Write"
		}
		return f.Sel.Name
	}
	return ""
}
