// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// keptTerms is a document a buyer keeps on a deal: a shop's terms page.
var keptTerms = []byte("<html>30 day refunds, ref-5521-kd</html>")

// keptDeal is an agreed deal whose buyer kept keptTerms and noted a digest
// alone, closed by a tick. It returns the deal and the terms page's bare
// SHA-256 (the wrapped digest its record seals).
func keptDeal(t *testing.T, notes ...func(t *testing.T, dealID string)) (*handshakeV1, string) {
	t.Helper()
	usePluginVerify(t)
	h := everydayBuyer(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object", writeFile(t, "terms.html", keptTerms), "--object-type", "shop.terms-page")
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object-digest", strings.Repeat("cd", 32), "--object-type", "delivery.proof")
	for _, note := range notes {
		note(t, h.dealID)
	}
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	return h, strings.TrimPrefix(cli.BytesDigest(keptTerms), "sha256:")
}

// keptWholeLine is what deal report says where it writes an own bundle that
// holds kept documents, with the default bound.
const keptWholeLine = "This file holds the documents you kept on this deal in full, up to 32 MiB, and a document may show an address. It is for you. For someone else, ask me for a shared copy: it never holds them."

// keptDocuments is the kept-documents member of a bundle file, nil when it
// has none.
func keptDocuments(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var b struct {
		Extensions map[string]struct {
			KeptDocuments []map[string]any `json:"kept_documents"`
		} `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(raw, &b))
	return b.Extensions[v1KeptDocumentsExtension].KeptDocuments
}

// The holder's own bundle carries each document they kept, with its bytes,
// its fingerprint and capsulectl's check of it (actionstate#4573), and the
// copy still verifies: the member is not signed.
func TestTheHoldersOwnBundleCarriesTheDocumentsTheyKept(t *testing.T) {
	h, digest := keptDeal(t)
	own := filepath.Join(t.TempDir(), "own.json")
	got := dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	printed, err := json.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(printed), "kept_documents", "the command's output does not print the documents")
	// Where the file is written, it says the file holds them whole, after
	// what the report already says, which stays.
	say, _ := got["say"].(string)
	assert.Contains(t, say, keptWholeLine)
	assert.Contains(t, say, "No witness has signed for these records", "the witness line is not replaced")
	assert.Equal(t, cli.VoiceReport, got["voice"], "in the report's own voice")

	raw := mustRead(t, own)
	kept := keptDocuments(t, raw)
	require.Len(t, kept, 1, "the digest-only note kept no document")
	doc := kept[0]
	assert.Equal(t, "shop.terms-page", doc["type"])
	assert.Equal(t, false, doc["type_registered"])
	assert.Equal(t, wrappedAsTransmitted, doc["wrapped_octets"])
	assert.Equal(t, digest, doc["digest"])
	assert.EqualValues(t, len(keptTerms), doc["size"])
	assert.NotEmpty(t, doc["at"])
	assert.Positive(t, doc["step"])
	content, err := base64.StdEncoding.DecodeString(doc["content"].(string))
	require.NoError(t, err)
	assert.Equal(t, keptTerms, content)
	checked := doc["checked"].(map[string]any)
	assert.Equal(t, verifyPass, checked["object_digest"])
	assert.Equal(t, verifyPass, checked["sealed_record"])
	assert.Equal(t, ownCheckProgram, checked["by"])
	assert.Regexp(t, `^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$`, checked["at"])
	assert.NotContains(t, doc, "left_out")

	verified, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", own)
	require.NoError(t, err, verified)
	assert.Contains(t, verified, `"VALID"`)

	// The own page's bundle does not carry the member: the page checks the
	// bundle without it.
	page := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", page)
	html := mustRead(t, page)
	drawn, ok := pageBundleText(string(html))
	require.True(t, ok, "the page carries its bundle")
	assert.NotContains(t, drawn, v1KeptDocumentsExtension)
	assert.NotContains(t, drawn, "kept_documents")
	of, err := selfVerifyReport(t.Context(), []byte(drawn), nil, "", nil)
	require.NoError(t, err)
	var report map[string]any
	require.NoError(t, json.Unmarshal(of, &report))
	assert.Equal(t, report["bundle_digest"], pageVerifyReport(t, html)["bundle_digest"], "the page's report is of the bundle it carries")
}

// No copy made for someone else, and no withheld form, carries the member, a
// kept document's bytes, or its wrapped digest: that digest is the bare
// SHA-256 of the document, so it stays in the holder's journal.
func TestNoSharedCopyCarriesAKeptDocumentOrItsDigest(t *testing.T) {
	h, digest := keptDeal(t)
	private := []string{v1KeptDocumentsExtension, "kept_documents", "ref-5521-kd", base64.StdEncoding.EncodeToString(keptTerms), digest}
	dir := t.TempDir()
	for _, share := range []string{"counterparty", "audit"} {
		path := filepath.Join(dir, share+".json")
		got := dealRun(t, "report", "--deal", h.dealID, "--share", share, "--to", "the other side", "--bundle", path)
		printed, err := json.Marshal(got)
		require.NoError(t, err)
		raw := mustRead(t, path)
		for _, p := range private {
			assert.NotContains(t, string(raw), p, share)
			assert.NotContains(t, string(printed), p, share)
		}
		page := filepath.Join(dir, share+".html")
		dealRun(t, "report", "--copy", path, "--html", page)
		for _, p := range private {
			assert.NotContains(t, string(mustRead(t, page)), p, share+" page")
		}
	}
	path := filepath.Join(dir, "withheld.json")
	dealRun(t, "report", "--deal", h.dealID, "--withheld", "--bundle", path)
	for _, p := range private {
		assert.NotContains(t, string(mustRead(t, path)), p, "withheld")
	}
}

// A copy handed to --copy that carries the member is refused, as one that
// carries held orders is, and nothing is written.
func TestACopyCarryingKeptDocumentsIsRefused(t *testing.T) {
	h, _ := keptDeal(t)
	shared := filepath.Join(t.TempDir(), "shared.json")
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the shop", "--bundle", shared)
	private := filepath.Join(t.TempDir(), "private.json")
	member := `"extensions":{"` + v1KeptDocumentsExtension + `":{"kept_documents":[]},`
	require.NoError(t, os.WriteFile(private, bytes.Replace(mustRead(t, shared), []byte(`"extensions":{`), []byte(member), 1), 0o600))
	out := filepath.Join(t.TempDir(), "page.html")
	err := dealRunErr(t, "report", "--copy", private, "--html", out)
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "the documents a party kept")
	assert.NoFileExists(t, out)
}

// A document of exactly 4 MiB is kept and reaches the own bundle whole; one
// byte more is refused when it is noted, so no document larger reaches it.
func TestAKeptDocumentOfFourMiBReachesTheOwnBundle(t *testing.T) {
	big := bytes.Repeat([]byte("k"), maxWrappedObject)
	h, _ := keptDeal(t, func(t *testing.T, dealID string) {
		err := dealRunErr(t, "note", "--deal", dealID, "--kind", "evidence", "--object", writeFile(t, "over.bin", append(big, 'k')), "--object-type", "shop.terms-page")
		require.ErrorIs(t, err, cli.ErrInput)
		dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--object", writeFile(t, "big.bin", big), "--object-type", "shop.terms-page")
	})
	own := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	kept := keptDocuments(t, mustRead(t, own))
	require.Len(t, kept, 2, "the terms page and the 4 MiB document; the refused one was never kept")
	assert.EqualValues(t, maxWrappedObject, kept[1]["size"])
	content, err := base64.StdEncoding.DecodeString(kept[1]["content"].(string))
	require.NoError(t, err)
	assert.True(t, bytes.Equal(big, content))
	assert.Equal(t, verifyPass, kept[1]["checked"].(map[string]any)["object_digest"])
}

// A note of a digest alone kept no bytes: the own bundle has no line for it,
// and no bytes of it, when it is the only note.
func TestADigestOnlyNoteGivesNoBytes(t *testing.T) {
	usePluginVerify(t)
	h := everydayBuyer(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object-digest", strings.Repeat("cd", 32), "--object-type", "delivery.proof")
	require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
	own := filepath.Join(t.TempDir(), "own.json")
	got := dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	raw := mustRead(t, own)
	assert.Nil(t, keptDocuments(t, raw))
	assert.NotContains(t, string(raw), v1KeptDocumentsExtension)
	assert.NotContains(t, got["say"], "documents you kept", "a file with none says nothing of them")
}

// A document whose step sealed that its bytes were kept, when the store no
// longer holds them, is a line with no bytes and the sentence that says so, and
// capsulectl's check says the bytes are not present.
func TestAMissingKeptDocumentSaysItIsNoLongerThere(t *testing.T) {
	h, digest := keptDeal(t)
	withSession(t, func(s *dealSession) {
		res, err := s.db.Exec(`UPDATE deal_v1_events SET local=json_remove(local,'$.evidence.wrapped.object') WHERE deal_id=? AND json_extract(local,'$.evidence.wrapped.object') IS NOT NULL`, h.dealID)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	own := filepath.Join(t.TempDir(), "own.json")
	got := dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	kept := keptDocuments(t, mustRead(t, own))
	require.Len(t, kept, 1)
	doc := kept[0]
	say, _ := got["say"].(string)
	assert.NotContains(t, say, "This file holds the documents you kept", "the file holds no document's bytes, so it does not say it does")
	assert.Equal(t, digest, doc["digest"], "the fingerprint is still on record")
	assert.Equal(t, keptDocumentGone, doc["left_out"])
	assert.Equal(t, "This document is no longer kept here. Its fingerprint is still on record, so a copy found elsewhere can be checked against it.", keptDocumentGone, "the PM's words")
	assert.NotContains(t, doc, "content")
	assert.NotContains(t, doc, "size")
	checked := doc["checked"].(map[string]any)
	assert.Equal(t, verifyNotPresent, checked["object_digest"])
	assert.Equal(t, verifyFail, checked["sealed_record"])
}

// A kept document whose bytes carry the deal's bank account is listed with
// its size and the account gate's refusal, and its bytes are in no file, the
// holder's own bundle included (actionstate#3827).
func TestAKeptDocumentCarryingTheAccountIsListedWithoutItsBytes(t *testing.T) {
	h, dir := notedAccountDeal(t)
	doc := []byte("<html>pay to account " + notedAccount + " by Friday</html>")
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object", writeFile(t, "invoice.html", doc), "--object-type", "shop.terms-page")
	dealRun(t, "tick", "--now")
	own := filepath.Join(dir, "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	raw := mustRead(t, own)
	kept := keptDocuments(t, raw)
	require.Len(t, kept, 1)
	assert.EqualValues(t, len(doc), kept[0]["size"])
	assert.Contains(t, kept[0]["left_out"], "bank account number")
	assert.NotContains(t, kept[0], "content")
	assert.NotContains(t, string(raw), notedAccount)
	assert.NotContains(t, string(raw), base64.StdEncoding.EncodeToString(doc))
}

// Only the account gate's refusal is said on a line: a store the gate cannot
// read is an error of the report, never a reason shown on the holder's page.
func TestAKeptDocumentTheGateCannotReadFailsTheReport(t *testing.T) {
	h, dir := notedAccountDeal(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--object", writeFile(t, "terms.html", keptTerms), "--object-type", "shop.terms-page")
	dealRun(t, "tick", "--now")
	withSession(t, func(s *dealSession) {
		_, err := s.db.Exec(`ALTER TABLE deal_account_keys RENAME TO deal_account_keys_gone`)
		require.NoError(t, err)
	})
	own := filepath.Join(dir, "own.json")
	err := dealRunErr(t, "report", "--deal", h.dealID, "--bundle", own)
	require.Error(t, err)
	assert.NotErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "deal_account_keys")
	assert.NoFileExists(t, own)
}

// The own page is not given the documents, so writing it says nothing of them;
// nor does a copy for someone else. The --bundle help says it too.
func TestOnlyTheOwnBundleSaysItHoldsTheDocuments(t *testing.T) {
	h, _ := keptDeal(t)
	dir := t.TempDir()
	page := dealRun(t, "report", "--deal", h.dealID, "--html", filepath.Join(dir, "own.html"))
	assert.NotContains(t, page["say"], "documents you kept")
	shared := dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the shop", "--bundle", filepath.Join(dir, "shared.json"))
	assert.NotContains(t, shared["say"], "documents you kept")
	help := dealReportCommand().Flags().Lookup("bundle").Usage
	assert.Contains(t, help, "holds the whole documents you kept with `deal note --object` (at most 32 MiB of them), which may show an address")
	assert.Contains(t, help, "use --share for a copy for someone else")
}

// One own bundle carries at most maxKeptDocumentBytes of document bytes, all
// documents together: at the bound they are all carried; one byte under it,
// the document that would pass it is listed with its size and fingerprint and
// no bytes, the report says the file would be over the bound with it, and the
// command its line names writes its bytes out.
func TestTheDocumentsInOneFileHaveATotalBound(t *testing.T) {
	second := []byte("<html>second kept page, kd-total</html>")
	h, _ := keptDeal(t, func(t *testing.T, dealID string) {
		dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--object", writeFile(t, "second.html", second), "--object-type", "shop.terms-page")
	})
	both := len(keptTerms) + len(second)
	for bound, carried := range map[int]bool{both: true, both - 1: false} {
		maxKeptDocumentBytes = bound
		t.Cleanup(func() { maxKeptDocumentBytes = 32 << 20 })
		own := filepath.Join(t.TempDir(), "own.json")
		got := dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
		raw := mustRead(t, own)
		kept := keptDocuments(t, raw)
		require.Len(t, kept, 2, "bound %d", bound)
		assert.Contains(t, kept[0], "content", "the first fits either way")
		assert.EqualValues(t, len(second), kept[1]["size"], "bound %d", bound)
		assert.NotEmpty(t, kept[1]["digest"], "bound %d", bound)
		assert.Equal(t, carried, strings.Contains(string(raw), base64.StdEncoding.EncodeToString(second)), "bound %d", bound)
		say, _ := got["say"].(string)
		limit := strconv.Itoa(bound) + " bytes"
		assert.Contains(t, say, "in full, up to "+limit+",", "the report states the bound")
		if carried {
			assert.NotContains(t, kept[1], "left_out")
			assert.NotContains(t, say, "would be over")
		} else {
			assert.NotContains(t, kept[1], "content")
			leftOut, _ := kept[1]["left_out"].(string)
			assert.Contains(t, leftOut, "Not in this file: with it, the file would be over "+limit+" of the documents you kept. Its fingerprint is on record, and `deal verify-object --deal ")
			assert.Contains(t, say, "Some are listed with their fingerprint and without their bytes: with them the file would be over "+limit+". I can still write each one out from your device.")
			// The command the line names is run as printed, and writes the
			// document's bytes out.
			start := strings.Index(leftOut, "`deal ")
			require.GreaterOrEqual(t, start, 0, leftOut)
			end := strings.Index(leftOut[start+1:], "`")
			require.GreaterOrEqual(t, end, 0, leftOut)
			args := strings.Fields(leftOut[start+len("`deal ") : start+1+end])
			dir := t.TempDir()
			for i, a := range args {
				if a == "DIR" {
					args[i] = dir
				}
			}
			dealRun(t, args...)
			assert.Equal(t, second, mustRead(t, filepath.Join(dir, "object")), "the printed command writes the document out")
		}
	}
}

// A shared copy does not carry a kept document's size either: the own bundle
// does (the control).
func TestASharedCopyDoesNotCarryAKeptDocumentsSize(t *testing.T) {
	odd := bytes.Repeat([]byte("s"), 7331)
	h, _ := keptDeal(t, func(t *testing.T, dealID string) {
		dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--object", writeFile(t, "odd.bin", odd), "--object-type", "shop.terms-page")
	})
	dir := t.TempDir()
	own := filepath.Join(dir, "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	require.Contains(t, string(mustRead(t, own)), `"size":7331`)
	for _, share := range []string{"counterparty", "audit"} {
		path := filepath.Join(dir, share+".json")
		dealRun(t, "report", "--deal", h.dealID, "--share", share, "--to", "the other side", "--bundle", path)
		assert.NotContains(t, string(mustRead(t, path)), `"size":7331`, share)
	}
}

// Bytes changed in the store after the step sealed them: capsulectl's check
// says FAIL, and the own copy still carries what the store holds, by intent,
// so the holder sees what they have and that it does not match.
func TestChangedStoredBytesCheckFail(t *testing.T) {
	h, digest := keptDeal(t)
	changed := []byte("<html>60 day refunds, ref-5521-kd</html>")
	withSession(t, func(s *dealSession) {
		res, err := s.db.Exec(`UPDATE deal_v1_events SET local=json_set(local,'$.evidence.wrapped.object',?) WHERE deal_id=? AND json_extract(local,'$.evidence.wrapped.object') IS NOT NULL`,
			base64.StdEncoding.EncodeToString(changed), h.dealID)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
	own := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", own)
	kept := keptDocuments(t, mustRead(t, own))
	require.Len(t, kept, 1)
	doc := kept[0]
	assert.Equal(t, digest, doc["digest"], "the sealed fingerprint")
	assert.Equal(t, verifyFail, doc["checked"].(map[string]any)["object_digest"])
	content, err := base64.StdEncoding.DecodeString(doc["content"].(string))
	require.NoError(t, err)
	assert.Equal(t, changed, content, "what the store holds")
}
