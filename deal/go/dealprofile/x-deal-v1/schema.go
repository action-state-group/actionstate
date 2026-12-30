// SPDX-License-Identifier: Apache-2.0

// Package xdealv1files ships the x-deal-v1 profile's files (its record
// schema) to Go code. Package xdealv1 reads them; a reader in another
// language reads the files themselves.
package xdealv1files

import _ "embed"

// Schema is x-deal-v1.schema.json.
//
//go:embed x-deal-v1.schema.json
var Schema []byte

// DisputeCopySchema is x-deal-v1-dispute-copy.schema.json: every container of
// a dispute copy, closed. The one exception is an offer's conditions, free text
// under any name, which the copy carries inside the offer's payload.
//
//go:embed x-deal-v1-dispute-copy.schema.json
var DisputeCopySchema []byte
