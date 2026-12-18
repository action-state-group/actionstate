package deal

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	cli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// shOwnerFile names, in a settings directory, the one deal database the
// History card settings beside it belong to (evidencebook#1608). The settings
// sit in the database's directory while the writer lock is per database file,
// so two databases in one directory would share the files under different
// locks; the first settings write claims the directory, and any other database
// is refused from then on.
const shOwnerFile = "standard-history-owner"

// shDatabaseName is p's database as the owner file records it: the file's name
// alone, so a directory that is moved, renamed, linked or remounted keeps its
// owner.
func shDatabaseName(p cli.Profile) string {
	return filepath.Base(p.Connection.Database)
}

// errSHOwner is the refusal of a database whose settings directory another
// database owns.
func errSHOwner(dir, owner string) error {
	return cli.InputError("The History card settings in " + dir + " belong to another deal database, " + filepath.Join(dir, owner) +
		". One directory holds one deal store's settings, so give this profile's database its own directory.")
}

// checkSHOwner refuses p when its settings directory is owned by another
// database whose file still exists. A directory with no owner file is not refused (claimSHOwner makes
// the claim, at the first settings write), so a store from before the owner
// file keeps working.
func checkSHOwner(p cli.Profile) error {
	_, err := shOwnerDir(p, false)
	return err
}

// takeSHOwner replaces an owner whose database is gone. Two databases taking
// over at once would both succeed, each holding only its own store lock, so
// the takeover runs under a lock of the directory's own and rereads the owner
// under it.
func takeSHOwner(dir, path, db string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	unlock, err := lockDealStoreCtx(ctx, filepath.Join(dir, shOwnerFile))
	if err != nil {
		return err
	}
	defer unlock()
	raw, err := readSetting(path)
	if err != nil {
		return err
	}
	owner := strings.TrimSuffix(string(raw), "\n")
	if owner == db {
		return nil
	}
	if _, e := os.Lstat(filepath.Join(dir, owner)); owner != "" && !errors.Is(e, os.ErrNotExist) {
		return errSHOwner(dir, owner)
	}
	return cli.AtomicFile(path, []byte(db+"\n"), true)
}

// shOwnerDir returns p's settings directory after the owner check; with claim,
// a directory nobody owns is claimed for p's database first. The claim is one
// whole file published without replacing (a lost race rereads the winner), so a
// refusal leaves every settings file as it was.
func shOwnerDir(p cli.Profile, claim bool) (string, error) {
	dir, err := shDir(p)
	if err != nil {
		return "", err
	}
	db := shDatabaseName(p)
	if db == shOwnerFile && isSQLiteFile(filepath.Join(dir, db)) {
		// A real database that happens to carry the owner file's name (a
		// profile may name any file) keeps working as before: it has no owner
		// record. The owner file itself is not one.
		return dir, nil
	}
	path := filepath.Join(dir, shOwnerFile)
	for range 2 {
		raw, err := readSetting(path)
		if err == nil {
			owner := strings.TrimSuffix(string(raw), "\n")
			if owner == db {
				return dir, nil
			}
			// An owner whose database is gone (moved out, renamed or deleted)
			// leaves the directory to its next writer; a read refuses nothing.
			_, e := os.Lstat(filepath.Join(dir, owner))
			if owner != "" && !errors.Is(e, os.ErrNotExist) {
				if e != nil {
					return "", e
				}
				return "", errSHOwner(dir, owner)
			}
			if !claim {
				return dir, nil
			}
			return dir, takeSHOwner(dir, path, db)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if !claim {
			return dir, nil
		}
		if err = cli.AtomicFile(path, []byte(db+"\n"), false); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	return "", errSHOwner(dir, "(unreadable)")
}

// isSQLiteFile is whether path starts with the SQLite file header.
func isSQLiteFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 16)
	_, err = io.ReadFull(f, head)
	return err == nil && string(head) == "SQLite format 3\x00"
}
