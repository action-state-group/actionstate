// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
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
		assert.Empty(t, uncheckedIn(report, nil), path)
	}
}

// A part of a nested bundle no one checked is named; one a passing entry lists,
// and one the core reads, are not.
func TestNestedPartsNoOneCheckedAreNamed(t *testing.T) {
	report := map[string]any{"extensions": []map[string]any{
		{"kind": "producer-key/v1", "status": "uninterpreted"},
		{"kind": "x-vendor/1", "status": "uninterpreted"},
		{"kind": "x-listed/1", "status": "uninterpreted"},
		{"kind": DealSaleExtension, "status": "pass", "read_by": dealReaderName, checkedPartsMember: []string{"x-listed/1"}, uncheckedPartsMember: []string{"x-deeper/1"}},
		{"kind": "composed/v1", "status": "pass", "composed": map[string]any{"members": []any{
			map[string]any{"bundle": map[string]any{"extensions": []any{map[string]any{"kind": "x-member/1", "status": "uninterpreted"}}}},
		}}},
	}}
	assert.Equal(t, []string{"x-vendor/1", "x-deeper/1", "x-member/1"}, uncheckedIn(report, nil))
}
