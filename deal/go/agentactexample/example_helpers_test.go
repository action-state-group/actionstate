// SPDX-License-Identifier: Apache-2.0

package agentactexample_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The helpers example_staple_test.go uses, copied from agentact's examples
// (example_helpers_test.go there) when the example moved here with dealprofile
// (evidencebook#1293), so agentact never imports the deal module.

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

// requestCase is one case of the request draft's request.json corpus.
type requestCase struct {
	ID          string `json:"id"`
	RequestJSON string `json:"request_json"`
	Expect      struct {
		WellFormed bool   `json:"well_formed"`
		Reason     string `json:"reason"`
	} `json:"expect"`
}

func requestCases() []requestCase {
	data, err := os.ReadFile("../../../testdata/evidence-request/request.json")
	if err != nil {
		log.Fatal(err)
	}
	var corpus struct {
		Cases []requestCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		log.Fatal(err)
	}
	return corpus.Cases
}

func requestCaseByID(id string) requestCase {
	for _, c := range requestCases() {
		if c.ID == id {
			return c
		}
	}
	log.Fatalf("no request case %s", id)
	return requestCase{}
}
