package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// A store per seller (actionstate#3567): a turned-on profile keeps one store
// for each seller under its own keys, beside the profile's own store, which
// keeps the deals it already had. The profile's store is opened first and held
// while a seller's is used, so its writer lock is the one lock of the whole
// profile.
const (
	sellersDir      = "sellers"
	sellersRootFile = "sellers.root"
	// sellerStoreMade, in a seller's store directory, says its database was
	// made.
	sellerStoreMade = "store-made"
	// sellerKeysFile, in a seller's store directory, is the keys that seller
	// has signed offers with, one in hex to a line.
	sellerKeysFile = "seller-keys"
)

// sellersOn is whether the profile keeps a store per seller.
func (s *dealSession) sellersOn() (bool, error) {
	_, err := os.Lstat(filepath.Join(s.root().storeDir(), sellersRootFile))
	if errors.Is(err, fs.ErrNotExist) {
		// Sellers' stores without the secret their keys come from are a loss
		// to restore, never a profile that keeps one store again.
		if _, serr := os.Lstat(filepath.Join(s.root().storeDir(), sellersDir)); serr == nil {
			return false, cli.InputError(sellersRootFile + " is missing from " + s.root().storeDir() + " while the sellers' stores are there: restore it from a backup")
		}
		return false, nil
	}
	return err == nil, err
}

// root is the session of the profile's own store.
func (s *dealSession) root() *dealSession {
	if s.home != nil {
		return s.home
	}
	return s
}

func (s *dealSession) sellerSecret() ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(s.root().storeDir(), sellersRootFile))
	if err != nil {
		return nil, err
	}
	secret, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(secret) != evidencebook.CounterpartyRootSize {
		return nil, cli.InputError(sellersRootFile + " does not hold the secret the sellers' keys are made from: restore it from a backup")
	}
	return secret, nil
}

func (s *dealSession) sellerSet() (*evidencebook.CounterpartySet, []byte, error) {
	secret, err := s.sellerSecret()
	if err != nil {
		return nil, nil, err
	}
	set, err := evidencebook.OpenCounterpartySet(filepath.Join(s.root().storeDir(), sellersDir), secret)
	return set, secret, err
}

// turnSellersOn makes the secret every seller's keys come from, once.
func (s *dealSession) turnSellersOn() error {
	if on, err := s.sellersOn(); err != nil || on {
		return err
	}
	if s.shelf != nil && s.shelf.WindowPolicy() != nil {
		return cli.InputError(windowedWithSellers)
	}
	secret := make([]byte, evidencebook.CounterpartyRootSize)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	return writeSeed(filepath.Join(s.root().storeDir(), sellersRootFile), ed25519.NewKeyFromSeed(secret))
}

// sellerProfile is the profile of c's store: the profile's settings over that
// store's database, keys and log.
func (s *dealSession) sellerProfile(c evidencebook.Counterparty, secret []byte) (cli.Profile, string, error) {
	keys, err := evidencebook.DeriveCounterpartyKeys(secret, c.Index)
	if err != nil {
		return cli.Profile{}, "", err
	}
	signer, err := evidencebook.NewEd25519Signer(keys.Checkpoint)
	if err != nil {
		return cli.Profile{}, "", err
	}
	p := s.root().p
	// The root session swapped a check plugin's pin for its inner checker;
	// this store's session adopts the pin itself, so it is given as written.
	if contract := s.root().contract; contract != nil {
		p.RulesChecker = contract.pin
	}
	p.Connection.Database = c.ShelfPath()
	// A check's records name their operator: never the profile's.
	p.Operator = keys.Operator
	p.Signing = cli.Secret{Value: hex.EncodeToString(keys.Record.Seed())}
	p.TrustedKeys = []string{hex.EncodeToString(keys.Record.Public().(ed25519.PublicKey))}
	p.Checkpoint.Signing = cli.Secret{Value: hex.EncodeToString(keys.Checkpoint.Seed())}
	p.Checkpoint.TrustedKeys = []string{evidencebook.KeyID(signer)}
	p.LogID = "deal-cadence/" + keys.LogID
	// A profile that signs records with ML-DSA does so in every store, each
	// under its own seed.
	if len(p.TrustedCOSEKeys) > 0 {
		// A key already made is only read: a read session writes nothing.
		var cose string
		var doc recordkey.Doc
		raw, err := os.ReadFile(filepath.Join(c.Dir, recordkey.File))
		switch {
		case err == nil:
			if err := json.Unmarshal(raw, &doc); err != nil || doc.COSEKey == "" {
				return cli.Profile{}, "", cli.InputError(recordKeyUnreadableLine(c.Label, filepath.Join(c.Dir, recordkey.File)))
			}
			cose = doc.COSEKey
		case !errors.Is(err, fs.ErrNotExist):
			return cli.Profile{}, "", err
		case s.root().shared:
			return cli.Profile{}, "", cli.InputError(fmt.Sprintf("The record key file for %q is missing on this computer (%s). Nothing is lost: it is made again the next time your agent records something for this seller. Until then, this seller's records can't be read.", c.Label, filepath.Join(c.Dir, recordkey.File)))
		default:
			seed := filepath.Join(c.Dir, recordkey.SeedFile)
			if _, err := os.Lstat(seed); errors.Is(err, fs.ErrNotExist) {
				if err := os.WriteFile(seed, []byte(hex.EncodeToString(keys.RecordMLDSASeed[:])+"\n"), 0o600); err != nil {
					return cli.Profile{}, "", err
				}
			} else if err != nil {
				return cli.Profile{}, "", err
			}
			if cose, _, err = createRecordKey(c.Dir); err != nil {
				return cli.Profile{}, "", err
			}
		}
		p.TrustedCOSEKeys = []string{cose}
	}
	return p, keys.Operator, nil
}

// sellerStore is the open store of c, a session of the profile's store. It is
// opened once and closed with the profile's.
func (s *dealSession) sellerStore(ctx context.Context, c evidencebook.Counterparty, secret []byte) (*dealSession, error) {
	root := s.root()
	id := hex.EncodeToString(c.Index)
	if st := root.sellers[id]; st != nil {
		return st, nil
	}
	p, operator, err := s.sellerProfile(c, secret)
	if err != nil {
		return nil, err
	}
	var st *dealSession
	if root.shared {
		st, err = openDealStoreRead(ctx, p)
		if st != nil {
			st.operatorName = operator
		}
	} else {
		made := filepath.Join(c.Dir, sellerStoreMade)
		// A lost list stops here, before anything is added to what is left.
		if _, err := s.madeSellers(); err != nil {
			return nil, err
		}
		if _, err = os.Stat(p.Connection.Database); errors.Is(err, fs.ErrNotExist) {
			// A store that was made and is gone is never made again, empty:
			// what it held would read as nothing spent.
			known, kerr := s.madeSellers()
			if kerr != nil {
				return nil, kerr
			}
			if _, err := os.Lstat(made); err == nil || known[id] != "" {
				return nil, cli.InputError(sellerGoneLine(c.Label, p.Connection.Database, false))
			}
			if err = initSellerStore(ctx, p); err != nil {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		}
		// The list first: a store that is marked made is always on it.
		if err = root.rememberSeller(id, c.Label); err != nil {
			return nil, err
		}
		if err = os.WriteFile(made, nil, 0o600); err != nil {
			return nil, err
		}
		if st, err = openDealSessionAs(ctx, p, operator); err == nil {
			if err = st.migrateSellerStore(ctx); err != nil {
				err = errors.Join(err, st.close())
			}
		}
	}
	if err != nil {
		return nil, err
	}
	st.home, st.label = root, c.Label
	if root.sellers == nil {
		root.sellers = map[string]*dealSession{}
	}
	root.sellers[id] = st
	return st, nil
}

// initSellerStore makes a seller's database, as `deal init` makes the
// profile's.
func initSellerStore(ctx context.Context, p cli.Profile) (err error) {
	unlock, err := lockDealStore(p.Connection.Database)
	if err != nil {
		return err
	}
	lock := &dealStoreLock{held: true}
	defer func() {
		lock.held = false
		err = errors.Join(err, unlock())
	}()
	t, err := openOwnedTarget(ctx, p, cli.UseInitialization, lock)
	if err != nil {
		return err
	}
	if err = errors.Join(t.MarkOwned(ctx, Name, lock), t.Close()); err != nil {
		return err
	}
	return os.Chmod(p.Connection.Database, 0o600)
}

// migrateSellerStore puts a new seller's store in the layout x-deal-v1 deals
// need, as `deal init` does the profile's.
func (s *dealSession) migrateSellerStore(ctx context.Context) error {
	if v, err := dealVersionSetting(s.p); err != nil || v != dealVersionV1 {
		return err
	}
	cad, _, err := s.cadenceOf(ctx)
	if err != nil {
		return err
	}
	if ok, err := cad.Migrated(ctx); err != nil || ok {
		return err
	}
	return cad.Migrate(ctx, cli.Clock())
}

// profileStores is every store of the profile: the profile's own first. A
// read over all the person's deals (the rules checker's history, the
// counterparty memory, their own book with a shop) goes through it. unread
// names the sellers whose store cannot be opened.
func (s *dealSession) readableStores(ctx context.Context) (stores []*dealSession, unread []string, err error) {
	on, err := s.sellersOn()
	if err != nil || !on {
		return []*dealSession{s}, nil, err
	}
	set, secret, err := s.sellerSet()
	if err != nil {
		return nil, nil, err
	}
	list, listErr := set.List()
	if listErr != nil {
		unread = append(unread, listErr.Error())
	}
	gone, err := s.goneSellers(list)
	if err != nil {
		return nil, nil, err
	}
	for _, label := range gone {
		unread = append(unread, sellerGoneLine(label, filepath.Join(s.root().storeDir(), sellersDir), false))
	}
	stores = []*dealSession{s.root()}
	for _, c := range list {
		st, err := s.sellerStore(ctx, c, secret)
		if err != nil {
			unread = append(unread, fmt.Sprintf("%q: %v", c.Label, err))
			continue
		}
		stores = append(stores, st)
	}
	return stores, unread, nil
}

// profileStores is readableStores for a read that needs all of them: what one
// store holds is unknown when it cannot be read, never nothing.
func (s *dealSession) profileStores(ctx context.Context) ([]*dealSession, error) {
	stores, unread, err := s.readableStores(ctx)
	if err == nil && len(unread) > 0 {
		err = unreadSellers(unread)
	}
	return stores, err
}

// recordKeyUnreadableLine says a seller's record key file cannot be read.
func recordKeyUnreadableLine(label, path string) string {
	return fmt.Sprintf("The record key file for %q can't be read on this computer (%s). Until this is fixed, your agent can't make any payments. Rename only that file and leave everything else in the folder: a new one is made the next time your agent records something for this seller.", label, path)
}

// sellerGoneLine says a seller's records are gone. pay is that a payment is
// asked for.
func sellerGoneLine(label, path string, pay bool) string {
	line := fmt.Sprintf("The records of %q are missing on this computer (%s). If you moved that folder, put the same one back; an older copy could hide a payment.", label, path)
	if pay {
		line += " Until then your agent can't make any payments, because it can't tell whether one was already made. You can still pay yourself, but this check won't cover it."
	}
	return line
}

// sellersPresent stops a payment while a seller's records are gone from this
// computer, or their record key file cannot be read.
func (s *dealSession) sellersPresent() error {
	on, err := s.sellersOn()
	if err != nil || !on {
		return err
	}
	set, _, err := s.sellerSet()
	if err != nil {
		return err
	}
	// A store whose name cannot be read is one of those the list lacks.
	list, _ := set.List()
	gone, err := s.goneSellers(list)
	if err != nil {
		return err
	}
	made, err := s.madeSellers()
	if err != nil {
		return err
	}
	var lines []string
	for _, label := range gone {
		lines = append(lines, sellerGoneLine(label, filepath.Join(s.root().storeDir(), sellersDir), true))
	}
	for _, c := range list {
		if _, err := os.Stat(c.ShelfPath()); !errors.Is(err, fs.ErrNotExist) {
			if path := filepath.Join(c.Dir, recordkey.File); len(s.root().p.TrustedCOSEKeys) > 0 && !recordKeyReadable(path) {
				lines = append(lines, recordKeyUnreadableLine(c.Label, path))
			}
			continue
		}
		_, merr := os.Lstat(filepath.Join(c.Dir, sellerStoreMade))
		if merr == nil || made[hex.EncodeToString(c.Index)] != "" {
			lines = append(lines, sellerGoneLine(c.Label, c.ShelfPath(), true))
		}
	}
	if len(lines) > 0 {
		return cli.InputError(strings.Join(lines, " "))
	}
	return nil
}

// recordKeyReadable is whether the record key file holds a key, or is not
// there: a missing one is made again.
func recordKeyReadable(path string) bool {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	var doc recordkey.Doc
	return err == nil && json.Unmarshal(raw, &doc) == nil && doc.COSEKey != ""
}

// asForPayment is err, said as a check says it for a settle or an answer on a
// deal whose store cannot be reached.
func (s *dealSession) asForPayment(c *cobra.Command, err error) error {
	kind, _ := c.Flags().GetString("kind")
	if c.Name() != "settle" && !(c.Name() == "note" && kind == "approval") {
		return err
	}
	if gone := s.sellersPresent(); gone != nil {
		return gone
	}
	return err
}

// unreadSellers is the refusal that names the sellers whose records cannot be
// read.
func unreadSellers(unread []string) error {
	return cli.InputError("not every seller's records can be read, so this cannot be answered: " + strings.Join(unread, "; "))
}

// tickStores ticks the profile's store and every seller's, each on its own
// cadence log. The answer is the profile's store's, with each seller's under
// "sellers"; a store that fails is reported there and stops no other. Its
// "due" is the earliest of them all, and "state" is "ticked" when any ticked.
func (s *dealSession) tickStores(ctx context.Context, tick func(*dealSession) (map[string]any, error)) (map[string]any, error) {
	out, err := tick(s)
	if err != nil {
		return nil, err
	}
	stores, unread, err := s.readableStores(ctx)
	if err != nil || len(stores) == 1 && len(unread) == 0 {
		return out, err
	}
	sellers := []map[string]any{}
	for _, st := range stores[1:] {
		one, err := tick(st)
		if err != nil {
			unread = append(unread, fmt.Sprintf("%q: %v", st.label, err))
			continue
		}
		one["seller"] = st.label
		sellers = append(sellers, one)
		if due, ok := one["due"].(string); ok {
			if have, ok := out["due"].(string); !ok || due < have {
				out["due"] = due
			}
		}
		if one["state"] == "ticked" {
			out["state"] = "ticked"
		}
	}
	out["sellers"] = sellers
	if len(unread) > 0 {
		out["sellers_not_ticked"] = unread
	}
	return out, nil
}

// holdsDeal is whether the store has a deal of this id.
func (s *dealSession) holdsDeal(ctx context.Context, dealID string) (bool, error) {
	ids, err := s.index.dealIDs(ctx)
	if err != nil || slices.Contains(ids, dealID) {
		return err == nil, err
	}
	if v1, err := s.v1DealIDs(ctx); err != nil || slices.Contains(v1, dealID) {
		return err == nil, err
	}
	return false, nil
}

// storeOfDeal is the store that holds the deal, or s when none does, so the
// command answers for an unknown deal as it always has.
func (s *dealSession) storeOfDeal(ctx context.Context, dealID string) (*dealSession, error) {
	return s.storeWhere(ctx, func(st *dealSession) (bool, error) { return st.holdsDeal(ctx, dealID) })
}

// storeFor is storeOfDeal ready for a x-deal-v1 record to be kept in it.
func (s *dealSession) storeFor(ctx context.Context, dealID string) (*dealSession, error) {
	st, err := s.storeOfDeal(ctx, dealID)
	if err != nil || st == s {
		return st, err
	}
	if _, err := st.requireMigrated(ctx); err != nil {
		return nil, err
	}
	return st, st.ensureV1Tables(ctx)
}

// storeOfOffer is storeOfDeal for an offer's digest.
func (s *dealSession) storeOfOffer(ctx context.Context, digest string) (*dealSession, error) {
	return s.storeWhere(ctx, func(st *dealSession) (bool, error) {
		if err := st.ensureV1Tables(ctx); err != nil {
			return false, err
		}
		held, err := st.offerByDigest(ctx, digest)
		return held != nil, err
	})
}

func (s *dealSession) storeWhere(ctx context.Context, holds func(*dealSession) (bool, error)) (*dealSession, error) {
	stores, unread, err := s.readableStores(ctx)
	if err != nil {
		return nil, err
	}
	for _, st := range stores {
		ok, err := holds(st)
		if err != nil {
			return nil, err
		}
		if ok {
			return st, nil
		}
	}
	if len(unread) > 0 {
		return nil, cli.InputError("not every seller's records can be read: " + strings.Join(unread, "; "))
	}
	return s, nil
}

// addSeller makes a new seller's store and opens it.
func (s *dealSession) addSeller(ctx context.Context, name string) (*dealSession, error) {
	set, secret, err := s.sellerSet()
	if err != nil {
		return nil, err
	}
	c, err := set.Add(ctx, name)
	if err != nil {
		return nil, err
	}
	return s.sellerStore(ctx, c, secret)
}

// namedSeller is the store of the seller of that name, or nil when the
// profile has none.
func (s *dealSession) namedSeller(ctx context.Context, name string) (*dealSession, error) {
	set, secret, err := s.sellerSet()
	if err != nil {
		return nil, err
	}
	c, err := set.Find(name)
	if errors.Is(err, fs.ErrNotExist) {
		list, lerr := set.List()
		if lerr != nil {
			return nil, lerr
		}
		gone, gerr := s.goneSellers(list)
		if gerr != nil {
			return nil, gerr
		}
		if slices.Contains(gone, name) {
			return nil, cli.InputError(sellerGoneLine(name, filepath.Join(s.root().storeDir(), sellersDir), true))
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.sellerStore(ctx, c, secret)
}

// recordKeyHex is the key the store's records are signed with, the one to
// give to its seller.
func (s *dealSession) recordKeyHex() string {
	if s.identity != nil {
		return hex.EncodeToString(s.identity.PublicKey())
	}
	return hex.EncodeToString(s.key.Public().(ed25519.PublicKey))
}

// sellersMadeFile lists, beside the sellers' directory, every seller store
// that was made: a JSON object of index to name (a name may hold any text). A
// store it names and the set does not list is lost, never one with nothing in
// it.
const sellersMadeFile = "sellers.made"

// sellersUnreadable stops a payment where the list of sellers cannot be relied
// on.
func (s *dealSession) sellersUnreadable() error {
	return cli.InputError(fmt.Sprintf("The list of your sellers (%s) can't be read on this computer. Don't replace it with an older copy: that could hide a payment. Until it can be read, your agent can't make payments.", filepath.Join(s.root().storeDir(), sellersMadeFile)))
}

func (s *dealSession) madeSellers() (map[string]string, error) {
	made := map[string]string{}
	path := filepath.Join(s.root().storeDir(), sellersMadeFile)
	unreadable := s.sellersUnreadable()
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		lost, err := s.sellersListLost()
		if err != nil {
			return nil, err
		}
		if lost {
			return nil, unreadable
		}
		return made, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &made); err != nil {
		return nil, unreadable
	}
	return made, nil
}

// sellersListLost is whether a profile with no list of its sellers once had
// one: a seller has a kept key, a seller's store is marked as made, or a
// seller was added and no store is left.
func (s *dealSession) sellersListLost() (bool, error) {
	if keyed, err := s.keyedSellers(); err != nil || len(keyed) > 0 {
		return err == nil, err
	}
	dir := filepath.Join(s.root().storeDir(), sellersDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	added, stores := false, false
	for _, e := range entries {
		if !e.IsDir() {
			added = true // the set's lock, made by the first seller added
			continue
		}
		stores = true
		if _, err := os.Lstat(filepath.Join(dir, e.Name(), sellerStoreMade)); err == nil {
			return true, nil
		}
	}
	return added && !stores, nil
}

func (s *dealSession) rememberSeller(id, label string) error {
	made, err := s.madeSellers()
	if err != nil || made[id] == label {
		return err
	}
	made[id] = label
	raw, err := json.Marshal(made)
	if err != nil {
		return err
	}
	return putSetting(filepath.Join(s.root().storeDir(), sellersMadeFile), raw)
}

// goneSellers are the names of the stores that were made and that list lacks.
func (s *dealSession) goneSellers(list []evidencebook.Counterparty) ([]string, error) {
	made, err := s.madeSellers()
	if err != nil {
		return nil, err
	}
	keyed, err := s.keyedSellers()
	if err != nil {
		return nil, err
	}
	// A seller with a kept key that neither list names was taken out of the
	// list of sellers: it is not read as never made.
	for _, id := range keyed {
		if _, ok := made[id]; !ok && !slices.ContainsFunc(list, func(c evidencebook.Counterparty) bool { return filepath.Base(c.Dir) == id }) {
			return nil, s.sellersUnreadable()
		}
	}
	for _, c := range list {
		delete(made, hex.EncodeToString(c.Index))
	}
	return slices.Sorted(maps.Values(made)), nil
}

// profileDir is where the profile's own settings are: beside its store, also
// for a seller's store under it.
func profileDir(p cli.Profile) (string, error) {
	dir, err := shDir(p)
	if err != nil {
		return "", err
	}
	if _, serr := os.Lstat(filepath.Join(dir, sellerStoreMade)); serr == nil && filepath.Base(filepath.Dir(dir)) == sellersDir {
		dir = filepath.Dir(filepath.Dir(dir))
	}
	return dir, nil
}

// keptWithNamed refuses a --with that names another seller than the one whose
// store holds the deal. A deal in the profile's own store has no seller.
func (s *dealSession) keptWithNamed(c *cobra.Command, dealID string) error {
	name, _ := c.Flags().GetString("with")
	if name == "" || s.label == "" || s.label == name {
		return nil
	}
	return cli.InputError(fmt.Sprintf("deal %s is kept with %s, not with %s, so this file was not received", dealID, s.label, name))
}

// historyStore is the one store a History of ids is written from. Each seller
// has their own keys and log, so a History is signed by one of them: deals of
// two sellers in one file would tie them together (actionstate#3567).
func (s *dealSession) historyStore(ctx context.Context, ids []string) (*dealSession, error) {
	if on, err := s.sellersOn(); err != nil || !on {
		return s, err
	}
	var one *dealSession
	for _, id := range ids {
		st, err := s.storeOfDeal(ctx, id)
		if err != nil {
			return nil, err
		}
		if one != nil && st.label != one.label {
			return nil, cli.InputError("these deals are with different sellers, and one History would show its reader that you are the same buyer with each of them: write a separate History for each seller's deals")
		}
		one = st
	}
	if one == nil || one == s {
		return s, nil
	}
	return one, one.ensureV1Tables(ctx)
}

// What standard-history and window say on a profile with seller stores.
const (
	standardHistoryWithSellers = "a Standard History is not made yet on a profile that keeps a store for each seller. To show your record with one seller, pick their deals with `deal history --deal ID --to WHO --out FILE`."
	windowedWithSellers        = "a profile whose store has windows cannot keep a store for each seller yet"
	windowWithSellers          = "windows are not made yet on a profile that keeps a store for each seller. To show your record with one seller, pick their deals with `deal history --deal ID --to WHO --out FILE`."
)

// refusedWithSellers makes each command under cmd refuse on a profile that
// keeps a store for each seller: what it writes would cover one store and read
// as all of them, or tie the sellers together.
func refusedWithSellers(cmd *cobra.Command, why string) *cobra.Command {
	for _, sub := range cmd.Commands() {
		refusedWithSellers(sub, why)
	}
	run := cmd.RunE
	if run == nil {
		return cmd
	}
	cmd.RunE = func(c *cobra.Command, args []string) error {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		on, err := (&dealSession{p: p}).sellersOn()
		if err != nil {
			return err
		}
		if on {
			return cli.InputError(why)
		}
		return run(c, args)
	}
	return cmd
}

// sellerName reads --with: required on a turned-on profile, refused on any
// other.
func (s *dealSession) sellerName(c *cobra.Command) (string, bool, error) {
	on, err := s.sellersOn()
	if err != nil {
		return "", false, err
	}
	name, _ := c.Flags().GetString("with")
	switch {
	case on && name == "":
		return "", true, cli.InputError("this profile keeps a store for each seller: ask the person who the seller is and give --with NAME")
	case !on && name != "":
		return "", false, cli.InputError("--with is for a profile that keeps a store for each seller: only the person turns that on, with `deal seller on`")
	}
	return name, on, nil
}

func (s *dealSession) sellerKeys() ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(s.p.Connection.Database), sellerKeysFile))
	if errors.Is(err, fs.ErrNotExist) {
		// A seller whose key was kept and whose list is gone would accept any
		// key: a loss to restore.
		keyed, err := s.keyedSellers()
		if err != nil {
			return nil, err
		}
		if slices.Contains(keyed, filepath.Base(s.storeDir())) {
			return nil, cli.InputError(fmt.Sprintf("the keys of %q are missing: restore %s from a backup", s.label, filepath.Join(s.storeDir(), sellerKeysFile)))
		}
		return nil, nil
	}
	keys := strings.Fields(string(raw))
	if err == nil && len(keys) == 0 {
		return nil, cli.InputError(fmt.Sprintf("the keys of %q are missing: restore %s from a backup", s.label, filepath.Join(s.storeDir(), sellerKeysFile)))
	}
	return keys, err
}

// sellersKeyedFile lists, in the profile's own directory, the seller stores
// that have a key list.
const sellersKeyedFile = "sellers.keyed"

func (s *dealSession) keyedSellers() ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(s.root().storeDir(), sellersKeyedFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return strings.Fields(string(raw)), err
}

func (s *dealSession) rememberKeyed() error {
	keyed, err := s.keyedSellers()
	id := filepath.Base(s.storeDir())
	if err != nil || slices.Contains(keyed, id) {
		return err
	}
	return putSetting(filepath.Join(s.root().storeDir(), sellersKeyedFile), []byte(strings.Join(append(keyed, id), "\n")+"\n"))
}

// offerStore is the store an offer received from the seller called name, and
// signed with key, goes to. A known name with another key, a known key under
// another name, and a deal id another store holds are refused: the person says
// which it is. keep records the key, once the offer is kept.
func (s *dealSession) offerStore(ctx context.Context, name, key, dealID string, newKey bool) (_ *dealSession, keep func() error, err error) {
	stores, err := s.profileStores(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, st := range stores {
		if st.label == name {
			continue
		}
		held, err := st.holdsDeal(ctx, dealID)
		if err != nil {
			return nil, nil, err
		}
		if held {
			return nil, nil, cli.InputError("this profile already holds deal " + dealID + ": an offer for a deal id it holds is refused")
		}
	}
	return s.sellerOfKey(ctx, name, key, newKey)
}

// sellerOfKey is the store of the seller called name who signs with key, made
// when the name is new, and the function that records the key as theirs. No
// key of ours is in a refusal.
func (s *dealSession) sellerOfKey(ctx context.Context, name, key string, newKey bool) (_ *dealSession, keep func() error, err error) {
	stores, err := s.profileStores(ctx)
	if err != nil {
		return nil, nil, err
	}
	var named *dealSession
	for _, st := range stores[1:] {
		if st.label == name {
			named = st
			continue
		}
		keys, err := st.sellerKeys()
		if err != nil {
			return nil, nil, err
		}
		if slices.Contains(keys, key) {
			return nil, nil, cli.InputError(fmt.Sprintf("this offer is signed by the key of %q, not of a seller called %q: ask the person, and receive it with --with %q if it is that seller", st.label, name, st.label))
		}
	}
	if named == nil {
		if named, err = s.addSeller(ctx, name); err != nil {
			return nil, nil, err
		}
	}
	keys, err := named.sellerKeys()
	if err != nil {
		return nil, nil, err
	}
	if slices.Contains(keys, key) {
		return named, func() error { return nil }, nil
	}
	if len(keys) > 0 && !newKey {
		return nil, nil, cli.InputError(fmt.Sprintf("you named %s, but this offer is signed with another key than the one kept for that seller: ask the person. A new seller: receive it with another --with name. The same seller with a new key: receive it again with --new-key", name))
	}
	return named, func() error { return named.writeSellerKeys(append(keys, key)) }, nil
}

// shellName is name as one argument of a command a person may run.
func shellName(name string) string {
	if strings.ContainsAny(name, " \t'\"$`\\&|;<>()*?[]{}!#~") {
		return "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
	}
	return name
}

// writeSellerKeys replaces the seller's key file whole, so an interrupted
// write loses no key.
func (s *dealSession) writeSellerKeys(keys []string) error {
	path := filepath.Join(filepath.Dir(s.p.Connection.Database), sellerKeysFile)
	if err := os.WriteFile(path+".new", []byte(strings.Join(keys, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(path+".new", path); err != nil {
		return err
	}
	return s.rememberKeyed()
}

func dealSellerCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "seller", Short: "A store for each seller: sellers who compare their records then find no key in common"}
	open := func(c *cobra.Command, fn func(context.Context, *dealSession) error) error {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		s, err := openDealSession(c.Context(), p)
		if err != nil {
			return err
		}
		return errors.Join(fn(c.Context(), s), s.close())
	}
	cmd.AddCommand(&cobra.Command{Use: "on", Short: "Keep a store for each new seller from now on. The person's step, never the agent's; the deals already there stay where they are", Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return open(c, func(_ context.Context, s *dealSession) error {
				if err := s.turnSellersOn(); err != nil {
					return err
				}
				return cli.Output(c, map[string]any{"store_per_seller": true})
			})
		}})
	cmd.AddCommand(&cobra.Command{Use: "add NAME", Short: "Make a seller's store and print the key to give to that seller only", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return open(c, func(ctx context.Context, s *dealSession) error {
				if on, err := s.sellersOn(); err != nil {
					return err
				} else if !on {
					return cli.InputError("this profile keeps one store: only the person turns that on, with `deal seller on`")
				}
				// A seller already here keeps their key: it is printed
				// again and nothing is made.
				st, err := s.namedSeller(ctx, args[0])
				if err == nil && st == nil {
					st, err = s.addSeller(ctx, args[0])
				}
				if err != nil {
					return err
				}
				return cli.Output(c, map[string]any{"seller": args[0], "public_key": st.recordKeyHex()})
			})
		}})
	return cmd
}
