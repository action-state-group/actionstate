package deal

// A witness that refuses the store's later checkpoints as not continuing what
// it holds (evidencebook#2894): an older copy of the folder put back, or a
// second copy used. An earlier checkpoint it did witness stays witnessed, and
// is shown after the refusal.

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
)

// witnessRefusedText is Sherlock's to change (evidencebook#2894).
const witnessRefusedText = "The witness refuses this store's later checkpoints: it holds a later record of this store than this folder does. " +
	"Was an older copy put back? Nothing can repair this yet. Keep the folder as it is, don't put an older copy back, " +
	"and don't send it to anyone (it holds your signing keys)."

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
// the cadence's deliveries, is a refusal for good as not continuing (HTTP 409).
// A refusal still to be sent again or proved again is no such answer, and one
// capsulectl re-anchored lets later checkpoints through. A receipt that does
// not verify answers nothing.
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
			_, text := cli.WitnessPendingReason(w, endpoint)
			size, refused = w.CheckpointSize, !strings.Contains(text, "capsulectl re-anchored it")
		}
	}
	return refused
}
