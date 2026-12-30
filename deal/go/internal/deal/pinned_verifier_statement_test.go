// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Group 7 (2/5): pinned-bytes tests for deal_verifier_statement.go, targeting
// the paths not fixed by existing tests (audit survivors VS01-VS12, VS14-VS16).
//
// Wall-clock note: dealVerifierStatementCommand (deal_verifier_statement.go:252)
// passes cli.Clock() to issueVerifierStatement. The CLI success cases verify
// checked_at is RFC3339 inside the call's [before, after] window, verify the
// unmodified file with verifyStatement, cross-check says/key_id, and normalize
// only checked_at/signature while issueVerifierStatement itself is pinned
// directly at a fixed timestamp.

type pg7VerifierStatementFixture struct {
	DateSigned []pg7DateSignedCase      `json:"date_signed"`
	SignedDate []pg7SignedDateCase      `json:"signed_date"`
	Issue      []pg7IssueStatementCase  `json:"issue"`
	Verify     []pg7VerifyStatementCase `json:"verify"`
	Words      []pg7StatementWordsCase  `json:"words"`
	CLI        []pg7VerifierCLICase     `json:"cli"`
}

type pg7DateSignedCase struct {
	Name    string   `json:"name"`
	Headers []string `json:"headers"`
	Got     bool     `json:"got"`
}

type pg7SignedDateCase struct {
	Name string       `json:"name"`
	Date string       `json:"date,omitempty"`
	Err  pg7ErrRecord `json:"err,omitempty"`
}

type pg7IssueStatementCase struct {
	Name   string       `json:"name"`
	JCS    string       `json:"jcs,omitempty"`
	Digest string       `json:"digest,omitempty"`
	Err    pg7ErrRecord `json:"err,omitempty"`
}

type pg7VerifyStatementCase struct {
	Name   string       `json:"name"`
	JCS    string       `json:"jcs,omitempty"`
	Digest string       `json:"digest,omitempty"`
	Err    pg7ErrRecord `json:"err,omitempty"`
}

type pg7StatementWordsCase struct {
	Name  string `json:"name"`
	Words string `json:"words"`
}

type pg7VerifierCLICase struct {
	Name          string       `json:"name"`
	StdoutJCS     string       `json:"stdout_jcs,omitempty"`
	Stderr        string       `json:"stderr,omitempty"`
	FileVerified  bool         `json:"file_verified,omitempty"`
	FileJCS       string       `json:"file_jcs,omitempty"`
	FileUnchanged bool         `json:"file_unchanged,omitempty"`
	Err           pg7ErrRecord `json:"err,omitempty"`
}

func TestPinnedVerifierStatement(t *testing.T) {
	cryptotest.SetGlobalRandom(t, 7200)
	holderKey := pg7Key("vs-holder")
	otherKey := pg7Key("vs-other")
	fixedNow := time.Date(2026, 11, 2, 12, 30, 0, 0, time.UTC)

	var out pg7VerifierStatementFixture

	// 1. dateSigned: case folding + whitespace trimming + non-match (closes VS03, VS04).
	for _, tc := range []struct {
		name    string
		headers []string
	}{
		{"exact_Date", []string{"From", "Date", "Subject"}},
		{"lowercase_date", []string{"from", "date", "subject"}},
		{"padded_mixed_case_date", []string{"From", "  DaTe\t ", "Subject"}},
		{"not_covered", []string{"From", "To", "Subject"}},
		{"empty_list", []string{}},
	} {
		out.DateSigned = append(out.DateSigned, pg7DateSignedCase{
			Name: tc.name, Headers: tc.headers, Got: dateSigned(tc.headers),
		})
	}

	// 2. signedDate: non-UTC timezone converted to UTC, 0 Date headers, >1 Date
	// headers, unreadable headers, unreadable date value (closes VS05-VS08).
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"non_utc_offset_to_utc", "From: a@shop.example\r\nDate: Mon, 02 Nov 2026 14:15:30 +0200\r\n\r\nhi\r\n"},
		{"negative_utc_offset", "From: a@shop.example\r\nDate: Mon, 02 Nov 2026 07:15:30 -0500\r\n\r\nhi\r\n"},
		{"zero_date_headers", "From: a@shop.example\r\nSubject: no date\r\n\r\nhi\r\n"},
		{"two_date_headers", "Date: Mon, 02 Nov 2026 10:00:00 +0000\r\nDate: Mon, 02 Nov 2026 12:00:00 +0000\r\nFrom: a@shop.example\r\n\r\nhi\r\n"},
		{"unreadable_date_value", "From: a@shop.example\r\nDate: sometime next tuesday\r\n\r\nhi\r\n"},
		{"malformed_headers", "Not a header line at all\r\n\r\n"},
	} {
		got, err := signedDate([]byte(tc.raw))
		out.SignedDate = append(out.SignedDate, pg7SignedDateCase{
			Name: tc.name, Date: got, Err: pg7ErrOf(err, ""),
		})
	}

	// 3. issueVerifierStatement: passing with non-UTC Date (converted to UTC),
	// passing without Date, non-DNS key refusal, failing DKIM refusal, unsigned
	// email refusal (closes VS01, VS02, VS08).
	emailWithDate := pg7MakeDKIMEmail(
		t, "with-date", "shop.example", "sel1",
		"orders@shop.example", "Mon, 02 Nov 2026 14:15:30 +0200",
		"Order 101 confirmed", "Total: $45.00\r\n",
		[]string{"From", "To", "Date", "Subject", "Message-ID"}, "dns",
	)
	stmtWithDate, err := issueVerifierStatement(emailWithDate, holderKey, fixedNow)
	require.NoError(t, err)
	jcsDate, digDate := pg7JCS(t, stmtWithDate)
	out.Issue = append(out.Issue, pg7IssueStatementCase{
		Name: "pass_with_non_utc_date", JCS: jcsDate, Digest: digDate,
	})

	emailNoDate := pg7MakeDKIMEmail(
		t, "no-date", "shop.example", "sel2",
		"orders@shop.example", "Mon, 02 Nov 2026 12:15:30 +0000",
		"Order 102 confirmed", "Total: $45.00\r\n",
		[]string{"From", "To", "Subject", "Message-ID"}, "dns",
	)
	stmtNoDate, err := issueVerifierStatement(emailNoDate, holderKey, fixedNow)
	require.NoError(t, err)
	jcsNoDate, digNoDate := pg7JCS(t, stmtNoDate)
	out.Issue = append(out.Issue, pg7IssueStatementCase{
		Name: "pass_without_date", JCS: jcsNoDate, Digest: digNoDate,
	})

	emailSupplied := pg7MakeDKIMEmail(
		t, "supplied", "shop.example", "sel1",
		"orders@shop.example", "Mon, 02 Nov 2026 12:15:30 +0000",
		"Order 103", "Body\r\n",
		[]string{"From", "Date", "Subject"}, "file",
	)
	_, err = issueVerifierStatement(emailSupplied, holderKey, fixedNow)
	require.Error(t, err)
	out.Issue = append(out.Issue, pg7IssueStatementCase{
		Name: "refuse_non_dns_key", Err: pg7ErrOf(err, ""),
	})

	emailTampered := pg7MakeDKIMEmail(
		t, "tampered", "shop.example", "sel1",
		"orders@shop.example", "Mon, 02 Nov 2026 12:15:30 +0000",
		"Order 104", "Total: $45.00\r\n",
		[]string{"From", "Date", "Subject"}, "dns",
	)
	emailTampered.Raw = bytes.Replace(emailTampered.Raw, []byte("$45.00"), []byte("$4.50"), 1)
	_, err = issueVerifierStatement(emailTampered, holderKey, fixedNow)
	require.Error(t, err)
	out.Issue = append(out.Issue, pg7IssueStatementCase{
		Name: "refuse_dkim_fail", Err: pg7ErrOf(err, ""),
	})

	emailUnsigned := pg7MakeDKIMEmail(
		t, "unsigned", "shop.example", "sel1",
		"orders@shop.example", "Mon, 02 Nov 2026 12:15:30 +0000",
		"Order 105", "Body\r\n", nil, "dns",
	)
	_, err = issueVerifierStatement(emailUnsigned, holderKey, fixedNow)
	require.Error(t, err)
	out.Issue = append(out.Issue, pg7IssueStatementCase{
		Name: "refuse_dkim_none", Err: pg7ErrOf(err, ""),
	})

	// 4. verifyStatement: valid, key_id != public_key exact refusal (closes VS09),
	// tampered signature, schema mismatch.
	goodBytes, err := json.Marshal(stmtWithDate)
	require.NoError(t, err)
	verifiedMap, err := verifyStatement(goodBytes)
	require.NoError(t, err)
	vJCS, vDig := pg7JCS(t, verifiedMap)
	out.Verify = append(out.Verify, pg7VerifyStatementCase{
		Name: "valid_with_date", JCS: vJCS, Digest: vDig,
	})

	// Re-signed statement whose verifier.key_id differs from verifier.public_key.
	var mismatchMap map[string]any
	pg7UnmarshalStrict(t, goodBytes, &mismatchMap)
	vObj, ok := mismatchMap["verifier"].(map[string]any)
	require.True(t, ok)
	vObj["key_id"] = pg7PubHex(otherKey)
	sigIn, err := statementSigningInput(mismatchMap)
	require.NoError(t, err)
	mismatchMap["signature"] = hex.EncodeToString(ed25519.Sign(holderKey, sigIn))
	mismatchBytes, err := json.Marshal(mismatchMap)
	require.NoError(t, err)
	_, err = verifyStatement(mismatchBytes)
	require.Error(t, err)
	out.Verify = append(out.Verify, pg7VerifyStatementCase{
		Name: "refuse_key_id_mismatch", Err: pg7ErrOf(err, ""),
	})

	tamperedBytes := bytes.Replace(goodBytes, []byte(`"shop.example"`), []byte(`"shop.exampl9"`), 1)
	_, err = verifyStatement(tamperedBytes)
	require.Error(t, err)
	out.Verify = append(out.Verify, pg7VerifyStatementCase{
		Name: "refuse_bad_signature", Err: pg7ErrOf(err, ""),
	})

	_, err = verifyStatement([]byte(`{"statement_type":"dkim-verification"}`))
	require.Error(t, err)
	out.Verify = append(out.Verify, pg7VerifyStatementCase{
		Name: "refuse_schema_mismatch", Err: pg7ErrOf(err, ""),
	})

	// 5. statementWords: with and without message_date.
	out.Words = append(out.Words,
		pg7StatementWordsCase{Name: "with_date", Words: statementWords(stmtWithDate)},
		pg7StatementWordsCase{Name: "without_date", Words: statementWords(stmtNoDate)},
	)

	// 6. CLI `deal verifier-statement` and `deal verify-statement` (closes VS10-VS16).
	{
		party := newPG7V0Party(t, "pg7-vs-cli", false)
		events := party.openV0Deal(pg7DealID)

		// Refusal: missing --out.
		_, stderr, cliErr := party.runCLI("verifier-statement", "--deal", pg7DealID)
		require.Error(t, cliErr)
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "issue_refuse_missing_out", Stderr: pg7NormPath(stderr, party.dir), Err: pg7ErrOf(cliErr, party.dir),
		})

		// Refusal: deal with nothing noted on it (0 sealed emails).
		noEmailOut := filepath.Join(party.dir, "no-email.json")
		party.reopen()
		_, stderr, cliErr = party.runCLI("verifier-statement", "--deal", pg7DealID, "--out", noEmailOut)
		require.Error(t, cliErr)
		assert.NoFileExists(t, noEmailOut)
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "issue_refuse_no_sealed_email", Stderr: pg7NormPath(stderr, party.dir), Err: pg7ErrOf(cliErr, party.dir),
		})

		// Seal 1 email (step 2), test existing-file refusal & success path.
		party.reopen()
		party.now = party.now.Add(5 * time.Minute)
		se1 := party.sealV0Step(pg7DealID, events, dealEvent{
			Kind: "evidence",
			Evidence: &dealEvidence{
				About:    "order",
				Source:   "merchant_email",
				Verified: true,
				Email:    emailWithDate,
			},
		}, false)
		events = append(events, se1)

		// Refusal: existing --out file with different content is refused and left unchanged.
		existingOut := filepath.Join(party.dir, "existing-stmt.json")
		sentinel := []byte("keep-this-untouched\n")
		require.NoError(t, os.WriteFile(existingOut, sentinel, 0o600))
		_, stderr, cliErr = party.runCLI("verifier-statement", "--deal", pg7DealID, "--out", existingOut)
		require.Error(t, cliErr)
		gotExisting, rErr := os.ReadFile(existingOut)
		require.NoError(t, rErr)
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name:          "issue_refuse_existing_file",
			Stderr:        pg7NormPath(stderr, party.dir),
			FileUnchanged: bytes.Equal(sentinel, gotExisting),
			Err:           pg7ErrOf(cliErr, party.dir),
		})

		// Success: 1 sealed email writes valid statement file & prints all 5 CLI fields.
		stmtOut1 := filepath.Join(party.dir, "stmt-1.json")
		before := time.Now().UTC().Truncate(time.Second)
		party.reopen()
		stdout, stderr, cliErr := party.runCLI("verifier-statement", "--deal", pg7DealID, "--out", stmtOut1)
		after := time.Now().UTC().Add(2 * time.Second)
		require.NoError(t, cliErr, stdout+stderr)
		rawWritten, rErr := os.ReadFile(stmtOut1)
		require.NoError(t, rErr)
		verifiedWritten, vErr := verifyStatement(rawWritten)
		require.NoError(t, vErr)
		checkedAt, ok := verifiedWritten["checked_at"].(string)
		require.True(t, ok)
		pg7CheckRFC3339InWindow(t, checkedAt, before, after)
		writtenSig, ok := verifiedWritten["signature"].(string)
		require.True(t, ok)
		require.Len(t, writtenSig, 128)

		normStdout := strings.ReplaceAll(stdout, checkedAt, "<checked-at>")
		normStdout = pg7NormPath(normStdout, party.dir)
		normStdoutJCS, _ := pg7RawJCS(t, []byte(normStdout))
		normFile := strings.ReplaceAll(string(rawWritten), checkedAt, "<checked-at>")
		normFile = strings.ReplaceAll(normFile, writtenSig, "<sig>")
		normFileJCS, _ := pg7RawJCS(t, []byte(normFile))
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name:         "issue_success_single_email",
			StdoutJCS:    normStdoutJCS,
			Stderr:       pg7NormPath(stderr, party.dir),
			FileVerified: true,
			FileJCS:      normFileJCS,
		})

		// Seal 2nd email (step 3): refuse without --step, succeed with --step 3.
		party.reopen()
		party.now = party.now.Add(5 * time.Minute)
		se2 := party.sealV0Step(pg7DealID, events, dealEvent{
			Kind: "evidence",
			Evidence: &dealEvidence{
				About:    "order",
				Source:   "merchant_email",
				Verified: true,
				Email:    emailNoDate,
			},
		}, false)
		events = append(events, se2)

		multiOut := filepath.Join(party.dir, "multi.json")
		_, stderr, cliErr = party.runCLI("verifier-statement", "--deal", pg7DealID, "--out", multiOut)
		require.Error(t, cliErr)
		assert.NoFileExists(t, multiOut)
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "issue_refuse_multiple_emails_without_step", Stderr: pg7NormPath(stderr, party.dir), Err: pg7ErrOf(cliErr, party.dir),
		})

		stmtOut3 := filepath.Join(party.dir, "stmt-step3.json")
		before3 := time.Now().UTC().Truncate(time.Second)
		party.reopen()
		stdout, stderr, cliErr = party.runCLI("verifier-statement", "--deal", pg7DealID, "--step", "3", "--out", stmtOut3)
		after3 := time.Now().UTC().Add(2 * time.Second)
		require.NoError(t, cliErr, stdout+stderr)
		rawWritten3, rErr := os.ReadFile(stmtOut3)
		require.NoError(t, rErr)
		verifiedWritten3, vErr := verifyStatement(rawWritten3)
		require.NoError(t, vErr)
		checkedAt3, ok := verifiedWritten3["checked_at"].(string)
		require.True(t, ok)
		pg7CheckRFC3339InWindow(t, checkedAt3, before3, after3)
		writtenSig3, ok := verifiedWritten3["signature"].(string)
		require.True(t, ok)

		normStdout3 := strings.ReplaceAll(stdout, checkedAt3, "<checked-at>")
		normStdout3 = pg7NormPath(normStdout3, party.dir)
		normStdoutJCS3, _ := pg7RawJCS(t, []byte(normStdout3))
		normFile3 := strings.ReplaceAll(string(rawWritten3), checkedAt3, "<checked-at>")
		normFile3 = strings.ReplaceAll(normFile3, writtenSig3, "<sig>")
		normFileJCS3, _ := pg7RawJCS(t, []byte(normFile3))
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name:         "issue_success_step_selected",
			StdoutJCS:    normStdoutJCS3,
			Stderr:       pg7NormPath(stderr, party.dir),
			FileVerified: true,
			FileJCS:      normFileJCS3,
		})

		// `deal verify-statement` CLI (100% deterministic over our fixed-timestamp statement!).
		fixedFile := filepath.Join(party.dir, "fixed-good.json")
		require.NoError(t, os.WriteFile(fixedFile, goodBytes, 0o600))
		fixedBadFile := filepath.Join(party.dir, "fixed-bad.json")
		require.NoError(t, os.WriteFile(fixedBadFile, tamperedBytes, 0o600))

		// Without --key.
		stdout, stderr, cliErr = pg7RunStandaloneCLI(t, "verify-statement", fixedFile)
		require.NoError(t, cliErr)
		vOutJCS, _ := pg7RawJCS(t, []byte(stdout))
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "verify_cli_no_key", StdoutJCS: vOutJCS, Stderr: stderr,
		})

		// With uppercase --key matching holder.
		stdout, stderr, cliErr = pg7RunStandaloneCLI(t, "verify-statement", fixedFile, "--key", strings.ToUpper(pg7PubHex(holderKey)))
		require.NoError(t, cliErr)
		vOutJCS, _ = pg7RawJCS(t, []byte(stdout))
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "verify_cli_matching_uppercase_key", StdoutJCS: vOutJCS, Stderr: stderr,
		})

		// With non-matching --key -> ErrStatementInvalid + exact reason & JSON fields.
		stdout, stderr, cliErr = pg7RunStandaloneCLI(t, "verify-statement", fixedFile, "--key", pg7PubHex(otherKey))
		require.Error(t, cliErr)
		vOutJCS, _ = pg7RawJCS(t, []byte(stdout))
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "verify_cli_wrong_key", StdoutJCS: vOutJCS, Stderr: stderr, Err: pg7ErrOf(cliErr, party.dir),
		})

		// Tampered statement file -> ErrStatementInvalid + exact reason & JSON fields.
		stdout, stderr, cliErr = pg7RunStandaloneCLI(t, "verify-statement", fixedBadFile)
		require.Error(t, cliErr)
		vOutJCS, _ = pg7RawJCS(t, []byte(stdout))
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "verify_cli_tampered", StdoutJCS: vOutJCS, Stderr: stderr, Err: pg7ErrOf(cliErr, party.dir),
		})

		// Missing input file.
		missingFile := filepath.Join(party.dir, "missing-stmt.json")
		stdout, stderr, cliErr = pg7RunStandaloneCLI(t, "verify-statement", missingFile)
		require.Error(t, cliErr)
		require.Empty(t, stdout)
		out.CLI = append(out.CLI, pg7VerifierCLICase{
			Name: "verify_cli_missing_file", Stderr: pg7NormPath(stderr, party.dir), Err: pg7ErrOf(cliErr, party.dir),
		})
		_ = events
	}

	pg7Compare(t, "verifier_statement.json", pg7Marshal(t, out))
}
