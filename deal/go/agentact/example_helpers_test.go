// SPDX-License-Identifier: Apache-2.0

package agentact_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"log"
	"path/filepath"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The helpers the root package's examples use (example_guide_test.go there),
// for the examples that moved here with the engine (evidencebook#1282).

// node is one party's book with the keys a counterparty pins for it.
type node struct {
	book *evidencebook.Book
	keys evidencebook.ResponderKeys
}

// openNode opens a book in dir with keys derived from seed. Real deployments
// load their keys from storage; fixed seeds keep the output stable.
func openNode(ctx context.Context, dir, id string, seed byte) node {
	key := func(b byte) ed25519.PrivateKey {
		s := make([]byte, ed25519.SeedSize)
		for i := range s {
			s[i] = b + byte(i)
		}
		return ed25519.NewKeyFromSeed(s)
	}
	recordKey, checkpointKey := key(seed), key(seed+100)
	store, err := evidencebook.OpenFileStore(filepath.Join(dir, "records"))
	if err != nil {
		log.Fatal(err)
	}
	substrate, err := evidencebook.OpenCLL(filepath.Join(dir, "cll.jsonl"), id+"-log", checkpointKey)
	if err != nil {
		log.Fatal(err)
	}
	signer, err := evidencebook.NewEd25519Signer(recordKey)
	if err != nil {
		log.Fatal(err)
	}
	originals, err := evidencebook.OpenOriginalsFile(ctx, filepath.Join(dir, "originals.jsonl"), id, signer.PublicKey())
	if err != nil {
		log.Fatal(err)
	}
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	book, err := evidencebook.Open(ctx, evidencebook.Config{
		BookID: id, Operator: id + "-operator",
		Store: store, Substrate: substrate, Originals: originals, Signer: signer,
		Now: func() time.Time { return now },
	})
	if err != nil {
		log.Fatal(err)
	}
	return node{book: book, keys: evidencebook.ResponderKeys{
		Signer:     evidencebook.KeyID(signer),
		Checkpoint: hex.EncodeToString(checkpointKey.Public().(ed25519.PublicKey)),
	}}
}
