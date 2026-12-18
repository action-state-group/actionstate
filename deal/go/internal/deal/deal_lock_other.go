//go:build !unix

package deal

import (
	"context"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// lockDealStore fails closed where no advisory file lock is implemented: deal
// steps must never be sealed without serializing writers.
func lockDealStore(string) (func() error, error) {
	return nil, cli.InputError("deal commands are supported on Linux and macOS only")
}

// lockDealStoreCtx fails closed as lockDealStore does.
func lockDealStoreCtx(context.Context, string) (func() error, error) {
	return nil, cli.InputError("deal commands are supported on Linux and macOS only")
}
