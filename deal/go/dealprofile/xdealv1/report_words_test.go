// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/deal-v1/own-words: base.json is a keep copy's words as the writer
// made them (internal/deal, EB_WRITE_WORDS_VECTORS=1), with the same journal
// checkpointed by two keys the agreement does not name; cases.json is what a
// reader decides on it, unchanged and changed. Go, Rust and Python read it.
const wordsVectors = "../../../../testdata/deal-v1/own-words/"

type wordsCase struct {
	Name          string          `json:"name"`
	Audience      string          `json:"audience"`
	DealID        string          `json:"deal_id"`
	CheckpointKey string          `json:"checkpoint_key"`
	Intent        string          `json:"intent"`
	Words         json.RawMessage `json:"words"`
	OK            bool            `json:"ok"`
	// AgreedAt is the agreement's time, where a case turns on it.
	AgreedAt string `json:"agreed_at,omitempty"`
}

func wordsCases(t *testing.T) []wordsCase {
	t.Helper()
	raw, err := os.ReadFile(wordsVectors + "base.json")
	require.NoError(t, err)
	var base struct {
		Agreement json.RawMessage `json:"agreement"`
		Words     json.RawMessage `json:"words"`
		RecordKey json.RawMessage `json:"record_key_checkpoint"`
		OtherKey  json.RawMessage `json:"other_key_checkpoint"`
	}
	require.NoError(t, json.Unmarshal(raw, &base))
	agreement, err := VerifyBook(base.Agreement)
	require.NoError(t, err)
	ag, ok := asAgree(agreement.Record.Body)
	require.True(t, ok)
	require.NotNil(t, ag.Intent)

	var cases []wordsCase
	add := func(name string, ok bool, edit func(c *wordsCase, w map[string]any)) {
		var w map[string]any
		require.NoError(t, json.Unmarshal(base.Words, &w))
		c := wordsCase{Name: name, Audience: dealprofile.AudienceKeep, DealID: agreement.Record.Block.DealID,
			CheckpointKey: ag.CheckpointKey, Intent: ag.Intent.Digest, OK: ok}
		if edit != nil {
			edit(&c, w)
		}
		out, err := json.Marshal(w)
		require.NoError(t, err)
		c.Words = out
		cases = append(cases, c)
	}
	lines := func(w map[string]any) []any { return w["lines"].([]any) }
	line := func(w map[string]any, i int) map[string]any { return lines(w)[i].(map[string]any) }
	member := func(m map[string]any, path ...string) map[string]any {
		for _, p := range path {
			m = m[p].(map[string]any)
		}
		return m
	}
	opening := func(w map[string]any, i int) map[string]any {
		return line(w, i)["openings"].([]any)[0].(map[string]any)
	}
	zero := strings.Repeat("0", 64)

	add("the words as the copy carries them", true, nil)
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAudit, dealprofile.AudienceAdjudicator} {
		add("on a copy for another reader: "+audience, false, func(c *wordsCase, _ map[string]any) { c.Audience = audience })
	}
	for name, cp := range map[string]json.RawMessage{"a checkpoint the record key signed": base.RecordKey, "a checkpoint another key signed": base.OtherKey} {
		add(name, false, func(_ *wordsCase, w map[string]any) {
			var v any
			require.NoError(t, json.Unmarshal(cp, &v))
			w["checkpoints"] = []any{v}
		})
	}
	add("a checkpoint whose listed root is not the signed one", false, func(_ *wordsCase, w map[string]any) { w["checkpoints"].([]any)[0].(map[string]any)["root"] = zero })
	add("a text that does not open the commitment", false, func(_ *wordsCase, w map[string]any) { opening(w, 0)["text"] = "buy two" })
	add("an opening of another member", false, func(_ *wordsCase, w map[string]any) { opening(w, 0)["member"] = "nonce" })
	add("no opening", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["openings"] = []any{} })
	add("a record_id that is not the record's digest", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["record_id"] = zero })
	add("the header of another record", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["header"] = line(w, 1)["header"] })
	add("a header that links another record", false, func(_ *wordsCase, w map[string]any) {
		member(line(w, 0), "header")["links"] = []any{map[string]any{"rel": "cites", "record": zero}}
	})
	add("a Capsule that does not commit to the header", false, func(_ *wordsCase, w map[string]any) {
		member(line(w, 0), "header")["committed_at"] = "2020-01-01T00:00:00Z"
	})
	add("a Capsule whose id does not recompute", false, func(_ *wordsCase, w map[string]any) { member(line(w, 0), "capsule")["operator"] = "someone else" })
	add("an inclusion proof of another place", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["inclusion"] = line(w, 1)["inclusion"] })
	add("a proof hash in upper case", false, func(_ *wordsCase, w map[string]any) {
		for _, name := range []string{"witness", "peaks_left", "peaks_right"} {
			if list, ok := member(line(w, 0), "inclusion")[name].([]any); ok && len(list) > 0 {
				list[0] = strings.ToUpper(list[0].(string))
				return
			}
		}
		panic("the first line's proof has no hash")
	})
	add("a commitment member named in upper case", false, func(_ *wordsCase, w map[string]any) {
		compute := member(member(line(w, 0), "capsule"), "model_attestation")["compute_attestation"].(map[string]any)
		compute["AGENT_INPUT_DIGEST"] = compute["agent_input_digest"]
		delete(compute, "agent_input_digest")
	})
	add("a text that is not a string", false, func(_ *wordsCase, w map[string]any) { opening(w, 0)["text"] = 7 })
	add("a checkpoint index past 32 bits", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["checkpoint"] = uint64(4294967296) })
	add("a line under no checkpoint", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["checkpoint"] = 1 })
	add("one record twice", false, func(_ *wordsCase, w map[string]any) { w["lines"] = append(lines(w), line(w, 0)) })
	add("no line", false, func(_ *wordsCase, w map[string]any) { w["lines"] = []any{} })
	add("an intent the agreement does not cite", false, func(c *wordsCase, _ map[string]any) { c.Intent = zero })
	add("an approval of another deal", false, func(c *wordsCase, _ map[string]any) { c.DealID = "deal-0000000000000000" })
	checkpoint := func(w map[string]any) map[string]any { return w["checkpoints"].([]any)[0].(map[string]any) }
	add("a line that names no checkpoint member", false, func(_ *wordsCase, w map[string]any) { delete(line(w, 0), "checkpoint") })
	add("a line with a null record_id", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["record_id"] = nil })
	add("a record_id that is not a string", false, func(_ *wordsCase, w map[string]any) { line(w, 0)["record_id"] = []any{} })
	add("an inclusion proof without its leaf_index", false, func(_ *wordsCase, w map[string]any) { delete(member(line(w, 0), "inclusion"), "leaf_index") })
	add("an inclusion proof with a null witness", false, func(_ *wordsCase, w map[string]any) { member(line(w, 0), "inclusion")["witness"] = nil })
	add("an inclusion proof whose version is true", false, func(_ *wordsCase, w map[string]any) { member(line(w, 0), "inclusion")["v"] = true })
	add("the default leaf format named", true, func(_ *wordsCase, w map[string]any) { member(line(w, 0), "inclusion")["leaf"] = "cll-02" })
	add("an empty leaf format", false, func(_ *wordsCase, w map[string]any) { member(line(w, 0), "inclusion")["leaf"] = "" })
	add("another leaf format", false, func(_ *wordsCase, w map[string]any) { member(line(w, 0), "inclusion")["leaf"] = "mmr-profile-01" })
	for _, c := range []struct {
		name, leaf string
		ok         bool
	}{
		{"an mmr-profile-01 proof", "mmr-profile-01", true},
		{"an mmr-profile-01 proof that names no leaf", "", false},
		{"a leaf format no reader takes", "cll-03", false},
	} {
		one := mmrWordsCase(t, base.Words)
		one.Name, one.OK = c.name, c.ok
		var w ReportWords
		require.NoError(t, json.Unmarshal(one.Words, &w))
		w.Lines[0].Inclusion.Leaf = c.leaf
		one.Words = extJSON(t, w)
		cases = append(cases, one)
	}
	add("a Capsule that carries a signature", false, func(_ *wordsCase, w map[string]any) {
		member(line(w, 0), "capsule")["signature"] = map[string]any{"deal_id": "another deal"}
	})
	add("a Capsule that carries a key_id", false, func(_ *wordsCase, w map[string]any) { member(line(w, 0), "capsule")["key_id"] = "anything" })
	add("a checkpoint issued at another instant of its second", false, func(_ *wordsCase, w map[string]any) {
		at := checkpoint(w)["issued_at"].(string)
		when, err := time.Parse(time.RFC3339Nano, at)
		require.NoError(t, err)
		checkpoint(w)["issued_at"] = when.Add(123 * time.Millisecond).Format(time.RFC3339Nano)
	})
	add("a checkpoint whose entries is not an integer", false, func(_ *wordsCase, w map[string]any) {
		checkpoint(w)["entries"] = json.RawMessage(fmt.Sprintf("%v.0", checkpoint(w)["entries"]))
	})
	add("a checkpoint member spelled otherwise", false, func(_ *wordsCase, w map[string]any) {
		checkpoint(w)["ROOT"] = checkpoint(w)["root"]
		delete(checkpoint(w), "root")
	})
	add("a checkpoint statement as a list of bytes", false, func(_ *wordsCase, w map[string]any) {
		raw, err := base64.StdEncoding.DecodeString(checkpoint(w)["statement"].(string))
		require.NoError(t, err)
		list := make([]any, len(raw))
		for i, b := range raw {
			list[i] = int(b)
		}
		checkpoint(w)["statement"] = list
	})
	add("a checkpoint statement with a line break", false, func(_ *wordsCase, w map[string]any) {
		text := checkpoint(w)["statement"].(string)
		checkpoint(w)["statement"] = text[:4] + "\n" + text[4:]
	})
	add("a checkpoint time written with a JSON escape", true, func(_ *wordsCase, w map[string]any) {
		at := checkpoint(w)["issued_at"].(string)
		require.True(t, strings.HasSuffix(at, "Z"), at)
		checkpoint(w)["issued_at"] = json.RawMessage(`"` + strings.TrimSuffix(at, "Z") + `\u005a"`)
	})
	add("a checkpoint with a null issued_at", false, func(_ *wordsCase, w map[string]any) { checkpoint(w)["issued_at"] = nil })
	return cases
}

func TestOwnWordsVectors(t *testing.T) {
	if os.Getenv("EB_WRITE_WORDS_VECTORS") == "1" {
		raw, err := json.MarshalIndent(wordsCases(t), "", " ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(wordsVectors+"cases.json", append(raw, '\n'), 0o644))
	}
	raw, err := os.ReadFile(wordsVectors + "cases.json")
	require.NoError(t, err)
	var cases []wordsCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.Len(t, cases, len(wordsCases(t)))
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var w ReportWords
			if err := strictUnmarshal(c.Words, &w); err != nil {
				require.False(t, c.OK, "%v", err)
				return
			}
			err := verifyWords(w, c.Audience, c.DealID, AgreeBody{CheckpointKey: c.CheckpointKey, Intent: &Ref{Digest: c.Intent}})
			if c.OK {
				require.NoError(t, err)
				return
			}
			assert.Error(t, err)
		})
	}
}

// The two keys the refused checkpoints are signed by sign a true checkpoint
// of the same journal: only the key is wrong.
func TestOwnWordsOtherKeysSignTheSameJournal(t *testing.T) {
	raw, err := os.ReadFile(wordsVectors + "base.json")
	require.NoError(t, err)
	var base struct {
		Words     ReportWords             `json:"words"`
		RecordKey evidencebook.Checkpoint `json:"record_key_checkpoint"`
		OtherKey  evidencebook.Checkpoint `json:"other_key_checkpoint"`
	}
	require.NoError(t, json.Unmarshal(raw, &base))
	var held evidencebook.Checkpoint
	require.NoError(t, json.Unmarshal(base.Words.Checkpoints[0], &held))
	for _, cp := range []evidencebook.Checkpoint{base.RecordKey, base.OtherKey} {
		assert.Equal(t, held.Root, cp.Root)
		assert.NotEqual(t, held.KeyID, cp.KeyID)
		_, err := evidencebook.VerifyCheckpoints([]evidencebook.Checkpoint{cp}, nil, cp.KeyID)
		assert.NoError(t, err)
	}
}

// A confirm_limits approval is of the cited intent only when that is the one
// record it approves: a ref of another kind to it does not make it so.
func TestAConfirmationApprovesOnlyTheCitedIntent(t *testing.T) {
	cited, other := strings.Repeat("a", 64), strings.Repeat("b", 64)
	rec := func(refs ...RelRef) Record { return Record{Block: Block{Refs: refs}} }
	assert.True(t, approvesOnly(rec(RelRef{Rel: "approves", Digest: cited}), cited))
	assert.False(t, approvesOnly(rec(RelRef{Rel: "approves", Digest: other}, RelRef{Rel: "source", Digest: cited}), cited))
	assert.False(t, approvesOnly(rec(RelRef{Rel: "approves", Digest: cited}, RelRef{Rel: "approves", Digest: other}), cited))
	assert.False(t, approvesOnly(rec(), cited))
}

// copy.json is one whole keep copy with words, as a holder's writer made it:
// every reader and the page accept the same file (actionstate#3405).
func TestTheSharedCopyWithWordsIsRead(t *testing.T) {
	raw, err := os.ReadFile(wordsVectors + "copy.json")
	require.NoError(t, err)
	var copied struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(raw, &copied))
	require.Contains(t, string(copied.Extensions[Profile]), `"words"`)
	_, err = VerifyReportBundle(copied.Extensions["x-deal-report/v0"], copied.Extensions[Profile])
	require.NoError(t, err)
}

// copy-null-words.json is that copy with "words": null. A null member reads as
// left out (actionstate#3405): the answer is that of the copy without it.
func TestACopyWithNullWordsReadsAsOneWithout(t *testing.T) {
	raw, err := os.ReadFile(wordsVectors + "copy-null-words.json")
	require.NoError(t, err)
	require.Regexp(t, `"words":\s*null`, string(raw))
	var copied struct {
		Extensions map[string]any `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(raw, &copied))
	ext := copied.Extensions[Profile].(map[string]any)
	report, err := json.Marshal(copied.Extensions["x-deal-report/v0"])
	require.NoError(t, err)
	read := func() (any, error) {
		b, err := json.Marshal(ext)
		require.NoError(t, err)
		got, err := VerifyReportBundle(report, b)
		return got, err
	}
	null, err := read()
	require.NoError(t, err)
	delete(ext["book"].(map[string]any), "words")
	without, err := read()
	require.NoError(t, err)
	assert.Equal(t, without, null)
}

// A member that differs only in case is another member, to every reader. The
// vector of this is refused by the Capsule's id too, so it is checked here.
func TestTheCommitmentMemberIsReadByItsExactName(t *testing.T) {
	capsule := func(name string) map[string]any {
		return map[string]any{"model_attestation": map[string]any{"compute_attestation": map[string]any{name: "aa"}}}
	}
	assert.Equal(t, "aa", committedInput(capsule("agent_input_digest")))
	assert.Nil(t, committedInput(capsule("AGENT_INPUT_DIGEST")))
}

// mmrWordsCase is the words of a deal whose journal log has the
// mmr-profile-01 leaf: the first line of the base words, its intent cited by
// a new agreement and appended to that buyer's journal.
func mmrWordsCase(t *testing.T, baseWords json.RawMessage) wordsCase {
	t.Helper()
	ctx := context.Background()
	var words ReportWords
	require.NoError(t, json.Unmarshal(baseWords, &words))
	line := words.Lines[0]
	intent, err := Decode(line.Record)
	require.NoError(t, err)
	d := newBundleDealCiting(t, nil, func(string) Record { return intent })
	log, err := d.buyer.shelf.Journal(ctx)
	require.NoError(t, err)
	d.buyer.tick()
	sealed, err := log.Append(ctx, evidencebook.Entry{RecordType: "deal_step", EpistemicType: evidencebook.ProducerClaim,
		Payloads: [][]byte{jcsOf(t, intent)}})
	require.NoError(t, err)
	d.buyer.tick()
	_, err = d.buyer.cadence.Stamp(ctx, d.buyer.now)
	require.NoError(t, err)
	cps, err := log.Checkpoints(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, cps)
	at := cps[len(cps)-1]
	bundle, err := log.Bundle(ctx, evidencebook.BundleRequest{Root: sealed.RecordID, Include: []string{sealed.RecordID}, At: &at, DisclosureRecordedElsewhere: true})
	require.NoError(t, err)
	var doc struct {
		Records     []map[string]json.RawMessage `json:"records"`
		Disclosures map[string]struct {
			Header json.RawMessage `json:"agent_input"`
		} `json:"disclosures"`
		Certificate struct {
			Leaf        string `json:"leaf"`
			Memberships map[string]struct {
				Proof WordsInclusion `json:"inclusion_proof"`
			} `json:"memberships"`
		} `json:"completeness_certificate"`
	}
	require.NoError(t, json.Unmarshal(bundle.JSON, &doc))
	require.Equal(t, "mmr-profile-01", doc.Certificate.Leaf)
	require.Len(t, doc.Records, 1)
	for name := range canonical.LocalOnlyFields {
		delete(doc.Records[0], name)
	}
	line.Checkpoint = 0
	line.Header, line.Capsule = doc.Disclosures[sealed.RecordID].Header, extJSON(t, doc.Records[0])
	line.Inclusion = doc.Certificate.Memberships[sealed.RecordID].Proof
	agreement, err := VerifyBook(d.buyerAgPair)
	require.NoError(t, err)
	ag, ok := asAgree(agreement.Record.Body)
	require.True(t, ok)
	return wordsCase{Audience: dealprofile.AudienceKeep, DealID: agreement.Record.Block.DealID,
		CheckpointKey: ag.CheckpointKey, Intent: ag.Intent.Digest,
		Words: extJSON(t, ReportWords{Checkpoints: []json.RawMessage{extJSON(t, at)}, Lines: []WordsLine{line}})}
}
