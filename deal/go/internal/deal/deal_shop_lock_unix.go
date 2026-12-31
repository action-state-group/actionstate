// SPDX-License-Identifier: Apache-2.0

//go:build unix

package deal

import (
	"errors"
	"os"
	"syscall"
)

// lockShopFile takes the file's lock, or returns nil without an error when
// another process has it. The lock belongs to the open file: a program that
// inherits the file holds the lock too, until the last of them is gone.
func lockShopFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, f.Close()
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}
