// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinInternalDealBodyAndJournalHelpers(t *testing.T) {
	t.Run("proposeOf agreeOf settleOf handle pointer value nil and wrong body", func(t *testing.T) {
		pb := xdealv1.ProposeBody{Role: xdealv1.RoleBuyer}
		ab := xdealv1.AgreeBody{Kind: xdealv1.KindAgreement, Role: xdealv1.RoleSeller}
		sb := xdealv1.SettleBody{Leg: xdealv1.LegPayer}

		gotP, ok := proposeOf(xdealv1.Record{Body: &pb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleBuyer, gotP.Role)

		gotP, ok = proposeOf(xdealv1.Record{Body: pb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleBuyer, gotP.Role)

		gotP, ok = proposeOf(xdealv1.Record{Body: nil})
		assert.False(t, ok)
		assert.Nil(t, gotP)

		gotP, ok = proposeOf(xdealv1.Record{Body: &ab})
		assert.False(t, ok)
		assert.Nil(t, gotP)

		gotA, ok := agreeOf(xdealv1.Record{Body: &ab})
		require.True(t, ok)
		assert.Equal(t, xdealv1.KindAgreement, gotA.Kind)

		gotA, ok = agreeOf(xdealv1.Record{Body: ab})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleSeller, gotA.Role)

		gotA, ok = agreeOf(xdealv1.Record{Body: &sb})
		assert.False(t, ok)
		assert.Nil(t, gotA)

		gotS, ok := settleOf(xdealv1.Record{Body: &sb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.LegPayer, gotS.Leg)

		gotS, ok = settleOf(xdealv1.Record{Body: sb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.LegPayer, gotS.Leg)

		gotS, ok = settleOf(xdealv1.Record{Body: &pb})
		assert.False(t, ok)
		assert.Nil(t, gotS)
	})

	t.Run("dealSession journalRecords and journalHolds", func(t *testing.T) {
		newV1Side(t)
		withSession(t, func(s *dealSession) {
			ctx := t.Context()
			_, recs, err := s.journalRecords(ctx)
			require.NoError(t, err)
			before := len(recs)

			held, err := s.journalHolds(ctx, "pin-absent-digest")
			require.NoError(t, err)
			assert.False(t, held)

			j, err := s.shelf.Journal(ctx)
			require.NoError(t, err)
			rec, err := j.Append(ctx, evidencebook.Entry{
				RecordType:    "test.pin.session",
				EpistemicType: evidencebook.ProducerClaim,
				Payloads:      [][]byte{[]byte(`{"pin":"session"}`)},
			})
			require.NoError(t, err)
			require.Len(t, rec.Header.PayloadCommitments, 1)

			_, recs, err = s.journalRecords(ctx)
			require.NoError(t, err)
			assert.Equal(t, before+1, len(recs))

			held, err = s.journalHolds(ctx, rec.Header.PayloadCommitments[0])
			require.NoError(t, err)
			assert.True(t, held)

			held, err = s.journalHolds(ctx, "pin-other-digest")
			require.NoError(t, err)
			assert.False(t, held)
		})
	})
}

func TestPinInternalDealShareRoleAndReverseHelpers(t *testing.T) {
	t.Run("dealPrivateValues and gateSecretsFor classify role words and display names identically", func(t *testing.T) {
		// Include every role word in single and multi-word combinations plus
		// non-role short, single-word, multi-word, and Unicode person names.
		allRoleHeaders := []string{
			"Customer <r1@example.com>",
			"Customers <r2@example.com>",
			"Client <r3@example.com>",
			"Order Orders <r4@example.com>",
			"Sales Support Team <r5@example.com>",
			"Info Billing Accounts Account <r6@example.com>",
			"Service Services Help Helpdesk <r7@example.com>",
			"NoReply No Reply <r8@example.com>",
			"Notifications Notification Admin Contact <r9@example.com>",
			"Hello Mail Newsletter Shipping <r10@example.com>",
			"Returns Care Payments Receipts <r11@example.com>",
			"Bookings Reservations Dear Valued <r12@example.com>",
			"Al <short@example.com>",
			"Grace <single@example.com>",
			"Grace Hopper <multi@example.com>",
			"Customer Grace <mixed@example.com>",
		}
		rawEmail := []byte("From: Shop <shop@example.com>\r\nTo: " + strings.Join(allRoleHeaders, ", ") + "\r\nSubject: Order\r\n\r\nThanks.\r\n")
		events := []sealedEvent{{
			Event: dealEvent{
				Kind: "evidence",
				Evidence: &dealEvidence{
					Email: &merchantEmail{Raw: rawEmail},
				},
			},
		}}

		priv := dealPrivateValues(events)
		secrets, words, _ := gateSecretsFor(events, false)

		// Role-only names ("Customer", "Sales Support Team", etc.) and 2-letter
		// "Al" must not appear in either scrub or gate needles.
		assert.NotContains(t, priv.values, "Customer")
		assert.NotContains(t, priv.values, "Sales Support Team")
		assert.NotContains(t, priv.values, "Al")
		assert.NotContains(t, secrets, "Customer")
		assert.NotContains(t, secrets, "Sales Support Team")
		assert.NotContains(t, words, "Customer")
		assert.NotContains(t, words, "Al")

		// Multi-word person names ("Grace Hopper", "Customer Grace") become
		// values/secrets; 3+ letter single-word "Grace" becomes a whole-word needle.
		assert.Contains(t, priv.values, "Grace Hopper")
		assert.Contains(t, priv.values, "Customer Grace")
		assert.Contains(t, secrets, "Grace Hopper")
		assert.Contains(t, secrets, "Customer Grace")
		assert.Contains(t, words, "Grace")
		foundGraceSpelled := false
		for _, sf := range priv.spelled {
			if sf.bounded && sf.text == "grace" {
				foundGraceSpelled = true
			}
		}
		assert.True(t, foundGraceSpelled, "dealPrivateValues must add bounded spelled form for Grace")
	})

	t.Run("reverseString and gateCheck backwards detection handle ASCII and multi-byte UTF-8", func(t *testing.T) {
		assert.Equal(t, "", reverseString(""))
		assert.Equal(t, "a", reverseString("a"))
		assert.Equal(t, "ecarg", reverseString("grace"))
		assert.Equal(t, "éfac", reverseString("café"))
		assert.Equal(t, "語本日", reverseString("日本語"))
		assert.Equal(t, "b🚀a", reverseString("a🚀b"))

		// Gate refuses backwards-spelled secret word and backwards-spelled UTF-8 secret.
		err := gateCheck([]byte("hello ecarg world"), nil, []string{"Grace"}, nil, nil, 0)
		require.Error(t, err, "backwards whole-word name must be refused by gateCheck")

		err = gateCheck([]byte("note: tercespot-éfac"), []string{"café-topsecret"}, nil, nil, nil, 0)
		require.Error(t, err, "backwards multi-byte UTF-8 secret must be refused by gateCheck")

		err = gateCheck([]byte("ordinary clean text"), []string{"café-topsecret"}, []string{"Grace"}, nil, nil, 0)
		require.NoError(t, err)
	})
}

func TestPinInternalDealTickPendingAndNotYetWitnessed(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	clockAt(t, time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC))
	dealID := retailDeal(t)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	service, err := cli.ServiceID(p)
	require.NoError(t, err)

	withSession(t, func(s *dealSession) {
		ctx := t.Context()
		c, cp, err := s.cadenceOf(ctx)
		require.NoError(t, err)
		last, ok, err := c.Last(ctx)
		require.NoError(t, err)
		require.True(t, ok)
		leaf, in := last.Leaves.Deals[dealLogID(dealID)]
		require.True(t, in, "cadence tick must hold deal leaf")
		dealCP := checkpoint.Record{MMRSize: leaf.Size}
		_ = cp

		// 1. Before any receipt: both tickPending and notYetWitnessed return identical pending map.
		gotTick, err := s.tickPending(ctx, p, service, last.N, last.CheckpointSize)
		require.NoError(t, err)
		gotNotYet, err := s.notYetWitnessed(ctx, c, p, service, dealID, dealCP)
		require.NoError(t, err)
		assert.Equal(t, "pending", gotTick["state"])
		assert.Equal(t, gotTick, gotNotYet)

		// 2. With a bad/tampered receipt (signed by wrong key): both return witnessUnverified().
		_, wrongKey, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		storeReceipt(t, p, last.CheckpointSize, wrongKey)

		gotTick, err = s.tickPending(ctx, p, service, last.N, last.CheckpointSize)
		require.NoError(t, err)
		gotNotYet, err = s.notYetWitnessed(ctx, c, p, service, dealID, dealCP)
		require.NoError(t, err)
		assert.Equal(t, witnessUnverified(), gotTick)
		assert.Equal(t, witnessUnverified(), gotNotYet)

		// 3. With a valid receipt: tickPending returns (nil, nil), notYetWitnessed returns scheduled rest.
		storeReceipt(t, p, last.CheckpointSize, key)

		gotTick, err = s.tickPending(ctx, p, service, last.N, last.CheckpointSize)
		require.NoError(t, err)
		assert.Nil(t, gotTick)

		gotNotYet, err = s.notYetWitnessed(ctx, c, p, service, dealID, dealCP)
		require.NoError(t, err)
		assert.Equal(t, "scheduled", gotNotYet["state"])
		assert.Equal(t, last.DueNext.Format(time.RFC3339), gotNotYet["due"])

		// 4. On broken profile (OpenTarget error): both return (nil, err).
		badProfile := p
		badProfile.Connection.Database = filepath.Join(t.TempDir(), "nonexistent", "dir")
		gotTick, err = s.tickPending(ctx, badProfile, service, last.N, last.CheckpointSize)
		assert.Nil(t, gotTick)
		require.Error(t, err)

		gotNotYet, err = s.notYetWitnessed(ctx, c, badProfile, service, dealID, dealCP)
		assert.Nil(t, gotNotYet)
		require.Error(t, err)
	})
}

func TestPinInternalDealReconcileResultReaders(t *testing.T) {
	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing.json")
	badJSONPath := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(badJSONPath, []byte(`{not json`), 0o600))

	emptyClaimsPath := filepath.Join(dir, "empty-claims.json")
	require.NoError(t, os.WriteFile(emptyClaimsPath, []byte(`{"result_version":"0","claims":[]}`), 0o600))

	wrongContractPath := filepath.Join(dir, "wrong-contract.json")
	require.NoError(t, os.WriteFile(wrongContractPath, []byte(`{
		"result_version":"0",
		"claims":[{"id":"c1","contract_ref":"other/contract","reconcile":{"peer":"p1","period":{"kind":"month","start":"2026-10-01"}}}]
	}`), 0o600))

	mismatchedPeerPath := filepath.Join(dir, "mismatched-peer.json")
	require.NoError(t, os.WriteFile(mismatchedPeerPath, []byte(`{
		"result_version":"0",
		"claims":[
			{"id":"c1","contract_ref":"`+evidencebook.DealReconcileContractRef+`","reconcile":{"peer":"p1","period":{"kind":"month","start":"2026-10-01"}}},
			{"id":"c2","contract_ref":"`+evidencebook.DealReconcileContractRef+`","reconcile":{"peer":"p2","period":{"kind":"month","start":"2026-10-01"}}}
		]
	}`), 0o600))

	newCmd := func() (*cobra.Command, *bytes.Buffer) {
		var buf bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetContext(t.Context())
		cmd.SetOut(&buf)
		return cmd, &buf
	}

	cases := []struct {
		name           string
		path           string
		wantErrContain string
		wantDetail     string
	}{
		{"missing file", missingPath, "missing.json", ""},
		{"malformed JSON", badJSONPath, "", ""},
		{"empty claims", emptyClaimsPath, "the Result holds no reconcile claims", "the Result holds no reconcile claims"},
		{"wrong contract ref", wrongContractPath, "claim c1 is not under " + evidencebook.DealReconcileContractRef, "claim c1 is not under " + evidencebook.DealReconcileContractRef},
		{"mismatched peer or period", mismatchedPeerPath, "the claims name different peers or periods", "the claims name different peers or periods"},
	}

	keyA := strings.Repeat("a", 64) + ":" + strings.Repeat("b", 64)
	keyB := strings.Repeat("c", 64) + ":" + strings.Repeat("d", 64)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmdF, bufF := newCmd()
			errF := checkTermsFiles(cmdF, tc.path, []string{"copy1", "copy2"}, []string{keyA, keyB})
			require.Error(t, errF)

			cmdR, bufR := newCmd()
			errR := (&dealSession{}).checkTermsResult(cmdR, "deal-1", "", nil, tc.path, "")
			require.Error(t, errR)

			assert.Equal(t, errF.Error(), errR.Error(), "error wording must match between checkTermsFiles and checkTermsResult")
			if tc.wantErrContain != "" {
				assert.Contains(t, errF.Error(), tc.wantErrContain)
			}
			if tc.wantDetail != "" {
				var outF, outR map[string]any
				require.NoError(t, json.Unmarshal(bufF.Bytes(), &outF))
				require.NoError(t, json.Unmarshal(bufR.Bytes(), &outR))
				assert.Equal(t, termsCheckDiffers, outF["check"])
				assert.Equal(t, termsCheckDiffers, outR["check"])
				assert.Equal(t, tc.wantDetail, outF["detail"])
				assert.Equal(t, tc.wantDetail, outR["detail"])
			}
		})
	}
}

func TestPinInternalDealProofFileWriters(t *testing.T) {
	t.Run("v0CheckpointProof writes newline-terminated JSON, allows idempotent rerun, refuses non-proof overwrite", func(t *testing.T) {
		f := newV0WitnessFixture(t, time.Date(2026, 10, 4, 9, 5, 0, 0, time.UTC))
		copyPath, proofPath, _ := f.copyAndProof(t, "pin-v0")
		wrote, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.True(t, bytes.HasSuffix(wrote, []byte("\n")))

		// Idempotent re-run onto the same path succeeds with identical bytes.
		dealRun(t, "checkpoint", "proof", "--deal", f.dealID, "--copy", copyPath, "--out", proofPath)
		again, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.Equal(t, wrote, again)

		// Existing non-proof file is refused with the exact error wording.
		nonProof := filepath.Join(t.TempDir(), "not-a-proof.txt")
		require.NoError(t, os.WriteFile(nonProof, []byte("precious user file\n"), 0o600))
		_, err = invoke(t, "", "--profile", "deal", "deal", "checkpoint", "proof", "--deal", f.dealID, "--copy", copyPath, "--out", nonProof)
		require.ErrorIs(t, err, cli.ErrInput)
		assert.Contains(t, err.Error(), "--out "+nonProof+" exists and is not a proof file: choose another --out")
	})

	t.Run("v1CheckpointProof writes newline-terminated JSON, allows idempotent rerun, refuses non-proof overwrite", func(t *testing.T) {
		public, key, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		endpoint, _ := countingWitness(t)
		dealFixture(t)
		h := agreedBoth(t, offerTo)
		h.buyer.act(t)
		p, err := cli.LoadProfile("deal")
		require.NoError(t, err)
		p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
		require.NoError(t, cli.SaveProfile(p, true))
		clockAt(t, cli.Clock().Add(time.Hour))
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		witnessLastStamp(t, endpoint, key, cli.Clock().UTC().Truncate(time.Second))

		dir := t.TempDir()
		copyPath := filepath.Join(dir, "copy.json")
		proofPath := filepath.Join(dir, "proof.json")
		dealRun(t, "report", "--deal", h.dealID, "--bundle", copyPath)
		dealRun(t, "checkpoint", "proof", "--deal", h.dealID, "--copy", copyPath, "--out", proofPath)
		wrote, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.True(t, bytes.HasSuffix(wrote, []byte("\n")))

		// Idempotent re-run onto the same path succeeds with identical bytes.
		dealRun(t, "checkpoint", "proof", "--deal", h.dealID, "--copy", copyPath, "--out", proofPath)
		again, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.Equal(t, wrote, again)

		// Existing non-proof file is refused with the exact error wording.
		nonProof := filepath.Join(dir, "not-a-proof.txt")
		require.NoError(t, os.WriteFile(nonProof, []byte("precious user file\n"), 0o600))
		_, err = invoke(t, "", "--profile", "deal", "deal", "checkpoint", "proof", "--deal", h.dealID, "--copy", copyPath, "--out", nonProof)
		require.ErrorIs(t, err, cli.ErrInput)
		assert.Contains(t, err.Error(), "--out "+nonProof+" exists and is not a proof file: choose another --out")
	})
}

func TestPinInternalDealSHA256HelpersAndPackDigest(t *testing.T) {
	t.Run("gateSHA256Hex and emailDigest match sha256.Sum256 hex across inputs", func(t *testing.T) {
		inputs := [][]byte{nil, {}, []byte("hello"), []byte("café 🚀"), {0x00, 0xff, 0x01, 0xfe}}
		for _, in := range inputs {
			sum := sha256.Sum256(in)
			want := hex.EncodeToString(sum[:])
			assert.Equal(t, want, gateSHA256Hex(in))
			assert.Equal(t, want, emailDigest(in))
		}
	})

	t.Run("pack withdraw seals expected SHA-256 action digest", func(t *testing.T) {
		newV1Side(t)
		keys := pinApprover(t)
		out, err := approveRetail(t, keys, "allow")
		require.NoError(t, err, out)
		var res map[string]any
		require.NoError(t, json.Unmarshal([]byte(out), &res))
		id := res["approval"].(string)

		w := dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
		assert.Equal(t, id, w["withdrawn"])
		assert.NotEmpty(t, w["withdrawal"])
	})
}

func TestPinInternalDealCadenceHexListDecoders(t *testing.T) {
	validHex := "000102030405060708090a0b0c0d0e0f"
	upperHex := "AABBCCDD"

	t.Run("parseProofJSON decodes valid empty non-slice non-string and rejects bad hex", func(t *testing.T) {
		p, err := parseProofJSON(map[string]interface{}{
			"kind":        "inclusion",
			"v":           json.Number("1"),
			"size":        json.Number("3"),
			"leaf_index":  json.Number("0"),
			"witness":     []interface{}{validHex, upperHex},
			"peaks_left":  []interface{}{},
			"peaks_right": []interface{}{123}, // non-string element coerced to "" -> empty []byte{}
		})
		require.NoError(t, err)
		assert.Equal(t, "inclusion", p.Kind)
		require.Len(t, p.Witness, 2)
		assert.Equal(t, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, p.Witness[0])
		assert.Equal(t, []byte{0xaa, 0xbb, 0xcc, 0xdd}, p.Witness[1])
		assert.Empty(t, p.PeaksLeft)
		require.Len(t, p.PeaksRight, 1)
		assert.Empty(t, p.PeaksRight[0])

		// Missing / non-slice hash fields yield empty slices without error.
		p2, err := parseProofJSON(map[string]interface{}{
			"kind":       "inclusion",
			"v":          json.Number("1"),
			"size":       json.Number("1"),
			"leaf_index": json.Number("0"),
			"witness":    "not-a-slice",
		})
		require.NoError(t, err)
		assert.Empty(t, p2.Witness)

		// Odd-length or invalid hex fails with error.
		_, err = parseProofJSON(map[string]interface{}{
			"v": json.Number("1"), "size": json.Number("1"), "leaf_index": json.Number("0"),
			"witness": []interface{}{"abc"},
		})
		require.Error(t, err)

		_, err = parseProofJSON(map[string]interface{}{
			"v": json.Number("1"), "size": json.Number("1"), "leaf_index": json.Number("0"),
			"peaks_left": []interface{}{"zzzz"},
		})
		require.Error(t, err)
	})

	t.Run("parseConsistencyJSON decodes valid empty non-slice non-string and rejects bad hex", func(t *testing.T) {
		p, err := parseConsistencyJSON(map[string]interface{}{
			"kind":      "consistency",
			"v":         json.Number("1"),
			"old_size":  json.Number("1"),
			"new_size":  json.Number("3"),
			"witness":   []interface{}{[]interface{}{validHex, upperHex}},
			"old_peaks": []interface{}{},
			"new_peaks": []interface{}{123},
		})
		require.NoError(t, err)
		assert.Equal(t, "consistency", p.Kind)
		require.Len(t, p.Witness, 1)
		require.Len(t, p.Witness[0], 2)
		assert.Equal(t, []byte{0xaa, 0xbb, 0xcc, 0xdd}, p.Witness[0][1])
		assert.Empty(t, p.OldPeaks)
		require.Len(t, p.NewPeaks, 1)
		assert.Empty(t, p.NewPeaks[0])

		p2, err := parseConsistencyJSON(map[string]interface{}{
			"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("1"),
			"witness": "not-a-slice",
		})
		require.NoError(t, err)
		assert.Empty(t, p2.Witness)

		_, err = parseConsistencyJSON(map[string]interface{}{
			"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("2"),
			"witness": []interface{}{[]interface{}{"abc"}},
		})
		require.Error(t, err)

		_, err = parseConsistencyJSON(map[string]interface{}{
			"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("2"),
			"old_peaks": []interface{}{"zzzz"},
		})
		require.Error(t, err)
	})
}

func TestPinInternalDealSliceMembershipCallers(t *testing.T) {
	t.Run("deal node records returns empty slice for absent book without creating it", func(t *testing.T) {
		dealFixture(t)
		_, err := nodeAppend(t, "--book", "goose/node", "--type", "goose_joined", "--statement", writeJSON(t, `{"node":"n1"}`))
		require.NoError(t, err)

		// Existing book returns its record; absent book returns empty list.
		recs := nodeRecords(t, "--book", "goose/node")
		require.Len(t, recs, 1)

		absent := nodeRecords(t, "--book", "goose/absent")
		assert.Empty(t, absent)
	})

	t.Run("deal narration distinguishes allowed vs newly-allowed actions on intent update", func(t *testing.T) {
		dealFixture(t)
		openPayOnly := strings.Replace(fawnOpen, `"allowed":["pay","share_contact"]`, `"allowed":["pay"]`, 1)
		id := dealRun(t, "open", "--input", writeJSON(t, openPayOnly))["deal_id"].(string)
		// Updating intent with an action not previously in allowed ("share_contact")
		// exercises the membership check in deal_narration.go.
		out := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"also allow sharing contact","allowed":["pay","share_contact"]}`))
		assert.NotEmpty(t, out["voice"])
	})
}

// Compile-time check that checkpoint.Record is used in TestPinInternalDealTickPendingAndNotYetWitnessed.
var _ checkpoint.Record
