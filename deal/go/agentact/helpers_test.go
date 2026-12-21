// SPDX-License-Identifier: Apache-2.0

package agentact

import (
	"context"
	"crypto/ed25519"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// testClock moves one second at each read, so every record commits at its
// own time.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Second)
	return c.t
}

func seededKey(seed byte) ed25519.PrivateKey {
	s := make([]byte, ed25519.SeedSize)
	for i := range s {
		s[i] = seed + byte(i)
	}
	return ed25519.NewKeyFromSeed(s)
}

// openBook opens a fresh book in a temporary directory with keys derived
// from seed, through the root package's public API alone.
func openBook(t *testing.T, id string, seed byte) *evidencebook.Book {
	t.Helper()
	return openBookWith(t, id, seed, nil)
}

// openBookWith is openBook with its substrate passed through wrap, when
// wrap is not nil.
func openBookWith(t *testing.T, id string, seed byte, wrap func(evidencebook.Substrate) evidencebook.Substrate) *evidencebook.Book {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	store, err := evidencebook.OpenFileStore(filepath.Join(dir, "records"))
	require.NoError(t, err)
	substrate, err := evidencebook.OpenCLL(filepath.Join(dir, "cll.jsonl"), id+"-log", seededKey(seed+100))
	require.NoError(t, err)
	var sub evidencebook.Substrate = substrate
	if wrap != nil {
		sub = wrap(sub)
	}
	signer, err := evidencebook.NewEd25519Signer(seededKey(seed))
	require.NoError(t, err)
	originals, err := evidencebook.OpenOriginalsFile(ctx, filepath.Join(dir, "originals.jsonl"), "book", signer.PublicKey())
	require.NoError(t, err)
	clock := &testClock{t: time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)}
	book, err := evidencebook.Open(ctx, evidencebook.Config{BookID: id, Operator: id + "-operator", Store: store, Substrate: sub, Originals: originals, Signer: signer, Now: clock.Now})
	require.NoError(t, err)
	t.Cleanup(func() { _ = book.Release() })
	return book
}
