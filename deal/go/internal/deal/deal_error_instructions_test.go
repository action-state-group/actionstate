// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	dealapi "github.com/action-state-group/actionstate/deal/go"
)

// Every capsulectl failure tells the agent to hold, so a failure's text must not also tell it to act
// (actionstate#3151). This reads every error message of package deal and of this package from the source.

var instructs = regexp.MustCompile("(?i)\\b(run|rerun|re-run|retry|try)\\b[^.]{0,60}(again|`|deal |capsulectl)|" +
	"\\brun `|\\(run |\\bmake the same call again|\\b(pass|give|add|move|make|start) [^.]{0,60}(--[a-z]|`|a new deal)|" +
	"`deal [a-z -]+[^`]*` (takes|first)")

// Why a message stays as it is for now.
const (
	finishFirst  = "names what finishes a half-done step or follows a write that kept losing its place; no payment, send or yes is repeated by it"
	ownSetup     = "the person's own store, keys, host or file name; the command did nothing"
	waitForLog   = "waits for a checkpoint or the rules checker; the command did nothing"
	refusedInput = "refused before anything was done: names the input or the step that comes first"
)

// errorInstructionsLeft are the messages that still instruct: each was refused before an act or names what completes
// one. A follow-up issue of #3151 takes them. Keyed by the start of the message.
var errorInstructionsLeft = map[string]string{
	"then run `deal check` again with that account":               refusedInput,
	"Run `deal check` again and show the person the new card":     refusedInput,
	"Run `deal check` with action pay and give its check_id":      refusedInput,
	"To record money you received, leave out --check":             refusedInput,
	"run `deal settle --deal ID --check CHECK --status":           refusedInput,
	"Give the check_id of this deal's `deal check`":               refusedInput,
	"Run `deal admit` for this deal first":                        refusedInput,
	"run deal check again with the payment's own reference":       refusedInput,
	"--yes is for a folder tied to no deal":                       refusedInput,
	" Ask the person: give them the link, which they can open":    refusedInput,
	"Not recorded: \"\" contains this deal's bank account number": refusedInput,
	" Ask them, then run this again with -- yes or -- no.":        refusedInput,
	// Only the agent knows which account it will pay, so it must answer this
	// one itself: it cannot be turned into a statement (actionstate#4301).
	"Which account will you pay? Give it with --paid-account":                  refusedInput,
	"the person took back a yes this check rests on, so it no longer authoriz": refusedInput,
	"deal  already has an admission decision, , and a deal has only one; Stor": refusedInput,
	"this capsule-engine output is already used by admit , and an output can ": refusedInput,
	"run `capsulectl deal admission evaluate --admit FILE` again":              refusedInput,
	"input has no admit body: run `capsule-engine admission evaluate` with --": refusedInput,
	"pass the output of `capsulectl deal admission evaluate` unchanged":        refusedInput,
	"the deal book kept changing, so this record was not written; make the sa": finishFirst,
	"canary: this profile is set to the legacy x-deal-v0, which can no longer": ownSetup,
	"give one of --profile, --read-key-file or --read-key-env":                 ownSetup,
	"the witness answers a log's checkpoint only to the log's own key: pass -": ownSetup,
	"profile  has no cadence log yet: run `deal canary run` on it first":       ownSetup,
	" already exists: deal init does not create a store in a directory that a": ownSetup,
	"this directory already holds a store, and a store's record key is fixed ": ownSetup,
	"deal profile %s and its store were created, but putting the store on its": finishFirst,
	"deal profile %s and its store were created, but putting the store in the": finishFirst,
	"the move is the note kind (--kind ): leave move out of --input":           refusedInput,
	"on an x-deal-v1 deal the user's answer to a check is bound to the card i": refusedInput,
	"in a typed deal the user's answer to a paused check is bound to the card": refusedInput,
	"this deal store's journal is split by window, which holds x-deal-v1 deal": ownSetup,
	"--guest-run goes with --html on an x-deal-v1 deal; --deal names no x-dea": refusedInput,
	"the deal's last step is half sealed: run any deal command on its writabl": finishFirst,
	"the card shown is not the card checked: pass the check's card exactly as": refusedInput,
	"retail.refused.check_beforecheck  was made before this deal was admitted": refusedInput,
	"retail.refused.check_other_paymentcheck  was admitted for a card payment": refusedInput,
	"the approval this deal's admission ran under was withdrawn, so its admit": refusedInput,
	"the person has not approved  (or withdrew it): run `deal pack approve --": refusedInput,
	"deal  already has an admission decision, , and a deal has only one: to d": refusedInput,
	"retail.refused.deny_unreadablethe person's deny list cannot be read (non": refusedInput,
	"retail.refused.card_missingthe shop showed a History card for this order": refusedInput,
	"retail.refused.card_beforethis shop showed a History card before that di": refusedInput,
	"deal store does not exist; run `deal init`":                               ownSetup,
	"the deal store has not moved onto its shelf yet: run any deal command on": finishFirst,
	"the deal's final close is not under a checkpoint yet: run `deal checkpoi": waitForLog,
	"more than one requester has held digest : , . Retry with `deal decline -": refusedInput,
	": a History carries each payment's amount and payment reference; no file": ownSetup,
	" already exists. Give --out the name of a file that doesn't exist yet.":   ownSetup,
	"the host's key  is not a readable key. The person can remove it and run ": ownSetup,
	"this host names  as its witness, and joining accepts it. If the person a": ownSetup,
	"this profile's store is the legacy x-deal-v0 layout, whose proofs a host": ownSetup,
	"this profile still has checkpoints queued for its own witness: run `deal": ownSetup,
	"chose names a merchant only while none is in play: leave who out. A chan": refusedInput,
	"retail.refused.old_answerthis answer was asked for before the approval w": refusedInput,
	"no page can be made: the ML-DSA signatures on these records could not be": ownSetup,
	"`answering` names no message the buyer sent in this deal. Give the capsu": refusedInput,
	"give one of --request FILE or --request-digest HEX":                       refusedInput,
	"this deal has no sealed opening step to check against: start a new deal ": refusedInput,
	"the History card counts x-deal-v1 deals by default (), and this deal sto": ownSetup,
	" must be a regular file that only its owner can read or write. If it is ": ownSetup,
	"Give %s the key that `deal seller add %s` prints and ask them to send th": refusedInput,
	"ask the person who the seller is and give --with NAME":                    refusedInput,
	" (run `deal tick` first)": waitForLog,
	"deal  has no sealed terms Result to share: run `deal terms-result` first": refusedInput,
	"no witnessed cadence chain covers the checkpoint your copy rests on yet:": waitForLog,
	"This deal store is in an older layout, and x-deal-v1 deals (the default)": ownSetup,
	"x-deal-v1 deals need this deal store in a new layout. The move is one-wa": ownSetup,
	"retail.refused.wrong_commandthis output is under the  rules pack":         refusedInput,
	"deal  was admitted under the  rules (): a deal has one admission decisio": finishFirst,
	"deal  was admitted under the  rules (), and the admit  is another decisi": finishFirst,
	"deal %s's journal holds a %s record (%s) that none of this profile's loc": refusedInput,
	"give each party's copy with --copy (deal report --share adjudicator --bu": refusedInput,
	"the person said no to the selling rules, so this sale is not agreed: if ": refusedInput,
	"the person has selling rules now, and this deal was decided without rule": refusedInput,
	"says that no selling rules were run, and `deal agree` alone makes that d": refusedInput,
	"the person withdrew the selling rules, so this sale is not agreed: run `": refusedInput,
	"the person has approved selling rules, so the sale is decided under them": refusedInput,
	"--input says that no selling rules were run: `deal agree` alone makes th": refusedInput,
	"you hold no case book of deal : run deal ruling first":                    refusedInput,
	"the act is not authorized: the user's answer to this check was not appli": refusedInput,
	"no stamp covers the checkpoint your copy rests on yet: run deal tick onc": waitForLog,
	"your book holds no statement naming this ruling yet; run deal receive on": finishFirst,
	"check  read the counterparty's History through a rules checker this prof": refusedInput,
	"your rules checker could not answer (), so the payment cannot be checked": waitForLog,
	". Nothing was sent. Run deal check --deal  again":                         refusedInput,
	"check  read the counterparty's History: give the same --history and --co": refusedInput,
	"a refund you receive is a payee leg, which cites no --check: give --rece": refusedInput,
	"the refund on check  was sent as reversing leg : give --reverses ":        refusedInput,
	"this admission decision (%s) does not admit the deal: an agreement cites": refusedInput,
	"deal  has no admission decision: run `capsulectl deal admission evaluate": refusedInput,
	"--pack-id and --digest pin one pack; give one --pack":                     refusedInput,
	"--admit seals one pack's decision; give one --pack":                       refusedInput,
	"deal  is not an x-deal-v1 deal this profile holds: make or receive its o": refusedInput,
	"deal %s already has an admission decision, %s, and a deal has only one; ": refusedInput,
	"this profile holds no offer with the digest : `deal receive FILE` takes ": refusedInput,
	"you began to decline this offer and it did not finish: run `deal offer d": finishFirst,
	"the acceptor's agreement has not been received: `deal receive FILE` take": refusedInput,
	"the deal book kept changing, so this record was not written; run the com": finishFirst,
	"a newer check of this payment replaced this one: use check %s, with the ": refusedInput,
	"this check states no time limit: run deal check again before paying. Not": refusedInput,
	"this check went stale at : run deal check again before paying. Nothing w": refusedInput,
	"The person's yes is recorded and stays usable for that check: run the co": finishFirst,
	"the person's yes comes with its words and its card: give --said":          refusedInput,
	"to record the order in one call give --intent and --opening together":     refusedInput,
	"which deal the paper is about cannot be told: give --deal":                refusedInput,
	"a refund you make is a payer leg: it rests on your cancel check (--check": refusedInput,
	"you owe this row: a payment you make rests on your pay check (--check), ": refusedInput,
	"no payment on check  was sent: run deal settle --deal  --check  --sent b": refusedInput,
	"--copy is a party's own copy, which carries its private details: give th": refusedInput,
	"Your deal book of  has records after its last checkpoint, and a report r": waitForLog,
	"give at most two --answer files: each party's answer to your request (`d": refusedInput,
	"give each party's copy that opened the case (--copy) or its answer to yo": refusedInput,
	"--decided-by is empty: give the deciding record's id `deal ruling check`": refusedInput,
	"give one or two --answer files: each party's answer to your request (`de": refusedInput,
	"give at most two --copy files: each party's `deal report --share adjudic": refusedInput,
	"--rail is sealed on the leg: give it with --status, when the rail answer": refusedInput,
	"--status settled or failed, when the rail answers (run --sent before the": refusedInput,
	"--routing-fee goes with a payment you make (--check)":                     refusedInput,
	"this check records no payment_ref (the checkout showed no reference befo": refusedInput,
	"this check records no payment_ref, so the order number comes when the ra": refusedInput,
	"check  is for a simulated payment (no money moves), and a  reference is ": refusedInput,
	"to check a file that `deal offer`, `deal offer decline` or `deal offer c": ownSetup,
	"a held object is sealed on a deal kept on a book; this deal is an older ": refusedInput,
}

func errorMessages(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	library, err := filepath.Glob("../../*.go")
	require.NoError(t, err)
	messages := map[string]string{}
	fset := token.NewFileSet()
	for _, file := range append(files, library...) {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, file, nil, 0)
		require.NoError(t, err)
		// The refusals table's messages are function results, not error calls.
		refusals := filepath.Base(file) == "deal_v1_refusals.go"
		ast.Inspect(parsed, func(n ast.Node) bool {
			var args []ast.Expr
			switch node := n.(type) {
			case *ast.CallExpr:
				name := ""
				switch f := node.Fun.(type) {
				case *ast.Ident:
					name = f.Name
				case *ast.SelectorExpr:
					name = f.Sel.Name
				}
				if !regexp.MustCompile(`(?i)(hint|errorf?|^new|refus|conflict|caseerr)`).MatchString(name) {
					return true
				}
				args = node.Args
			case *ast.ReturnStmt:
				if !refusals {
					return true
				}
				args = node.Results
			default:
				return true
			}
			var said strings.Builder
			for _, a := range args {
				ast.Inspect(a, func(m ast.Node) bool {
					if lit, ok := m.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						text, err := strconv.Unquote(lit.Value)
						require.NoError(t, err)
						said.WriteString(text)
					}
					return true
				})
			}
			if said.Len() > 0 {
				messages[said.String()] = fset.Position(n.Pos()).String()
			}
			return true
		})
	}
	return messages
}

func TestNoUnlistedDealErrorInstructs(t *testing.T) {
	used := map[string]bool{}
	for message, at := range errorMessages(t) {
		if !instructs.MatchString(message) {
			continue
		}
		listed := false
		for part := range errorInstructionsLeft {
			if strings.Contains(message, part) {
				used[part], listed = true, true
			}
		}
		assert.True(t, listed, "%s tells the reader to act while every failure says hold: %q", at, message)
	}
	for part := range errorInstructionsLeft {
		assert.True(t, used[part], "no message still instructs with %q: take it off the list", part)
	}
}

func TestTheInstructionPatternCatchesWhatWasChanged(t *testing.T) {
	for _, was := range []string{
		"input file not found: x. If `deal report` wrote it, run `capsulectl --profile p deal report --deal ID` again",
		"deal d's local events moved while a step was sealed; run the command again",
		"the shared copy is on record, but p could not be written: run deal report again to write and record a new copy",
		"the checkpoint the report rests on is not one of the deal book's: run deal report again",
	} {
		assert.True(t, instructs.MatchString(was), was)
	}
}

// Both ends of a step refused because other records arrived: before and after the deal-book record.
func TestAMovedStepSaysWhatIsRecorded(t *testing.T) {
	before := error(&stepsMovedError{dealID: "d1"})
	after := afterRecord(before)
	for err, want := range map[error]string{
		before: "this step was not recorded. The person decides what to do.",
		after:  "the record is in your deal book, but the local list of steps was not updated. The person decides what to do.",
	} {
		assert.Contains(t, err.Error(), "deal d1's local events moved while a step was sealed; "+want)
		assert.ErrorIs(t, err, cli.ErrConflict)
		assert.False(t, cli.FailureResult(err)["retryable"].(bool))
	}
}

// The payment proof is sealed after the leg it proves: its refusal says the record is in the book.
func TestAMovedProofStepSaysTheRecordIsInTheBook(t *testing.T) {
	build := afterRecordStep(func(dealapi.StepFacts) (dealapi.StepParts, error) {
		return dealapi.StepParts{}, &stepsMovedError{dealID: "d1"}
	})
	_, err := build(dealapi.StepFacts{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the record is in your deal book, but the local list of steps was not updated.")
}
