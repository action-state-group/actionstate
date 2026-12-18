// SPDX-License-Identifier: Apache-2.0

package book

import (
	"context"

	"github.com/action-state-group/evidencebook/capsulectl/internal/recordkey"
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
