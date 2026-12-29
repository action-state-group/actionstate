// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/internal/plugin/recordkey"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pg5PageKeysFixture struct {
	Target          string                 `json:"target"`
	ContextAndParse []pg5PageKeyParseCase  `json:"context_and_parse"`
	PageRecordKeys  []pg5RecordKeyKeepCase `json:"page_record_keys"`
	RefuseMLDSAPage []pg5RefusePageCase    `json:"refuse_mldsa_page"`
	CLIEndToEnd     []pg5PageKeysCLICase   `json:"cli_end_to_end"`
}

type pg5ParsedKeyDesc struct {
	Alg       int64  `json:"alg"`
	PubLen    int    `json:"pub_len"`
	PubSHA256 string `json:"pub_sha256"`
}

type pg5PageKeyParseCase struct {
	Name      string             `json:"name"`
	HexCount  int                `json:"hex_count"`
	Keys      []pg5ParsedKeyDesc `json:"keys"`
	ErrorKind string             `json:"error_kind,omitempty"`
	Error     string             `json:"error,omitempty"`
}

type pg5RecordKeyKeepCase struct {
	Name string             `json:"name"`
	Kept []pg5ParsedKeyDesc `json:"kept"`
}

type pg5RefusePageCase struct {
	Name      string `json:"name"`
	Allowed   bool   `json:"allowed"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg5PageKeysCLICase struct {
	Name              string `json:"name"`
	ExitError         bool   `json:"exit_error"`
	ErrorKind         string `json:"error_kind,omitempty"`
	ErrorText         string `json:"error_text,omitempty"`
	FileExists        bool   `json:"file_exists"`
	HasPageKeySource  bool   `json:"has_page_key_source,omitempty"`
	MLDSAKeyCount     int    `json:"mldsa_key_count,omitempty"`
	ExistingUnchanged bool   `json:"existing_unchanged,omitempty"`
}

func pg5DescribeKeys(keys []cosekey.Key) []pg5ParsedKeyDesc {
	out := make([]pg5ParsedKeyDesc, len(keys))
	for i, k := range keys {
		sum := sha256.Sum256(k.Pub)
		out[i] = pg5ParsedKeyDesc{
			Alg:       k.Alg,
			PubLen:    len(k.Pub),
			PubSHA256: hex.EncodeToString(sum[:]),
		}
	}
	return out
}

func TestPinnedPageKeys(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg5Seed("TestPinnedPageKeys"))

	fix := pg5PageKeysFixture{
		Target: "deal/go/internal/deal/deal_page_keys.go",
	}

	_, id65A, hex65A, key65A := pg5MLDSA65Key(t, "pk-65-buyer")
	_, id65B, hex65B, key65B := pg5MLDSA65Key(t, "pk-65-seller")
	_, id87, hex87, key87 := pg5MLDSA87Key(t, "pk-87")
	_, _, hexUnused, keyUnused := pg5MLDSA65Key(t, "pk-65-unused")
	edKey := pg3Ed25519Key("pk-ed")
	edID := pg5Ed25519Identity(t, edKey)
	cpKey := pg3Ed25519Key("pk-cp")

	// 1. withPageKeys, pageKeyHex, pageKeys.
	for _, tc := range []struct {
		name string
		ctx  context.Context
	}{
		{"empty_context", context.Background()},
		{"nil_slice", withPageKeys(context.Background(), nil)},
		{"single_mldsa65", withPageKeys(context.Background(), []string{hex65A})},
		{"two_keys_65_and_87", withPageKeys(context.Background(), []string{hex65A, hex87})},
		{"invalid_hex_error", withPageKeys(context.Background(), []string{"not-valid-hex"})},
		{"invalid_cbor_error", withPageKeys(context.Background(), []string{"deadbeef"})},
	} {
		rawHex := pageKeyHex(tc.ctx)
		parsed, err := pageKeys(tc.ctx)
		row := pg5PageKeyParseCase{Name: tc.name, HexCount: len(rawHex)}
		if err != nil {
			row.ErrorKind, row.Error, _ = pg3ErrInfo(err)
		} else {
			row.Keys = pg5DescribeKeys(parsed)
		}
		fix.ContextAndParse = append(fix.ContextAndParse, row)
	}

	// Build deterministic Ed25519, ML-DSA-65 (buyer & seller), and ML-DSA-87 bundles.
	edBundle, _, _, _ := pg5AssembleDeterministicBundle(
		t, "pk-ed-b", "deal/pk-ed", edID, pg3Pub(edKey), nil, cpKey,
		[]pg5LogRecordSpec{{ActionID: "ed-1", Payload: map[string]any{"role": dealRoleBuyer}, Timestamp: pg5BaseTime}},
		pg5BaseTime.Add(1*time.Minute), nil, "all",
	)
	mldsa65BuyerBundle, _, _, _ := pg5AssembleDeterministicBundle(
		t, "pk-65-buyer-b", "deal/pk-65-buyer", id65A, nil, []cosekey.Key{key65A}, cpKey,
		[]pg5LogRecordSpec{{ActionID: "m65-buyer-1", Payload: map[string]any{"role": dealRoleBuyer}, Timestamp: pg5BaseTime}},
		pg5BaseTime.Add(1*time.Minute), nil, "all",
	)
	mldsa65SellerBundle, _, _, _ := pg5AssembleDeterministicBundle(
		t, "pk-65-seller-b", "deal/pk-65-seller", id65B, nil, []cosekey.Key{key65B}, cpKey,
		[]pg5LogRecordSpec{{ActionID: "m65-seller-1", Payload: map[string]any{"role": dealRoleSeller}, Timestamp: pg5BaseTime}},
		pg5BaseTime.Add(1*time.Minute), nil, "all",
	)
	mldsa87Bundle, _, _, _ := pg5AssembleDeterministicBundle(
		t, "pk-87-b", "deal/pk-87", id87, nil, []cosekey.Key{key87}, cpKey,
		[]pg5LogRecordSpec{{ActionID: "m87-1", Payload: map[string]any{"role": dealRoleBuyer}, Timestamp: pg5BaseTime}},
		pg5BaseTime.Add(1*time.Minute), nil, "all",
	)

	// Extract raw COSE_Sign1 hex from mldsa65BuyerBundle and mldsa87Bundle for embedded-JSON & multi-key tests.
	sigOf := func(b map[string]any) string {
		recs, ok := b["records"].([]any)
		require.True(t, ok)
		rec0, ok := recs[0].(map[string]any)
		require.True(t, ok)
		s, ok := rec0["signature"].(string)
		require.True(t, ok)
		return s
	}
	sig65A := sigOf(mldsa65BuyerBundle)
	sig87 := sigOf(mldsa87Bundle)
	embeddedJSON, err := json.Marshal(map[string]any{"inner": map[string]any{"signature": sig65A}})
	require.NoError(t, err)

	// 2. pageRecordKeys.
	for _, tc := range []struct {
		name  string
		keys  []cosekey.Key
		value any
	}{
		{"empty_keys_slice", nil, mldsa65BuyerBundle},
		{"ed25519_bundle_keeps_no_mldsa_key", []cosekey.Key{key65A, key87}, edBundle},
		{"mldsa65_drops_unused_key", []cosekey.Key{keyUnused, key65A, key65B}, mldsa65BuyerBundle},
		{"mldsa65_and_87_preserves_input_order", []cosekey.Key{keyUnused, key87, key65A}, []any{mldsa65BuyerBundle, mldsa87Bundle}},
		{"embedded_json_string_walked", []cosekey.Key{keyUnused, key65A}, map[string]any{"text_json": string(embeddedJSON), "bad_json": "{not-json", "non_hex": "zzz", "non_cbor": "deadbeef"}},
		{"deeply_nested_in_array_and_json", []cosekey.Key{key65A, key87}, map[string]any{"items": []any{"plain", string(embeddedJSON), map[string]any{"sig": sig87}}}},
	} {
		kept := pageRecordKeys(tc.keys, tc.value)
		fix.PageRecordKeys = append(fix.PageRecordKeys, pg5RecordKeyKeepCase{
			Name: tc.name,
			Kept: pg5DescribeKeys(kept),
		})
	}

	// 3. refuseMLDSAPage.
	tampered65 := pg5CloneMap(t, mldsa65BuyerBundle)
	tRecs, ok := tampered65["records"].([]any)
	require.True(t, ok)
	tRec0, ok := tRecs[0].(map[string]any)
	require.True(t, ok)
	tRec0["action_id"] = "tampered-mldsa"

	for _, tc := range []struct {
		name  string
		keys  []string
		value map[string]any
	}{
		{"ed25519_allowed_without_keys", nil, edBundle},
		{"ed25519_skips_page_keys_check_even_with_invalid_key_hex", []string{"not-hex"}, edBundle},
		{"buyer_mldsa65_allowed_with_matching_key", []string{hex65A}, mldsa65BuyerBundle},
		{"seller_mldsa65_allowed_with_matching_key", []string{hex65B}, mldsa65SellerBundle},
		{"mldsa87_allowed_with_matching_key", []string{hex87}, mldsa87Bundle},
		{"mldsa65_allowed_when_second_key_matches", []string{hexUnused, hex65A}, mldsa65BuyerBundle},
		{"mldsa65_refused_with_no_keys", nil, mldsa65BuyerBundle},
		{"mldsa65_refused_with_wrong_key", []string{hex65B}, mldsa65BuyerBundle},
		{"mldsa65_refused_with_invalid_key_hex", []string{"not-hex"}, mldsa65BuyerBundle},
		{"mldsa65_refused_when_signature_tampered", []string{hex65A}, tampered65},
	} {
		rErr := refuseMLDSAPage(withPageKeys(ctx, tc.keys), tc.value)
		row := pg5RefusePageCase{Name: tc.name, Allowed: rErr == nil}
		if rErr != nil {
			row.ErrorKind, row.Error, row.SafeError = pg3ErrInfo(rErr)
		}
		fix.RefuseMLDSAPage = append(fix.RefuseMLDSAPage, row)
	}

	// 4. End-to-end CLI (`deal report --html` + `deal verify --bundle`) on a real ML-DSA-65 v1 deal!
	{
		dir := t.TempDir()
		// Create deterministic ML-DSA-65 record-key files in dir (record-key.json + record-key.seed)
		// using recordkey.Create under cryptotest.SetGlobalRandom!
		pubBytes, err := recordkey.Create(dir)
		require.NoError(t, err)
		coseHex := pg5MLDSACOSEKeyHex(t, -49, pubBytes)
		identity, err := recordkey.Identity(dir, false)
		require.NoError(t, err)

		edOwn := pg3Ed25519Key("pk-cli-own")
		edCP := pg3Ed25519Key("pk-cli-cp")
		edSigner, err := evidencebook.NewEd25519Signer(edOwn)
		require.NoError(t, err)
		ownSeedPath := pg5WriteFile(t, dir, "signing.seed", []byte(hex.EncodeToString(edOwn.Seed())))
		cpSeedPath := pg5WriteFile(t, dir, "checkpoint.seed", []byte(hex.EncodeToString(edCP.Seed())))
		dbPath := filepath.Join(dir, "deal.db")

		p := cli.Profile{
			Name:            "pg5-mldsa-cli",
			Type:            "sqlite",
			Namespace:       "deal",
			LogID:           "deal/cadence/pg5-mldsa-cli",
			Signing:         cli.Secret{File: ownSeedPath},
			TrustedKeys:     []string{pg3PubHex(edOwn)},
			TrustedCOSEKeys: []string{hexUnused, coseHex},
		}
		p.Connection.Database = dbPath
		p.Checkpoint.Signing = cli.Secret{File: cpSeedPath}
		p.Checkpoint.TrustedKeys = []string{pg3PubHex(edCP)}

		db, _, err := cli.SqliteConnection(p)
		require.NoError(t, err)
		for _, stmt := range append(dealIndexSchema, dealShelfSchema...) {
			_, err = db.ExecContext(ctx, stmt)
			require.NoError(t, err)
		}
		_, err = db.ExecContext(ctx, `INSERT OR REPLACE INTO deal_shelf (id, version, seen) VALUES (1, ?, 0)`, dealShelfVersion)
		require.NoError(t, err)
		secret := pg3Secret32("pk-cli-secret")
		_, err = db.ExecContext(ctx, `INSERT INTO deal_store (id, secret) VALUES (1, ?)`, secret)
		require.NoError(t, err)

		originals, err := dealOriginals(p, db, []ed25519.PublicKey{pg3Pub(edOwn)})
		require.NoError(t, err)
		require.NoError(t, originals.Init(ctx))

		now := pg5BaseTime
		clock := func() time.Time { return now }
		v1Prof := &xdealv1.ReceiveProfile{}
		shelf, err := evidencebook.OpenSQLiteShelf(ctx, evidencebook.ShelfConfig{
			Path:           dbPath,
			LockPath:       dbPath + ".deal.lock",
			Receive:        evidencebook.ReceiveConfig{Profile: v1Prof},
			Random:         newPG3Reader("pk-cli-shelf"),
			Operator:       "pg5-mldsa-cli",
			Developer:      "capsulectl-deal",
			Signer:         edSigner,
			RecordIdentity: identity,
			CheckpointKey:  edCP,
			Originals:      originals,
			Now:            clock,
			AuthenticatedIndexes: func(string) []evidencebook.AuthenticatedIndex {
				return []evidencebook.AuthenticatedIndex{}
			},
		})
		require.NoError(t, err)
		v1Prof.Shelf = shelf
		cadence, err := shelf.Cadence(ctx, evidencebook.CadenceConfig{
			LogID: p.LogID,
			Ended: func(context.Context, string) (bool, error) { return false, nil },
		})
		require.NoError(t, err)
		require.NoError(t, cadence.Migrate(ctx, now))
		st, err := dealapi.Open(ctx, dealapi.Config{
			Shelf:          shelf,
			DB:             db,
			SigningKey:     pg3Pub(edOwn),
			CheckpointKey:  pg3Pub(edCP),
			ShelfLogID:     p.LogID,
			Now:            clock,
			Random:         newPG3Reader("pk-cli-store"),
			ReceiveProfile: v1Prof,
		})
		require.NoError(t, err)

		// Offer and agree as buyer (one-sided / acceptorless not needed; use a seller key and agree).
		seller := newPG3Party(t, "pg5-mldsa-seller", "s1", true)
		body := pg3BuyerOfferBody(seller.pubHex(), nil)
		offered, err := st.Offer(ctx, body, "pk-offer")
		require.NoError(t, err)
		require.NoError(t, st.MarkWritten(ctx, offered))
		dealID := offered.DealID

		// Seller receives offer & agrees; buyer receives seller's agreement & agrees.
		sInfo, err := seller.session.readReceived(ctx, offered.Pair)
		require.NoError(t, err)
		_, err = seller.session.shelf.Receive(ctx, offered.Pair, nil)
		require.NoError(t, err)
		require.NoError(t, seller.session.noteReceived(ctx, sInfo))
		sAdmit := pg3Admit(t, seller, dealID, pg3Hex32("pack-digest"), "pk-sel", []string{"paid_as_agreed", "delivered"})
		sellerAg, err := seller.session.store.Agree(ctx, seller.session.cadence, offered.Digest, dealapi.AgreeOptions{Admit: sAdmit})
		require.NoError(t, err)

		now = now.Add(2 * time.Minute)
		bSess := &dealSession{
			p: p, dp: p, db: db, key: edOwn, keys: []ed25519.PublicKey{pg3Pub(edOwn)}, secret: secret,
			dkey: dealprofile.DealKey(secret, dealID), originals: originals, shelf: shelf, cadence: cadence,
			store: st, v1Profile: v1Prof, unlock: shelf.Release, v1: true, identity: identity,
		}
		require.NoError(t, cli.MarkStoreOwned(ctx, db, Name, bSess))
		bSess.index = bSess.books()
		bInfo, err := bSess.readReceived(ctx, sellerAg.Pair)
		require.NoError(t, err)
		_, err = shelf.Receive(ctx, sellerAg.Pair, &sellerAg.StampProof)
		require.NoError(t, err)
		require.NoError(t, bSess.noteReceived(ctx, bInfo))

		// Admit & agree as ML-DSA buyer.
		bPartyWrap := &pg3Party{t: t, session: bSess, now: now}
		bAdmit := pg3Admit(t, bPartyWrap, dealID, pg3Hex32("pack-digest"), "pk-buy", []string{"paid_as_agreed", "delivered"})
		_, err = st.Agree(ctx, cadence, offered.Digest, dealapi.AgreeOptions{Admit: bAdmit})
		require.NoError(t, err)
		require.NoError(t, bSess.close())

		outDir := t.TempDir()
		bundlePath := filepath.Join(outDir, "mldsa-bundle.json")
		pagePath := filepath.Join(outDir, "mldsa-page.html")
		occupiedPage := pg5WriteFile(t, outDir, "occupied-page.html", []byte("do-not-overwrite-page"))

		// Export bundle & HTML page with matching + unused keys -> page carries ONLY the signer key (1, not 2!).
		_, _, bErr := pg5RunVerifyCLI(t, &p, "deal", "report", "--deal", dealID, "--bundle", bundlePath)
		require.NoError(t, bErr)
		_, _, pErr := pg5RunVerifyCLI(t, &p, "deal", "report", "--deal", dealID, "--html", pagePath)
		require.NoError(t, pErr)
		pageRaw, err := os.ReadFile(pagePath)
		require.NoError(t, err)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5PageKeysCLICase{
			Name:             "cli_report_html_with_matching_and_unused_key",
			ExitError:        false,
			FileExists:       true,
			HasPageKeySource: strings.Contains(string(pageRaw), `"candidateKeysSource":"page"`),
			MLDSAKeyCount:    strings.Count(string(pageRaw), `"alg":-49,"crv"`),
		})

		// Existing --html file with other content refused and left unchanged.
		_, _, occErr := pg5RunVerifyCLI(t, &p, "deal", "report", "--deal", dealID, "--html", occupiedPage)
		require.Error(t, occErr)
		gotOcc, err := os.ReadFile(occupiedPage)
		require.NoError(t, err)
		assert.Equal(t, "do-not-overwrite-page", string(gotOcc))
		kOcc, txtOcc, _ := pg3ErrInfo(occErr)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5PageKeysCLICase{
			Name:              "cli_report_html_existing_file_refused",
			ExitError:         true,
			ErrorKind:         kOcc,
			ErrorText:         pg3NormPath(txtOcc, outDir),
			FileExists:        true,
			ExistingUnchanged: string(gotOcc) == "do-not-overwrite-page",
		})

		// Profile with wrong key -> refuseMLDSAPage fires and writes NO HTML file!
		pWrong := p
		pWrong.TrustedCOSEKeys = []string{hexUnused}
		refusedPath := filepath.Join(outDir, "refused-wrong-key.html")
		_, _, rwErr := pg5RunVerifyCLI(t, &pWrong, "deal", "report", "--deal", dealID, "--html", refusedPath)
		require.Error(t, rwErr)
		_, statErr := os.Stat(refusedPath)
		kRW, txtRW, _ := pg3ErrInfo(rwErr)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5PageKeysCLICase{
			Name:       "cli_report_html_wrong_key_refused",
			ExitError:  true,
			ErrorKind:  kRW,
			ErrorText:  txtRW,
			FileExists: !os.IsNotExist(statErr),
		})

		// Profile with NO keys -> refuseMLDSAPage fires and writes NO HTML file!
		pNone := p
		pNone.TrustedCOSEKeys = nil
		refusedNone := filepath.Join(outDir, "refused-no-key.html")
		_, _, rnErr := pg5RunVerifyCLI(t, &pNone, "deal", "report", "--deal", dealID, "--html", refusedNone)
		require.Error(t, rnErr)
		_, statErr2 := os.Stat(refusedNone)
		kRN, txtRN, _ := pg3ErrInfo(rnErr)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5PageKeysCLICase{
			Name:       "cli_report_html_no_keys_refused",
			ExitError:  true,
			ErrorKind:  kRN,
			ErrorText:  txtRN,
			FileExists: !os.IsNotExist(statErr2),
		})

		// CLI `verify --bundle` WITH --trusted-cose-key passes, WITHOUT fails!
		_, _, vOK := pg5RunVerifyCLI(t, nil, "verify", "--bundle", bundlePath, "--trusted-cose-key", coseHex)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5PageKeysCLICase{
			Name:       "cli_verify_mldsa_bundle_with_key_passes",
			ExitError:  vOK != nil,
			FileExists: true,
		})
		_, _, vFail := pg5RunVerifyCLI(t, nil, "verify", "--bundle", bundlePath)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg5PageKeysCLICase{
			Name:       "cli_verify_mldsa_bundle_without_key_fails",
			ExitError:  vFail != nil,
			FileExists: true,
		})
	}

	pg5Compare(t, "page_keys.json", pg3Marshal(t, fix))
}
