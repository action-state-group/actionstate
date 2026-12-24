// SPDX-License-Identifier: Apache-2.0

// The sealed hash of an order file, for a deal that names an adjudicator
// (actionstate#3185): the deal book holds only a commitment, so no copy lets
// a reader test a guess of the file's contents against it.

package deal

import (
	"regexp"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

var orderSHA256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// OrderCommitment is the sha256-jcs-nonce256 commitment of an order file's
// SHA-256 (lower-case hex), written as "sha256:<hex>".
func OrderCommitment(nonceHex, sha256Hex string) (string, error) {
	if !orderSHA256Pattern.MatchString(sha256Hex) {
		return "", inputError("an order's SHA-256 is 64 lower-case hex characters")
	}
	return dealprofile.CommitText(nonceHex, "sha256:"+sha256Hex)
}
