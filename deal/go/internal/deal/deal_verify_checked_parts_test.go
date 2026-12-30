// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every part of a good deal copy is accounted for, so `verify --bundle` can
// pass it (actionstate#4118).
func TestDealVerifyAccountsForEveryPartOfAGoodCopy(t *testing.T) {
	for _, path := range []string{
		filepath.Join(dealVerifyDir, "v1-keep.json"),
		filepath.Join(dealVerifyDir, "v1-counterparty.json"),
		filepath.Join(dealVerifyDir, "v0-own.json"),
		filepath.Join(dealVerifyDir, "v0-counterparty.json"),
		filepath.Join(dealVerifyDir, "sale.json"),
		filepath.Join(dealVerifyDir, "history.json"),
		filepath.Join("testdata", "v1-witnessed", "keep.json"),
		filepath.Join("testdata", "deal", "v0-sale-store", "sale-bundle.json"),
	} {
		value, err := cli.DecodeBundleJSON(mustRead(t, path))
		require.NoError(t, err)
		report, err := tellingReport(value, nil)
		require.NoError(t, err)
		assert.Equal(t, "VALID", report["verdict"], path)
		assert.Empty(t, uncheckedIn(value, report, nil), path)
	}
}

// A part of a nested bundle no one checked is named; one a passing entry lists,
// and one the core reads, are not.
func TestNestedPartsNoOneCheckedAreNamed(t *testing.T) {
	report := map[string]any{"extensions": []map[string]any{
		{"kind": "record-keys/v1", "status": "uninterpreted"},
		{"kind": "x-vendor/1", "status": "uninterpreted"},
		{"kind": "x-listed/1", "status": "uninterpreted"},
		{"kind": DealSaleExtension, "status": "pass", "read_by": dealReaderName, checkedPartsMember: []string{"x-listed/1"}, uncheckedPartsMember: []string{"x-deeper/1"}},
		{"kind": "composed/v1", "status": "pass", "composed": map[string]any{"members": []any{
			map[string]any{"bundle": map[string]any{"extensions": []any{map[string]any{"kind": "x-member/1", "status": "uninterpreted"}}}},
		}}},
	}}
	assert.Equal(t, []string{"x-vendor/1", "x-deeper/1", "x-member/1"}, uncheckedIn(map[string]interface{}{}, report, nil))
}

// A producer-key declaration counts only as one well-formed key.
func TestNestedProducerKeyMustBeWellFormed(t *testing.T) {
	report := map[string]any{"extensions": []any{map[string]any{"kind": "producer-key/v1", "status": "uninterpreted"}}}
	key := strings.Repeat("a", 64)
	for name, one := range map[string]struct {
		block map[string]interface{}
		want  int
	}{
		"well formed":      {map[string]interface{}{"public_key": key}, 0},
		"uppercase":        {map[string]interface{}{"public_key": strings.ToUpper(key)}, 1},
		"something beside": {map[string]interface{}{"public_key": key, "note": "x"}, 1},
		"empty":            {map[string]interface{}{}, 1},
	} {
		bundle := map[string]interface{}{"extensions": map[string]interface{}{"producer-key/v1": one.block}}
		assert.Len(t, uncheckedIn(bundle, report, nil), one.want, name)
	}
}

// Only the states written before a witness holds anything, and a verified
// witnessed chain, account for a cadence chain; a seller's mark only when it
// is empty.
func TestCheckedPartsAccountForNothingUnverified(t *testing.T) {
	entry := map[string]any{"kind": DealProfile, "status": "pass"}
	parts := func(chain, mark map[string]interface{}) []string {
		exts := map[string]interface{}{DealCadenceExtension: chain, dealSellerExtension: mark}
		return (&dealReader{}).checkedParts(map[string]interface{}{"extensions": exts}, entry)
	}
	full := map[string]interface{}{"note": "x"}
	for _, state := range []string{"not_configured", "scheduled", "pending", "not_carried"} {
		assert.Equal(t, []string{DealCadenceExtension}, parts(map[string]interface{}{"state": state}, full), state)
	}
	for _, state := range []string{"unverified", "witnessed", "something_else", ""} {
		assert.Empty(t, parts(map[string]interface{}{"state": state}, full), state)
	}
	assert.Equal(t, []string{dealSellerExtension}, parts(map[string]interface{}{"state": "unverified"}, map[string]interface{}{}))
	written := []map[string]interface{}{
		{"state": "scheduled", "cadence": "every 5m", "due": "2026-12-30T00:00:00Z"},
		{"state": "pending", "cadence": "every 5m", "reason": "r", "text": "t", "tick": json.Number("3")},
	}
	for _, chain := range written {
		assert.Equal(t, []string{DealCadenceExtension}, parts(chain, full), chain)
	}
	// Anything the writer does not put there is data nothing checked.
	for _, chain := range []map[string]interface{}{
		{"state": "not_configured", "path": []interface{}{}},
		{"state": "not_carried", "cadence": "every 5m"},
		{"state": "scheduled", "cadence": map[string]interface{}{"size": json.Number("1")}},
		{"state": "scheduled", "receipts": "r"},
		{"state": "pending", "tick": "3"},
		{"state": "scheduled", "": json.Number("1")},
	} {
		assert.Empty(t, parts(chain, full), chain)
	}
}

// A page embeds the report of dealAssess, which says nothing of parts.
func TestAPagesReportSaysNothingOfParts(t *testing.T) {
	value, err := cli.DecodeBundleJSON(mustRead(t, filepath.Join(dealVerifyDir, "sale.json")))
	require.NoError(t, err)
	_, _, report, err := dealAssess(value)
	require.NoError(t, err)
	raw, err := json.Marshal(report)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), checkedPartsMember)
	assert.NotContains(t, string(raw), uncheckedPartsMember)
}

// A part no one reads, in a bundle a sale or a History nests, is named.
func TestAnUnreadPartOfANestedBundleIsNamed(t *testing.T) {
	for file, kind := range map[string]string{"sale.json": DealSaleExtension, "history.json": HistorySelectionExtension} {
		value, err := cli.DecodeBundleJSON(mustRead(t, filepath.Join(dealVerifyDir, file)))
		require.NoError(t, err)
		assert.Empty(t, nestedUnchecked(value, kind, nil), file)
		section, _ := value["extensions"].(map[string]interface{})[kind].(map[string]interface{})
		carried, _ := section[nestedCarriers[kind]].(map[string]interface{})
		require.NotEmpty(t, carried, file)
		for _, one := range carried {
			bundle, _ := one.(map[string]interface{})
			exts, _ := bundle["extensions"].(map[string]interface{})
			require.NotNil(t, exts, file)
			exts["x-vendor/1"] = map[string]interface{}{"note": "x"}
		}
		assert.Equal(t, []string{"x-vendor/1"}, nestedUnchecked(value, kind, nil), file)
	}
}
