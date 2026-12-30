// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package deal

import (
	"os"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// lockShopFile fails closed as lockDealStore does.
func lockShopFile(string) (*os.File, error) {
	return nil, cli.InputError("deal commands are supported on Linux and macOS only")
}
