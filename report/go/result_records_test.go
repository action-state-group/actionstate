// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/internal/plugin/resultplugin"
	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/disclosure"
	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	outcomeBundle = presentationDir + "/4-monthly-outcome/bundle.json"
	// outcomeSummary is a calibration-summary/v1 record of the fixture,
	// the one summary its claim claims[32] cites.
	outcomeSummary = "5e5267302492a4e2bac49d8a91d901baa1b04e21206c790ec3820da06cb38b4f"
)

func calibrationClaims(claims []evidenceresult.Claim) int {
	n := 0
	for _, claim := range claims {
		if claim.Type == evidenceresult.TypeCalibration {
			n++
		}
	}
	return n
}

// The committed fixture's Result cites its calibration summaries and
// ratings by Capsule ID. Build checks it against every record of the
// bundle, keyed by capsule_id with its verified agent_input, and the same
// Result without those records is refused.
func TestTheFixturesCalibrationClaimsCheckAgainstTheBundlesRecords(t *testing.T) {
	value := decode(t, mustRead(t, outcomeBundle))
	root, err := resultRootOf(value)
	require.NoError(t, err)
	records := resultRecords(value, aacbundle.VerifyBundle(value).Disclosures)
	require.Len(t, records, 45, "every record the bundle carries, cited or not")
	disclosed := 0
	for _, record := range records {
		assert.Len(t, record.Digest, 64)
		if !record.Withheld {
			disclosed++
			assert.NotNil(t, record.Payload)
		} else {
			assert.Nil(t, record.Payload)
		}
	}
	assert.Equal(t, 43, disclosed, "the two records the bundle discloses nothing of are withheld")

	checked, err := resultplugin.CheckResult(root.document, "", records)
	require.NoError(t, err)
	assert.Len(t, checked.Claims, 36)
	assert.Equal(t, 4, calibrationClaims(checked.Claims))
	_, err = resultplugin.CheckResult(root.document, "", nil)
	assert.Contains(t, findingsOf(t, err), "which names no record among the records supplied")

	page, err := Build(mustRead(t, outcomeBundle), View{Card: "outcome"})
	require.NoError(t, err)
	assert.NotEmpty(t, page.HTML)
}

// A summary the bundle withholds cannot be a calibration claim's one
// summary: the page is refused, not rendered with the claim unchecked.
func TestAWithheldCalibrationSummaryRefusesThePage(t *testing.T) {
	raw := edited(t, mustRead(t, outcomeBundle), func(value map[string]interface{}) {
		delete(value["disclosures"].(map[string]interface{}), outcomeSummary)
	})
	_, err := Build(raw, View{Card: "outcome"})
	require.ErrorIs(t, err, ErrRefused)
	assert.ErrorContains(t, err, "carries a Result that cannot be rendered")
	assert.ErrorContains(t, err, "the Result does not cross-check: 1 finding(s)")
}

// A shared copy that withholds a human rating still checks: Evidence Result
// section 4.1 reads a withheld rating as present and unreadable, which
// leaves the calibration claim valid. Only a withheld summary or Close is
// refused (TestAWithheldCalibrationSummaryRefusesThePage).
func TestAWithheldHumanRatingLeavesACalibrationClaimValid(t *testing.T) {
	const rating = "0f897d106745"
	raw := edited(t, mustRead(t, outcomeBundle), func(value map[string]interface{}) {
		disclosures := value["disclosures"].(map[string]interface{})
		for id := range disclosures {
			if strings.HasPrefix(id, rating) {
				delete(disclosures, id)
			}
		}
	})
	value := decode(t, raw)
	withheld := 0
	for _, record := range resultRecords(value, aacbundle.VerifyBundle(value).Disclosures) {
		if strings.HasPrefix(record.Digest, rating) {
			assert.True(t, record.Withheld)
		}
		if record.Withheld {
			withheld++
		}
	}
	assert.Equal(t, 3, withheld, "the two records the bundle never discloses, and the rating")
	_, err := Build(raw, View{Card: "outcome"})
	require.NoError(t, err)
}

// A diagnostic page goes on past a failed verification, but never reads a
// payload the bundle verifier did not match to its commitment: a summary
// capsule whose content no longer seals to its capsule_id is not among the
// verified records, so its disclosure is read as withheld and its
// calibration claim is refused rather than checked against an unverified
// payload.
func TestADiagnosticPageReadsNoPayloadTheVerifierDidNotMatch(t *testing.T) {
	raw := edited(t, mustRead(t, outcomeBundle), func(value map[string]interface{}) {
		for _, item := range value["records"].([]interface{}) {
			if record := item.(map[string]interface{}); record["capsule_id"] == outcomeSummary {
				record["action_id"] = "tampered"
			}
		}
	})
	value := decode(t, raw)
	for _, record := range resultRecords(value, aacbundle.VerifyBundle(value).Disclosures) {
		if record.Digest == outcomeSummary {
			assert.True(t, record.Withheld, "a disclosure of a capsule that does not verify is not read")
			assert.Nil(t, record.Payload)
		}
	}
	_, err := Build(raw, View{Card: "outcome"})
	require.Error(t, err, "no diagnostic option, no page")
	_, err = Build(raw, View{Card: "outcome", Diagnostic: true})
	require.ErrorIs(t, err, ErrRefused)
	assert.ErrorContains(t, err, "carries a Result that cannot be rendered")
}

// A mismatched agent_input disclosure is read as withheld, never as the
// payload; one that matches is read as it is.
func TestResultRecordsReadsOnlyMatchedDisclosures(t *testing.T) {
	a, b, c := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	value := map[string]interface{}{
		"records": []interface{}{
			map[string]interface{}{"capsule_id": a},
			map[string]interface{}{"capsule_id": b},
			map[string]interface{}{"capsule_id": c},
		},
		"disclosures": map[string]interface{}{
			a: map[string]interface{}{"agent_input": map[string]interface{}{"k": "a"}},
			b: map[string]interface{}{"agent_input": map[string]interface{}{"k": "b"}},
		},
	}
	checked := []aacbundle.DisclosureResult{
		{CapsuleID: a, Member: "agent_input", Status: disclosure.Match},
		{CapsuleID: b, Member: "agent_input", Status: disclosure.Mismatch},
	}
	assert.Equal(t, []evidenceresult.Record{
		{Digest: a, Payload: map[string]interface{}{"k": "a"}},
		{Digest: b, Withheld: true},
		{Digest: c, Withheld: true},
	}, resultRecords(value, checked))
}

// A close claim's state is read from the links of every record supplied,
// cited or not (Evidence Result section 4.1). The vector is
// agent-action-capsule's pos-example-org-close-agreed-result at 8e126079
// (vectors/evidence-result), each record standing as a capsule keyed by the
// digest the Result cites it by. An uncited counterparty record that rebuts
// the Close makes the asserted AGREED wrong, so the Result is refused: the
// records handed to the gate include records no claim cites.
func TestACloseClaimIsCheckedAgainstEveryRecordTheBundleCarries(t *testing.T) {
	doc, err := cli.DecodeBundleJSON(mustRead(t, filepath.Join("testdata", "result", "pos-example-org-close-agreed-result.json")))
	require.NoError(t, err)
	var headers []interface{}
	decoder := json.NewDecoder(bytes.NewReader(mustRead(t, filepath.Join("testdata", "result", "pos-example-org-close-agreed-result.records.json"))))
	decoder.UseNumber()
	require.NoError(t, decoder.Decode(&headers))
	const closeID = "7b9e508ea9d171b390fb5010fac13b7adef103b90f04b40dc5fc29db1ee7e4b1"
	const peerID = "3ecbca8f4ab6f103e127d9783f1b978b6428593a74ad6629cc7a66cf07e8a14c"
	bundleOf := func(ids []string, payloads []interface{}) (map[string]interface{}, []aacbundle.DisclosureResult) {
		var records []interface{}
		disclosures := map[string]interface{}{}
		var checked []aacbundle.DisclosureResult
		for i, id := range ids {
			records = append(records, map[string]interface{}{"capsule_id": id})
			disclosures[id] = map[string]interface{}{"agent_input": payloads[i]}
			checked = append(checked, aacbundle.DisclosureResult{CapsuleID: id, Member: "agent_input", Status: disclosure.Match})
		}
		return map[string]interface{}{"records": records, "disclosures": disclosures}, checked
	}

	value, checked := bundleOf([]string{closeID, peerID}, headers)
	result, err := resultplugin.CheckResult(doc, "", resultRecords(value, checked))
	require.NoError(t, err)
	var state string
	for _, claim := range result.Claims {
		if claim.Type == evidenceresult.TypeClose {
			state = claim.Close.State
		}
	}
	assert.Equal(t, "AGREED", state)

	rebuttal := map[string]interface{}{
		"book_id":     "example-org-sor",
		"record_type": "close",
		"links":       []interface{}{map[string]interface{}{"target": closeID, "type": "rebuts"}},
	}
	value, checked = bundleOf([]string{closeID, peerID, strings.Repeat("d", 64)}, append(append([]interface{}{}, headers...), rebuttal))
	_, err = resultplugin.CheckResult(doc, "", resultRecords(value, checked))
	assert.Contains(t, findingsOf(t, err), "asserted AGREED but the cited Close's counterparty links read CONTESTED")
}

// findingsOf is the gate's findings behind a refusal whose line only counts them.
func findingsOf(t *testing.T, err error) string {
	t.Helper()
	var refused *evidenceresult.Error
	require.ErrorAs(t, err, &refused)
	return refused.Error()
}
