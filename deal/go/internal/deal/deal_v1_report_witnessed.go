// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"errors"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
)

// What v1BookWitnessed says beside verify's own statuses (v1Witnessed).
const (
	witnessedNoneHeld = "none_held" // no receipt is held for the checkpoint
	witnessedUnknown  = "unknown"   // the proofs or the pins could not be read
)

// v1BookWitnessed is whether a witness has signed for the checkpoint at that a
// report rests on, as verify's `witnessed` member says it for a copy, and
// with two more answers: none_held and unknown. It reads the proofs this
// store holds, contacts no one, writes nothing, and never stops a report
// (actionstate#4585). directory is the witness directory the caller names, nil
// for the profile's own pins.
func (s *dealSession) v1BookWitnessed(ctx context.Context, d *v1Deal, at dealprofile.Checkpoint, directory []byte) map[string]any {
	unknown := func(reason string) map[string]any {
		return map[string]any{"status": witnessedUnknown, "reason": reason}
	}
	book, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return unknown("the deal's book could not be read")
	}
	held, err := book.Checkpoints(ctx)
	if err != nil {
		return unknown("the deal's checkpoints could not be read")
	}
	rests := restsOn{logID: at.LogID, root: at.Root, size: at.MMRSize}
	for _, cp := range held {
		if cp.TreeSize == at.MMRSize && cp.Root == at.Root {
			rests.keyID = cp.KeyID
		}
	}
	if directory == nil {
		pins, err := pinnedWitnessPins(s.p)
		if err == nil {
			directory, err = directoryJSONOf(pins)
		}
		if err != nil {
			return unknown("the witness this profile pins could not be read")
		}
	}
	var dir witness.Directory // of no witness, where the profile pins none
	if directory != nil {
		if dir, err = witness.ParseDirectory(directory); err != nil {
			return unknown("the witness directory could not be read")
		}
	}
	cad, err := s.requireMigrated(ctx)
	if err != nil {
		return unknown("the stamps this store holds could not be read")
	}
	best, err := pageStampProof(ctx, cad, d.OwnAgreementID, rests, dir)
	if err != nil {
		return witnessedReadError(err)
	}
	if best == nil || len(best.receipts) == 0 {
		return map[string]any{"status": witnessedNoneHeld}
	}
	return rests.witnessed(&entryProof{StampProof: &best.proof, WitnessReceipts: best.receipts}, &dir, decodeWitnessRows(directory))
}

// witnessedReadError is the answer where no proof could be given.
func witnessedReadError(err error) map[string]any {
	if errors.Is(err, errStampProofFails) {
		return map[string]any{"status": "failed", "reason": errStampProofFails.Error()}
	}
	return map[string]any{"status": witnessedUnknown, "reason": "the stamps this store holds could not be read"}
}

// witnessedSay is the sentence for each answer a reader must not take for a
// witness's word.
var witnessedSay = map[string]string{
	witnessedNoneHeld: "say.report.witnessed_none_held",
	witnessedUnknown:  "say.report.witnessed_unknown",
	"failed":          "say.report.witnessed_failed",
	"withheld":        "say.report.witnessed_withheld",
}

// sayWitnessed puts the answer on a report or settlement view: the member for
// a reader's program and, unless a witness's receipt verifies, a sentence for
// the person. made is whether this command made the checkpoint.
func sayWitnessed(c *cobra.Command, out, witnessed map[string]any, made bool) map[string]any {
	out["witnessed"] = witnessed
	if made {
		out["checkpoint_made"] = true
	}
	status, _ := witnessed["status"].(string)
	if status == "verified" {
		return out
	}
	key := witnessedSay[status]
	if witnessed["reason"] == witnessedUntimed {
		key = "say.report.witnessed_untimed"
	}
	return speakFor(c, out, func(w cli.Wording) cli.Narration {
		say := w.Line(key, nil)
		if made {
			say = w.Line("say.report.checkpoint_made", nil) + " " + say
		}
		return cli.Narration{Voice: cli.VoiceReport, Say: say}
	})
}
