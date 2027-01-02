// SPDX-License-Identifier: Apache-2.0

// Package offercopy checks the deal store's own copy of a received offer.
package offercopy

import (
	"context"
	"database/sql"
	"errors"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
)

// AsKept refuses (unmatched.Error) a received offer whose kept content is another
// than the one of its digest. An offer that isn't among the received ones is fine:
// the holder's own, or none. db holds the deal store's tables.
func AsKept(ctx context.Context, db *sql.DB, digest string) error {
	var payload []byte
	var signer string
	err := db.QueryRowContext(ctx, `SELECT payload, signer_key FROM deal_v1_offers WHERE offer_digest=?`, digest).Scan(&payload, &signer)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	rec, err := xdealv1.Decode(payload)
	if err == nil {
		var kept string
		if kept, err = xdealv1.Digest(rec); err == nil && kept == digest {
			return nil
		}
	}
	return &unmatched.Error{Records: []unmatched.Record{{ID: digest, From: signer}}}
}
