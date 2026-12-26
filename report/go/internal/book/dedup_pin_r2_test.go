// SPDX-License-Identifier: Apache-2.0

package book

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinBookDigestAndCloseRefHelpers(t *testing.T) {
	t.Run("sourceDigest and chainDigest match canonical JCS SHA-256 hex with exact numbers", func(t *testing.T) {
		// Use max IEEE-754 safe integer (2^53 - 1) so UseNumber() is exercised
		// within AAC §5.1 bounds.
		cursor := int64(9007199254740991)
		ceiling := int64(123456)
		rec := backfillSourceRecord{
			Kind:                 "row",
			Cursor:               &cursor,
			Source:               "claude-code",
			ID:                   "row-1",
			At:                   "2026-10-04T09:00:00Z",
			RecordKind:           "tool_call",
			RawDigest:            "abcd",
			MerchantDomain:       "shop.example",
			Currency:             "USD",
			LineItems:            []string{"item-1", "café"},
			ApprovedCeilingMinor: &ceiling,
		}
		gotSrc, err := rec.sourceDigest()
		require.NoError(t, err)
		require.Len(t, gotSrc, 64)

		rawHost, err := json.Marshal(rec.hostRecord())
		require.NoError(t, err)
		var hostVal any
		dec := json.NewDecoder(bytes.NewReader(rawHost))
		dec.UseNumber()
		require.NoError(t, dec.Decode(&hostVal))
		jcsHost, err := canonical.JCS(hostVal)
		require.NoError(t, err)
		sumHost := sha256.Sum256(jcsHost)
		assert.Equal(t, hex.EncodeToString(sumHost[:]), gotSrc)

		chain := evidencebook.WindowChain{
			V:      2,
			Base:   "deal/base",
			Period: evidencebook.WindowDay,
			Since:  "2026-10-01T00:00:00Z",
			From:   "2026-10-01",
			To:     "2026-10-02",
		}
		gotChain, err := chainDigest(chain)
		require.NoError(t, err)
		require.Len(t, gotChain, 64)

		rawChain, err := json.Marshal(chain)
		require.NoError(t, err)
		var chainVal any
		dec2 := json.NewDecoder(bytes.NewReader(rawChain))
		dec2.UseNumber()
		require.NoError(t, dec2.Decode(&chainVal))
		jcsChain, err := canonical.JCS(chainVal)
		require.NoError(t, err)
		sumChain := sha256.Sum256(jcsChain)
		assert.Equal(t, hex.EncodeToString(sumChain[:]), gotChain)
	})

	t.Run("checkCloseRefs pins close_ref and peer_close_ref membership checks", func(t *testing.T) {
		okClaim := resultClaim{
			ID:           "c1",
			Evidence:     []string{"aaa", "bbb"},
			CloseRef:     "aaa",
			ClosePeerRef: "bbb",
		}
		require.NoError(t, checkCloseRefs(okClaim, evidencebook.RecordTypeClose))

		noPeer := resultClaim{
			ID:       "c2",
			Evidence: []string{"aaa"},
			CloseRef: "aaa",
		}
		require.NoError(t, checkCloseRefs(noPeer, evidencebook.RecordTypeClose))

		missingClose := resultClaim{
			ID:       "c3",
			Evidence: []string{"bbb"},
			CloseRef: "aaa",
		}
		err := checkCloseRefs(missingClose, evidencebook.RecordTypeClose)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "close.close_ref aaa is not among its evidence[]")

		missingPeer := resultClaim{
			ID:           "c4",
			Evidence:     []string{"aaa"},
			CloseRef:     "aaa",
			ClosePeerRef: "bbb",
		}
		err = checkCloseRefs(missingPeer, evidencebook.RecordTypeClose)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "close.peer_close_ref bbb is not among its evidence[]")
	})
}
