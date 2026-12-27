package deal

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// `deal node request` and `deal node respond` are the core's request and
// respond verbs (cli.EvidenceRequestCommand and cli.EvidenceRespondCommand,
// which `book request` and `book respond` share) on a node's own book of the
// deal profile's shelf (evidencebook#624): the node asks another party for
// evidence and records what came back or that nothing came back, and answers
// the requests addressed to it, each a signed record of the node book. The
// transport (the Nostr mailbox, a relay, a pipe) is the host's; these verbs
// read and write files and record.

// nodeResponseResult is what `request --response` prints: the core's result plus
// the answer's witness standing, as `book request --response` prints it.
type nodeResponseResult struct {
	cli.EvidenceRequestResult
	Witness string `json:"witness,omitempty"`
}

// nodeBookError words a book refusal as an input error, as `book` does.
func nodeBookError(err error) error {
	if errors.Is(err, evidencebook.ErrNotFound) {
		return errors.Join(cli.InputError("not found in the node book: "+err.Error()), err)
	}
	if errors.Is(err, evidencebook.ErrInvalid) {
		return errors.Join(cli.InputError("the node book refused this as invalid: "+err.Error()), err)
	}
	return err
}

// olderProfile is why this build does nothing with a request under an
// evidence-interop version it does not read, and nil for one it reads. A
// request that names no profile, or an empty one, is version 0's. A profile
// this module has never heard of, or one that is no string, gets the store's
// own refusal. The member is read by its exact name: a request may carry
// members of its own, "Profile" among them.
func olderProfile(request json.RawMessage) error {
	var members map[string]json.RawMessage
	if json.Unmarshal(request, &members) != nil || members == nil {
		return nil
	}
	named := ""
	profile := &named
	// A pointer, so that null, which is no string, is told from "".
	if raw, ok := members["profile"]; ok && (json.Unmarshal(raw, &profile) != nil || profile == nil) {
		return nil
	}
	readBy := ". actionstate v0.45.0 reads it"
	switch *profile {
	case "":
		*profile = "evidence-interop/0"
	case "evidence-interop/0", "evidence-interop/1":
	case "evidence-interop/2":
		readBy = "" // no release's book recorded one
	default:
		return nil
	}
	return cli.InputError("this request asks under " + *profile + ", an older version this build does not read; it reads " + evidencerequest.ProfileID +
		". Nothing was checked or recorded, and this says nothing about whether an answer to it is valid" + readBy)
}

// askedUnderOlder is olderProfile for the request recorded as recordID. The
// store would check its answer as a newer one, and a valid older answer would
// go on record as one that failed.
func askedUnderOlder(ctx context.Context, b *evidencebook.Book, recordID string) error {
	asked, err := b.Get(ctx, recordID)
	if err != nil || asked.Header.RecordType != evidencebook.RecordTypeRequest {
		return nil // RecordResponse names what is wrong with it
	}
	var statement map[string]json.RawMessage
	if err = json.Unmarshal(asked.Header.Statement, &statement); err != nil {
		return err
	}
	return olderProfile(statement["request"])
}

func dealNodeRequestCommand() *cobra.Command {
	cmd := cli.EvidenceRequestCommand(func(c *cobra.Command, p cli.Profile, in cli.EvidenceRequestInput) (err error) {
		book, _ := c.Flags().GetString("book")
		if err = nodeBookID(p, book); err != nil {
			return err
		}
		// The witnesses whose receipts count on the answer's anchor, read before
		// the shelf opens, so a bad directory records nothing.
		var witnesses []evidencebook.WitnessRow
		if in.WitnessDirectory != "" {
			raw, e := os.ReadFile(in.WitnessDirectory)
			if e != nil {
				return cli.InputError("--witness-directory: " + e.Error())
			}
			if witnesses, e = evidencebook.ParseWitnessDirectory(raw); e != nil {
				return cli.InputError("--witness-directory: " + e.Error())
			}
		}
		var req evidencebook.EvidenceRequest
		if in.Request != nil {
			if in.Responder == "" || in.Output == "" {
				return cli.InputError("--request needs --responder and --output")
			}
			if req, err = parseNodeRequest("--request", in.Request); err != nil {
				return err
			}
		}
		ctx := c.Context()
		s, err := openDealSession(ctx, p)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		b, err := s.shelf.Open(ctx, book)
		if err != nil {
			return err
		}
		switch {
		case in.Request != nil:
			sent, e := b.Request(ctx, req, in.Responder)
			if e != nil {
				return nodeBookError(e)
			}
			result := cli.EvidenceRequestResult{RecordID: sent.RecordID, RequestDigest: sent.Digest, Output: in.Output}
			if e = cli.AtomicFile(in.Output, sent.Bytes, false); e != nil {
				// The request is on record already: report it, and the bytes to
				// send, rather than lose them with the file.
				result.Output, result.Request = "", sent.Bytes
				return errors.Join(e, cli.Output(c, result))
			}
			return cli.Output(c, result)
		case in.Response != nil:
			if e := askedUnderOlder(ctx, b, in.For); e != nil {
				return e
			}
			keys := evidencebook.ResponderKeys{Signer: in.ResponderSigner, Checkpoint: in.ResponderCheckpoint, Witnesses: witnesses}
			reply := evidencebook.Message{Octets: in.Response, MediaType: evidencebook.MediaTypeJSON}
			record, e := b.RecordResponse(ctx, in.For, reply, keys)
			if e != nil {
				return nodeBookError(e)
			}
			var st evidencebook.ResponseStatement
			if e = json.Unmarshal(record.Header.Statement, &st); e != nil {
				return e
			}
			result := nodeResponseResult{
				EvidenceRequestResult: cli.EvidenceRequestResult{RecordID: record.RecordID, RequestDigest: st.RequestDigest, Outcome: st.Outcome, Reason: st.Reason},
				Witness:               st.Witness,
			}
			if st.Outcome == evidencebook.OutcomeRefusal {
				answer, e := evidencebook.ParseReply(reply)
				if e != nil {
					return e
				}
				if answer.Refusal != nil {
					result.Detail, result.Next = answer.Refusal.Detail, cli.NextAfterRefusal(st.Reason, answer.Refusal.Detail)
				}
			}
			return cli.Output(c, result)
		default:
			record, e := b.RecordAbsence(ctx, in.For, in.WindowEnd, in.Route)
			if e != nil {
				return nodeBookError(e)
			}
			var st evidencebook.AbsenceRecord
			if e = json.Unmarshal(record.Header.Statement, &st); e != nil {
				return e
			}
			return cli.Output(c, cli.EvidenceRequestResult{RecordID: record.RecordID, RequestDigest: st.RequestDigest, Outcome: st.Outcome})
		}
	})
	cmd.Flags().String("book", "", "The node's book on the shelf (required)")
	cmd.Short = "Ask a party for evidence from a node book, or record its answer or its absence (each is a signed record of the node book)"
	// The core's help describes a deal copy, where a bad receipt fails the answer.
	// On a node book a carried receipt is unsigned, so it can only add standing.
	cmd.Flags().Lookup("witness-directory").Usage = "With --response: a witness directory (witnesses.json format). The answer reads witness \"witnessed\" only when a receipt from a witness in it covers the answer's anchor checkpoint; without it, or with no such receipt, \"unwitnessed\". A receipt that does not verify counts for nothing"
	cmd.Flags().Lookup("request").Usage = "Evidence request JSON to ask with: the request map of draft-mih-agent-evidence-request-00 (a one-member subject such as {\"full_history\":null}, and coverage with exactly one of expected_pin or min_freshness)"
	return cmd
}

func dealNodeRespondCommand() *cobra.Command {
	cmd := cli.EvidenceRespondCommand(func(c *cobra.Command, p cli.Profile, in cli.EvidenceRespondInput) (err error) {
		book, _ := c.Flags().GetString("book")
		if err = nodeBookID(p, book); err != nil {
			return err
		}
		policy := evidencebook.DefaultSharePolicy()
		if in.PolicyPath != "" {
			raw, e := cli.ReadInput(in.PolicyPath)
			if e != nil {
				return e
			}
			if e = cli.DecodeJSONAs("--policy "+in.PolicyPath, raw, &policy); e != nil {
				return e
			}
		}
		ctx := c.Context()
		s, err := openDealSession(ctx, p)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, s.close()) }()
		b, err := s.shelf.Open(ctx, book)
		if err != nil {
			return err
		}
		// The operator running respond is the transport: --requester is the
		// identity they authenticated the request's sender as, and the only
		// input to the book's relationship gate. Empty, only public subjects
		// are answered.
		reply, record, e := b.Respond(ctx, evidencebook.Message{Octets: in.Request, MediaType: evidencebook.MediaTypeJSON},
			evidencebook.RespondOptions{AuthenticatedRequester: in.Requester, Policy: policy})
		if e != nil {
			return nodeBookError(e)
		}
		result := cli.EvidenceRespondResult{RecordID: record.RecordID, Output: in.Output}
		switch {
		case record.RecordID != "":
			var st evidencebook.AnsweredStatement
			if e = json.Unmarshal(record.Header.Statement, &st); e != nil {
				return e
			}
			result.RequestDigest, result.Outcome, result.Reason, result.Relationship = st.RequestDigest, st.Outcome, st.Reason, st.Relationship
		case reply.Refusal != nil:
			// A malformed or unauthenticated request is refused without a record:
			// such traffic never grows the book.
			result.RequestDigest, result.Outcome, result.Reason = reply.Refusal.RequestDigest, evidencebook.OutcomeRefusal, reply.Refusal.Reason
			result.Detail = reply.Refusal.Detail
			result.Next = cli.NextAfterRefusing(in.Request, evidencebook.MediaTypeJSON, result.Detail)
		case reply.Envelope != nil:
			result.RequestDigest, result.Outcome = reply.Envelope.RequestDigest, evidencebook.OutcomeArtifact
		}
		if e = cli.AtomicFile(in.Output, reply.Octets, false); e != nil {
			// The reply is signed (and, when record_id is set, on record)
			// already: report it rather than lose it with the file.
			result.Output, result.Response = "", reply.Octets
			return errors.Join(e, cli.Output(c, result))
		}
		return cli.Output(c, result)
	})
	cmd.Flags().String("book", "", "The node's book on the shelf (required)")
	cmd.Short = "Answer a request addressed to a node book with a signed reply, and record it"
	cmd.Long = strings.TrimSpace(cmd.Long + `

On a node book. This is the one verb that can answer a requester from a node's own book, so it says what it can show,
as observed on a node book under the default policy. With no --requester: the history_card/1 and history_card/2
derivations are answered (the book's checkpoint commitments only); the checkpoints subject, checkpoint_range and every
other subject get a signed refusal (policy_declined). A requester you authenticated with --requester is also answered
the checkpoints subject; checkpoint_range is still declined. The standard_history derivations (/1 and /3) are not
served from a node book at all (derivation_unsupported): a node book counts no deals, and the standard card comes
from the deal verbs. A record, exchange or correlation subject is served only when every record it names has that
requester as its counterparty (history_segments "counterparties", the default; "peers" is read the same way). No
node verb writes a counterparty on a record, so the records they seal are served to no one by these subjects.

Recording: an answer or a refusal to a well-formed request from a requester you authenticated is a signed record of the
node book. A malformed request, or one with no --requester, is answered without a record, so the book is not an audit
of every reply sent.

--requester is for an identity your transport authenticated (a verified signature over the request, mutual TLS), never
a name the requester declared: it is the only input to what that requester may be served. Pass --policy only to change
what the book shares, and only for a book whose records you would show that requester.`)
	return cmd
}

// dealNodeReplyCheckCommand is the signature check a late reply gets: whether
// a reply is an answer, an artifact or a refusal, that the responder signed for
// the request with a given digest. It records nothing; the host records a late
// reply beside an absence with `deal node append`.
func dealNodeReplyCheckCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reply-check",
		Short: "Whether a reply carries the named responder's signature for the request with a given digest (seals nothing)",
		Long: `Check a reply file offline: it must parse as an evidence-request reply (an envelope or a refusal), name the
request with --request-digest, and carry a valid signature of --signer. The result is {"signed": true|false, "kind":
"artifact"|"refusal"}; a reply that does not qualify is signed: false, not an error. Nothing is recorded: this is the
check a reply gets that arrives after its request's absence was recorded.

signed checks that the reply parses and carries the responder's signature for the request. It does not check a
refusal's reason against the registered tokens, or the answer under the responder's pinned checkpoint key and the
witness receipts, as recording an answer with deal node request --response does: a late reply that passes this check
is not the same as a recorded, verified answer. --signer is the responder's signing key as 64 hex characters.`,
		Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			path, _ := c.Flags().GetString("reply")
			digest, _ := c.Flags().GetString("request-digest")
			signerFlag, _ := c.Flags().GetString("signer")
			if path == "" || digest == "" || signerFlag == "" {
				return cli.InputError("--reply, --request-digest and --signer are required")
			}
			keys, err := cli.ParseKeys([]string{signerFlag})
			if err != nil || len(keys) != 1 {
				return cli.InputError("--signer must be a 32-byte Ed25519 public key in hex")
			}
			signer := hex.EncodeToString(keys[0])
			raw, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			reply, err := evidencebook.ParseReply(evidencebook.Message{Octets: raw, MediaType: evidencebook.MediaTypeJSON})
			if err != nil {
				return cli.Output(c, map[string]any{"signed": false})
			}
			switch {
			case reply.Refusal != nil:
				r := reply.Refusal
				return cli.Output(c, map[string]any{"signed": r.KeyID == signer && r.RequestDigest == digest && r.Verify() == nil, "kind": "refusal"})
			case reply.Envelope != nil:
				e := reply.Envelope
				signed := e.RequestDigest == digest && e.Responder == signer
				if signed {
					body, bodyErr := e.SigningBody()
					sig, sigErr := hex.DecodeString(e.Sig)
					signed = bodyErr == nil && sigErr == nil && evidencerequest.VerifySignature(e.Responder, body, sig) == nil
				}
				return cli.Output(c, map[string]any{"signed": signed, "kind": "artifact"})
			}
			return cli.Output(c, map[string]any{"signed": false})
		},
	}
	cmd.Flags().String("reply", "", "The reply file (required)")
	cmd.Flags().String("request-digest", "", "The digest of the request it should answer (required)")
	cmd.Flags().String("signer", "", "The responder's signing key as hex (required)")
	return cmd
}

// nodeRequestInput is the request map of draft-mih-agent-evidence-request-00 in
// JSON, as `request --request` reads it (the same file `book request` reads).
// The book plugin keeps the same reader: the two plugins cannot link each
// other's package (the launcher boundary), and evidencebook exports the
// request as a struct only.
type nodeRequestInput struct {
	Subject  map[string]json.RawMessage `json:"subject"`
	Coverage struct {
		ExpectedPin  string          `json:"expected_pin,omitempty"`
		MinFreshness json.RawMessage `json:"min_freshness,omitempty"`
	} `json:"coverage"`
	Derivation string `json:"derivation,omitempty"`
	Deadline   string `json:"deadline,omitempty"`
	Nonce      string `json:"nonce,omitempty"`
	Route      string `json:"route,omitempty"`
	Profile    string `json:"profile,omitempty"`
}

func parseNodeRequest(label string, raw []byte) (evidencebook.EvidenceRequest, error) {
	var in nodeRequestInput
	if err := cli.DecodeJSONAs(label, raw, &in); err != nil {
		return evidencebook.EvidenceRequest{}, err
	}
	req := evidencebook.EvidenceRequest{
		Coverage:   evidencebook.Coverage{ExpectedPin: in.Coverage.ExpectedPin},
		Derivation: in.Derivation, Deadline: in.Deadline, Nonce: in.Nonce, Route: in.Route, Profile: in.Profile,
	}
	if len(in.Subject) != 1 {
		return req, cli.InputError(label + ": subject is a map with exactly one member, its form: full_history, checkpoints, checkpoint_range, record, exchange, range or correlation")
	}
	for form, content := range in.Subject {
		req.Subject.Kind = evidencebook.SubjectKind(form)
		var err error
		switch req.Subject.Kind {
		case evidencebook.SubjectFullHistory, evidencebook.SubjectCheckpoints:
			if string(bytes.TrimSpace(content)) != "null" {
				err = errors.New("its content is null")
			}
		case evidencebook.SubjectRecord, evidencebook.SubjectExchange:
			err = json.Unmarshal(content, &req.Subject.Digest)
		case evidencebook.SubjectRange, evidencebook.SubjectCheckpointRange:
			// *uint64 so a null position is refused rather than read as 0.
			var pair []*uint64
			if err = json.Unmarshal(content, &pair); err == nil && (len(pair) != 2 || pair[0] == nil || pair[1] == nil) {
				err = errors.New("its content is two log positions")
			} else if err == nil {
				req.Subject.Range = [2]uint64{*pair[0], *pair[1]}
			}
		case evidencebook.SubjectCorrelation:
			err = json.Unmarshal(content, &req.Subject.Correlation)
		default:
			err = errors.New("not a subject form")
		}
		if err != nil {
			return req, cli.InputError(fmt.Sprintf("%s: subject %q: %v", label, form, err))
		}
	}
	if floor := bytes.TrimSpace(in.Coverage.MinFreshness); len(floor) > 0 {
		req.Coverage.MinFreshness = &evidencebook.Freshness{}
		var err error
		switch {
		case string(floor) == "null":
			err = errors.New("null")
		case floor[0] == '"':
			err = json.Unmarshal(floor, &req.Coverage.MinFreshness.Time)
		default:
			var size uint64
			err = json.Unmarshal(floor, &size)
			req.Coverage.MinFreshness.Size = &size
		}
		if err != nil {
			return req, cli.InputError(label + ": min_freshness is a log size or an RFC 3339 UTC time")
		}
	}
	return req, nil
}
