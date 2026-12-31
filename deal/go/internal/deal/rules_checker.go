package deal

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/action-state-group/actionstate/deal/go/agentact"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// rulesHistoryMax is the most acts a checker's history holds (a variable
// for tests).
var rulesHistoryMax = 1000

// rulesBeforeExec runs between hashing the checker and running it (tests).
var rulesBeforeExec = func() {}

// dealRulesFinding is one rule's result, as the checker reported it.
type dealRulesFinding struct {
	ID      string `json:"id"`
	Check   string `json:"check,omitempty"`
	Verdict string `json:"verdict"`
	// Disposition is what the rule does on its own when it fails: "ask" or
	// "deny" (capsule-cli#341). Absent when the checker does not say.
	Disposition string          `json:"disposition,omitempty"`
	Reason      string          `json:"reason,omitempty"`
	Limit       json.RawMessage `json:"limit,omitempty"`
	Value       json.RawMessage `json:"value,omitempty"`
}

// dealRules is what a check says about the profile's rules, sealed in its
// verdict: evaluated (with the ruleset, the verdict and every finding), not
// evaluated (a configured checker that could not answer, and why), or not
// configured.
type dealRules struct {
	Status string `json:"status"`
	// Cause is why a configured checker's answer was not evaluated, as a
	// token (the sealed form); Reason says it in words, for the prompt.
	Cause     string `json:"cause,omitempty"`
	Reason    string `json:"reason,omitempty"`
	RulesetID string `json:"ruleset_id,omitempty"`
	// Kind is the pinned pack's kind as the profile's pin stated it when the check ran (an open
	// string; empty when the pin stated none). It is sealed with the check, and a copy shares the
	// pack with a counterparty or an adjudicator only when it is exactly "deal" (evidencebook-deal#146).
	Kind             string             `json:"kind,omitempty"`
	DefinitionDigest string             `json:"definition_digest,omitempty"`
	CheckerSHA256    string             `json:"checker_sha256,omitempty"`
	Verdict          string             `json:"verdict,omitempty"`
	Findings         []dealRulesFinding `json:"findings,omitempty"`
	// Tier is how the checker said it reached the verdict (recomputed,
	// judged or human), as reported; empty when it did not say, which reads
	// as judged. It is recorded and shown, and changes nothing.
	Tier string `json:"tier,omitempty"`
	// Grade is the grade of the evidence behind the result (self-attested,
	// witnessed or countersigned), as reported; empty when none was stated.
	// Recorded and shown; it changes nothing.
	Grade string `json:"grade,omitempty"`
	// History is what the checker was given beside the record.
	History *dealRulesHistory `json:"history,omitempty"`
	// ReceivedHistory binds, by digest, the counterparty's verified History
	// the run read (`deal check --history`, capsule-cli#327 §5.4): set when
	// the checker was started with it, whatever it answered, and sealed on
	// an x-deal-v1 verdict as its received_history member (v1Record). Its
	// AloneDeny marks a deny the checker gave only given the History, which
	// the check asks about instead (D1 condition 1, effectiveRulesVerdict);
	// Verdict keeps the checker's deny, so the bound input re-checks.
	ReceivedHistory *xdealv1.ReceivedHistoryDigests `json:"received_history,omitempty"`
	// Notice is the checker's one line for the person (external-check-result/v0
	// notice), as the run reported it. Only the run that was given received
	// cards is read for it (receivedNotice); json:"-" keeps it out of every
	// marshalled form of the rules block.
	Notice string `json:"-"`
	// Input is what the sealed run read, until it is sealed as a
	// rules_check_input record (rules_input.go).
	Input *agentact.RulesInput `json:"-"`
	// InputID is that record's id, the verdict's rules_input.
	InputID string `json:"-"`
	// Matched is the earlier act a repeat matched, from a run that asked for
	// it (askMatched). It can name a deal with another counterparty, so it is
	// never sealed or shared: json:"-" keeps it out of every record.
	Matched string `json:"-"`
}

// dealRulesHistory states the history a checker was given: how many earlier
// acts, over how many days, and whether that is all of them (false when
// more than the cap were sealed, or some could not be read).
type dealRulesHistory struct {
	Days     int  `json:"days"`
	Acts     int  `json:"acts"`
	Complete bool `json:"complete"`
	// Since is the cutoff the history was read from (acts sealed before it
	// were left out), so the card tells the same window apart: never
	// sealed or sent.
	Since time.Time `json:"-"`
	// sent is, by the capsule_id of each record sent, the act it stands for,
	// so a matched id resolves to a deal on this device alone.
	sent map[string]sentAct
}

// sentAct is an act of the history sent to a checker.
type sentAct struct {
	deal, id string
	at       time.Time
	v1       bool
}

// externalCheckResult is the neutral shape a checker prints.
type externalCheckResult struct {
	Schema           string             `json:"schema"`
	RulesetID        string             `json:"ruleset_id"`
	DefinitionDigest string             `json:"definition_digest"`
	Verdict          string             `json:"verdict"`
	Tier             string             `json:"tier"`
	Grade            string             `json:"grade"`
	Findings         []dealRulesFinding `json:"findings"`
	Notice           *struct {
		Line string `json:"line"`
	} `json:"notice"`
}

//go:embed assets/external-check-result-v0.schema.json
var externalCheckSchemaJSON []byte

var (
	externalCheckOnce     sync.Once
	externalCheckCompiled *jsonschema.Schema
	externalCheckErr      error
)

func compiledExternalCheckSchema() (*jsonschema.Schema, error) {
	externalCheckOnce.Do(func() {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(externalCheckSchemaJSON))
		if err != nil {
			externalCheckErr = err
			return
		}
		c := jsonschema.NewCompiler()
		const id = "external-check-result-v0.schema.json"
		if err = c.AddResource(id, doc); err != nil {
			externalCheckErr = err
			return
		}
		externalCheckCompiled, externalCheckErr = c.Compile(id)
	})
	return externalCheckCompiled, externalCheckErr
}

// parseExternalCheck reads a checker's output: exactly one JSON value, valid
// against the shipped external-check-result/v0 schema, or a reason it is not.
func parseExternalCheck(out []byte) (externalCheckResult, error) {
	var r externalCheckResult
	decoder := json.NewDecoder(bytes.NewReader(out))
	decoder.UseNumber()
	var doc interface{}
	if err := decoder.Decode(&doc); err != nil {
		return r, errors.New("its output is not one " + cli.ExternalCheckSchema + " JSON object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return r, errors.New("its output holds more than one JSON value")
	}
	if m, ok := doc.(map[string]interface{}); !ok || m["schema"] != cli.ExternalCheckSchema {
		return r, errors.New("its output is not " + cli.ExternalCheckSchema)
	}
	schema, err := compiledExternalCheckSchema()
	if err != nil {
		return r, err
	}
	if err = schema.Validate(doc); err != nil {
		return r, errors.New("its output does not fit " + cli.ExternalCheckSchema + ": " + cli.FirstSchemaError(err))
	}
	if err = json.Unmarshal(out, &r); err != nil {
		return r, errors.New("its output is not one " + cli.ExternalCheckSchema + " JSON object")
	}
	return r, checkerUnnamed(out)
}

// runRulesChecker runs the profile's pinned checker on its input (the
// record of what is about to happen, with the history) and says what came of
// it. It never errors: a checker that could not answer is a result too.
//
// It runs exactly the bytes it hashed: the executable is read once, hashed,
// and run from a private copy, so a file swapped after the check is not what
// runs.
//
// role is the side the check acts as: the answer is held to that role's
// pinned definition digests (cli.ProfileRulesChecker.ForRole), so swapping one
// role's pin changes only that role's check.
//
// keep asks for what the run read (dealRules.Input): the files its arguments
// name are then handed to it as private copies (keptArguments).
func runRulesChecker(ctx context.Context, p cli.Profile, role string, input []byte, history *dealRulesHistory, keep bool) dealRules {
	return runPinnedChecker(ctx, p, role, input, history, keep, false)
}

// matchedFlag asks capsule-engine's guard check which earlier act a repeat
// matched (capsule-engine#376).
const matchedFlag = "--matched-capsule-id"

// guardCheckUsage is the whole line an older guard check prints for arguments
// it does not know, whichever flags its version has.
var guardCheckUsage = regexp.MustCompile(`^(capsule-engine: )?usage: capsule-engine guard check( \[--[a-z-]+ [^\]\r\n]+\])* < external-check-input\.json$`)

// matchedSubcommand is how many of the pinned arguments come before the flags
// of a check that may know matchedFlag, 0 for any other command. An older
// `guard check` does not, nor does every plugin's `check --emit` (Muse's
// capsulectl-actionstate, evidencebook#2726): isUsageRefusal reads both.
func matchedSubcommand(arguments []string) int {
	invocation, err := agentact.ParseGuardCheck(arguments)
	if err != nil {
		return 0
	}
	return invocation.Subcommand
}

// isUsageRefusal reports whether a failed run is a checker refusing its
// arguments: the one usage line an older guard check prints, and nothing else,
// or the usage exit (2) with a usage text that lists `check --emit`, as a
// plugin's `check --emit` answers.
// The pinned command is then run as pinned, so a failure that is not about the
// flag comes back from that run.
func isUsageRefusal(stderr string, err error) bool {
	text := strings.TrimSpace(stderr)
	var exit *exec.ExitError
	return guardCheckUsage.MatchString(text) ||
		(errors.As(err, &exit) && exit.ExitCode() == 2 && strings.HasPrefix(text, "usage: ") && strings.Contains(text, " check --emit "))
}

// runPinnedChecker is runRulesChecker; askMatched also asks a `guard check`
// which earlier act a repeat matched, for the interactive check's own run.
func runPinnedChecker(ctx context.Context, p cli.Profile, role string, input []byte, history *dealRulesHistory, keep, askMatched bool) dealRules {
	pin := p.RulesChecker
	if len(pin.Command) == 0 {
		return dealRules{Status: "not_configured"}
	}
	notEvaluated := func(cause, why string) dealRules {
		return dealRules{Status: "not_evaluated", Cause: cause, Reason: why, CheckerSHA256: pin.SHA256}
	}
	copied, sum, cleanup, err := privateExecutableCopy(pin.Command[0])
	defer cleanup()
	switch {
	case err != nil:
		return notEvaluated("checker_unavailable", "the pinned rules checker cannot be run: "+cli.SafeError(err))
	case sum != pin.SHA256:
		return notEvaluated("checker_changed", "the rules checker changed since it was pinned"+rePinHint)
	}
	rulesBeforeExec()
	timeout, err := cli.RulesTimeout(pin.Timeout)
	if err != nil {
		return notEvaluated("checker_unavailable", cli.SafeError(err))
	}
	// The files are read before the checker's own time starts, so a slow read
	// never leaves the checker none.
	arguments := pin.Command[1:]
	var kept *agentact.RulesInput
	if keep {
		arguments, kept = keptArguments(arguments, filepath.Dir(copied), input)
	}
	run := func(args []string) (stdout, stderr bytes.Buffer, timedOut bool, err error) {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, copied, args...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
		cmd.Stdin = bytes.NewReader(input)
		cmd.Stdout, cmd.Stderr = &limitedWriter{w: &stdout, n: cli.RulesMaxOutput}, &limitedWriter{w: &stderr, n: 4096}
		cli.KillGroupOnCancel(cmd)
		cmd.WaitDelay = time.Second
		err = cmd.Run()
		return stdout, stderr, ctx.Err() == context.DeadlineExceeded, err
	}
	// Right after the subcommand, ahead of any "--". The arguments kept for a
	// re-run (keptArguments) never carry it.
	subcommand := 0
	if askMatched {
		subcommand = matchedSubcommand(pin.Command[1:])
	}
	asked := subcommand > 0
	var stdout, stderr bytes.Buffer
	var timedOut bool
	if asked {
		stdout, stderr, timedOut, err = run(slices.Concat(arguments[:subcommand], []string{matchedFlag}, arguments[subcommand:]))
		// A checker that does not know the flag refuses its arguments; any
		// other failure is the check's own answer.
		if err != nil && !timedOut && isUsageRefusal(stderr.String(), err) {
			asked = false
		}
	}
	if !asked {
		stdout, stderr, timedOut, err = run(arguments)
	}
	// A checker from before agent_effort refuses the whole input, and would
	// evaluate no rule: the pinned command runs once more without the member,
	// and the input kept is the bytes that run read.
	if err != nil && !timedOut && agentEffortRefused.MatchString(strings.TrimSpace(stderr.String())) {
		if without, had := withoutAgentEffort(input); had {
			input = without
			if kept != nil {
				kept.Input = input
			}
			args := arguments
			if asked {
				args = slices.Concat(arguments[:subcommand], []string{matchedFlag}, arguments[subcommand:])
			}
			stdout, stderr, timedOut, err = run(args)
		}
	}
	switch {
	case timedOut:
		return notEvaluated("timeout", "the rules checker did not answer within "+timeout.String())
	case err != nil:
		why := strings.TrimSpace(stderr.String())
		if why == "" {
			why = err.Error()
		}
		return notEvaluated("refused", "the rules checker refused the record: "+firstLine(why))
	}
	result, err := parseExternalCheck(stdout.Bytes())
	if err != nil {
		return notEvaluated("unreadable", "the rules checker's answer could not be read: "+err.Error())
	}
	if pinned := pin.ForRole(role).PinnedDigests(); len(pinned) > 0 && !slices.Contains(pinned, result.DefinitionDigest) {
		return notEvaluated("ruleset_changed", "the ruleset changed since it was pinned ("+result.RulesetID+" reports another definition digest)"+rePinHint)
	}
	rules := dealRules{Status: "evaluated", RulesetID: result.RulesetID, Kind: pin.Kind, DefinitionDigest: result.DefinitionDigest, CheckerSHA256: pin.SHA256,
		Verdict: result.Verdict, Tier: result.Tier, Grade: result.Grade, Findings: result.Findings, History: history, Input: kept}
	if asked {
		rules.Matched = matchedCapsuleID(stdout.Bytes())
	}
	// The notice is read only from the run that was given cards (receivedNotice).
	if result.Notice != nil {
		rules.Notice = result.Notice.Line
	}
	return rules
}

// matchedCapsuleID is the first finding's matched_capsule_id in an output
// parseExternalCheck accepted, "" when none has one. It is read apart from
// dealRulesFinding, which is sealed.
func matchedCapsuleID(out []byte) string {
	var r struct {
		Findings []struct {
			Matched string `json:"matched_capsule_id"`
		} `json:"findings"`
	}
	if json.Unmarshal(out, &r) != nil {
		return ""
	}
	for _, f := range r.Findings {
		if f.Matched != "" {
			return f.Matched
		}
	}
	return ""
}

// matchedDealLine names the person's own earlier deal behind a matched id,
// from the history that was sent: "" when the id was not sent or nothing but
// the date can be said. It is shown, never sealed or shared.
func (s *dealSession) matchedDealLine(ctx context.Context, history *dealRulesHistory, matched string) string {
	if history == nil || matched == "" {
		return ""
	}
	sent, ok := history.sent[matched]
	if !ok {
		return ""
	}
	// The earlier deal may be with another seller: read it in its own store.
	if on, err := s.sellersOn(); err != nil {
		return ""
	} else if on {
		if s, err = s.storeOfDeal(ctx, sent.deal); err != nil {
			return ""
		}
	}
	// Read without loading the deal: the check is working on its own.
	var events []sealedEvent
	if sent.v1 {
		var err error
		if events, err = s.v1Events(ctx, sent.deal); err != nil {
			return ""
		}
	} else {
		steps, err := s.index.steps(ctx, stepFilter{DealID: sent.deal})
		if err != nil {
			return ""
		}
		for _, st := range steps {
			var ev dealEvent
			if json.Unmarshal([]byte(st.Local), &ev) != nil {
				return ""
			}
			events = append(events, sealedEvent{CapsuleID: st.CapsuleID, Event: ev})
		}
	}
	if len(events) == 0 || events[0].Event.Open == nil {
		return ""
	}
	for _, se := range events {
		if act := se.Event.Act; se.CapsuleID == sent.id && act != nil {
			open := *events[0].Event.Open
			currency := act.Currency
			if currency == "" {
				currency = open.Terms.Currency
			}
			return earlierDealLine(*act, actPayee(events, sent.id), currency, sent.at, cli.Clock())
		}
	}
	return ""
}

// actPayee is who an act was with: the one it names, or else the one the check
// it rests on read; "" when neither says.
func actPayee(events []sealedEvent, actID string) string {
	var named string
	for _, se := range events {
		if act := se.Event.Act; se.CapsuleID == actID && act != nil {
			named = act.Payee
		}
	}
	if named != "" {
		return named
	}
	snapshot := v1ActCheck(events, actID)
	for i, se := range events {
		if sn := se.Event.Snapshot; se.CapsuleID == snapshot && sn != nil {
			state, err := foldDeal(events[:i])
			if err != nil {
				return ""
			}
			who := state.who
			if sn.Who != nil {
				who = overlayWho(who, *sn.Who)
			}
			// The payee first, as the pay card says it.
			if who.Payee != "" {
				return who.Payee
			}
			return who.Name
		}
	}
	return ""
}

// earlierDealLine is the words Sherlock2 approved for it (evidencebook#1474):
// "The earlier one, in another deal: $60 to Lamp Shop, Oct 21."
func earlierDealLine(act dealAct, payee, currency string, at, now time.Time) string {
	var what string
	if act.AmountMinor != nil {
		what = spokenMoney(*act.AmountMinor, currency)
		if payee != "" {
			what += " to " + payee
		}
	} else if payee != "" && act.Action == "pay" {
		what = actionNames[act.Action] + " " + payee
	} else if payee != "" {
		what = actionNames[act.Action] + " with " + payee
	}
	if what == "" {
		return ""
	}
	at, layout := at.Local(), "Jan 2"
	if at.Year() != now.Local().Year() {
		layout = "Jan 2, 2006"
	}
	return "The earlier one, in another deal: " + what + ", " + at.Format(layout) + "."
}

var privateCopyBufPool = sync.Pool{New: func() any { b := make([]byte, 256*1024); return &b }}

// privateExecutableCopy reads the executable at path once (under a trusted
// plugin root), hashes those bytes and writes them to a new file in a private
// directory: the copy runs, so what runs is what was hashed. cleanup removes
// it.
func privateExecutableCopy(path string) (copied, sum string, cleanup func(), err error) {
	cleanup = func() {}
	checked, err := cli.CheckedTrustedPath(path)
	if err != nil {
		return "", "", cleanup, err
	}
	// Read the checked path, not path: a link swapped after the check
	// reaches nothing copied.
	f, err := os.Open(checked)
	if err != nil {
		return "", "", cleanup, err
	}
	defer f.Close()
	base := ""
	if cache, e := os.UserCacheDir(); e == nil {
		// Under the user's cache, not the system temp directory, which may
		// not allow running files.
		base = filepath.Join(cache, "capsulectl")
		if e = os.MkdirAll(base, 0o700); e != nil {
			base = ""
		}
	}
	dir, err := os.MkdirTemp(base, "rules-checker-")
	if err != nil {
		return "", "", cleanup, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	copied = filepath.Join(dir, filepath.Base(path))
	out, err := os.OpenFile(copied, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return "", "", cleanup, err
	}
	bufp := privateCopyBufPool.Get().(*[]byte)
	defer privateCopyBufPool.Put(bufp)
	h := sha256.New()
	n, err := io.CopyBuffer(io.MultiWriter(out, h), io.LimitReader(f, cli.RulesMaxExecutable+1), *bufp)
	closeErr := out.Close()
	if err != nil {
		return "", "", cleanup, err
	}
	if n > cli.RulesMaxExecutable {
		return "", "", cleanup, errors.New("the rules checker is larger than 256 MiB")
	}
	if closeErr != nil {
		return "", "", cleanup, closeErr
	}
	return copied, hex.EncodeToString(h.Sum(nil)), cleanup, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// limitedWriter keeps at most n bytes.
type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		keep := p
		if len(keep) > l.n {
			keep = keep[:l.n]
		}
		l.n -= len(keep)
		if _, err := l.w.Write(keep); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// sealableRules is r, or, when what the checker said cannot be sealed (it
// would carry a phone number, an email address, a counterparty's details or
// a word a record may not carry), the rules not evaluated: the check pauses
// and says why, and is sealed. A checker's answer never fails the check.
func sealableRules(r dealRules, localValues []string) dealRules {
	if r.Status != "evaluated" {
		return r
	}
	body, err := rulesBody(r)
	if err == nil {
		err = scanRecord(map[string]interface{}{"body": map[string]interface{}{"rules": body}}, localValues)
	}
	if err == nil {
		return r
	}
	why := cli.SafeError(err)
	if i := strings.Index(why, "refusing to seal: "); i >= 0 {
		why = why[i+len("refusing to seal: "):]
	}
	return dealRules{Status: "not_evaluated", Cause: "unreadable", CheckerSHA256: r.CheckerSHA256,
		Reason: "the rules checker's answer could not be sealed (" + why + ")", ReceivedHistory: r.ReceivedHistory}
}

// rulesDeclaredNotMeasured is the reason a checker gives for a rule its
// ruleset declares and it does not measure (verdict not_evaluable, naming no
// check). Such a rule never moves the verdict, so it is said quietly beside
// it, never as a difference or a warning. Any other not_evaluable is a rule
// the checker could not evaluate on this record, and stays a difference.
const rulesDeclaredNotMeasured = "declared, not measured"

// isDeclaredRule says f is a rule the ruleset declares and no check
// measures. It names no check: the sealed finding carries no reason, so a
// verifier tells a declared rule from a measured one by its check alone
// (xdealv1.RulesUnevaluated). This reads both, so the two differ only on a
// finding that names no check with another reason: the check pauses on it
// and the verifier reads it as declared, the fail-closed direction
// (Sherlock2, u250, ops evidence-network/inbox.md:704, 2026-11-26, condition 1).
func isDeclaredRule(f dealRulesFinding) bool {
	return f.Verdict == "not_evaluable" && f.Reason == rulesDeclaredNotMeasured && f.Check == ""
}

// acceptanceRuleVerdict is how the user's rules decided the rule that
// releases a seller's details on the buyer's acceptance
// (seller.release_on_acceptance, s13): "fail", "not_evaluable", or "" when
// it passed or was not reported. Only then can the card speak of the
// acceptance, and only a fail can be the cause of a deny (capsule-engine#179).
func acceptanceRuleVerdict(r *dealRules) string {
	if r == nil || r.Status != "evaluated" {
		return ""
	}
	verdict := ""
	for _, f := range r.Findings {
		if isDeclaredRule(f) || (f.Verdict != "fail" && f.Verdict != "not_evaluable") {
			continue
		}
		// Under a deny, a rule that only asks is not why it stopped
		// (actionstate#3937).
		if r.Verdict == "deny" && f.Verdict == "fail" && f.Disposition == "ask" {
			continue
		}
		name, _, _ := strings.Cut(f.Check, "/")
		if name == "release_on_acceptance" || strings.HasSuffix(name, ".release_on_acceptance") {
			if f.Verdict == "fail" {
				return "fail"
			}
			verdict = f.Verdict
		}
	}
	return verdict
}

// oneCommitmentRule names a ruleset's one-commitment-per-sale rule.
const oneCommitmentRule = "s11-one-commitment-per-sale"

// oneBuyerVerdict says whether the one-commitment rule failed, and whether no
// other measured rule that refuses on its own did: one that only asks is not a
// second reason for the refusal.
func oneBuyerVerdict(r *dealRules) (failed, alone bool) {
	if r == nil || r.Status != "evaluated" {
		return false, false
	}
	others := false
	for _, f := range r.Findings {
		if isDeclaredRule(f) || recordedOnly(r, f) || f.Verdict != "fail" {
			continue
		}
		// One that only asks is neither why it stopped nor a second reason
		// (actionstate#3937).
		switch {
		case f.Disposition == "ask":
		case strings.Contains(f.ID, oneCommitmentRule):
			failed = true
		default:
			others = true
		}
	}
	return failed, failed && !others
}

// declaredRules are the ids of the rules the ruleset declares and the checker
// does not measure.
func declaredRules(r *dealRules) []string {
	var ids []string
	if r == nil || r.Status != "evaluated" {
		return nil
	}
	for _, f := range r.Findings {
		if isDeclaredRule(f) {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

// ruleCauses are what flagged an evaluated check, each in the words the
// checker gave (its reason, else its id), in the order it reported them: the
// failing rules, and the rules it could not evaluate, which also move a
// verdict that is not an allow (rulesDifferences) and are said as such.
// Under an allow only a rule it could not evaluate flags the check
// (unevaluatedUnderAllow), so only those are named. Declared rules are never
// among them: they take no part in the verdict.
func ruleCauses(r *dealRules) []string {
	if r == nil || r.Status != "evaluated" {
		return nil
	}
	var causes []string
	for _, f := range r.Findings {
		if isDeclaredRule(f) || recordedOnly(r, f) || f.Verdict != "fail" && f.Verdict != "not_evaluable" || r.Verdict == "allow" && f.Verdict != "not_evaluable" {
			continue
		}
		cause := strings.TrimSpace(shownReason(f.Reason))
		if cause == "" {
			cause = f.ID
		}
		if f.Verdict == "not_evaluable" {
			cause += " (could not be checked)"
		}
		causes = append(causes, cause)
	}
	return causes
}

// declaredRulesLine says them, by each id's short form (its first part, when
// the id is a numbered rule such as r14-...), as the receipt's not-yet-checked
// note continues: "r14, r24, r25 (in the ruleset, not measured by this
// checker)".
func declaredRulesLine(ids []string) string {
	short := make([]string, len(ids))
	for i, id := range ids {
		short[i] = id
		if head, _, ok := strings.Cut(id, "-"); ok && numberedRule.MatchString(head) {
			short[i] = head
		}
	}
	return strings.Join(short, ", ") + " (in the ruleset, not measured by this checker)"
}

var numberedRule = regexp.MustCompile(`^[a-z]{0,3}[0-9]{1,4}$`)

// ruleSellerCommitUnchecked is the hold on a seller's commit whose selling rules could not be checked
// (#2680): a sale's one rule that stops the same item being sold twice (s11) did not run, so no yes
// is offered. Offers keep the pause; declining a buyer or closing a thread is not a commit.
const ruleSellerCommitUnchecked = "seller_commit_unchecked"

// sellerCommitRefusal is the difference that refuses a seller's commit when its rules were not
// checked, for every cause (a changed or unavailable checker, a timeout, a refusal, an unreadable
// answer, a changed ruleset) and when the checker ran but could not evaluate the one-commitment
// rule. It is nil for any other action or role, and for a profile with no checker (not configured).
// cause is "" when the checker ran. Pins with and without a protocol take the same path.
func sellerCommitRefusal(w cli.Wording, action, role string, r *dealRules) (d *dealDifference, cause string) {
	if action != "commit" || role != dealRoleSeller || r == nil {
		return nil, ""
	}
	say := func(key string, v cli.V) *dealDifference {
		return &dealDifference{Question: "safety", Rule: ruleSellerCommitUnchecked, Text: w.Line(key, v)}
	}
	switch r.Status {
	case "not_evaluated":
		switch r.Cause {
		case "checker_changed":
			return say("card.deny.commit.unchecked_checker", nil), r.Cause
		case "ruleset_changed":
			return say("card.deny.commit.unchecked_ruleset", nil), r.Cause
		}
		return say("card.deny.commit.unchecked_other", cli.V{"reason": strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(r.Reason, rePinHint)), "."), ";")}), r.Cause
	case "evaluated":
		for _, f := range r.Findings {
			if f.Verdict == "not_evaluable" && strings.Contains(f.ID, oneCommitmentRule) {
				return say("card.deny.commit.unchecked_rule", nil), "rule_not_evaluated"
			}
		}
	}
	return nil, ""
}

// rePinHint ends a sealed not-checked reason that a re-pin fixes.
const rePinHint = "; re-pin it with deal pin --rules-checker FILE (profile update --rules-checker FILE for a check plugin)"

// everydayUnnamed are the rows of asg/everyday that may name no check: the
// rules it declares (r14, r24, r25), the rules whose pack records a missing
// fact only (r07, r10, r19, r21, r22, r26) and the engine's own marker row.
// Which missing fact is only recorded is the pack's, applied by the engine and
// pinned by its definition digest, not repeated here. A constant: neither the
// engine's result nor the pinned engine module carries the list. It mirrors
// asg/everyday 0.3.11 (engine/go/packs/everyday-0.3.11/pack-source.yaml) and,
// for r28 (the agent's notes unreadable), 0.3.12;
// TestEverydayUnnamedMirrorsThePack fails when a pack's list differs.
var everydayUnnamed = []string{"r14-", "r24-", "r25-", "r07-", "r10-", "r19-", "r21-", "r22-", "r26-", "r28-"}

// everydayUnnamedFor is everydayUnnamed for one pack: from 0.4.0 r24 and r25
// are measured, so their findings always name their check.
func everydayUnnamedFor(rulesetID string) []string {
	if v, ok := strings.CutPrefix(rulesetID, everydayRuleset+"0."); !ok || strings.HasPrefix(v, "3.") {
		return everydayUnnamed
	}
	return slices.DeleteFunc(slices.Clone(everydayUnnamed), func(p string) bool { return p == "r24-" || p == "r25-" })
}

// dealIDConflictRow is capsule-engine's guard.DealIDConflictRow.
const dealIDConflictRow = "deal_id_conflict"

// checkerUnnamed refuses an answer of asg/everyday 0.3.11 or later that leaves
// a not_evaluable finding without its check where the pack does not allow it,
// or that names a disposition on one (x-deal PROFILE §8; actionstate#2875). A
// verifier reads a finding without a check as one that asks for nothing, so
// such an answer is never sealed.
func checkerUnnamed(out []byte) error {
	var r struct {
		RulesetID string             `json:"ruleset_id"`
		Findings  []dealRulesFinding `json:"findings"`
	}
	if json.Unmarshal(out, &r) != nil || !recordsMissingFacts(r.RulesetID) {
		return nil
	}
	for _, f := range r.Findings {
		if f.Verdict != "not_evaluable" || f.Check != "" {
			continue
		}
		listed := f.ID == dealIDConflictRow || slices.ContainsFunc(everydayUnnamedFor(r.RulesetID), func(p string) bool { return strings.HasPrefix(f.ID, p) })
		if f.Disposition != "" || !listed {
			return fmt.Errorf("its finding %s names no check, and the ruleset does not only declare or record it", f.ID)
		}
	}
	return nil
}

// recordsMissingFacts reports whether rulesetID is asg/everyday 0.3.11 or
// later, 0.4.0 and on included.
func recordsMissingFacts(rulesetID string) bool {
	version, found := strings.CutPrefix(rulesetID, everydayRuleset+"0.")
	minor, patch, cut := strings.Cut(version, ".")
	m, err := strconv.Atoi(minor)
	n, perr := strconv.Atoi(patch)
	if !found || !cut || err != nil || perr != nil || strconv.Itoa(m) != minor || strconv.Itoa(n) != patch || n < 0 {
		return false
	}
	return m > 3 || m == 3 && n >= everydayRecordsFrom
}

// everydayRecordsFrom is the first everyday pack that says itself which
// unevaluated rules ask: it gives those a disposition and leaves the ones it
// only records without one (actionstate#2875).
const everydayRecordsFrom = 11

// recordOnlyCheck is the check whose failure the ruleset only records
// (capsule-engine's guard recordOnly): it carries no disposition.
const recordOnlyCheck = "effort_recorded/"

// recordedOnly reports whether f is a rule left unevaluated that the ruleset
// only records, or a record-only check's failure: it holds nothing and is no
// reason on a card. An overall verdict of not_evaluable holds whatever its
// findings say.
func recordedOnly(r *dealRules, f dealRulesFinding) bool {
	if f.Verdict == "fail" && f.Disposition == "" && strings.HasPrefix(f.Check, recordOnlyCheck) {
		return true
	}
	if f.Verdict != "not_evaluable" || f.Check != "" || f.Disposition != "" || r.Verdict == "not_evaluable" {
		return false
	}
	return recordsMissingFacts(r.RulesetID)
}

// rulesDifferences are the differences the rules add to a check: a deny, an
// escalation, a rule left unevaluated, or a checker that could not answer.
// An allow adds none unless a measured rule was left unevaluated; a profile
// with no checker adds none.
func rulesDifferences(r *dealRules) []dealDifference {
	if r == nil {
		return nil
	}
	if historyAloneDeny(r) {
		// Read as the escalation condition 1 allows, with a line saying why.
		asked := *r
		asked.Verdict = effectiveRulesVerdict(r)
		return append(rulesDifferences(&asked), dealDifference{Question: "safety", Rule: "rules_escalate", Text: historyAloneText})
	}
	if r.Status == "not_evaluated" {
		return []dealDifference{{Question: "safety", Rule: "rules_not_checked", Text: "Your rules were not checked: " + r.Reason}}
	}
	if r.Status != "evaluated" {
		return nil
	}
	if r.Verdict == "allow" {
		return unevaluatedUnderAllow(r)
	}
	failing := 0
	for _, f := range r.Findings {
		if !isDeclaredRule(f) && !recordedOnly(r, f) && f.Verdict == "fail" {
			failing++
		}
	}
	var out []dealDifference
	for _, f := range r.Findings {
		if isDeclaredRule(f) {
			// Declared by the ruleset, not measured by this checker: it
			// never moves the verdict, so it is never a difference.
			continue
		}
		if f.Verdict != "fail" && f.Verdict != "not_evaluable" || recordedOnly(r, f) {
			continue
		}
		// The Rule token is the overall verdict's (settleCheck reads it);
		// the label is the finding's own: under a deny, a rule that only asks
		// still reads as asking (capsule-cli#341).
		rule := "rules_" + r.Verdict
		text := fmt.Sprintf("%s: %s", f.ID, f.Reason)
		if len(f.Limit) > 0 || len(f.Value) > 0 {
			text += fmt.Sprintf(" (limit %s; value %s)", compactJSON(f.Limit), compactJSON(f.Value))
		}
		switch {
		case r.Verdict != "deny" && r.Verdict != "escalate":
			rule, text = "rules_not_evaluable", "Your rules were not fully checked: "+text
		case f.Verdict == "not_evaluable":
			text = "Your rules were not fully checked: " + text
		case r.Verdict == "deny" && (f.Disposition == "deny" || f.Disposition == "" && failing == 1):
			// One failing rule under a deny is the rule that denies.
			text = "Not allowed by your rules: " + text
		case f.Disposition == "ask", r.Verdict == "escalate":
			// An escalation has no rule that denies.
			text = "Your rules ask for approval: " + text
		default:
			// A deny whose checker does not say which rule denies.
			text = "Flagged by your rules: " + text
		}
		out = append(out, dealDifference{Question: "safety", Rule: rule, Field: findingField(f.ID), Text: text})
	}
	if len(out) == 0 {
		// A verdict with no failing finding named: still not an allow.
		rule := map[string]string{"deny": "rules_deny", "escalate": "rules_escalate"}[r.Verdict]
		if rule == "" {
			rule = "rules_not_evaluable"
		}
		out = append(out, dealDifference{Question: "safety", Rule: rule, Text: "Your rules (" + r.RulesetID + "): " + r.Verdict})
	}
	return out
}

// unevaluatedUnderAllow are the differences of an allow: one
// rules_not_evaluable per measured rule the checker could not evaluate. A cap
// that cannot be evaluated never allows, whatever the checker's overall
// verdict says, so the check pauses for the person (u503; Sherlock2's ruling
// u249, ops evidence-network/inbox.md:703, 2026-11-26; evidencebook#982), and a standing intent never approves it.
func unevaluatedUnderAllow(r *dealRules) []dealDifference {
	var out []dealDifference
	for _, f := range r.Findings {
		if f.Verdict != "not_evaluable" || isDeclaredRule(f) || recordedOnly(r, f) {
			continue
		}
		text := fmt.Sprintf("Your rules were not fully checked: %s: %s", f.ID, f.Reason)
		out = append(out, dealDifference{Question: "safety", Rule: "rules_not_evaluable", Field: findingField(f.ID), Text: text})
	}
	return out
}

// historyAloneText says why a deny reads as a question: the counterparty's
// History alone never decides no (D1 condition 1).
const historyAloneText = "Your rules would refuse this only because of the counterparty's History, which never refuses on its own: you decide"

// effectiveRulesVerdict is the rules verdict a check acts on: the checker's,
// except a deny History alone caused, which asks (escalate).
func effectiveRulesVerdict(r *dealRules) string {
	switch {
	case r == nil:
		return ""
	case historyAloneDeny(r):
		return "escalate"
	}
	return r.Verdict
}

// historyAloneDeny is whether r is a deny the checker gave only given the
// counterparty's History.
func historyAloneDeny(r *dealRules) bool {
	return r.Verdict == "deny" && r.ReceivedHistory != nil && r.ReceivedHistory.AloneDeny
}

func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "not stated"
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return "not stated"
	}
	return b.String()
}

var findingFieldChars = regexp.MustCompile(`[^a-z0-9_]+`)

// findingField is a finding's id as a difference field (lowercase, a-z0-9_).
func findingField(id string) string {
	f := strings.Trim(findingFieldChars.ReplaceAllString(strings.ToLower(id), "_"), "_")
	if f == "" || f[0] < 'a' || f[0] > 'z' {
		f = "rule_" + f
	}
	return f
}

// rulesInput is what a rules checker reads on stdin, one
// external-check-input/v0 object: the record (the sealed capsule of the step
// about to be checked, with its disclosed agent_input, whose body is what is
// about to happen) and the history (the profile's earlier sealed acts with an
// amount, from every deal, in the same shape), as data. capsulectl names no
// rule: a checker with a limit over a rolling window evaluates it over the
// history, and reports it not_evaluable when that is not enough.
//
// In a typed deal it also carries task_authority_record: the whole sealed
// task-authority record the check's task_authority_ref names, exactly as
// sealed (SHA-256 of its JCS bytes is the ref's digest; its plan is at
// body), so a checker recomputes the binding before it reads the plan: the
// opening one, or the version the user confirmed later (a confirm_limits
// approval, sealed as a task-authority record in typed records). It is
// absent when the task authority in force is not a task-authority record
// (an x-deal-v0 deal), and in a deal with none.
func (s *dealSession) rulesInput(ctx context.Context, capsuleID string, events []sealedEvent) ([]byte, *dealRulesHistory, error) {
	var record map[string]interface{}
	var err error
	if s.v1 {
		// A v1 deal seals no v0 Capsule: the checker gets the v0-shaped
		// record built from the local snapshot (xdealv1-write-path §12 item 6).
		var checked []sealedEvent
		if checked, err = s.withAgreedRecourse(ctx, capsuleID, events); err == nil {
			record, err = s.v1CapsuleWithInput(capsuleID, checked)
		}
	} else {
		record, err = s.capsuleWithInput(ctx, capsuleID)
	}
	if err != nil {
		return nil, nil, err
	}
	if record == nil {
		return nil, nil, errors.New("the checked step's record is not retained")
	}
	history, scope, err := s.rulesHistory(ctx)
	if err != nil {
		return nil, nil, err
	}
	// The payee keyed per profile, as the check's companion seals it: a
	// rule keyed on who was paid before reads one merchant as one payee
	// across the profile's deals.
	for _, se := range events {
		if cp := se.Event.CounterpartyProfile; se.Event.Kind == "counterparty_profile" && cp != nil && cp.Check == capsuleID {
			record["counterparty_profile"] = counterpartyProfileBlock(cp.Payee)
		}
	}
	// proposal_at: on a seller's commit resting on an accepted offer, when
	// that offer was made; on an offer answering the buyer's message, when
	// that message was sent (deal_proposal.go). A rule holds the proposal to
	// its expiry.
	if at, err := s.acceptedProposalAt(ctx, capsuleID, events); err != nil {
		return nil, nil, err
	} else if at != "" {
		record["proposal_at"] = at
	}
	if at, err := s.answeredProposalAt(ctx, capsuleID, events); err != nil {
		return nil, nil, err
	} else if at != "" {
		record["proposal_at"] = at
	}
	// deal_claims: where the user sells, what the agent stated to the buyer
	// earlier in this deal (a condition, a warranty), so a rule on a required
	// disclosure finds a statement made before the offer. The words stay a
	// commitment: the claim record's own values, never its text.
	claims, err := s.dealClaimsInput(ctx, capsuleID, events)
	if err != nil {
		return nil, nil, err
	}
	if len(claims) > 0 {
		record["deal_claims"] = claims
	}
	// representing_opening: on a represent check, the words the agent is
	// about to tell the buyer, with their nonce, so a seller ruleset judges
	// the words themselves; the sealed record keeps only their commitment.
	for _, se := range events {
		if sn := se.Event.Snapshot; se.CapsuleID == capsuleID && sn != nil && sn.Representing != nil {
			record["representing_opening"] = map[string]interface{}{"nonce": se.Event.Nonces["representing_text"], "text": sn.Representing.Text}
		}
	}
	// party_role: the side of the deal the user is on, as its opening intent
	// sealed it (buyer when it names none), sent on every check, always
	// explicit, so a checker selects its rules without inferring the side.
	input := map[string]interface{}{"schema": cli.ExternalCheckInput, "party_role": dealRole(events), "record": record, "history": history,
		"history_scope": map[string]interface{}{"days": scope.Days, "max_records": rulesHistoryMax, "complete": scope.Complete}}
	// rules_pin: on a profile that pins rules per role, the acting role's pin
	// alone (never the other role's), so the checker selects the pack and
	// digests the profile means for this side. Absent without roles, so a
	// profile without them sends what it sent before.
	if pin := rulesPin(s.p.RulesChecker, dealRole(events)); pin != nil {
		input["rules_pin"] = pin
	}
	// offer: on a v1 seller's commit check, the offer the deal was opened on
	// (v1OfferInput). Left out when the deal's offer is not held, so the rule
	// reads not_evaluable and the check still runs.
	if offer, err := s.v1OfferInput(ctx, capsuleID, events); err != nil {
		return nil, nil, err
	} else if offer != nil {
		input["offer"] = offer
	}
	if task := taskAuthorityAt(events, ""); task != "" {
		for _, se := range events {
			if se.Digest == task && (se.Event.Kind == "task_authority" || se.Event.Approval != nil) {
				ta, err := s.stepCapsule(ctx, se.CapsuleID, events)
				if err != nil {
					return nil, nil, err
				}
				if record, ok := ta["agent_input"].(map[string]interface{}); ok && record["type"] == dealprofile.TypeTaskAuthority {
					input["task_authority_record"] = record
				}
			}
		}
	}
	opening, err := dealBoundsOpening(events)
	if err != nil {
		return nil, nil, err
	}
	if opening != nil {
		input["commercial_bounds_opening"] = opening
	}
	// On a sale's thread, the sale's item reference, in the clear for this
	// device's own checker only: equal across the sale's threads, so a rule
	// can hold the sale to one accepted commitment. No record carries it.
	if item := events[0].Event.Open.ItemRef; item != "" {
		input["item_ref"] = item
	}
	if dealID := s.checkedCommitDeal(capsuleID, events); dealID != "" {
		if err := s.setCheckItemRef(ctx, dealID, input, history, scope.sent); err != nil {
			return nil, nil, err
		}
	}
	// agent_effort: on a buyer's deal, what the agent's notes held before this
	// check (agentEffortOf). A seller's deal sends none.
	if dealRole(events) == dealRoleBuyer {
		input[agentEffortMember] = agentEffortOf(capsuleID, events)
	}
	raw, err := json.Marshal(input)
	return raw, scope, err
}

// agentEffortMember is the checker input's account of the agent's own notes
// (x-deal PROFILE §8).
const agentEffortMember = "agent_effort"

// agentEffort is that member: booleans alone, never the notes' words. The
// tool never sets journal_unreadable: a deal whose steps cannot be read fails
// the check before any input is built.
type agentEffort struct {
	Searched          bool `json:"searched"`
	OptionsListed     bool `json:"options_listed"`
	RecommendedBought bool `json:"recommended_bought"`
}

// agentEffortOf reads the agent's moves up to the check capsuleID, since the
// purchase before it: a payment, or an earlier action of the check's own kind,
// ends a purchase, while an order and then its payment are one. recommended_bought is whether the latest recommendation names the item that
// check is about.
func agentEffortOf(capsuleID string, events []sealedEvent) agentEffort {
	var out agentEffort
	recommended, item, action := "", "", ""
	for _, se := range events {
		if sn := se.Event.Snapshot; se.CapsuleID == capsuleID && sn != nil {
			action = sn.Action
		}
	}
	for _, se := range events {
		if purchaseAct(events, se.Event) && (se.Event.Act.Action == "pay" || se.Event.Act.Action == action) {
			out, recommended = agentEffort{}, ""
		}
		if m := se.Event.AgentMove; m != nil {
			switch m.Move {
			case moveSearched:
				out.Searched = true
			case moveOptions:
				out.OptionsListed = true
			case moveRecommended:
				recommended = m.Item
			}
		}
		if se.CapsuleID == capsuleID {
			if sn := se.Event.Snapshot; sn != nil && sn.Terms != nil {
				item = sn.Terms.Item
			}
			break
		}
	}
	if item == "" {
		// A check that states no item is about the deal's item as it stood at
		// the check, a change since the agreement included.
		upto := events
		if i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.CapsuleID == capsuleID }); i >= 0 {
			upto = events[:i+1]
		}
		if state, err := foldDeal(upto); err == nil {
			item = state.terms.Item
		}
	}
	out.RecommendedBought = recommended != "" && sameItemName(recommended, item)
	return out
}

// agentEffortRefused is the whole refusal of a checker whose input schema does
// not have agent_effort: one failure, an unknown member at the top. A checker
// that has it and refuses its content fails below "/". The second form is
// the Action State plugin 0.0.19's (actionstate#4064).
var agentEffortRefused = regexp.MustCompile(`^(?:(?:[a-z-]+: )*external-check-input-v0\.schema\.json: does not validate|capsulectl actionstate: external-check-input-v0\.schema\.json: the input does not validate): at '/': additionalProperties$`)

// withoutAgentEffort is input with agent_effort left out, and whether it had
// one.
func withoutAgentEffort(input []byte) ([]byte, bool) {
	var doc map[string]json.RawMessage
	if json.Unmarshal(input, &doc) != nil || doc[agentEffortMember] == nil {
		return input, false
	}
	delete(doc, agentEffortMember)
	out, err := json.Marshal(doc)
	if err != nil {
		return input, false
	}
	return out, true
}

// withAgreedRecourse is events with the checked pay step's recourse read over
// what the deal already agreed (actionstate#2875), for the checker's input
// only: no record is sealed from it.
func (s *dealSession) withAgreedRecourse(ctx context.Context, capsuleID string, events []sealedEvent) ([]sealedEvent, error) {
	for i, se := range events {
		sn := se.Event.Snapshot
		if se.CapsuleID != capsuleID || sn == nil || sn.Action != "pay" {
			continue
		}
		state, err := foldDeal(events[:i])
		if err != nil {
			return nil, err
		}
		recourse := state.wayToPay()
		if sn.Recourse != nil {
			recourse = overlayRecourse(recourse, *sn.Recourse)
		}
		recourse = recourse.onItsRail()
		// The stricter of what was said, as the card is judged.
		if use, rail, both := stricterWay(s.waysSaid(ctx, se.Event.DealID, events[:i]), recourse); rail != "" || both {
			recourse = use
		}
		snap := *sn
		snap.Recourse = &recourse
		out := slices.Clone(events)
		out[i].Event.Snapshot = &snap
		return out, nil
	}
	return events, nil
}

// v1OfferInput is the external-check input's `offer` on the check of an
// x-deal-v1 seller's commit, and of a buyer's payment that the offer they
// agreed to lists two or more times: {"digest", "record"}, the offer this deal was
// opened on, as sealed. The record is the whole sealed propose record, and
// digest is its record digest (xdealv1.Digest), so a checker recomputes the
// digest before it reads the terms at record.body.terms and compares the
// commit with them.
//
// A v1 deal's events hold no offer snapshot (an offer on v1 is `deal offer`,
// a journal record), so offerAccepted does not apply: the offer is the one
// the holder's own agreement cites, else the deal's offer_digest. A deal id
// can hold two received offers (deal_v1 keeps the first, deal_v1_offers
// both), and `deal agree` may cite the second, so the agreement decides.
// nil on an x-deal-v0 deal, any other buyer's payment or action, and when the
// offer is not held (the rule then reads not_evaluable).
func (s *dealSession) v1OfferInput(ctx context.Context, checked string, events []sealedEvent) (map[string]interface{}, error) {
	role, action := dealRole(events), "commit"
	if role == dealRoleBuyer {
		action = "pay"
	}
	dealID := ""
	var snap *dealSnapshot
	for _, se := range events {
		if se.CapsuleID == checked && se.Event.Snapshot != nil && se.Event.Snapshot.Action == action {
			dealID, snap = se.Event.DealID, se.Event.Snapshot
		}
	}
	if !s.v1 || dealID == "" || role != dealRoleSeller && role != dealRoleBuyer {
		return nil, nil
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return nil, err
	}
	digest, agreed := d.OfferDigest, false
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, err
	}
	for _, r := range book {
		if ag, ok := agreeOf(r); ok && ag.Kind == xdealv1.KindAgreement && ag.Offer.Digest != "" {
			if ag.Role != role {
				// The agreement made the holder the other side: the deal opened
				// is not the one this agreement is to.
				return nil, nil
			}
			digest, agreed = ag.Offer.Digest, true
			break
		}
	}
	if digest == "" {
		return nil, nil
	}
	held, err := s.offerByDigest(ctx, digest)
	if err != nil || held == nil {
		return nil, err
	}
	if held.Record.Block.DealID != dealID {
		return nil, nil
	}
	if got, err := xdealv1.Digest(held.Record); err != nil {
		return nil, err
	} else if got != digest {
		return nil, fmt.Errorf("%w: the held offer %s does not hash to its digest", evidencebook.ErrCorrupt, digest)
	}
	// A buyer's only where it lists this payment twice: the one rule that reads it.
	if role == dealRoleBuyer {
		prop, ok := proposeOf(held.Record)
		if !ok || !agreed || snap.AmountMinor == nil || !listsTwice(listedRows(prop), *snap.AmountMinor, paidCurrency(events, snap)) {
			return nil, nil
		}
	}
	return map[string]interface{}{"digest": digest, "record": held.Record}, nil
}

// rulesPin is the external-check input's rules_pin for the role the check
// acts as: the pack its pin names and the definition digests its ruleset must
// report one of (cli.ProfileRulesChecker.ForRole). nil when the profile pins
// no roles, and when that pin names neither.
func rulesPin(r cli.ProfileRulesChecker, role string) map[string]interface{} {
	if len(r.Roles) == 0 {
		return nil
	}
	pin := r.ForRole(role)
	m := map[string]interface{}{}
	if pin.Pack != "" {
		m["pack"] = pin.Pack
	}
	if digests := pin.PinnedDigests(); len(digests) > 0 {
		m["definition_digests"] = digests
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

// acceptedProposalAt is, for the check of a seller's commit, the sealed `at`
// of the offer the commit rests on: the latest offer, accepted, with no
// change of details since (offerAccepted, the commit gate's own reading).
// The value is the offer's proposed-action record's `at` exactly as sealed.
// Empty on a buyer's deal, on any other action, and when no acceptance is in
// force (the commit is then sealed unauthorized, changed_after_acceptance or
// offer_not_accepted).
func (s *dealSession) acceptedProposalAt(ctx context.Context, checked string, events []sealedEvent) (string, error) {
	if dealRole(events) != dealRoleSeller {
		return "", nil
	}
	commit := false
	for _, se := range events {
		if se.CapsuleID == checked && se.Event.Snapshot != nil && se.Event.Snapshot.Action == "commit" {
			commit = true
		}
	}
	if !commit {
		return "", nil
	}
	acceptance, _, _ := offerAccepted(events)
	offer := ""
	for _, se := range events {
		if se.CapsuleID == acceptance && se.Event.Acceptance != nil {
			offer = se.Event.Acceptance.Offer
		}
	}
	if offer == "" {
		return "", nil
	}
	sealed, err := s.stepCapsule(ctx, offer, events)
	if err != nil {
		return "", err
	}
	record, _ := sealed["agent_input"].(map[string]interface{})
	at, _ := record["at"].(string)
	if at == "" {
		return "", errors.New("refusing to check: the accepted offer's sealed record is not on this device, so the rules checker cannot be told when it was made")
	}
	return at, nil
}

// dealClaimsInput are, where the user sells, the deal's agent claims sealed
// before the checked step, in seal order: each as its sealed claim record
// states it (capsule id, record digest, class, source_kind, at,
// text_commitment, and its authority_basis or unchecked). A claim with no class, or sealed with its text in the
// clear (before claims were committed), is left out. None on a buyer's deal.
func (s *dealSession) dealClaimsInput(ctx context.Context, checked string, events []sealedEvent) ([]interface{}, error) {
	if dealRole(events) != dealRoleSeller {
		return nil, nil
	}
	var before int64
	for _, se := range events {
		if se.CapsuleID == checked {
			before = se.Event.N
		}
	}
	var out []interface{}
	for _, se := range events {
		c := se.Event.Claim
		if se.Event.Kind != "claim" || c == nil || c.SourceKind != "agent" || c.Class == "" || (before > 0 && se.Event.N >= before) {
			continue
		}
		sealed, err := s.stepCapsule(ctx, se.CapsuleID, events)
		if err != nil || sealed == nil {
			return nil, err
		}
		record, _ := sealed["agent_input"].(map[string]interface{})
		block, _ := record["x-deal-v0"].(map[string]interface{})
		body, _ := record["body"].(map[string]interface{})
		commitment, _ := body["text_commitment"].(string)
		if block == nil || commitment == "" {
			continue
		}
		entry := map[string]interface{}{
			"capsule_id": se.CapsuleID, "record_digest": se.Digest, "class": body["class"],
			"source_kind": body["source_kind"], "at": block["at"], "text_commitment": commitment,
		}
		// Under the representation rules: what authorized it, as sealed, or
		// that nothing did. A claim sealed in the new shape carries it in its
		// claim_authority step (none yet: pending, so it counts for nothing);
		// an older claim carries it itself.
		verdict := body
		if se.Event.ClaimShape != "" {
			verdict = nil
			for _, later := range events {
				if a := later.Event.ClaimAuthority; later.Event.Kind == "claim_authority" && a != nil && a.Claim == se.CapsuleID {
					authority, err := s.stepCapsule(ctx, later.CapsuleID, events)
					if err != nil || authority == nil {
						return nil, err
					}
					record, _ := authority["agent_input"].(map[string]interface{})
					verdict, _ = record["body"].(map[string]interface{})
				}
			}
		}
		if basis, ok := verdict["authority_basis"]; ok {
			entry["authority_basis"] = basis
		}
		if verdict["unchecked"] == true {
			entry["unchecked"] = true
		}
		out = append(out, entry)
	}
	return out, nil
}

// boundsOpeningInForce is the opening of the floor in force: its
// commercial-bounds/v0 document, the nonce and the bounds_commitment it was
// sealed as. Only the profile's own rules checker, on this device, gets it:
// it checks the opening against the commitment, then reads the floor. Nil,
// with no error, when no floor is in force (the limits in force set no
// floor).
//
// When a floor is in force and its opening cannot be built (the deal's
// limits cannot be read, no opening on this device recomputes to the
// commitment, or the one that does is not a commercial-bounds document) it
// fails closed: a checker given no opening would find the floor rule not
// applicable, so the check must not run without it. The error names the
// cause, never the floor.
func boundsOpeningInForce(events []sealedEvent) (map[string]interface{}, error) {
	state, err := foldDeal(events)
	if err != nil {
		// Limits that cannot be read are only a reason to refuse when a step
		// of the deal set a floor: with none, nothing changes.
		if !dealSetsAFloor(events) {
			return nil, nil
		}
		return nil, fmt.Errorf("refusing to check: the deal's limits could not be read, so a floor in force could not be opened for the rules checker: %w", err)
	}
	if state.intent.MinTotalMinor == nil {
		return nil, nil
	}
	// A floor is in force: its commitment comes from the step that set it.
	// One that cannot be recomputed here (its opening's nonce is missing)
	// is no reason to send the checker nothing.
	commitment := state.intent.boundsCommit
	// A checker verifies the opening against the task authority it is given
	// (task_authority_record). A task-authority step seals the floor under
	// its own nonce, so when one is in force, its own opening is the one
	// sent, never another step's opening of the same floor.
	if task := taskAuthorityAt(events, ""); task != "" {
		for _, se := range events {
			if se.Digest != task || se.Event.Kind != "task_authority" || se.Event.TaskAuthority == nil || se.Event.TaskAuthority.MinTotalMinor == nil {
				continue
			}
			nonce := se.Event.Nonces["bounds"]
			if nonce == "" {
				return nil, errors.New("refusing to check: the task authority in force sets a floor but its opening is not on this device, so the rules checker cannot be given it")
			}
			if commitment, err = dealprofile.CommitText(nonce, dealTexts(se.Event)["bounds"]); err != nil {
				return nil, errors.New("refusing to check: the task authority's floor could not be opened for the rules checker")
			}
		}
	}
	if commitment == "" {
		return nil, errors.New("refusing to check: a floor is in force but its opening is not on this device, so the rules checker cannot be given it")
	}
	for _, se := range events {
		text, ok := dealTexts(se.Event)["bounds"]
		nonce := se.Event.Nonces["bounds"]
		if !ok || nonce == "" {
			continue
		}
		if c, err := dealprofile.CommitText(nonce, text); err == nil && c == commitment {
			return boundsOpening(text, nonce, c)
		}
	}
	return nil, errors.New("refusing to check: a floor is in force but no opening on this device recomputes to its bounds_commitment, so the rules checker cannot be given it")
}

// boundsOpening is the opening a checker is given for a floor sealed as
// commitment over text under nonce, or an error when text is not a
// commercial-bounds document.
func boundsOpening(text, nonce, commitment string) (map[string]interface{}, error) {
	var doc map[string]interface{}
	if json.Unmarshal([]byte(text), &doc) != nil || doc["type"] != dealprofile.TypeCommercialBounds {
		return nil, errors.New("refusing to check: the floor in force opens to something other than a commercial-bounds document, so the rules checker cannot be given it")
	}
	return map[string]interface{}{"document": doc, "nonce": nonce, "bounds_commitment": commitment}, nil
}

// dealSetsAFloor reports whether any step of the deal set a floor.
func dealSetsAFloor(events []sealedEvent) bool {
	for _, se := range events {
		e := se.Event
		switch {
		case e.Open != nil && e.Open.Intent.MinTotalMinor != nil,
			e.Intent != nil && e.Intent.MinTotalMinor != nil,
			e.TaskAuthority != nil && e.TaskAuthority.MinTotalMinor != nil,
			e.Approval != nil && e.Approval.Limits != nil && e.Approval.Limits.New.MinTotalMinor != nil:
			return true
		}
	}
	return false
}

// dealBoundsOpening builds the opening of the floor in force for a check; a
// test replaces it to stand in for a store whose opening cannot be built.
var dealBoundsOpening = boundsOpeningInForce

// capsuleWithInput is a sealed capsule with its disclosed agent_input; nil
// when the input is not retained.
func (s *dealSession) capsuleWithInput(ctx context.Context, capsuleID string) (map[string]interface{}, error) {
	capsule, err := cli.GetCapsuleWithKeys(ctx, s.t.Artifacts, capsuleID, s.coseKeys)
	if err != nil {
		return nil, err
	}
	overlay, err := cli.DisclosureOverlay(ctx, s.t.Artifacts, []string{capsuleID}, nil, nil)
	if err != nil {
		return nil, err
	}
	members, _ := overlay[capsuleID].(map[string]interface{})
	input, ok := members["agent_input"]
	if !ok {
		return nil, nil
	}
	capsule["agent_input"] = input
	return capsule, nil
}

// stepCapsule is the record of one of the deal's own steps: rebuilt from the
// local events on an x-deal-v1 deal, which seals no v0 Capsule, and read from
// the deal's log otherwise.
func (s *dealSession) stepCapsule(ctx context.Context, capsuleID string, events []sealedEvent) (map[string]interface{}, error) {
	if s.v1 {
		return s.v1CapsuleWithInput(capsuleID, events)
	}
	return s.capsuleWithInput(ctx, capsuleID)
}

// v0Readers reads the sealed records of x-deal-v0 deals other than the one the
// session has open (an x-deal-v1 session has none open): each on a copy of the
// session with that deal's log, kept until close.
type v0Readers struct {
	s    *dealSession
	open map[string]*dealSession
}

// of is the session that reads dealID's records; nil when the deal cannot be
// opened.
func (r *v0Readers) of(ctx context.Context, dealID string) *dealSession {
	if reader, ok := r.open[dealID]; ok {
		return reader
	}
	reader := *r.s
	reader.t, reader.book, reader.onBook, reader.legacy, reader.v1 = nil, nil, false, nil, false
	opened := &reader
	if err := reader.openToRead(ctx, dealID); err != nil {
		opened = nil
	}
	if r.open == nil {
		r.open = map[string]*dealSession{}
	}
	r.open[dealID] = opened
	return opened
}

// openToRead opens an x-deal-v0 deal's log for reading only: nothing is
// finished, registered or cut on it, as useDeal does for a command on the deal.
func (s *dealSession) openToRead(ctx context.Context, dealID string) (err error) {
	if err = s.db.QueryRowContext(ctx, `SELECT deal_key FROM deal_keys WHERE deal_id=?`, dealID).Scan(&s.dkey); err != nil {
		return err
	}
	// Only the capsule store is read, so the deal's book is not opened: opening
	// one commits its pending records.
	s.dp = s.p
	s.dp.LogID = dealLogID(dealID)
	s.t, err = openOwnedTarget(ctx, s.dp, cli.UseRead, s)
	return err
}

func (r *v0Readers) close() error {
	var errs []error
	for _, reader := range r.open {
		if reader != nil && reader.t != nil {
			errs = append(errs, reader.t.Close())
		}
	}
	return errors.Join(errs...)
}

// rulesHistory is the profile's sealed acts with an amount, from every deal
// on this profile's own store, sealed in the last rulesHistoryDays days,
// newest first and at most rulesHistoryMax of them, with what it covers.
//
// An act on a sale's thread carries the sale's item reference beside it
// (item_ref), the same plain reference a check of that sale's threads is
// given at the top level, so a rule can see an earlier thread's acceptance of
// the same item. Like that one, it is for this device's own checker only: no
// record carries it.
func (s *dealSession) rulesHistory(ctx context.Context) (_ []interface{}, _ *dealRulesHistory, err error) {
	// A store that cannot be read leaves the history incomplete, never short of
	// what it holds as if nothing were there.
	stores, unreadStores, err := s.readableStores(ctx)
	if err != nil {
		return nil, nil, err
	}
	// An earlier x-deal-v0 act is read from its own deal's log, in its store.
	readers := map[*dealSession]*v0Readers{}
	defer func() {
		for _, r := range readers {
			err = errors.Join(err, r.close())
		}
	}()
	type act struct {
		store    *dealSession
		deal, id string
		at       time.Time
		v1       bool
		// proven is set for a payment of a deal that does not match what
		// was sealed (actionstate#4319).
		proven *sealedPayment
	}
	var acts []act
	// An act whose event or time cannot be read is missing from the history.
	unread, v1Incomplete := false, false
	// Taken after the first index read and before its v1 acts are read.
	var since time.Time
	for _, store := range stores {
		readers[store] = &v0Readers{s: store}
		// In the order the acts were indexed: the sort below is stable, so it
		// keeps that order among acts of the same second.
		indexed, err := store.index.steps(ctx, stepFilter{Kinds: []string{"act"}, Indexed: true})
		if err != nil {
			return nil, nil, err
		}
		if since.IsZero() {
			since = cli.Clock().Add(-cli.RulesHistoryDays * 24 * time.Hour)
		}
		for _, st := range indexed {
			deal, id := st.DealID, st.CapsuleID
			var ev dealEvent
			if json.Unmarshal([]byte(st.Local), &ev) != nil {
				unread = true
				continue
			}
			if ev.Act == nil || ev.Act.AmountMinor == nil {
				continue
			}
			at, e := time.Parse(time.RFC3339, ev.At)
			if e != nil {
				unread = true
				continue
			}
			acts = append(acts, act{store, deal, id, at, false, nil})
		}
		// An x-deal-v1 deal's acts are its local act events (xdealv1-write-path
		// §13 item 9): every act that cites a check, a payment counted from its
		// send, a perform or a failed payment with no amount. Each is read as the
		// v0-shaped record of its own deal's events, never the current deal's.
		v1Acts, incomplete, err := store.v1RulesActs(ctx)
		if err != nil {
			return nil, nil, err
		}
		v1Incomplete = v1Incomplete || incomplete
		for _, va := range v1Acts {
			acts = append(acts, act{store, va.deal, va.id, va.at, true, va.proven})
		}
	}
	acts = slices.DeleteFunc(acts, func(a act) bool { return a.at.Before(since) })
	sort.SliceStable(acts, func(i, j int) bool { return acts[i].at.After(acts[j].at) })
	scope := &dealRulesHistory{Days: cli.RulesHistoryDays, Complete: !v1Incomplete && !unread && len(unreadStores) == 0, Since: since}
	if len(acts) > rulesHistoryMax {
		acts, scope.Complete = acts[:rulesHistoryMax], false
	}
	history := []interface{}{}
	scope.sent = map[string]sentAct{}
	v1Events := map[string][]sealedEvent{}
	keep := func(record map[string]interface{}, a act) error {
		if id, ok := record["capsule_id"].(string); ok {
			scope.sent[id] = sentAct{a.deal, a.id, a.at, a.v1}
		}
		// A limit over a period is the person's, over every seller, and a
		// rule may key it on who operates: an act from another seller's store
		// is the same person's, so it goes to the checker, on this computer,
		// under the operator of the deal being checked.
		if a.store != s {
			record["operator"] = s.operator()
			// Its signature holds that store's public key, and this input is
			// sealed in this seller's store: sellers who compare what they
			// hold must find no key in common.
			delete(record, "signature")
			// Each store keys a payee under its own secret, so one shop would
			// read as a different payee in each: it is keyed again here, for
			// the checker alone, under the secret of the deal being checked.
			if record["counterparty_profile"] != nil {
				cp, err := a.store.actPayeeUnder(ctx, s, a.deal, a.id, v1Events[a.deal])
				if err != nil {
					return err
				}
				if cp == nil {
					delete(record, "counterparty_profile")
					scope.Complete = false
				} else {
					record["counterparty_profile"] = cp
				}
			}
		}
		history = append(history, record)
		return nil
	}
	items := map[string]string{}
	for _, a := range acts {
		if a.proven != nil {
			// It counts toward a total and names nobody, so the history is
			// not complete about who was paid.
			scope.Complete = false
			record := a.store.provenHistoryRecord(ctx, a.proven)
			if record == nil {
				continue
			}
			if err := keep(record, a); err != nil {
				return nil, nil, err
			}
			continue
		}
		if a.v1 {
			evs, ok := v1Events[a.deal]
			if !ok {
				// A deal whose events cannot be read is left out, as an
				// unreadable record is: the history is then incomplete.
				if evs, err = a.store.v1Events(ctx, a.deal); err != nil {
					evs = nil
				}
				v1Events[a.deal] = evs
			}
			if evs == nil {
				scope.Complete = false
				continue
			}
			read, counted := a.store.failedSendHistory(ctx, a.deal, a.id, evs)
			if !counted {
				continue
			}
			record, complete := a.store.v1HistoryAct(a.deal, a.id, read)
			if !complete {
				scope.Complete = false
			}
			if record == nil {
				continue
			}
			if err := keep(record, a); err != nil {
				return nil, nil, err
			}
			continue
		}
		record, complete, err := a.store.v0HistoryAct(ctx, readers[a.store], a.id)
		if err != nil {
			return nil, nil, err
		}
		if !complete {
			scope.Complete = false
		}
		if record == nil {
			continue
		}
		item, ok := items[a.deal]
		if !ok {
			if item, err = a.store.dealItemRef(ctx, a.deal); err != nil {
				return nil, nil, err
			}
			items[a.deal] = item
		}
		if item != "" {
			record["item_ref"] = item
		}
		if err := keep(record, a); err != nil {
			return nil, nil, err
		}
	}
	scope.Acts = len(history)
	return history, scope, nil
}

// dealItemRef is the item reference a deal opened with: its sale's, on a
// sale's thread; empty on any other deal.
func (s *dealSession) dealItemRef(ctx context.Context, dealID string) (string, error) {
	open, err := s.index.steps(ctx, stepFilter{DealID: dealID, N: 1})
	if err != nil || len(open) == 0 {
		return "", err
	}
	var ev dealEvent
	if err = json.Unmarshal([]byte(open[0].Local), &ev); err != nil {
		return "", err
	}
	if ev.Open == nil {
		return "", nil
	}
	return ev.Open.ItemRef, nil
}

// localStep is a sealed step's local event and its deal, by capsule id.
func (s *dealSession) localStep(ctx context.Context, capsuleID string) (string, *dealEvent, error) {
	steps, err := s.index.steps(ctx, stepFilter{CapsuleID: capsuleID})
	if err != nil || len(steps) == 0 {
		return "", nil, err
	}
	var ev dealEvent
	if err = json.Unmarshal([]byte(steps[0].Local), &ev); err != nil {
		return "", nil, err
	}
	return steps[0].DealID, &ev, nil
}

// actCheck is the check an earlier act rests on (the capsule id of its
// checked snapshot), with the act's deal: the verdict the act rests on, then
// the check that verdict is of. The act rests on its approval's verdict, or,
// in typed records, on a verdict that needed no approval, which authorizes
// the act itself. authorized is whether the act cites an authorization at
// all; check is empty when it cites none (an unchecked act) or when a link
// from it is missing.
func (s *dealSession) actCheck(ctx context.Context, actID string) (dealID string, authorized bool, check string, err error) {
	dealID, act, err := s.localStep(ctx, actID)
	if err != nil || act == nil || act.Act == nil || act.Act.AuthorizedBy == "" {
		return "", false, "", err
	}
	_, verdict, err := s.localStep(ctx, act.Act.AuthorizedBy)
	if err != nil || verdict == nil {
		return "", true, "", err
	}
	if verdict.Approval != nil {
		if _, verdict, err = s.localStep(ctx, verdict.Approval.Check); err != nil || verdict == nil {
			return "", true, "", err
		}
	}
	if verdict.Check == nil || verdict.Check.Snapshot == "" {
		return "", true, "", nil
	}
	return dealID, true, verdict.Check.Snapshot, nil
}

// v0HistoryAct is an earlier x-deal-v0 act as the rules history gives it:
// its sealed record, with who the act was with, read from the check it rests
// on: the payee keyed per profile (the check's companion) and the
// counterparty the check sealed (an act record names no counterparty itself).
// complete is false when the act cannot be read, or when it cites an
// authorization whose chain to its check, or the check itself, cannot be
// read: the act is then kept without who it was with, and a rule never reads
// that merchant as new without saying so (evidencebook#955, as v1HistoryAct
// does for v1). An unchecked act cites no authorization, so it has no
// counterparty and leaves the history complete. record is nil when the act
// cannot be read.
func (s *dealSession) v0HistoryAct(ctx context.Context, readers *v0Readers, actID string) (record map[string]interface{}, complete bool, err error) {
	actDeal, _, err := s.localStep(ctx, actID)
	if err != nil {
		return nil, false, err
	}
	reader := readers.of(ctx, actDeal)
	if reader == nil {
		return nil, false, nil
	}
	record, err = reader.capsuleWithInput(ctx, actID)
	if err != nil || record == nil {
		return nil, false, nil
	}
	dealID, authorized, check, err := s.actCheck(ctx, actID)
	if err != nil {
		return nil, false, err
	}
	if !authorized {
		return record, true, nil
	}
	if check == "" {
		return record, false, nil
	}
	cp, err := s.checkCounterpartyProfile(ctx, dealID, check)
	if err != nil {
		return nil, false, err
	}
	if cp != nil {
		record["counterparty_profile"] = cp
	}
	sealed, err := reader.capsuleWithInput(ctx, check)
	if err != nil || sealed == nil {
		return record, false, nil
	}
	if party := sealedCounterparty(sealed); party != nil {
		record["counterparty"] = party
	}
	return record, true, nil
}

// sealedCounterparty is the counterparty a sealed check names: its x-deal-v0
// header's, or a typed check's body's; nil when it names none.
func sealedCounterparty(sealed map[string]interface{}) map[string]interface{} {
	record, _ := sealed["agent_input"].(map[string]interface{})
	if block, ok := record["x-deal-v0"].(map[string]interface{}); ok {
		cp, _ := block["counterparty"].(map[string]interface{})
		return cp
	}
	body, _ := record["body"].(map[string]interface{})
	cp, _ := body["counterparty"].(map[string]interface{})
	return cp
}

// v1ActCheck is, among a v1 deal's events, the check an act rests on, as
// actCheck reads it for a v0 act: the act's authorization (an approval, or
// a verdict that needed none) and the check that verdict is of. Empty when
// any link is missing.
func v1ActCheck(events []sealedEvent, actID string) string {
	byID := make(map[string]*dealEvent, len(events))
	for i := range events {
		byID[events[i].CapsuleID] = &events[i].Event
	}
	act := byID[actID]
	if act == nil || act.Act == nil || act.Act.AuthorizedBy == "" {
		return ""
	}
	verdict := byID[act.Act.AuthorizedBy]
	if verdict != nil && verdict.Approval != nil {
		verdict = byID[verdict.Approval.Check]
	}
	if verdict == nil || verdict.Check == nil {
		return ""
	}
	return verdict.Check.Snapshot
}

// actPayeeUnder is the payee of the check an act of this store rests on, keyed
// under under's secret; nil when the check or its payee cannot be read. evs is
// the deal's events when the act is x-deal-v1's, else nil.
func (s *dealSession) actPayeeUnder(ctx context.Context, under *dealSession, dealID, actID string, evs []sealedEvent) (map[string]interface{}, error) {
	var check string
	var snap *dealSnapshot
	if evs != nil {
		check = v1ActCheck(evs, actID)
		for _, se := range evs {
			if se.CapsuleID == check && se.Event.Snapshot != nil {
				snap = se.Event.Snapshot
			}
		}
	} else {
		var err error
		if dealID, _, check, err = s.actCheck(ctx, actID); err != nil {
			return nil, err
		}
		steps, err := s.index.steps(ctx, stepFilter{DealID: dealID})
		if err != nil {
			return nil, err
		}
		for _, st := range steps {
			var ev dealEvent
			if st.CapsuleID == check && json.Unmarshal([]byte(st.Local), &ev) == nil {
				snap = ev.Snapshot
			}
		}
	}
	if check == "" || snap == nil {
		return nil, nil
	}
	cp, err := under.counterpartyProfileStep(*snap)
	if err != nil || cp == nil {
		return nil, err
	}
	return counterpartyProfileBlock(cp.Payee), nil
}

// v1HistoryAct is an earlier x-deal-v1 act as the rules history gives it:
// the v0-shaped record of its own deal's events, with who the act was with,
// as a v0 act carries it (rulesHistory): the payee keyed per profile and the
// counterparty its check sealed, so a rule keyed on an earlier payment to this
// merchant reads a v1 payment too (evidencebook#890). Both records are built
// under the act's own deal key, never the key of the deal being checked, so
// their per-deal fingerprints are the ones that deal sealed. complete is false
// when the act, its chain to its check, or the check cannot be read; record is
// nil when the act cannot.
func (s *dealSession) v1HistoryAct(dealID, actID string, evs []sealedEvent) (record map[string]interface{}, complete bool) {
	defer func(key []byte) { s.dkey = key }(s.dkey)
	s.dkey = dealprofile.DealKey(s.secret, dealID)
	record, err := s.v1CapsuleWithInput(actID, performMovesNoMoney(evs, actID))
	if err != nil || record == nil {
		return nil, false
	}
	// Every act the history reads rests on an authorization (v1RulesActs), so
	// one whose chain to its check is broken is kept without who it was with,
	// and the history is then not complete: a rule never reads that merchant
	// as new without saying so.
	check := v1ActCheck(evs, actID)
	if check == "" {
		return record, false
	}
	if cp := v1CheckCounterpartyProfile(evs, check); cp != nil {
		record["counterparty_profile"] = cp
	}
	sealed, err := s.v1CapsuleWithInput(check, evs)
	if err != nil || sealed == nil {
		return record, false
	}
	if party := sealedCounterparty(sealed); party != nil {
		record["counterparty"] = party
	}
	return record, true
}

// performMovesNoMoney is evs with the act actID, when it is a v1 perform (v1ActEvent
// stores one as a commit with no amount), given amount 0 for the rules history. A
// perform states no amount and moves no money: an x-deal-v1 deal's money moves only in
// a settle (PROFILE.md sections 5 and 7), and a return is a perform that changes
// neither the agreement nor a row (section 5, "A return"). Without an amount the
// rebuilt v0 record is a decided commit the rules checker refuses ("deal body has no
// amount_minor"), which refused every check of a buyer whose history held a return
// (evidencebook#2089). It is a copy read only here: the stored event and the sealed v1
// record are unchanged, so a shelf written before this works.
func performMovesNoMoney(evs []sealedEvent, actID string) []sealedEvent {
	for i, se := range evs {
		if se.CapsuleID != actID || se.Event.Act == nil || se.Event.Act.Action != "commit" || se.Event.Act.AmountMinor != nil {
			continue
		}
		out := slices.Clone(evs)
		act := *se.Event.Act
		act.AmountMinor = new(int64)
		out[i].Event.Act = &act
		return out
	}
	return evs
}

// v1CheckCounterpartyProfile is the payee keyed per profile that a v1
// check's companion sealed, as a block; nil when it has none.
func v1CheckCounterpartyProfile(events []sealedEvent, check string) map[string]interface{} {
	var out map[string]interface{}
	for _, se := range events {
		if cp := se.Event.CounterpartyProfile; se.Event.Kind == "counterparty_profile" && cp != nil && cp.Check == check {
			out = counterpartyProfileBlock(cp.Payee)
		}
	}
	return out
}

// checkCounterpartyProfile is the payee keyed per profile that a v0 check's
// companion sealed, as a block: nil when it has none, as for a check sealed
// before checks had a companion.
func (s *dealSession) checkCounterpartyProfile(ctx context.Context, dealID, check string) (map[string]interface{}, error) {
	steps, err := s.index.steps(ctx, stepFilter{DealID: dealID, Kinds: []string{"counterparty_profile"}})
	if err != nil {
		return nil, err
	}
	var out map[string]interface{}
	for _, st := range steps {
		var ev dealEvent
		if json.Unmarshal([]byte(st.Local), &ev) == nil && ev.CounterpartyProfile != nil && ev.CounterpartyProfile.Check == check {
			out = counterpartyProfileBlock(ev.CounterpartyProfile.Payee)
		}
	}
	return out, nil
}

// receivedNotice is the checker's one line about the cards a host received,
// for the person. The sealed rules block comes from a run given no cards, so
// nothing the cards could change reaches it: this second run is read for its
// notice alone, and a run that is not evaluated, or prints none, says why
// there is no line and nothing else of it is kept.
func receivedNotice(ctx context.Context, p cli.Profile, role string, input []byte, received []json.RawMessage) (line, unavailable string) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(input, &doc); err != nil {
		return "", "the rules checker's input could not be extended with the cards"
	}
	cards, err := json.Marshal(received)
	if err != nil {
		return "", "the cards could not be handed to the rules checker"
	}
	doc["received_cards"] = cards
	extended, err := json.Marshal(doc)
	if err != nil {
		return "", "the cards could not be handed to the rules checker"
	}
	run := runRulesChecker(ctx, p, role, extended, nil, false)
	switch {
	case run.Status != "evaluated":
		// The cause, never the run's own words: its stderr may carry a card.
		return "", "the rules checker did not read the cards (" + run.Cause + ")"
	case run.Notice == "":
		return "", "the rules checker printed no line about the cards"
	}
	return run.Notice, ""
}

// v1RulesAct is an x-deal-v1 act the rules history reads.
type v1RulesAct struct {
	deal, id string
	at       time.Time
	proven   *sealedPayment
}

// v1RulesActs are every x-deal-v1 deal's local act events that rest on a
// check (AuthorizedBy set); the buyer's refund received, which cites none,
// reaches only the money fold. Each deal's book is reconciled first, so an
// act a stopped run sealed but did not record locally (or a payment whose
// failed leg did not yet clear its amount) is read as it stands.
func (s *dealSession) v1RulesActs(ctx context.Context) ([]v1RulesAct, bool, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='deal_v1_events'`).Scan(&exists); err != nil || exists == 0 {
		return nil, false, err
	}
	failed, err := s.reconcileAllV1(ctx)
	if err != nil {
		return nil, false, err
	}
	// A deal that does not match what was sealed gives the payments its
	// sealed records show, and no other act (actionstate#4319).
	sealed, err := s.sealedDeals(ctx)
	if err != nil {
		return nil, false, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id, n, local FROM deal_v1_events WHERE kind='act' ORDER BY deal_id, n`)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []v1RulesAct
	for rows.Next() {
		var deal, local string
		var stored any
		if err := rows.Scan(&deal, &stored, &local); err != nil {
			return nil, false, err
		}
		n := storedInt(stored)
		var ev dealEvent
		if failed[deal] || sealed[deal] != nil && !sealed[deal].confirmed || json.Unmarshal([]byte(local), &ev) != nil || ev.Act == nil || ev.Act.AuthorizedBy == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, ev.At)
		if err != nil {
			continue
		}
		out = append(out, v1RulesAct{deal, v1EventID(deal, n), at, nil})
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, false, err
	}
	for _, id := range slices.Sorted(maps.Keys(sealed)) {
		if d := sealed[id]; !d.confirmed {
			for _, p := range d.payments {
				out = append(out, v1RulesAct{id, v1EventID(id, p.n), p.at, p})
			}
		}
	}
	// A test payment moved no money: it uses up no limit, and is no earlier
	// payment to the shop. Only the shop's own word counts, so an agent
	// cannot take a payment out of the count by calling it a test.
	tests := map[string]bool{}
	return slices.DeleteFunc(out, func(a v1RulesAct) bool {
		test, seen := tests[a.deal]
		if !seen {
			test = s.shopSaysTest(ctx, a.deal) && s.shopOfferAsSealed(ctx, a.deal)
			tests[a.deal] = test
		}
		return test
	}), len(failed) > 0, nil
}

// reconcileAllV1 reconciles every x-deal-v1 deal whose book this profile holds
// (reconcileV1Acts). A deal that cannot be reconciled does not stop the
// others or the check that asked: its acts are left out and the history is
// marked incomplete, as for a record it cannot read.
func (s *dealSession) reconcileAllV1(ctx context.Context) (failed map[string]bool, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT deal_id FROM deal_v1 WHERE own_agreement_id != ''`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	failed = map[string]bool{}
	for _, id := range ids {
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			failed[id] = true
			continue
		}
		if d == nil {
			continue
		}
		book, err := s.ownBookV1(ctx, d)
		if err == nil {
			_, err = s.reconcileV1Acts(ctx, id, book)
		}
		if err != nil {
			failed[id] = true
		}
	}
	return failed, nil
}

// shownFinding is a finding as the check command prints it: the sealed
// finding with its words (findingWords). The words are shown, never sealed:
// the check record, its card and the check response carry the finding alone.
type shownFinding struct {
	dealRulesFinding
	Words string `json:"words,omitempty"`
}

// shownRules is the rules block as the check command prints it: every member
// of the sealed block, and each finding with its words (evidencebook#1241).
// Its Findings take the place of the embedded block's in JSON (the shallower
// field wins), so no other member changes.
type shownRules struct {
	*dealRules
	Findings []shownFinding `json:"findings,omitempty"`
}

// rulesShown is the rules block a check prints, its findings worded with the
// profile's wording and money in the check's currency; nil for no block.
func rulesShown(w cli.Wording, r *dealRules, state dealState, snap dealSnapshot, events []sealedEvent) *shownRules {
	if r == nil {
		return nil
	}
	currency := checkCurrency(state, snap)
	m := findingMoney{currency: currency, prices: oneCurrency(state, events, currency)}
	shown := &shownRules{dealRules: r}
	for _, f := range r.Findings {
		shown.Findings = append(shown.Findings, shownFinding{dealRulesFinding: f, Words: findingWords(w, r, f, m)})
	}
	return shown
}

// pricedRules is r as a card and a difference say it: each failed price row's
// reason is its words (findingWords), so its amounts, which the checker does
// not state (evidencebook#3205), are said from its value and limit in this
// command's money forms. The sealed block keeps the checker's words.
func pricedRules(w cli.Wording, r *dealRules, state dealState, snap dealSnapshot, events []sealedEvent) *dealRules {
	shown := rulesShown(w, r, state, snap, events)
	if shown == nil {
		return nil
	}
	priced := *r
	priced.Findings = slices.Clone(r.Findings)
	for i, f := range shown.Findings {
		if f.Verdict == "fail" && f.Check == priceAsOfferedCheck {
			priced.Findings[i].Reason = f.Words
		}
	}
	return &priced
}

// checkCurrency is the currency a check's card states money in: the deal's
// terms, as the snapshot overlays them, else the deal's opening, else the one
// the user asked in (the one resolver of checkCard, cardAmount and the
// checker's findings, so they never say one amount at two scales).
func checkCurrency(state dealState, snap dealSnapshot) string {
	terms := state.terms
	if snap.Terms != nil {
		terms = overlayTerms(terms, *snap.Terms)
	}
	return cli.FirstNonEmpty(terms.Currency, state.open.Terms.Currency, state.intent.Asked.Currency)
}

// oneCurrency reports whether every amount of the deal is in currency: it is
// stated by the deal's opening, which every amount that states none is in
// (actionBody), and neither the deal's terms nor any step's terms, change or
// act states another. A price row's offer was an earlier step whose amount
// the finding carries with no currency, so its figures are said only then: a
// deal whose opening states no currency has amounts of no known currency.
func oneCurrency(state dealState, events []sealedEvent, currency string) bool {
	if currency == "" || len(events) == 0 || events[0].Event.Open == nil || !strings.EqualFold(events[0].Event.Open.Terms.Currency, currency) {
		return false
	}
	same := func(c string) bool { return c == "" || strings.EqualFold(c, currency) }
	terms := func(t *dealTerms) bool { return t == nil || same(t.Currency) }
	if !terms(&state.terms) {
		return false
	}
	for _, se := range events {
		e := se.Event
		if e.Open != nil && !terms(&e.Open.Terms) {
			return false
		}
		if e.Snapshot != nil && !terms(e.Snapshot.Terms) {
			return false
		}
		if e.Change != nil && !terms(e.Change.Terms) {
			return false
		}
		if e.Act != nil && !same(e.Act.Currency) {
			return false
		}
	}
	return true
}

// findingMoney is how a check's findings say money: in the check's currency,
// and a price row's amounts only when every amount of the deal is in it.
type findingMoney struct {
	currency string
	prices   bool
}

// priceAsOfferedCheck is the terms-checker's evaluator that a deal pack's row
// names when the commit's price must be the price offered: its failed finding
// carries the commit's amount as value and the offer's as limit, in minor
// units of the deal's currency (evidencebook-skills scripts/studio/terms-checker).
const priceAsOfferedCheck = "price_as_offered"

// priceTail is what the terms-checker puts at the end of a failed price
// finding's reason in place of the figures, "(the commit price is not the
// price offered)"; a checker pinned before evidencebook#3205 put them there in
// its own form ("(the commit was $0.60, the offer $0.50)"). Other words in
// brackets stay. The words say the figures in spokenMoney's form instead.
var priceTail = regexp.MustCompile(`\s*\((?:the commit price is not the price offered|the commit was \$-?\d+\.\d{2}, the offer \$-?\d+\.\d{2})\)$`)

// sellerReasons are the checker's reasons this command says in its own words,
// matched whole: capsule-engine's r02 and r06 call the party "merchant", the
// person is told "seller" (evidencebook#1447). The sealed finding keeps the
// checker's words.
var sellerReasons = map[string]string{
	"no earlier payment to this merchant from this profile":                                                   "no earlier payment to this seller from this profile",
	"no earlier payment to this merchant in this deal (a merchant paid in an earlier deal is not recognised)": "no earlier payment to this seller in this deal (a seller paid in an earlier deal is not recognised)",
}

// shownReason is a checker's reason as a person reads it.
func shownReason(reason string) string {
	if said, ok := sellerReasons[reason]; ok {
		return said
	}
	return reason
}

// shownDifference is a sealed difference's text as a person reads it: the
// text holds a finding's reason inside "<id>: <reason>".
func shownDifference(text string) string {
	for checker, said := range sellerReasons {
		text = strings.ReplaceAll(text, checker, said)
	}
	return text
}

// findingWords is one finding said for a person, in the words the card uses
// and in its two amount forms (spokenMoney; capsule-viewer#844 is to own this
// formatter when it lands):
//   - a failed price row of a deal pack: its rule, then the commit's and the
//     offer's amounts (card.finding.price_as_offered);
//   - a spending limit that was exceeded (exceededLimit): "over your {limit}",
//     the card's own phrase (card.facts.over with limitPhrase), and for a
//     total over a period what it comes to with this order
//     (card.finding.over_period);
//   - any other: the checker's reason (shownReason; else the id), and for a measured rule
//     it could not evaluate, that it could not be checked, as ruleCauses says.
//
// Checker text is made one printable line before it is put in any line, and
// the whole is at most packWordMax runes, cut in the checker's text, never in
// the figures. A line the profile's wording cannot render says the rule.
func findingWords(w cli.Wording, r *dealRules, f dealRulesFinding, m findingMoney) string {
	money := func(v int64) string { return spokenMoney(v, m.currency) }
	rule := checkerLine(shownReason(f.Reason), math.MaxInt)
	if rule == "" {
		rule = checkerLine(f.ID, math.MaxInt)
	}
	if rule == "" {
		rule = f.Verdict
	}
	plain := fitLine(rule, func(s string) string { return s })
	if f.Verdict == "fail" && f.Check == priceAsOfferedCheck {
		// Its value and limit are prices, never a spending limit: one that
		// cannot be said as prices keeps the checker's reason.
		commit, cok := signedMinorAmount(f.Value)
		offer, ook := signedMinorAmount(f.Limit)
		if !cok || !ook || r.Kind != "deal" || !m.prices {
			return plain
		}
		if stripped := priceTail.ReplaceAllString(rule, ""); stripped != "" {
			rule = stripped
		}
		// Said together, in one unit (Sherlock on #2665).
		commitSaid, offerSaid := pairMoney(commit, offer, m.currency)
		return orRule(plain, fitLine(rule, func(s string) string {
			return w.Line("card.finding.price_as_offered", cli.V{"rule": s, "value": commitSaid, "limit": offerSaid})
		}))
	}
	if limit, value, kind, over := exceededLimit(f); over {
		// A per-order limit is the card's phrase alone; a total over a period
		// also says what the period comes to with this order (Sherlock2 on
		// evidencebook#1241).
		limitWords, valueSaid := money(limit), ""
		days, period := strings.CutSuffix(kind, "-day")
		if period {
			// A limit and what it comes to are said in one unit (Sherlock on #2665).
			limitWords, valueSaid = pairMoney(limit, value, m.currency)
		}
		v := limitValues([]limitSaid{{limitPhrase(limitWords, kind), personSet(f)}})
		if period {
			window := days + " days"
			if days == "1" {
				window = "1 day"
			}
			v["value"], v["window"] = valueSaid, window
			return orRule(plain, w.Line("card.finding.over_period", v))
		}
		return orRule(plain, w.Line("card.facts.over", v))
	}
	if f.Verdict == "not_evaluable" && !isDeclaredRule(f) {
		return orRule(plain, fitLine(rule, func(s string) string { return s + " (could not be checked)" }))
	}
	return plain
}

// orRule is line, or the rule when the profile's wording did not make it one
// bounded printable line (a pinned pack's line may name another placeholder,
// which leaves it empty, or hold breaks or run long): words are never empty
// and never more than one line of packWordMax runes.
func orRule(rule, line string) string {
	if strings.TrimSpace(line) == "" || checkerLine(line, packWordMax) != line {
		return rule
	}
	return line
}

// fitLine renders the rule in its line and, when that is longer than
// packWordMax runes, cuts the rule (never the rest of the line) with an
// ellipsis so the whole fits.
func fitLine(rule string, render func(string) string) string {
	line := render(rule)
	over := utf8.RuneCountInString(line) - packWordMax
	if over <= 0 {
		return line
	}
	rs := []rune(rule)
	keep := max(len(rs)-over-1, 1)
	return render(string(rs[:keep]) + "…")
}

// signedMinorAmount reads a finding's number as a whole amount of minor
// units that may be negative (a price, unlike a limit), one spokenMoney can
// say: math.MinInt64 has no positive counterpart, so it is refused.
func signedMinorAmount(raw json.RawMessage) (int64, bool) {
	// A bare JSON number only: json.Number would also take a quoted string.
	var n any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if len(raw) == 0 || dec.Decode(&n) != nil {
		return 0, false
	}
	num, isNum := n.(json.Number)
	if !isNum {
		return 0, false
	}
	v, err := strconv.ParseInt(num.String(), 10, 64)
	return v, err == nil && v != math.MinInt64
}
