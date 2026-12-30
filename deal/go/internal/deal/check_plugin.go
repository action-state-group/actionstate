// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	emitartifact "github.com/action-state-group/capsule-evidence/go/artifact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/cll"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// The deal plugin's side of the check-plugin/v0 contract (capsule-cli
// docs/CHECK-PLUGIN.md; capsule-emit#536 step 2). A profile whose
// rules_checker pin sets `protocol: check-plugin/v0` has `deal settle --sent`
// gated through the contract: the pinned plugin is run by capsule-cli's own
// runner (cli.Checker), its answer is sealed before anything is sent, and an
// ask_human resumes only with a person's answer that cli.Checker.Approve
// accepts. The deal plugin keeps its own log, so the capsules go to a host
// log of the deal store's shelf, never into a deal book or the journal.
//
// The existing rules checker (the executable a protocol-less pin names) is
// reached through `check-adapter`, which speaks check-plugin/v0 on stdin and
// stdout and runs that checker with today's code (runRulesChecker,
// runRulesGivenHistory, rulesChange). The deal's own `deal check` and its
// pre-send evaluation keep reading the same pinned checker in this process.

const (
	// checkAdapterName is the adapter's command word and plugin name.
	checkAdapterName    = "check-adapter"
	checkAdapterVersion = "v0"
	// checkLogID is the shelf host log the contract's capsules are kept in: a
	// log of the store in the cadence's live set, apart from every deal's own
	// log and from the journal, so no deal reader meets a check capsule.
	checkLogID = "check/plugin"
	// adapterMaxInput bounds what the adapter reads on stdin.
	adapterMaxInput = 64 << 20
)

// checkContract is set on a session whose profile pins a check plugin.
type checkContract struct {
	// pin is the profile's pin as written: the adapter or any other plugin.
	pin cli.ProfileRulesChecker
	// inner is the rules checker the pin's adapter arguments name, which
	// `deal check` and the pre-send evaluation read through s.p.RulesChecker.
	// innerErr says why it could not be read; the session then holds a pin
	// that cannot run, so a check fails closed.
	innerErr error
}

// adoptContractPin returns the contract a profile's pin sets, or nil for the
// older pin (a protocol-less rules checker, left exactly as it was). Under a
// contract pin it swaps p.RulesChecker for the adapter's inner checker, so
// every existing read of the rules checker (the check, the History re-run,
// the report's pins) is the same code on the same checker.
func adoptContractPin(p *cli.Profile) *checkContract {
	if p.RulesChecker.Protocol != cli.CheckProtocol {
		return nil
	}
	c := &checkContract{pin: p.RulesChecker}
	// Any other check plugin (capsule-cli's allow-list, say) gates the send and
	// leaves the deal's own check with no rules checker configured, as a
	// profile with none: only a check-adapter pin names the rules checker.
	var inner cli.ProfileRulesChecker
	if len(p.RulesChecker.Command) > 1 && p.RulesChecker.Command[1] == checkAdapterName {
		var err error
		if inner, err = adapterInnerPin(p.RulesChecker.Command); err != nil {
			c.innerErr = err
			// A pin that cannot run: the check says the checker is unavailable.
			inner = cli.ProfileRulesChecker{Command: []string{"/nonexistent/check-adapter-pin"}, SHA256: strings.Repeat("0", 64)}
		}
	}
	p.RulesChecker = inner
	return c
}

// adapterPinFile is the file `check-adapter --inner-pin` names: today's
// rules checker pin file, with the executable's SHA-256 written in it.
type adapterPinFile struct {
	Command           []string                  `json:"command"`
	SHA256            string                    `json:"sha256"`
	Timeout           string                    `json:"timeout,omitempty"`
	Kind              string                    `json:"kind,omitempty"`
	DefinitionDigest  string                    `json:"definition_digest,omitempty"`
	DefinitionDigests []string                  `json:"definition_digests,omitempty"`
	Roles             map[string]adapterPinRole `json:"roles,omitempty"`
}

// adapterPinRole is one side's entry of a pin file's roles, by the names the
// file uses: the core's type names them for its YAML profile alone, so a JSON
// decode of it takes none of the digest members.
type adapterPinRole struct {
	Pack              string   `json:"pack,omitempty"`
	DefinitionDigest  string   `json:"definition_digest,omitempty"`
	DefinitionDigests []string `json:"definition_digests,omitempty"`
}

// adapterArgs reads `check-adapter --inner-pin FILE --inner-pin-sha256 HEX`
// from a pin's command: the pin's own argv is under the pin's SHA-256 of the
// adapter and is the user's policy, so the inner checker and its digests are
// stated there and nowhere else.
func adapterArgs(command []string) (file, sum string, err error) {
	if len(command) < 2 || command[1] != checkAdapterName {
		return "", "", fmt.Errorf("the pinned command is not `%s %s`", filepath.Base(command[0]), checkAdapterName)
	}
	fs := pflag.NewFlagSet(checkAdapterName, pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("inner-pin", "", "")
	fs.String("inner-pin-sha256", "", "")
	if err = fs.Parse(command[2:]); err != nil {
		return "", "", err
	}
	file, _ = fs.GetString("inner-pin")
	sum, _ = fs.GetString("inner-pin-sha256")
	if file == "" || !filepath.IsAbs(file) || !cli.Hex64.MatchString(sum) || fs.NArg() != 0 {
		return "", "", errors.New("the adapter needs --inner-pin ABSOLUTE_FILE --inner-pin-sha256 HEX64 and nothing else")
	}
	return file, sum, nil
}

// adapterInnerPin reads the rules checker a check-adapter pin names, holding
// the file to the SHA-256 the pin states.
func adapterInnerPin(command []string) (cli.ProfileRulesChecker, error) {
	file, sum, err := adapterArgs(command)
	if err != nil {
		return cli.ProfileRulesChecker{}, err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return cli.ProfileRulesChecker{}, fmt.Errorf("the adapter's inner pin cannot be read: %w", err)
	}
	if got := sha256.Sum256(raw); hex.EncodeToString(got[:]) != sum {
		return cli.ProfileRulesChecker{}, errors.New("the adapter's inner pin file changed since it was pinned")
	}
	var f adapterPinFile
	if err = cli.DecodeJSONAs("the adapter's inner pin", raw, &f); err != nil {
		return cli.ProfileRulesChecker{}, err
	}
	if len(f.Command) == 0 || !filepath.IsAbs(f.Command[0]) || !cli.Hex64.MatchString(f.SHA256) {
		return cli.ProfileRulesChecker{}, errors.New("the adapter's inner pin needs an absolute command and its sha256")
	}
	if _, err = cli.RulesTimeout(f.Timeout); err != nil {
		return cli.ProfileRulesChecker{}, err
	}
	pin := cli.ProfileRulesChecker{Command: f.Command, SHA256: f.SHA256, Timeout: f.Timeout, Kind: f.Kind}
	for role, r := range f.Roles {
		if pin.Roles == nil {
			pin.Roles = map[string]cli.ProfileRulesRole{}
		}
		pin.Roles[role] = cli.ProfileRulesRole(r)
	}
	if len(f.DefinitionDigests) > 0 {
		pin.DefinitionDigests = f.DefinitionDigests
	} else {
		pin.DefinitionDigest = f.DefinitionDigest
	}
	return pin, nil
}

// contractPayload is what a deal sends the adapter as the action's payload: exactly what
// today's rules checker is given and what the pre-send comparison needs. Its
// digest is the action's payload_digest.
type contractPayload struct {
	Role     string            `json:"role"`
	Input    json.RawMessage   `json:"input"`
	History  *dealRulesHistory `json:"history,omitempty"`
	Received *receivedHistory  `json:"received_history,omitempty"`
	// Approved is the rules block of the check the user approved, which a
	// send's re-run is compared with (rulesChange).
	Approved *dealRules `json:"approved_rules,omitempty"`
}

func gateSHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ---- the adapter ---------------------------------------------------------

// checkAdapterCommand is the existing rules checker speaking check-plugin/v0:
// one check-plugin-input/v0 on stdin, one check-plugin-result/v0 on stdout. It
// is not `deal check` and prints no external-check-result/v0; that stays the
// inner protocol it speaks to the pinned rules checker.
func checkAdapterCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:    checkAdapterName,
		Hidden: true,
		Short:  "Answer check-plugin/v0 for the profile's rules checker (pinned by `profile update --rules-checker`, not run by hand)",
		Args:   cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			inner, err := adapterInnerPin(append([]string{"capsulectl-deal", checkAdapterName}, adapterFlagArgs(c)...))
			if err != nil {
				return err
			}
			raw, err := io.ReadAll(io.LimitReader(c.InOrStdin(), adapterMaxInput+1))
			if err != nil || len(raw) > adapterMaxInput {
				return errors.New("the check input is unreadable or too large")
			}
			answer, err := adapterAnswer(c.Context(), inner, raw)
			if err != nil {
				return err
			}
			out, err := json.Marshal(answer)
			if err != nil {
				return err
			}
			_, err = c.OutOrStdout().Write(append(out, '\n'))
			return err
		},
	}
	cmd.Flags().String("inner-pin", "", "The rules checker's pin file (absolute path)")
	cmd.Flags().String("inner-pin-sha256", "", "The SHA-256 of the pin file")
	return cmd
}

func adapterFlagArgs(c *cobra.Command) []string {
	file, _ := c.Flags().GetString("inner-pin")
	sum, _ := c.Flags().GetString("inner-pin-sha256")
	return []string{"--inner-pin", file, "--inner-pin-sha256", sum}
}

func adapterRefuse(code, text string) cli.CheckAnswer {
	return cli.CheckAnswer{Schema: cli.CheckResultSchema, Decision: cli.DecisionRefuse,
		Reasons: []cli.CheckReason{{Code: code, Text: text}}, Plugin: cli.CheckPluginID{Name: checkAdapterName, Version: checkAdapterVersion}}
}

// adapterAnswer maps one check-plugin input to one answer. An input that
// breaks the contract is an error (the runner records a crash and refuses);
// everything else, a checker that cannot answer included, is an answer.
func adapterAnswer(ctx context.Context, inner cli.ProfileRulesChecker, raw []byte) (cli.CheckAnswer, error) {
	var in cli.CheckInput
	if err := json.Unmarshal(raw, &in); err != nil || in.Schema != cli.CheckInputSchema {
		return cli.CheckAnswer{}, errors.New("the input is not " + cli.CheckInputSchema)
	}
	if len(in.Action.Payload) == 0 {
		return adapterRefuse("payload_required", "the rules checker reads the deal's record, so its pin needs send_payload: true; nothing was sent to it"), nil
	}
	if "sha256:"+gateSHA256Hex(in.Action.Payload) != in.Action.PayloadDigest {
		return adapterRefuse("payload_digest_mismatch", "the payload is not the one the action's payload_digest names"), nil
	}
	var pay contractPayload
	dec := json.NewDecoder(bytes.NewReader(in.Action.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pay); err != nil || len(pay.Input) == 0 {
		return adapterRefuse("payload_unreadable", "the payload is not what the deal sends the rules checker"), nil
	}
	p := cli.Profile{RulesChecker: inner}
	var rules dealRules
	if pay.Received != nil {
		var err error
		if rules, err = runRulesGivenHistory(ctx, p, pay.Role, pay.Input, pay.History, pay.Received, false, false); err != nil {
			return adapterRefuse("history_unreadable", cli.SafeError(err)), nil
		}
	} else {
		rules = runRulesChecker(ctx, p, pay.Role, pay.Input, pay.History, false)
	}
	return mapRulesAnswer(pay.Approved, rules), nil
}

// mapRulesAnswer is the verdict map (Sherlock2's rulings on capsule-emit#536,
// plan section 8). now is the checker's answer to the record as it stands; orig
// is the rules block of the check the user approved, nil when the send rests
// on none. A run that is no worse than what was approved is allow; a deny is
// refuse; every other difference, a rule newly escalating or not evaluable
// and a deny the counterparty's History alone caused, asks the person. A
// checker that could not answer refuses with the cause as the code.
func mapRulesAnswer(orig *dealRules, now dealRules) cli.CheckAnswer {
	plugin := cli.CheckPluginID{Name: checkAdapterName, Version: checkAdapterVersion}
	if now.Status != "evaluated" {
		code := now.Cause
		if code == "" {
			code = "not_evaluated"
		}
		// The sealed reason is the cause alone: the checker's own words (its
		// stderr's first line) may carry the record it was given, and only the
		// payload digest may reach the log.
		return adapterRefuse(code, "the rules checker could not give an answer: "+code)
	}
	refuse, lead, _ := rulesChange(orig, now)
	// A finding's id and reason are the ruleset's words about this deal (an id
	// can be an item reference): the sealed answer counts the findings that
	// stand and names none.
	standing := 0
	for _, f := range now.Findings {
		if f.Verdict != "pass" && f.Verdict != "" {
			standing++
		}
	}
	reasons := func(code string) []cli.CheckReason {
		text := lead
		if standing > 0 {
			text += fmt.Sprintf(" (%d finding(s) stand; see the deal check)", standing)
		}
		return []cli.CheckReason{{Code: code, Text: text}}
	}
	switch {
	case !refuse:
		return cli.CheckAnswer{Schema: cli.CheckResultSchema, Decision: cli.DecisionAllow,
			Reasons: []cli.CheckReason{{Code: "rules_no_worse", Text: "nothing stands against the action that the user did not already approve"}}, Plugin: plugin}
	case effectiveRulesVerdict(&now) == "deny":
		return cli.CheckAnswer{Schema: cli.CheckResultSchema, Decision: cli.DecisionRefuse, Reasons: reasons("rules_deny"), Plugin: plugin}
	case now.Verdict == "not_evaluable":
		return cli.CheckAnswer{Schema: cli.CheckResultSchema, Decision: cli.DecisionAskHuman, Reasons: reasons("not_evaluable"), Plugin: plugin}
	}
	return cli.CheckAnswer{Schema: cli.CheckResultSchema, Decision: cli.DecisionAskHuman, Reasons: reasons("rules_escalate"), Plugin: plugin}
}

// ---- the check log -------------------------------------------------------

// shelfCheckLog is cli.CheckLog over the shelf's check host log. Every call
// runs under the shelf's lock through HostLog.Write, on the log's own stores.
type shelfCheckLog struct {
	host *evidencebook.HostLog
	// cose is the profile's trusted_cose_keys: PublishWith refuses an
	// identity they do not list.
	cose []string
}

// shelfArtifacts is the shelf's artifact store as cli.ArtifactStore asks for
// it: the shelf provisions its own originals, so Init has nothing to do.
type shelfArtifacts struct{ evidencebook.ArtifactStore }

func (shelfArtifacts) Init(context.Context) error { return nil }

func (l shelfCheckLog) target(st evidencebook.HostLogStores) *cli.Target {
	return &cli.Target{Artifacts: shelfArtifacts{st.Originals}, Log: st.Log}
}

// checkPublishHook lets a test fail a publish of one kind of check capsule
// (nil in the plugin).
var checkPublishHook func(kind string) error

func runCheckPublishHook(r cli.Request) error {
	if checkPublishHook == nil {
		return nil
	}
	var body struct {
		Kind string `json:"kind"`
	}
	_ = json.Unmarshal(r.Payload, &body)
	return checkPublishHook(body.Kind)
}

func (l shelfCheckLog) Publish(ctx context.Context, r cli.Request, key ed25519.PrivateKey) (pub cli.Publication, err error) {
	if err = runCheckPublishHook(r); err != nil {
		return pub, err
	}
	err = l.host.Write(ctx, func(st evidencebook.HostLogStores) error {
		pub, err = l.target(st).Publish(ctx, r, key)
		return err
	})
	return pub, err
}

// PublishWith is Publish under the store's ML-DSA record key
// (cli.CheckIdentityLog).
func (l shelfCheckLog) PublishWith(ctx context.Context, r cli.Request, identity emit.SigningIdentity) (pub cli.Publication, err error) {
	if err = runCheckPublishHook(r); err != nil {
		return pub, err
	}
	err = l.host.Write(ctx, func(st evidencebook.HostLogStores) error {
		t := l.target(st)
		t.Profile.TrustedCOSEKeys = l.cose
		pub, err = t.PublishWith(ctx, r, identity)
		return err
	})
	return pub, err
}

func (l shelfCheckLog) Get(ctx context.Context, id string) (rec emitartifact.Record, err error) {
	err = l.host.Write(ctx, func(st evidencebook.HostLogStores) error {
		rec, err = st.Originals.Get(ctx, id)
		return err
	})
	return rec, err
}

func (l shelfCheckLog) Entries(ctx context.Context, fn func(id string, rec emitartifact.Record) bool) error {
	return l.entries(ctx, fn, false)
}

// allEntries is Entries that does not skip an id the log holds without its
// capsule: that is an error, for a reader that must see every record.
func (l shelfCheckLog) allEntries(ctx context.Context, fn func(id string, rec emitartifact.Record) bool) error {
	return l.entries(ctx, fn, true)
}

func (l shelfCheckLog) entries(ctx context.Context, fn func(id string, rec emitartifact.Record) bool, all bool) error {
	return l.host.Write(ctx, func(st evidencebook.HostLogStores) error {
		var after uint64
		for {
			entries, err := st.Log.ScanEntries(ctx, after, 500)
			if err != nil {
				return err
			}
			if len(entries) == 0 {
				return nil
			}
			for _, e := range entries {
				after = e.Seq
				id := hex.EncodeToString(e.Value)
				rec, err := st.Originals.Get(ctx, id)
				if errors.Is(err, emitartifact.ErrNotFound) && !all {
					continue
				}
				if err != nil {
					return fmt.Errorf("read check log entry %d: %w", e.Seq, err)
				}
				if fn(id, rec) {
					return nil
				}
			}
		}
	})
}

func (l shelfCheckLog) Claim(ctx context.Context, record emitartifact.Record) (claimID string, inserted bool, err error) {
	err = l.host.Write(ctx, func(st evidencebook.HostLogStores) error {
		if _, gerr := st.Originals.Get(ctx, record.CapsuleID); gerr != nil {
			if !errors.Is(gerr, emitartifact.ErrNotFound) {
				return gerr
			}
			if perr := st.Originals.Put(ctx, record); perr != nil {
				if _, gerr = st.Originals.Get(ctx, record.CapsuleID); gerr != nil {
					return perr
				}
			}
		}
		id, derr := hex.DecodeString(record.CapsuleID)
		if derr != nil {
			return derr
		}
		res, aerr := st.Log.Append(ctx, cll.AppendInput{Value: id, AppendedAt: time.Now().UTC()})
		if aerr != nil {
			return cli.ErrPending
		}
		claimID, inserted = record.CapsuleID, res.Outcome == cll.AppendInserted
		return nil
	})
	return claimID, inserted, err
}

// checker builds the capsule-cli Checker over the store's check log, signing
// with the profile's key (never an approver).
func (s *dealSession) checker(ctx context.Context) (cli.Checker, error) {
	if s.shelf == nil {
		return cli.Checker{}, errors.New("the deal store's shelf is not open: the check cannot be recorded")
	}
	host, err := s.shelf.HostLog(ctx, checkLogID, true)
	if err != nil {
		return cli.Checker{}, err
	}
	trusted := slices.Clone(s.keys)
	own := s.key.Public().(ed25519.PublicKey)
	if !slices.ContainsFunc(trusted, func(k ed25519.PublicKey) bool { return k.Equal(own) }) {
		trusted = append(trusted, own)
	}
	operator := s.p.Operator
	if operator == "" {
		operator = "capsulectl"
	}
	checker := cli.Checker{Log: shelfCheckLog{host: host, cose: s.p.TrustedCOSEKeys}, Key: s.key, Trusted: trusted, Pin: s.contract.pin, Operator: operator, Developer: "capsulectl"}
	if s.identity != nil {
		identity, err := s.recordSigningIdentity()
		if err != nil {
			return cli.Checker{}, err
		}
		checker.Identity, checker.TrustedCOSE = &identity, s.coseKeys
	}
	return checker, nil
}

// ---- the gate ------------------------------------------------------------

// sendGate is what the gate decided for one send and what its action record
// still needs: the digests, the answer, a person's answer when one released
// it, and whether the record is already sealed (a send that was held or
// refused seals its not-run record at the gate).
type sendGate struct {
	checker      cli.Checker
	actionDigest string
	record       map[string]any
	allowed      bool
	decision     string
	done         bool
	// frozen is the action record's seal request, built once the gate allowed
	// the send (freeze) and committed with the send as its binding.
	frozen json.RawMessage
}

// sendArgv is the settle command as the action's argv: its subcommand path and
// every flag given, in flag order, without the flag that only carries a
// person's answer, so an approval binds to the send itself.
func sendArgv(c *cobra.Command) []string {
	argv := []string{c.CommandPath()}
	c.Flags().Visit(func(f *pflag.Flag) {
		if f.Name == "approval" {
			return
		}
		if slice, ok := f.Value.(pflag.SliceValue); ok {
			for _, v := range slice.GetSlice() {
				argv = append(argv, "--"+f.Name+"="+v)
			}
			return
		}
		argv = append(argv, "--"+f.Name+"="+f.Value.String())
	})
	return argv
}

// contractGate runs the contract before a send: the pinned plugin on the
// declared send (or a person's approval of an ask_human it gave), the answer
// sealed first, and an error unless the send may go ahead. It runs last in
// the store's Before hook, after every business refusal, so an approval is
// claimed only for a send the deal would otherwise make.
func (s *dealSession) contractGate(ctx context.Context, c *cobra.Command, dealID string, events []sealedEvent, in settleIn, cb *xdealv1.CheckBody, cand xdealv1.Record) (*sendGate, error) {
	if s.contract.innerErr != nil {
		return nil, cli.Hint(cli.ErrRefused, "the check adapter's pin cannot be read, so nothing was checked or sent: "+cli.SafeError(s.contract.innerErr))
	}
	si := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Digest == in.check && se.Event.Snapshot != nil })
	ci := -1
	if si >= 0 {
		ci = slices.IndexFunc(events, func(se sealedEvent) bool {
			return se.Event.Check != nil && se.Event.Check.Snapshot == events[si].CapsuleID
		})
	}
	if si < 0 || ci < 0 {
		return nil, fmt.Errorf("%w: check %s has no local step", cli.ErrConflict, in.check)
	}
	// The check read the deal as a v1 check does (recheckAtSend sets the same).
	s.dkey = dealprofile.DealKey(s.secret, dealID)
	s.v1 = true
	input, history, err := s.rulesInput(ctx, events[si].CapsuleID, events[:ci])
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(contractPayload{Role: dealRole(events), Input: input, History: history, Received: in.history, Approved: events[ci].Event.Check.Rules})
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(cand.Body)
	if err != nil {
		return nil, err
	}
	argv := sendArgv(c)
	argvJSON, _ := json.Marshal(argv)
	name := "deal.settle.sent." + cb.Action
	payloadDigest := "sha256:" + gateSHA256Hex(payload)
	// The approval binds what the store will send, not only the candidate
	// record: the check's own body (action, amount, currency, the reference it
	// carries) and the leg the send names, a refund's original included.
	checkBody, err := json.Marshal(cb)
	if err != nil {
		return nil, err
	}
	ctxJSON, err := json.Marshal(map[string]string{"deal_id": dealID, "check": in.check, "candidate_sha256": gateSHA256Hex(body),
		"check_body_sha256": gateSHA256Hex(checkBody), "row": in.row, "reverses": in.reverses, "remedy_row": in.remedyRow})
	if err != nil {
		return nil, err
	}
	program, _ := os.Executable()
	cwd, _ := os.Getwd()
	actionDigest := cli.CheckActionDigest(name, payloadDigest, argv, program, cwd, ctxJSON)
	checker, err := s.checker(ctx)
	if err != nil {
		return nil, err
	}
	g := &sendGate{checker: checker, actionDigest: actionDigest, record: map[string]any{
		"action_name": name, "deal_id": dealID, "check_id": in.check, "journal_events": len(events), "payload_digest": payloadDigest, "action_digest": actionDigest, "argv_digest": "sha256:" + gateSHA256Hex(argvJSON)}}

	// seal writes the not-run record, and prints what the person or agent
	// needs: the answer's id and, for a hold, the answer's own record.
	notRun := func(decision string, held error, answerID string, reasons []string) (*sendGate, error) {
		g.record["ran"], g.record["decision"] = false, decision
		g.decision, g.done = decision, true
		pub, _, perr := checker.SealActionRecord(ctx, actionDigest, g.record)
		out := map[string]any{"deal_id": dealID, "check": in.check, "sent": false, "decision": decision, "answer_capsule_id": answerID, "reasons": reasons}
		if perr == nil {
			out["record_capsule_id"] = pub.CapsuleID
		}
		if decision == cli.DecisionAskHuman {
			if rec, gerr := checker.Log.Get(ctx, answerID); gerr == nil {
				out["check_answer"] = rec
			}
			out["next"] = "the check asked a person: have them run `capsulectl record answer --check FILE --allow|--refuse --reason TEXT --out APPROVAL` on their own profile, with the check_answer above saved as FILE, then run this command again with --approval APPROVAL"
		}
		var result any = out
		if decision == cli.DecisionAskHuman {
			// The person hears that nothing was paid and why, never the
			// finding count (evidencebook#2756). Our adapter's own hold is
			// answered in chat: a new card and their yes, which the adapter
			// then allows. Any other check's, and ours when it still asks
			// after that, takes their signed answer (actionstate#3037).
			say := "say.settle.held_not_shown"
			if ourRulesHold(s.contract.pin.Command, reasons) && !heldAfterAnAnswer(ctx, checker.Log, events, dealID, name, in.check) {
				out["next"] = "run `deal check` again now and show the person its card with this sentence; after their yes, run this command again with that check's id"
			} else {
				say = "say.settle.needs_signature"
				if len(s.contract.pin.ApproverKeys) == 0 {
					say = "say.settle.needs_key"
				}
				out["next"] = "tell the person only the sentence. If they want to go ahead, save the check_answer above to a file, tell them where it is, and walk them through \"A held payment that needs a signature\" in the deal skill's references/setup.md: they sign it on their own profile, never you. Then run this command again with --approval APPROVAL"
			}
			result = cli.Speak(out, s.p, func(w cli.Wording) cli.Narration {
				return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: w.Line(say, nil)}
			})
		}
		if oerr := cli.Output(c, result); oerr != nil {
			return g, errors.Join(held, oerr)
		}
		return g, errors.Join(held, perr)
	}

	if path, _ := c.Flags().GetString("approval"); path != "" {
		raw, rerr := cli.ReadInput(path)
		if rerr != nil {
			return nil, rerr
		}
		var approval emitartifact.Record
		if rerr = cli.DecodeJSONAs("--approval", raw, &approval); rerr != nil {
			return nil, rerr
		}
		appr, aerr := checker.Approve(ctx, approval, actionDigest)
		if errors.Is(aerr, cli.ErrApprovalSpent) {
			g.record["check"], g.record["answer_capsule_id"], g.record["claim_capsule_id"], g.record["ran"] = "approval_spent", appr.AnswerID, appr.ClaimID, false
			if pub, _, perr := checker.SealActionRecord(ctx, actionDigest, g.record); perr == nil {
				fmt.Fprintln(c.ErrOrStderr(), "recorded as not run: "+pub.CapsuleID)
			}
		}
		if aerr != nil {
			return nil, aerr
		}
		g.record["check"], g.record["answer_capsule_id"], g.record["human_answer_capsule_id"] = "answered", appr.AnswerID, appr.HumanID
		if appr.Decision != cli.DecisionAllow {
			return notRun("refuse_by_human", cli.Hint(cli.ErrRefused, "the person refused: nothing was sent"), appr.AnswerID, nil)
		}
		g.allowed, g.decision = true, "allow_by_human"
		return g, nil
	}

	chk := cli.CheckInput{Action: cli.CheckAction{Name: name, PayloadDigest: payloadDigest, ArgvDigest: "sha256:" + gateSHA256Hex(argvJSON), Payload: payload},
		Identity: cli.CheckIdentity{Operator: checker.Operator, Developer: checker.Developer}, Context: ctxJSON}
	outcome, err := checker.Run(ctx, chk)
	if err != nil {
		return nil, err
	}
	// Nothing is sent unless the answer is sealed and appended first.
	// A plugin's stderr may carry the payload it was given: the sealed answer
	// keeps the failure class and the output digest, and the words stay local.
	sealed := outcome
	if sealed.Detail != "" {
		sealed.Detail = "the check plugin's own message is not recorded"
	}
	answerID, err := checker.SealAnswer(ctx, actionDigest, sealed)
	if err != nil {
		return nil, err
	}
	g.record["check"], g.record["answer_capsule_id"] = "answered", answerID
	var reasons []string
	if outcome.Answer != nil {
		for _, r := range outcome.Answer.Reasons {
			reasons = append(reasons, r.Code+": "+r.Text)
		}
	} else {
		reasons = []string{outcome.Failure + ": " + outcome.Detail}
	}
	switch outcome.Decision {
	case cli.DecisionAllow:
		g.allowed, g.decision = true, cli.DecisionAllow
		return g, nil
	case cli.DecisionAskHuman:
		return notRun(cli.DecisionAskHuman, cli.ErrPaused, answerID, reasons)
	}
	why := "the check did not allow this payment: " + strings.Join(reasons, "; ") + ". Nothing was sent"
	// A plugin an upgrade replaced no longer matches its pin, and the checker's own words for that are withheld:
	// say what to do (actionstate#4049).
	if outcome.Answer == nil && pinnedProgramChanged(s.contract.pin) {
		why += rePinHint
	}
	return notRun(cli.DecisionRefuse, cli.Hint(cli.ErrRefused, why), answerID, reasons)
}

// pinnedProgramChanged reports whether the file the pin runs is no longer the
// one it hashed; a file that cannot be read is not reported as changed.
func pinnedProgramChanged(pin cli.ProfileRulesChecker) bool {
	if len(pin.Command) == 0 {
		return false
	}
	_, sum, cleanup, err := privateExecutableCopy(pin.Command[0])
	defer cleanup()
	return err == nil && sum != pin.SHA256
}

// finishGate seals the action record of a send the gate allowed, once
// SendPayment has answered, from the binding the store holds for the send
// (check_recovery.go), never from this run's own gate. A send the store
// committed before it failed is recorded as run; a send another attempt
// committed is not this attempt's, so nothing is sealed for it; a send that
// was never committed gets the not-run record. The record that cannot be
// sealed after a send is pending (exit 4), and the send's record is completed
// by running the same command again or `deal settle --finish-check-record`
// (evidencebook#1365). Nothing is sent twice.
func (s *dealSession) finishGate(ctx context.Context, c *cobra.Command, st *dealapi.Store, g *sendGate, in settleIn, sendErr error) error {
	if g == nil || g.done {
		return sendErr
	}
	send, err := st.SendOf(ctx, in.dealID, in.check)
	if err != nil {
		return errors.Join(sendErr, err)
	}
	if send == nil {
		// Never committed: the not-run record, as a refusal's.
		g.record["ran"], g.record["decision"] = false, g.decision
		if _, _, err := g.checker.SealActionRecord(ctx, g.actionDigest, g.record); err != nil {
			return errors.Join(sendErr, err)
		}
		return sendErr
	}
	if !g.ownsSend(send) {
		return sendErr
	}
	if _, err := sealOwn(ctx, g.checker, send); err == nil {
		return sendErr
	} else {
		fmt.Fprintln(c.ErrOrStderr(), "the payment is counted as in flight but its check record is not sealed (exit 4; nothing is sent again). Run the same `deal settle --sent` command again, or `deal settle --deal "+in.dealID+" --check "+in.check+" --finish-check-record`: either seals the record from the answer this send was committed with")
		return errors.Join(sendErr, cli.ErrPending, err)
	}
}

// replayedApproval answers a --approval run that SendPayment refused before
// the gate ran: the payment is already in flight (the in-flight check comes
// first), so the person's answer may be one this send already spent. The
// answer is checked against the action digest it names; a spent one is the
// contract's approval_spent (exit 2) with a best-effort not-run record, and
// any other outcome keeps the store's own refusal.
func (s *dealSession) replayedApproval(ctx context.Context, c *cobra.Command, st *dealapi.Store, in settleIn, sendErr error) error {
	prev, err := st.SendOf(ctx, in.dealID, in.check)
	if err != nil || prev == nil {
		return sendErr
	}
	checker, err := s.checker(ctx)
	if err != nil {
		return sendErr
	}
	raw, err := cli.ReadInput(in.approval)
	if err != nil {
		return sendErr
	}
	var approval emitartifact.Record
	if cli.DecodeJSONAs("--approval", raw, &approval) != nil {
		return sendErr
	}
	// The digest is the one of this deal's own sealed send record, never the
	// approval's own: an approval written for another action is not claimed.
	var body struct {
		ActionDigest string
		Answer       string
	}
	_ = checker.Log.Entries(ctx, func(_ string, rec emitartifact.Record) bool {
		var p map[string]any
		for _, a := range rec.Artifacts {
			if a.Name == "payload" && a.State == emitartifact.Present {
				_ = json.Unmarshal(a.Content, &p)
			}
		}
		if p["kind"] == "check-action-record/v0" && p["deal_id"] == in.dealID && p["check_id"] == in.check && p["ran"] == true {
			body.ActionDigest, _ = p["action_digest"].(string)
			body.Answer, _ = p["answer_capsule_id"].(string)
		}
		return false // keep scanning: true stops the scan
	})
	// Only the answer this send ran on: a later hold of the same action has its
	// own answer, and Approve would claim it.
	var named struct {
		Answer string `json:"check_answer_capsule_id"`
	}
	for _, a := range approval.Artifacts {
		if a.Name == "payload" && a.State == emitartifact.Present {
			_ = json.Unmarshal(a.Content, &named)
		}
	}
	if body.ActionDigest == "" || named.Answer == "" || named.Answer != body.Answer {
		return sendErr
	}
	appr, aerr := checker.Approve(ctx, approval, body.ActionDigest)
	if !errors.Is(aerr, cli.ErrApprovalSpent) {
		return sendErr
	}
	rec := map[string]any{"action_digest": body.ActionDigest, "check": "approval_spent", "answer_capsule_id": appr.AnswerID,
		"claim_capsule_id": appr.ClaimID, "ran": false, "decision": "approval_spent"}
	if pub, _, perr := checker.SealActionRecord(ctx, body.ActionDigest, rec); perr == nil {
		fmt.Fprintln(c.ErrOrStderr(), "recorded as not run: "+pub.CapsuleID)
	}
	return aerr
}

// notShownReason is a reason the send is held for that the approved card did
// not show (mapRulesAnswer), as the gate words it: the code, then its text.
func notShownReason(r string) bool {
	return strings.HasPrefix(r, "rules_escalate: ") || strings.HasPrefix(r, "not_evaluable: ")
}

// adapterSelf is this program: our check-adapter is the pin's command being
// this very file, whatever it is named.
var adapterSelf = os.Executable

func isThisProgram(path string) bool {
	self, err := adapterSelf()
	if err != nil {
		return false
	}
	a, aerr := os.Stat(self)
	b, berr := os.Stat(path)
	return aerr == nil && berr == nil && os.SameFile(a, b)
}

// ourRulesHold says whether a hold is our check-adapter's over the rules alone:
// the pin runs the adapter (never told from the reason codes, which any plugin
// can reuse) and every reason is one a new card can show.
func ourRulesHold(command, reasons []string) bool {
	return len(command) > 1 && isThisProgram(command[0]) && command[1] == checkAdapterName &&
		len(reasons) > 0 && !slices.ContainsFunc(reasons, func(r string) bool { return !notShownReason(r) })
}

// heldAfterAnAnswer says whether the card this send runs under (check) was made
// after an earlier hold of this action and the person said yes to it: they have
// answered in chat once, and are not asked to again. Each hold's record says how
// long the deal's journal was then (journal_events); one without it counts from
// the start, and a log that cannot be read counts as answered, so the stricter
// path is taken.
func heldAfterAnAnswer(ctx context.Context, log cli.CheckLog, events []sealedEvent, dealID, action, check string) bool {
	heldAt := -1 // the journal's length at the first such hold
	err := log.Entries(ctx, func(_ string, rec emitartifact.Record) bool {
		for _, a := range rec.Artifacts {
			var p struct {
				Kind     string `json:"kind"`
				Deal     string `json:"deal_id"`
				Action   string `json:"action_name"`
				Check    string `json:"check_id"`
				Decision string `json:"decision"`
				Events   int    `json:"journal_events"`
			}
			if a.Name == "payload" && json.Unmarshal(a.Content, &p) == nil && p.Kind == "check-action-record/v0" &&
				p.Deal == dealID && p.Action == action && p.Decision == cli.DecisionAskHuman && p.Check != check &&
				(heldAt < 0 || p.Events < heldAt) {
				heldAt = p.Events
			}
		}
		return false
	})
	if err != nil {
		return true
	}
	if heldAt < 0 {
		return false
	}
	current, card := false, ""
	for i, se := range events {
		switch {
		case se.Digest == check:
			current = true
		case current && card == "" && se.Event.Check != nil:
			if i < heldAt {
				return false // the card was made before anything was held
			}
			card = se.CapsuleID
		case card != "":
			// A check that passed is approved by the standing intent: no one
			// was asked, so it is not their answer.
			if a := se.Event.Approval; a != nil && a.Check == card && a.Proceed && a.Approver != "standing_intent" {
				return true
			}
		}
	}
	return false
}
