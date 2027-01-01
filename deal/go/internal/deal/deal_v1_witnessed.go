package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The witness time of an x-deal-v1 copy's own book, beside the copy and never
// in it (Sherlock2, 2026-11-25: no witness evidence in any copy, since a
// stamp proof shows the holder's shelf checkpoint and log position, which #46
// hides). `verify --bundle F --stamp-proof P --witness-directory W` reads the
// proof `deal checkpoint proof` writes for that copy and reports, in its
// x-deal-v1 entry, `witnessed: {status, witness, at}`:
//   - verified: a receipt verifies, under W, over the shelf checkpoint the
//     stamp proof binds this copy's checkpoint into; witness is that row's
//     name in W (the reader's own label, not something the copy proves) and
//     at the receipt's own registration time, the earliest when several;
//   - failed: the proof is not of this copy's own signed checkpoint or does
//     not verify, or a receipt fails and none verifies;
//   - withheld: no directory, no receipt held, or no receipt that could be
//     checked under the directory.
// Each also names the W row of the witness it reports on, when W lists one
// (deal_witnessed_row.go): witness, the row's name, and independent_of, its
// list as W states it ([] when the row has none); on failed the row of the
// first receipt that does not verify, on withheld the first receipt's whose
// witness W lists (evidencebook#1073).
// It is never a claim: a witness result leaves the copy's verdict as it was.

// stampProofFlag is verify's flag for the proof file.
const stampProofFlag = "stamp-proof"

// readStampProof reads a proof file as `deal checkpoint proof` writes it.
func readStampProof(path string) (*entryProof, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, cli.InputError("cannot read --" + stampProofFlag + " " + path)
	}
	var p entryProof
	if err := json.Unmarshal(raw, &p); err != nil || p.StampProof == nil {
		return nil, cli.InputError("--" + stampProofFlag + " " + path + " is not a proof file (deal checkpoint proof --out)")
	}
	return &p, nil
}

// v1Witnessed is the witnessed member for the copy value, given its proof.
func v1Witnessed(value map[string]interface{}, proof *entryProof, dir *witness.Directory, rows witnessRows) witnessedAnswer {
	if dir == nil {
		return witnessWithheld("no witness directory was given (--witness-directory)")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return witnessFailed("the copy could not be read")
	}
	vb, err := evidencebook.VerifyBundle(raw)
	if err != nil {
		return witnessFailed("the copy does not verify")
	}
	return checkpointOfCopy(vb).witnessed(proof, dir, rows)
}

// witnessedAnswer is the witnessed member: a status, why where it is not
// verified, and the members of the row it reports on (deal_witnessed_row.go).
type witnessedAnswer struct {
	At               string   `json:"at,omitempty"`
	AtBounds         string   `json:"at_bounds,omitempty"`
	ForkDetection    string   `json:"fork_detection,omitempty"`
	IndependentOf    []string `json:"independent_of,omitzero"` // [] where the row has none
	OwnWitness       bool     `json:"own_witness,omitempty"`
	OwnWitnessDomain string   `json:"own_witness_domain,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	Status           string   `json:"status"`
	Via              string   `json:"via,omitempty"`
	Witness          *string  `json:"witness,omitempty"` // "" where the row has no name
	WitnessName      string   `json:"witness_name,omitempty"`
}

func witnessWithheld(reason string) witnessedAnswer {
	return witnessedAnswer{Status: "withheld", Reason: reason}
}

func witnessFailed(reason string) witnessedAnswer {
	return witnessedAnswer{Status: "failed", Reason: reason}
}

// ofRow is the answer with the members of the row for tsURL, when dir lists it.
func (a witnessedAnswer) ofRow(rows witnessRows, dir *witness.Directory, tsURL string) witnessedAnswer {
	members, listed := rows.rowMembers(dir, tsURL)
	if !listed {
		return a
	}
	name, _ := members["witness"].(string)
	a.Witness = &name
	a.IndependentOf, _ = members["independent_of"].([]string)
	a.OwnWitness, _ = members["own_witness"].(bool)
	a.OwnWitnessDomain, _ = members["own_witness_domain"].(string)
	a.WitnessName, _ = members["witness_name"].(string)
	return a
}

// witnessedUntimed is why a receipt that verifies is still withheld.
const witnessedUntimed = "a witness receipt verifies but carries no time"

// restsOn names the signed checkpoint a copy or a report rests on; keyID is
// "" when its signature did not verify.
type restsOn struct {
	logID, root, keyID string
	size               uint64
}

func checkpointOfCopy(vb evidencebook.VerifiedBundle) restsOn {
	at := restsOn{logID: vb.LogID, root: vb.Anchor.Root, size: uint64(vb.Anchor.MMRSize)}
	if vb.AnchorAuthenticated {
		at.keyID = vb.AnchorKeyID
	}
	return at
}

// witnessed is the witnessed member for the checkpoint at, given a proof of it
// and the directory its receipts are checked under.
func (at restsOn) witnessed(proof *entryProof, dir *witness.Directory, rows witnessRows) witnessedAnswer {
	v, err := evidencebook.VerifyStampProof(*proof.StampProof)
	if err != nil {
		return witnessFailed("the stamp proof does not verify: " + err.Error())
	}
	if reason := stampProofOf(at, v); reason != "" {
		return witnessFailed(reason)
	}
	if len(proof.WitnessReceipts) == 0 {
		return witnessWithheld("no witness receipt is held for this checkpoint yet")
	}
	var (
		seen          time.Time
		verified, bad bool
		untimed       bool // a receipt that verifies and carries no time
		// The receipts whose rows the member names: the one that verified
		// with the earliest time, else the first that does not verify, else
		// the first of a witness dir lists.
		best, badRow, listed string
		// viaHost and prefixOnly say how the earliest verified receipt covers
		// the checkpoint: through a host's checkpoint, and then perhaps only
		// the log entries up to it (HLW §4.3).
		viaHost, prefixOnly bool
	)
	for _, rc := range proof.WitnessReceipts {
		check, _, when, ok, err := evidencebook.VerifyWitnessReceiptTime(proof.StampProof.ShelfCheckpoint, rc, *dir)
		switch {
		case err != nil:
			return witnessFailed("the stamp proof's shelf checkpoint does not verify")
		case check.State == evidencebook.WitnessVerified && ok:
			if !verified || when.Before(seen) {
				best, seen, verified = rc.TSURL, when, true
				viaHost, prefixOnly = check.ViaHost, check.PrefixOnly
			}
		case check.State == evidencebook.WitnessVerified:
			untimed = true // no time is guessed
		case check.State == evidencebook.WitnessInvalid:
			bad, badRow = true, firstListed(badRow, rc.TSURL, dir)
		}
		listed = firstListed(listed, rc.TSURL, dir)
	}
	switch {
	case verified:
		member := witnessedAnswer{Status: "verified"}.ofRow(rows, dir, best)
		member.At = seen.Format(time.RFC3339)
		if viaHost {
			// Not a receipt over this checkpoint, and no witness checked this
			// holder's log for forks (HLW §4.3, §7).
			member.Via = "host log"
			member.ForkDetection = "none: the host's own check, which is not independent"
			if prefixOnly {
				member.AtBounds = "the log entries up to this checkpoint, not the checkpoint itself"
			}
		}
		return member
	case bad:
		return witnessFailed("a witness receipt does not verify under the witness directory").ofRow(rows, dir, badRow)
	}
	if untimed {
		return witnessWithheld(witnessedUntimed).ofRow(rows, dir, listed)
	}
	return witnessWithheld("no receipt verifies under the witness directory").ofRow(rows, dir, listed)
}

// v1PageWitness is what `deal report --html` gives the page's verify run: the
// stamp proof of this copy whose receipt under the directory has the earliest
// time (#2001; `checkpoint proof` ranks by the agreement's named witnesses
// instead, newest first, #1680) and the witness directory's path. The directory is --witness-directory W when given, else the
// profile's own pinned witness (pinnedWitnessDirectory), so a book the pinned
// witness stamped reads as witnessed without a flag (evidencebook#1622,
// Sherlock2). A profile with no pin has no directory, and with no stamp
// covering the copy's checkpoint yet there is no proof: nil, and the page draws
// no witness time. The returned cleanup removes a directory file written for the
// pin; the caller defers it past the verify run. A failure of the default (the
// pins unreadable, the cadence not openable) is reported on stderr and leaves
// the page without a witness answer; an explicit directory that does not read is
// refused.
func (s *dealSession) v1PageWitness(ctx context.Context, c *cobra.Command, d *v1Deal, bundle []byte) (*entryProof, string, func(), error) {
	noop := func() {}
	dirPath, _ := c.Flags().GetString("witness-directory")
	var dir witness.Directory
	if dirPath != "" {
		raw, err := os.ReadFile(dirPath)
		if err != nil {
			return nil, "", noop, cli.InputError("cannot read --witness-directory " + dirPath)
		}
		if dir, err = witness.ParseDirectory(raw); err != nil {
			return nil, "", noop, cli.InputError("--witness-directory " + dirPath + " is not a witness directory: " + err.Error())
		}
	} else {
		// The pinned witness is an addition to a page that renders without it:
		// when it cannot be read or checked (an unreadable host, a store the
		// cadence cannot open), the page keeps its old answer and the reason
		// goes to stderr. An explicit --witness-directory fails loudly above.
		proof, path, cleanup, err := s.v1PagePinnedWitness(ctx, d, bundle)
		if err != nil {
			fmt.Fprintf(c.ErrOrStderr(), "capsulectl: the page's witness check was skipped: %v\n", err)
			return nil, "", noop, nil
		}
		return proof, path, cleanup, nil
	}
	// The directory was given and reads; what this store holds is another
	// matter, and never stops the page (actionstate#4585).
	proof, path, err := s.v1PageProof(ctx, d, bundle, dir, dirPath)
	if err != nil {
		fmt.Fprintf(c.ErrOrStderr(), "capsulectl: the page's witness check was skipped: %v\n", err)
		return nil, "", noop, nil
	}
	return proof, path, noop, nil
}

// v1PageProof is the stamp proof of the copy the page draws, with dirPath: the
// covering stamp whose receipt under dir has the earliest time
// (pageStampProof, #2001), else the newest stamp holding any receipt,
// else the newest (#1680).
func (s *dealSession) v1PageProof(ctx context.Context, d *v1Deal, bundle []byte, dir witness.Directory, dirPath string) (*entryProof, string, error) {
	cad, err := s.requireMigrated(ctx)
	if err != nil {
		return nil, "", err
	}
	vb, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		return nil, "", err
	}
	best, err := pageStampProof(ctx, cad, d.OwnAgreementID, checkpointOfCopy(vb), dir)
	if err != nil || best == nil {
		return nil, dirPath, err
	}
	return &entryProof{StampProof: &best.proof, WitnessReceipts: best.receipts}, dirPath, nil
}

// stampProofOf says why a verified stamp proof is not of the copy's own
// signed checkpoint, or "" when it is: the copy's anchor is signed, by the
// key that signed the proof's checkpoints (VerifyStampProof holds both to one
// key), for the same log, root and size. A proof is outside input, so a root
// and size alone are not enough: another key's checkpoint over the same
// records would pass (Codex, #935).
func stampProofOf(at restsOn, v evidencebook.VerifiedStampProof) string {
	switch {
	case at.keyID == "":
		return "the copy's checkpoint is not signed, so no stamp proof is of it"
	case v.KeyID != at.keyID:
		return "the stamp proof is signed by another key than the copy's checkpoint"
	case v.BookCheckpoint.LogID != at.logID:
		return "the stamp proof is of another log than the copy's"
	case v.BookCheckpoint.Root != at.root || v.BookCheckpoint.TreeSize != at.size:
		return "the stamp proof is not of this copy's checkpoint"
	}
	return ""
}

// v1PagePinnedWitness is v1PageWitness's default: the proof and a directory
// file of the profile's pins, nil and "" when it pins no witness.
func (s *dealSession) v1PagePinnedWitness(ctx context.Context, d *v1Deal, bundle []byte) (*entryProof, string, func(), error) {
	pins, err := pinnedWitnessPins(s.p)
	if err != nil {
		return nil, "", nil, err
	}
	raw, err := directoryJSONOf(pins)
	if err != nil || raw == nil {
		return nil, "", func() {}, err // no pin: this profile trusts no witness
	}
	dir, err := witness.ParseDirectory(raw)
	if err != nil {
		return nil, "", nil, err
	}
	// The directory holds only the pinned witnesses' endpoints and public
	// keys; the verify run reads it offline.
	tmp, err := os.MkdirTemp("", "capsulectl-deal-witness-")
	if err != nil {
		return nil, "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	dirPath := filepath.Join(tmp, "witnesses.json")
	if err := os.WriteFile(dirPath, raw, 0o600); err != nil {
		cleanup()
		return nil, "", nil, err
	}
	proof, path, err := s.v1PageProof(ctx, d, bundle, dir, dirPath)
	if err != nil {
		cleanup()
		return nil, "", nil, err
	}
	return proof, path, cleanup, nil
}
