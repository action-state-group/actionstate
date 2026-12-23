// SPDX-License-Identifier: Apache-2.0

package book

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// requireShelfRecordKeyFiles is recordkey.RequireEd25519Book on a case shelf. A
// new case book has no record of its own, so another book of the shelf is read.
func requireShelfRecordKeyFiles(ctx context.Context, opened openedBook, dir string) error {
	if opened.book.Size() > 0 {
		return recordkey.RequireEd25519Book(ctx, opened.book, dir)
	}
	ids, err := opened.caseShelf.Books(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		other, err := opened.caseShelf.Open(ctx, id)
		if err != nil {
			return bookError(err)
		}
		if other.Size() > 0 {
			return recordkey.RequireEd25519Book(ctx, other, dir)
		}
	}
	return nil
}

// recordKeyDoc is record-key.json of an ML-DSA store in dir.
func recordKeyDoc(dir string) (recordkey.Doc, error) {
	var doc recordkey.Doc
	public, err := recordkey.PublicKey(dir)
	if err != nil {
		return doc, err
	}
	if public == nil {
		return doc, cli.InputError("this profile's store signs its records with the profile's Ed25519 key: there is no ML-DSA record key to export")
	}
	data, err := os.ReadFile(filepath.Join(dir, recordkey.File))
	if err != nil {
		return doc, err
	}
	if err = json.Unmarshal(data, &doc); err != nil {
		return doc, err
	}
	// PublicKey checked public_key alone; the COSE_Key this file also states
	// is what gets trusted and exported, so it must be that same key.
	keys, err := cli.ParseCOSEKeys([]string{doc.COSEKey})
	if err != nil || !bytes.Equal(keys[0].Pub, public.Bytes()) {
		return doc, cli.InputError(filepath.Join(dir, recordkey.File) + ": cose_key is not the key public_key names")
	}
	return doc, nil
}

// recordKeyCommands is `book record-key`.
func recordKeyCommands() *cobra.Command {
	group := &cobra.Command{Use: "record-key", Short: "The ML-DSA key that signs an ML-DSA store's records"}
	export := &cobra.Command{Use: "export", Short: "Write the store's public record key as a COSE_Key file, the file --candidate-key-file takes (reads only; the private key never leaves the store)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		out, _ := c.Flags().GetString("out")
		if out == "" {
			return cli.InputError("--out is required")
		}
		// A deal profile's database is a file: its record key sits beside it.
		dir := p.Connection.Database
		if p.Type == "sqlite" {
			dir = filepath.Dir(dir)
		}
		doc, err := recordKeyDoc(dir)
		if err != nil {
			return err
		}
		raw, err := hex.DecodeString(doc.COSEKey)
		if err != nil {
			return cli.InputError(filepath.Join(dir, recordkey.File) + ": cose_key is not hex")
		}
		if err = cli.AtomicFile(out, raw, false); err != nil {
			return err
		}
		return cli.Output(c, map[string]string{"algorithm": doc.Algorithm, "out": out})
	}}
	export.Flags().String("out", "", "The COSE_Key file to write; an existing file is not replaced")
	group.AddCommand(export)
	return group
}
