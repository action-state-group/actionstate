//go:build unix

package deal

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

// lockDealStore takes an exclusive advisory lock beside the profile's SQLite
// file, so concurrent writers (sub-agents included) seal one deal step at a
// time and each step chains to the one before it.
func lockDealStore(dbPath string) (func() error, error) {
	f, e := os.OpenFile(dbPath+".deal.lock", os.O_RDWR|os.O_CREATE, 0o600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); e != nil {
		return nil, errors.Join(e, f.Close())
	}
	return func() error {
		return errors.Join(syscall.Flock(int(f.Fd()), syscall.LOCK_UN), f.Close())
	}, nil
}

// lockDealStoreCtx is lockDealStore for a command that holds no session: it
// takes the same lock file, but gives up when ctx ends instead of waiting
// without bound behind a long writer.
func lockDealStoreCtx(ctx context.Context, dbPath string) (func() error, error) {
	f, e := os.OpenFile(dbPath+".deal.lock", os.O_RDWR|os.O_CREATE, 0o600)
	if e != nil {
		return nil, e
	}
	for {
		// A command whose context has ended takes no lock, free or not.
		if e = ctx.Err(); e != nil {
			return nil, errors.Join(e, f.Close())
		}
		e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if e == nil {
			break
		}
		if !errors.Is(e, syscall.EWOULDBLOCK) && !errors.Is(e, syscall.EINTR) {
			return nil, errors.Join(e, f.Close())
		}
		select {
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err(), f.Close())
		case <-time.After(10 * time.Millisecond):
		}
	}
	return func() error {
		return errors.Join(syscall.Flock(int(f.Fd()), syscall.LOCK_UN), f.Close())
	}, nil
}
