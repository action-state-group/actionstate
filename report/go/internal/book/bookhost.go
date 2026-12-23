package book

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"go.yaml.in/yaml/v3"
)

// BookBackend is the evidence book behind every book profile in the
// capsulectl-book plugin: the core's publish, cll and bundle commands reach
// a book profile's log through it (cli.RegisterLogBackend).
type BookBackend struct{}

var _ cli.LogBackend = BookBackend{}

// Init is `store init` on a book profile: the book's files, no signing.
func (BookBackend) Init(ctx context.Context, p cli.Profile) error {
	if err := refuseOrphanSeed(p); err != nil {
		return err
	}
	if err := initBookFiles(ctx, p); err != nil {
		return err
	}
	announceStoreKey(p)
	return nil
}

// InitWithRecordKey is `store init --record-key` on a book profile (the core's
// cli.RecordKeyInitializer): it fixes the store's record key, then creates the
// book's files as Init does.
func (BookBackend) InitWithRecordKey(ctx context.Context, p cli.Profile, recordKey string) error {
	made, err := applyRecordKey(p, recordKey)
	if err != nil {
		return err
	}
	if err := initBookFiles(ctx, p); err != nil {
		return errors.Join(err, undoRecordKey(p, made))
	}
	return finishRecordKey(p, made)
}

// refuseOrphanSeed refuses an init that named no record key over a seed an
// interrupted init left without its record-key.json: going on would make an
// Ed25519 store beside a private key that no later read can use.
func refuseOrphanSeed(p cli.Profile) error {
	dir := p.Connection.Database
	hasKey, err := pathExists(filepath.Join(dir, recordkey.File))
	if err != nil {
		return err
	}
	hasSeed, err := pathExists(filepath.Join(dir, recordkey.SeedFile))
	if err != nil || hasKey || !hasSeed {
		return err
	}
	seed := filepath.Join(dir, recordkey.SeedFile)
	for _, existing := range []string{shelfFile(p), filepath.Join(dir, "book", "log.jsonl")} {
		exists, err := pathExists(existing)
		if err != nil {
			return err
		}
		if exists {
			return cli.Hint(cli.ErrInput, "this directory holds an ML-DSA-65 seed ("+seed+") without "+recordkey.File+" beside an existing store: the seed is a private key, keep it, and restore "+recordkey.File+" from a backup")
		}
	}
	return cli.Hint(cli.ErrInput, "this directory holds an ML-DSA-65 seed ("+seed+") without "+recordkey.File+", as an interrupted init leaves it: run the init again with --record-key ml-dsa-65 to finish that key (the seed is a private key, keep it)")
}

// finishRecordKey is what follows a key applyRecordKey made, once its store
// exists: the profile trusts that key, which every write needs, and the
// creation notice goes to stderr (stdout is the command's result).
func finishRecordKey(p cli.Profile, made []string) error {
	if len(made) == 0 {
		return nil
	}
	if err := trustRecordKey(p); err != nil {
		return fmt.Errorf("the store was created, but its record key was not added to profile %s's trusted_cose_keys (add the cose_key value of %s with `capsulectl profile update --profile %s --trusted-cose-key <cose_key>`, repeating the flag for every key already listed, which it otherwise replaces): %w", p.Name, filepath.Join(p.Connection.Database, recordkey.File), p.Name, err)
	}
	fmt.Fprintf(noticeOut, "capsulectl: this store's records are signed with ML-DSA-65: the private key is %s in %s, back it up and do not share it (losing it leaves the store readable but not writable). Its public key was added to profile %s's trusted_cose_keys. To let someone else check the records, give them the key from `capsulectl book record-key export --profile %s --out FILE`, which they pass as --candidate-key-file FILE. Pass --record-key ed25519 to create a store signed with Ed25519.\n", recordkey.SeedFile, p.Connection.Database, p.Name, p.Name)
	return nil
}

// trustRecordKey adds the store's record key, made by this run, to the
// profile's trusted_cose_keys. Nothing listed is removed or replaced: no
// profile writer takes a lock, so the profile file is read again right before
// it is saved, and a file that changed meanwhile (a revoked key, say) gets
// the one change applied to its new content.
func trustRecordKey(p cli.Profile) error {
	doc, err := recordKeyDoc(p.Connection.Database)
	if err != nil {
		return err
	}
	path, err := cli.ProfilePath(p.Name)
	if err != nil {
		return err
	}
	for range 3 {
		before, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// LoadProfile applies the core's checks (owner-only regular file,
		// one document). It is a second read, so what it loaded must be what
		// the compared bytes say: the file may have changed and changed back.
		stored, err := cli.LoadProfile(p.Name)
		if err != nil {
			return err
		}
		var compared cli.Profile
		if err = yaml.Unmarshal(before, &compared); err != nil || !reflect.DeepEqual(compared, stored) {
			continue
		}
		if slices.Contains(stored.TrustedCOSEKeys, doc.COSEKey) {
			return nil
		}
		stored.TrustedCOSEKeys = append(stored.TrustedCOSEKeys, doc.COSEKey)
		beforeProfileRecheck()
		now, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Equal(before, now) {
			return cli.SaveProfile(stored, true)
		}
	}
	return fmt.Errorf("profile %s kept changing while this run added the key", p.Name)
}

// beforeProfileRecheck lets a test change the profile between trustRecordKey's
// read and its save.
var beforeProfileRecheck = func() {}

// announceStoreKey says, on stderr, which record key a new store uses when
// the run named none: the key files a crashed earlier init left in the
// directory make it an ML-DSA store, and a run without the flag must not do
// that silently.
func announceStoreKey(p cli.Profile) {
	if has, err := pathExists(filepath.Join(p.Connection.Database, recordkey.File)); err == nil && has {
		fmt.Fprintf(noticeOut, "capsulectl: this store's records are signed with ML-DSA-65: %s in %s holds its key (a store's record key is fixed when it is created)\n", recordkey.File, p.Connection.Database)
	}
}

// undoRecordKey removes the key files applyRecordKey made when the store
// was not: a failed creation leaves the choice of key open, not fixed.
func undoRecordKey(p cli.Profile, made []string) error {
	var errs []error
	for _, name := range made {
		if err := os.Remove(filepath.Join(p.Connection.Database, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// applyRecordKey fixes the record key a new store signs with: "ml-dsa-65"
// gives the store's directory its key files, "ed25519" leaves them out. A
// store's record key is fixed when it is created, so a key that differs from
// an existing store's is refused and nothing is switched. The creation notice
// goes to stderr, never stdout, which is the command's result. made names the
// key files this run wrote: none when the store already had its key.
func applyRecordKey(p cli.Profile, key string) (made []string, err error) {
	dir := p.Connection.Database
	hasKey, err := pathExists(filepath.Join(dir, recordkey.File))
	if err != nil {
		return nil, err
	}
	hasSeed, err := pathExists(filepath.Join(dir, recordkey.SeedFile))
	if err != nil {
		return nil, err
	}
	switch key {
	case recordkey.Algorithm:
		if hasKey {
			return nil, nil
		}
		for _, existing := range []string{shelfFile(p), filepath.Join(dir, "book", "log.jsonl")} {
			exists, err := pathExists(existing)
			if err != nil {
				return nil, err
			}
			if exists {
				return nil, cli.Hint(cli.ErrInput, "this profile's store already exists and signs its records with Ed25519 ("+existing+"); a store's record key is fixed when it is created: use a new profile directory for an ML-DSA-65 store")
			}
		}
		if _, err = recordkey.Create(dir); err != nil {
			return nil, err
		}
		// Only files this run made are its to remove: a seed an interrupted
		// init left is the key's, and stays.
		if hasSeed {
			return []string{recordkey.File}, nil
		}
		return []string{recordkey.File, recordkey.SeedFile}, nil
	case "ed25519":
		if hasSeed && !hasKey {
			return nil, cli.Hint(cli.ErrInput, "this directory holds an ML-DSA-65 seed ("+filepath.Join(dir, recordkey.SeedFile)+") without "+recordkey.File+": the seed is a private key, keep it; restore "+recordkey.File+" from a backup, or use a new profile directory for an Ed25519 store")
		}
		if hasKey {
			return nil, cli.Hint(cli.ErrInput, "this profile's store signs its records with ML-DSA-65 ("+filepath.Join(dir, recordkey.File)+"); a store's record key is fixed when it is created: use a new profile directory for an Ed25519 store")
		}
		return nil, nil
	}
	return nil, cli.InputError("--record-key must be ml-dsa-65 or ed25519")
}

// pathExists reports whether path exists.
func pathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	}
	return false, err
}

// Open opens the profile's book over the artifact store the core opened.
func (BookBackend) Open(ctx context.Context, p cli.Profile, artifacts cli.ArtifactStore) (cli.OwnedLog, error) {
	opened, err := openBookWith(ctx, p, false, artifacts)
	if err != nil {
		return nil, err
	}
	return &bookLog{opened: opened, profile: p}, nil
}

// OwnsLogID reports whether logID is one of the profile's logs besides its
// log_id: a window log "<log_id>/<label>" of its windowed store
// (capsule-cli's LogIDOwner, which the core asks only for ids of that form).
// Any read error is false, which keeps the core's refusal.
func (BookBackend) OwnsLogID(p cli.Profile, logID string) bool {
	if ownsCaseLogID(p, logID) {
		// A book of the profile's case shelf (evidencebook#1209), signed
		// under the profile's own keys.
		exists, err := hasCaseShelf(p)
		return err == nil && exists
	}
	label, ok := strings.CutPrefix(logID, p.LogID+"/")
	if !ok {
		return false
	}
	policy, err := evidencebook.ReadShelfWindow(context.Background(), shelfFile(p))
	if err != nil || policy == nil || policy.Base != p.LogID {
		return false
	}
	w, err := policy.Period.ParseWindow(label)
	// Not a window that ends by the store's start (the first window of a
	// converted store begins after its period's start, evidencebook#808);
	// no upper bound, since a clock a little behind the newest window must
	// not refuse its checkpoints, and the core still checks the signature
	// and the trusted key.
	return err == nil && w.End.After(policy.Since)
}

// List is `cll list` on a book profile.
func (BookBackend) List(ctx context.Context, p cli.Profile, after, through uint64, limit int, all bool) (any, uint64, error) {
	return listBookFiles(ctx, p, after, through, limit, all)
}

// WitnessStore keeps a book's checkpoint deliveries in book/witness.json,
// or on a windowed store the current window's in book/witness/<label>.json.
func (BookBackend) WitnessStore(p cli.Profile) cll.WitnessStateStore {
	if onCaseShelf(p) {
		return caseWitnessStore(p)
	}
	windowed, err := isWindowedStore(p)
	if err == nil && !windowed {
		return newBookWitnessStore(p)
	}
	if err == nil {
		var store bookWitnessStore
		if store, err = currentWitnessStore(p); err == nil {
			return store
		}
	}
	// Never the JSONL store's file for a store that may be windowed: every
	// call reports why the window's could not be read.
	return failingWitnessStore{err: err}
}

// bookLog is one open book, as the core's commands use it.
type bookLog struct {
	opened  openedBook
	profile cli.Profile
	// placer places the records Publish appends at a stated time; nil commits
	// them at the book's clock. Only `book case publish --backfilled` sets it.
	placer placer
}

func (b *bookLog) Publish(ctx context.Context, r cli.Request, key ed25519.PrivateKey) (cli.Publication, error) {
	return publishOwn(ctx, b.opened.book, b.opened.originals, b.profile, r, key, b.placer)
}

func (b *bookLog) Append(ctx context.Context, record artifact.Record) (uint64, string, error) {
	// The core put the capsule in the artifact store before this. Putting it
	// again through the book's durable store (a byte-identical retry, which
	// the store admits) syncs it, so the wrapper never outlives the capsule
	// it names.
	if err := b.opened.originals.Put(ctx, record); err != nil {
		return 0, "", err
	}
	return appendWrapped(ctx, b.opened.book, record)
}

func (b *bookLog) Checkpoint(ctx context.Context, service string) (map[string]any, error) {
	return checkpointBook(ctx, b.profile, b.opened.book, service)
}

func (b *bookLog) Bundle(ctx context.Context, req cli.LogBundleRequest) ([]byte, error) {
	conduct, err := conductPacks(b.profile)
	if err != nil {
		return nil, err
	}
	bundle, err := bookBundle(ctx, b.opened.book, b.opened.originals, req.Root, req.ClosureDepth, req.Payloads, req.Suppress, req.Withhold, req.Disclose, req.AttachOriginals, req.ProducerKey, conduct)
	return bundle.JSON, err
}

// WithholdsPayloads says Bundle honors LogBundleRequest.Withhold, which
// `disclose --withhold-payload` fills (cli.LogWithholder).
func (b *bookLog) WithholdsPayloads() bool { return true }

func (b *bookLog) Release() error { return b.opened.release() }

// bookOf is the evidence book behind a target the core opened on a book
// profile in this plugin.
func bookOf(t *cli.Target) *bookLog {
	if b, ok := t.Owned.(*bookLog); ok {
		return b
	}
	return nil
}
