// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	emit "github.com/action-state-group/capsule-evidence/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/sent-message/vectors.json: the sent message, the new
// members of an offer and an agreement, and sent pairs of messages
// (PROFILE.md, evidencebook#3410). Rust and Python read the same file.
// EB_WRITE_KIND1_VECTORS=1 rewrites it.
const kind1Vectors = "../../../../testdata/deal-v1/sent-message/vectors.json"

type kind1Case struct {
	Name   string          `json:"name"`
	Record json.RawMessage `json:"record,omitempty"`
	Pair   json.RawMessage `json:"pair,omitempty"`
	Valid  bool            `json:"valid"`
	Stage  string          `json:"stage,omitempty"`
}

func kind1Cases(t *testing.T) []kind1Case {
	t.Helper()
	load := func(path string) map[string]any {
		raw, err := os.ReadFile("../x-deal-v1/fixtures/appendix-a/" + path)
		require.NoError(t, err)
		var v map[string]any
		require.NoError(t, json.Unmarshal(raw, &v))
		if inner, ok := v["record"].(map[string]any); ok {
			return inner
		}
		return v
	}
	offer, agreement := load("buyer-journal/05-offer.json"), load("buyer-book/01-agreement.json")
	// with is rec with its body and block members set; a nil value removes one.
	with := func(rec map[string]any, body, block map[string]any) json.RawMessage {
		out := maps.Clone(rec)
		for name, change := range map[string]map[string]any{"body": body, "x-deal-v1": block} {
			m := maps.Clone(out[name].(map[string]any))
			for k, v := range change {
				if v == nil {
					delete(m, k)
				} else {
					m[k] = v
				}
			}
			out[name] = m
		}
		raw, err := json.Marshal(out)
		require.NoError(t, err)
		return raw
	}
	hexA, hexB := strings.Repeat("a", 64), strings.Repeat("b", 64)
	dealID := offer["x-deal-v1"].(map[string]any)["deal_id"].(string)
	block := map[string]any{"profile": "x-deal-v1", "canonicalization": "jcs", "record_type": TypeSentMessage,
		"at": "2026-11-01T10:00:00Z"}
	message := map[string]any{"x-deal-v1": block, "body": map[string]any{"conversation": hexA, "previous": nil,
		"seen": nil, "to": nil, "content_commitment": hexB}}
	set := func(m map[string]any) json.RawMessage {
		body := maps.Clone(message["body"].(map[string]any))
		maps.Copy(body, m)
		raw, err := json.Marshal(map[string]any{"x-deal-v1": block, "body": body})
		require.NoError(t, err)
		return raw
	}
	messages := map[string]any{"sent": hexA, "seen": nil}
	noMessages := map[string]any{"sent": nil, "seen": nil}
	ref := map[string]any{"type": "record", "digest_alg": nil, "digest": hexA}
	if r, ok := offer["body"].(map[string]any)["counter_to"].(map[string]any); ok {
		ref = maps.Clone(r)
		ref["digest"] = hexA
	} else if r, ok := agreement["body"].(map[string]any)["offer"].(map[string]any); ok {
		ref = maps.Clone(r)
		ref["digest"] = hexA
	}
	record := func(name string, raw json.RawMessage, stage string) kind1Case {
		return kind1Case{Name: name, Record: raw, Valid: stage == "", Stage: stage}
	}
	cases := []kind1Case{
		record("a first message, before any deal", set(nil), ""),
		record("a message of a deal, after others", with(message, map[string]any{"previous": hexA, "seen": hexB, "to": "key"},
			map[string]any{"deal_id": dealID}), ""),
		record("a message with its text in the record", set(map[string]any{"text": "hello"}), StageSchema),
		record("a message with no commitment", with(message, map[string]any{"content_commitment": nil}, nil), StageSchema),
		record("a conversation that is not 64 hex", set(map[string]any{"conversation": "c1"}), StageSchema),
		record("a message with a place in the journal", with(message, nil, map[string]any{"seq": 1}), StageRecord),
		record("a message with marks", with(message, nil, map[string]any{"marks": []any{"m"}}), StageRecord),
		record("an offer with its conversation", with(offer, map[string]any{"conversation": hexA}, nil), ""),
		record("an offer with messages", with(offer, map[string]any{"conversation": hexA, "messages": messages}, nil), ""),
		record("an offer that replaces an agreement", with(offer, map[string]any{"replaces": ref}, nil), ""),
		record("an offer with messages and no conversation", with(offer, map[string]any{"messages": messages}, nil), StageRecord),
		record("an offer whose messages name none", with(offer, map[string]any{"conversation": hexA, "messages": noMessages}, nil), StageRecord),
		record("an agreement with a pin", with(agreement, map[string]any{"journal_pin": map[string]any{"root": hexA}}, nil), ""),
		record("an agreement with messages", with(agreement, map[string]any{"messages": messages}, nil), ""),
		record("an agreement whose messages name none", with(agreement, map[string]any{"messages": noMessages}, nil), StageRecord),
		record("a pin that states a count", with(agreement, map[string]any{"journal_pin": map[string]any{"root": hexA, "count": 3}}, nil), StageSchema),
		record("a pin with no root", with(agreement, map[string]any{"journal_pin": map[string]any{}}, nil), StageSchema),
	}
	pair := func(name, actionID, stage string, raw json.RawMessage) kind1Case {
		identity, err := emit.NewEd25519SigningIdentity(testKey(7))
		require.NoError(t, err)
		sealed, err := emit.Seal(emit.SealInput{
			Capsule: emit.Input{ActionID: actionID, ActionType: emit.ActionTypeFYI, Operator: "buyer-agent", Developer: "xdealv1-test",
				Timestamp: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)},
			Payload: raw, Identity: identity,
		})
		require.NoError(t, err)
		p, err := Pair(sealed.Payload, sealed.Envelope, raw)
		require.NoError(t, err)
		return kind1Case{Name: name, Pair: p, Valid: stage == "", Stage: stage}
	}
	before := set(nil)
	after := with(message, nil, map[string]any{"deal_id": dealID})
	return append(cases,
		pair("a sent message before any deal", hexA+SentSuffix, "", before),
		pair("a sent message of a deal", hexA+SentSuffix, "", after),
		pair("a sent message named by its deal", dealID+SentSuffix, StageSent, after),
		pair("a sent message of another conversation", hexB+SentSuffix, StageSent, before),
	)
}

func TestSentMessageVectors(t *testing.T) {
	if os.Getenv("EB_WRITE_KIND1_VECTORS") == "1" {
		raw, err := json.MarshalIndent(map[string]any{"cases": kind1Cases(t)}, "", " ")
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll("../../../../testdata/deal-v1/sent-message", 0o755))
		require.NoError(t, os.WriteFile(kind1Vectors, append(raw, '\n'), 0o644))
	}
	raw, err := os.ReadFile(kind1Vectors)
	require.NoError(t, err)
	var v struct {
		Cases []kind1Case `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(raw, &v))
	require.Len(t, v.Cases, len(kind1Cases(t)))
	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			var err error
			if c.Pair != nil {
				_, err = VerifySent(c.Pair, nil)
			} else {
				err = Check(c.Record)
			}
			if !c.Valid {
				var se *StageError
				require.True(t, errors.As(err, &se), "%v", err)
				assert.Equal(t, c.Stage, se.Stage)
				return
			}
			require.NoError(t, err)
			if c.Record != nil {
				rec, err := Decode(c.Record)
				require.NoError(t, err)
				again, _, err := Encode(rec)
				require.NoError(t, err)
				assert.JSONEq(t, string(c.Record), string(again))
			}
		})
	}
}
