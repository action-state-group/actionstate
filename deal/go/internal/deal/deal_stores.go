package deal

import (
	"context"
	"crypto/ed25519"
	"path/filepath"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// What a command takes from the store it works on (actionstate#3567). A
// profile has one store today; a command reads these from here, not from the
// profile, so that a deal's store can be another one.

// operator is the operator name the store's records are sealed under.
func (s *dealSession) operator() string { return s.p.Name }

// storeDir is the directory of the store's database and record key files.
func (s *dealSession) storeDir() string { return filepath.Dir(s.p.Connection.Database) }

// signingKey reads the key that signs the store's records, where it is read
// again after the session opened (s.key is the one it opened with).
func (s *dealSession) signingKey() (ed25519.PrivateKey, error) { return cli.PrivateKey(s.p.Signing) }

// hasCheckpointKey is whether the store has a key to sign its checkpoints.
func (s *dealSession) hasCheckpointKey() bool { return s.p.Checkpoint.Signing != (cli.Secret{}) }

// checkpointKey is the key that signs the store's checkpoints.
func (s *dealSession) checkpointKey() (ed25519.PrivateKey, error) {
	if !s.hasCheckpointKey() {
		return nil, errNoCheckpointKey(s.p)
	}
	return cli.PrivateKey(s.p.Checkpoint.Signing)
}

// profileStores is every store of the profile. A read over all the person's
// deals (the rules checker's history, the counterparty memory, their own book
// with a shop) goes through it and reads each.
func (s *dealSession) profileStores(context.Context) ([]*dealSession, error) {
	return []*dealSession{s}, nil
}

// profileSteps is the steps f selects, from every store of the profile.
func (s *dealSession) profileSteps(ctx context.Context, f stepFilter) ([]indexedStep, error) {
	stores, err := s.profileStores(ctx)
	if err != nil {
		return nil, err
	}
	var out []indexedStep
	for _, st := range stores {
		steps, err := st.index.steps(ctx, f)
		if err != nil {
			return nil, err
		}
		out = append(out, steps...)
	}
	return out, nil
}
