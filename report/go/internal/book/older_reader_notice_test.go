package book

import (
	"encoding/base64"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const newerFormatNotice = "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid. It is not: they need to update."

func statedLeaf(leaf string) map[string]any {
	return map[string]any{"completeness_certificate": map[string]any{"leaf": leaf}}
}

// A report over case books holds each case's bundle as a record's payload.
func TestOlderReaderNoticeAsksEveryBundleInside(t *testing.T) {
	inside := func(leaf string) map[string]any {
		raw, err := json.Marshal(statedLeaf(leaf))
		require.NoError(t, err)
		b := statedLeaf("cll-02")
		b["records"] = []any{map[string]any{"payload": base64.RawURLEncoding.EncodeToString(raw)}}
		return b
	}
	assert.Equal(t, newerFormatNotice, olderReaderNotice(statedLeaf("mmr-profile-01")))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(inside("mmr-profile-01")))
	assert.Empty(t, olderReaderNotice(inside("cll-02")))
	assert.Empty(t, olderReaderNotice(map[string]any{"completeness_certificate": map[string]any{}}), "a bundle that states no format")
}

// says runs a command that writes a file and checks that it says the notice
// once, on stderr and in its result.
func says(t *testing.T, args ...string) {
	t.Helper()
	stdout, stderr, err := invokeSplit(t, args...)
	require.NoError(t, err, stderr)
	assert.Equal(t, 1, strings.Count(stderr, newerFormatNotice), args)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &result), stdout)
	assert.Equal(t, newerFormatNotice, result["reader_notice"], args)
}

func TestBookFilesWarnAboutOlderReaders(t *testing.T) {
	t.Run("close --bundle-out", func(t *testing.T) {
		newAnswerPair(t)
		args := []string{"close", "--profile", "a", "--period", "day", "--date", "2026-09-24", "--counterparty", "b"}
		says(t, append(args, "--bundle-out", filepath.Join(t.TempDir(), "close.json"))...)
		_, stderr, err := invokeSplit(t, args...)
		require.NoError(t, err)
		assert.NotContains(t, stderr, newerFormatNotice, "no bundle, no notice")
	})
	t.Run("report derive, then report build", func(t *testing.T) {
		x := newPackExchange(t, packFileBody(""))
		response, bundle := x.record(), filepath.Join(x.dir, "bundle.json")
		says(t, "report", "derive", "--profile", "a", "--response", response, "--pack", x.digest, "--result", x.result(response, ""), "--out", bundle)
		assert.NotContains(t, string(mustRead(t, bundle)), newerFormatNotice, "the file itself does not say it")
		says(t, "report", "build", "--bundle", bundle, "--card", "outcome", "--out", filepath.Join(x.dir, "report.html"))
	})
	t.Run("disclose --case", func(t *testing.T) {
		p := backfillProfile(t)
		backfillPinClock(t, "2026-09-27T19:05:00Z")
		pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
		require.NoError(t, err)
		a := caseOf(t, pass, caseA)
		published, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", caseConversationRequest(t, a.ImportBatch, a.ImportedAt))
		require.NoError(t, err, published)
		var root cli.Publication
		require.NoError(t, json.Unmarshal([]byte(published), &root))
		out, err := invoke(t, "", "case", "checkpoint", "--profile", p.Name, "--case", caseA)
		require.NoError(t, err, out)
		args := []string{"disclose", "--profile", p.Name, "--case", caseA, "--root", root.CapsuleID, "--payloads", "selected"}
		stdout, stderr, err := invokeSplit(t, append(args, "--out", filepath.Join(t.TempDir(), "case.json"))...)
		require.NoError(t, err, stderr)
		assert.Equal(t, 1, strings.Count(stderr, newerFormatNotice))
		assert.Empty(t, stdout, "this command prints no result")
		stdout, stderr, err = invokeSplit(t, args...)
		require.NoError(t, err, stderr)
		assert.Equal(t, 1, strings.Count(stderr, newerFormatNotice), "a bundle on stdout too")
		assert.NotContains(t, stdout, newerFormatNotice)
	})
	t.Run("report build of a bundle in the older format", func(t *testing.T) {
		bundle := filepath.Join(presentationDir, "4-monthly-outcome", "bundle.json")
		stdout, stderr, err := invokeSplit(t, "report", "build", "--bundle", bundle, "--card", "outcome", "--out", filepath.Join(t.TempDir(), "report.html"))
		require.NoError(t, err, stderr)
		assert.NotContains(t, stderr, newerFormatNotice)
		assert.NotContains(t, stdout, "reader_notice")
	})
}

// The notice says the file is not invalid, so a page of an invalid bundle does
// not carry it.
func TestADiagnosticPageOfAnInvalidBundleGetsNoNotice(t *testing.T) {
	tampered := rewriteBundle(t, "../../testdata/derived-report/bundle.json", func(value map[string]interface{}) {
		record := value["records"].([]interface{})[0].(map[string]interface{})
		record["signature"] = strings.Repeat("0", len(record["signature"].(string)))
	})
	stdout, stderr, err := invokeSplit(t, "report", "build", "--bundle", tampered, "--card", "outcome", "--diagnostic", "--out", filepath.Join(t.TempDir(), "report.html"))
	require.ErrorIs(t, err, cli.ErrBundleInvalid)
	assert.Contains(t, stdout, `"page":"diagnostic"`)
	assert.Contains(t, stdout, `"verdict":"INVALID"`)
	assert.NotContains(t, stdout+stderr, newerFormatNotice)
}

// A report in the older format can carry deal receipts in the newer one.
func TestTheNoticeReadsTheReceiptsAPageCarries(t *testing.T) {
	newer, err := json.Marshal(statedLeaf("mmr-profile-01"))
	require.NoError(t, err)
	older, err := json.Marshal(statedLeaf("cll-02"))
	require.NoError(t, err)
	receipts := &report.Receipts{Deals: []report.Receipt{{Exchange: "a", Bundle: string(newer)}, {Exchange: "b", Held: true}}}
	say := func(ignored ...string) string {
		c := &cobra.Command{}
		c.SetErr(io.Discard)
		return sayOlderReaders(c, append([][]byte{older}, carriedReceipts(receipts, ignored)...)...)
	}
	assert.Equal(t, newerFormatNotice, say())
	assert.Empty(t, say("a"), "an ignored receipt is not on the page")
	receipts.Deals[0].NoDeal = true
	assert.Empty(t, say(), "nor is the bundle of an entry that states no deal")
	receipts.Deals[0].NoDeal, receipts.Deals[0].Refused = false, "no"
	assert.Empty(t, say(), "nor of a refused one")
	assert.Empty(t, carriedReceipts(nil, nil))
}

// fileWritersWithoutNotice are the functions that write a file or print bytes
// and say no notice, each with its reason. A new writer fails the test below
// until it says the notice or is listed here.
var fileWritersWithoutNotice = map[string]string{
	"book.go requestCommand":               "a request, no bundle",
	"book.go respondCommand":               "a reply: who asks under evidence-interop/3 has a reader that knows the format",
	"booklog.go save":                      "the migration's own state",
	"card.go cardRegisterCommand":          "a card registration, no bundle",
	"history_check.go historyCheckCommand": "a verdict on stdout",
	"holder_pages.go holderPageCommand":    "the holder's own page, no bundle",
	"recordkey.go recordKeyCommands":       "a key file",
	"report_receipts.go dealVerify":        "temporary: only this process reads it",
	"window_cmd.go windowCommands":         "a window chain, no bundle",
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
				case "sayOlderReaders", "addReaderNotice", "olderReaderNotice":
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
