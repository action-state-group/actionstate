package deal

// A witness that refuses the store's new checkpoints as not continuing what
// it holds (evidencebook#2894): an older copy of the folder put back, or a
// second copy used. An earlier checkpoint it did witness stays witnessed, and
// is shown after the refusal.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
)

// witnessRefusedText is Sherlock's, word for word (evidencebook#2894).
const witnessRefusedText = "The witness refuses this store's new checkpoints: it already accepted a history of this store that this folder does not match. " +
	"Was an older copy put back? Nothing can repair this yet. Don't start new deals in this store. " +
	"Keep the folder as it is, don't put an older copy back, and don't send it to anyone (it holds your signing keys). " +
	"Report only this message at https://github.com/action-state-group/actionstate/issues."

// notThisLog are capsulectl's reasons for not re-anchoring a refused
// checkpoint that say the witness's last checkpoint does not fit this log
// (capsulectl cli/witness_reanchor.go reproveCheckpoint).
var notThisLog = []string{
	"the witness's last accepted checkpoint is not an earlier one",
	"the witness's last accepted size is not a size of this log",
	"the witness's last accepted checkpoint is not this log's",
}

// refusalFirst is a checkpoint status's witness value, with the refusal ahead
// of it when the witness refuses the store: state "refused", and what was
// really witnessed earlier kept beside it. It only reads the cadence log.
func (s *dealSession) refusalFirst(ctx context.Context, p cli.Profile, witness map[string]any) (_ map[string]any, err error) {
	service, err := cli.ServiceID(p)
	if err != nil || service == "" || p.LogID == "" { // no cadence log, nothing delivered
		return witness, err
	}
	t, err := cli.OpenTarget(ctx, p, cli.UseCLLRead)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, t.Close()) }()
	state, err := t.Log.LoadCLL(ctx)
	if err != nil {
		return nil, err
	}
	if !witnessRefuses(state.Witnesses, service, p.Checkpoint.Endpoint, func(w cll.WitnessState) bool { return cli.VerifyWitness(p, w) == nil }) {
		return witness, nil
	}
	out := map[string]any{"state": "refused", "text": witnessRefusedText}
	if witness["state"] == "witnessed" {
		for _, k := range []string{"extent", "witnessed_mmr_size", "tick", "tick_at"} {
			if v, ok := witness[k]; ok {
				out[k] = v
			}
		}
	}
	return out, nil
}

// witnessRefuses is whether the latest answer that stands from service, of all
// the cadence's deliveries, is a refusal as not continuing (HTTP 409) that
// capsulectl gave up on because the witness's last checkpoint does not fit this
// log. A first refusal is sent again and a second one re-anchored, so those
// are not refusals yet. A receipt that does not verify answers nothing.
func witnessRefuses(rows []cll.WitnessState, service, endpoint string, verifies func(cll.WitnessState) bool) bool {
	var size uint64
	var refused bool
	for _, w := range rows {
		if w.WitnessID != service || w.CheckpointSize < size {
			continue
		}
		switch {
		case w.Receipt != nil && verifies(w):
			size, refused = w.CheckpointSize, false
		case cli.WitnessNotRetried(w) && cli.WitnessAnsweredStatus(w) == http.StatusConflict:
			// The reason is in the row's text, whichever way the row keeps it.
			_, text := cli.WitnessPendingReason(w, endpoint)
			switch {
			case slices.ContainsFunc(notThisLog, func(why string) bool { return strings.Contains(text, why) }):
				size, refused = w.CheckpointSize, true
			case strings.Contains(text, "capsulectl re-anchored it"):
				// Proved again from the witness's checkpoint; no receipt is kept.
				size, refused = w.CheckpointSize, false
			}
		}
	}
	return refused
}
