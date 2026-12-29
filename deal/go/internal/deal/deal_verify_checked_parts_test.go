// SPDX-License-Identifier: Apache-2.0

package deal

import (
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
		verdict, _, report, err := dealAssess(value)
		require.NoError(t, err)
		assert.Equal(t, "VALID", verdict, path)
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
}
