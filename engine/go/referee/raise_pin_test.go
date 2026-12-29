package referee

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/agent-action-capsule/go/verify"
)

// sealByHand seals a body whatever it declares: the library refuses to compute
// an ID for a digest_alg it does not support.
func sealByHand(t *testing.T, body map[string]any, priv ed25519.PrivateKey, sha384 bool) []byte {
	t.Helper()
	jcs, err := canonical.JCS(body)
	if err != nil {
		t.Fatal(err)
	}
	sum256 := sha256.Sum256([]byte(jcs))
	digest := sum256[:]
	if sha384 {
		sum := sha512.Sum384([]byte(jcs))
		digest = sum[:]
	}
	body["capsule_id"] = hex.EncodeToString(digest)
	body["key_id"] = hex.EncodeToString(priv.Public().(ed25519.PublicKey))
	body["signature"] = testSignEd25519COSE(priv, digest)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Halves that agent-action-capsule v0.31.0 verified and v0.39.0 refuses
// (actionstate#3517), and the digest_alg cases of its cnsa-sha384/record vectors.
func TestHalvesRefusedSinceTheRaise(t *testing.T) {
	terms := []byte(`{"item":"beans"}`)
	var termsVal any
	if err := json.Unmarshal(terms, &termsVal); err != nil {
		t.Fatal(err)
	}
	ad, err := ActionDigest("buy", termsVal)
	if err != nil {
		t.Fatal(err)
	}
	sellerPriv, _ := testKey(52)
	_, seller, _ := sealSHA256Capsule(t, testHalfBody(ad, "seller"), sellerPriv)
	buyerPriv, _ := testKey(51)
	bind := func(buyer []byte) error {
		return BindOpenings(
			Party{Half: buyer, Action: "buy", Terms: terms},
			Party{Half: seller, Action: "buy", Terms: terms},
		)
	}
	if err := bind(sealByHand(t, testHalfBody(ad, "buyer"), buyerPriv, false)); err != nil {
		t.Fatalf("control: %v", err)
	}

	digest := "3333333333333333333333333333333333333333333333333333333333333333"
	backfilled := func(edit map[string]any) map[string]any {
		mode := map[string]any{
			"mode": "backfilled", "import_batch": "import-2026-09",
			"imported_at": "2026-09-22T00:00:00Z", "source_asserted_at": "2026-01-01T00:00:00Z",
			"source_ref": map[string]any{"type": "x-external-ledger-entry", "digest_alg": "SHA-256", "digest": digest},
		}
		for k, v := range edit {
			mode[k] = v
		}
		return mode
	}
	errored := func(status string) map[string]any {
		effect := map[string]any{"type": "write_order", "status": status, "irreversibility_class": "two_way", "request_digest": digest}
		mode := "not_applicable"
		if status == "confirmed" {
			effect["response_digest"], effect["effect_attestation"], mode = digest, "gateway_executed", "confirmed"
		}
		return map[string]any{
			"assurance":   map[string]any{"attestation_mode": "self_attested", "effect_mode": mode, "ledger_mode": "standalone"},
			"disposition": map[string]any{"approver": "policy", "decision": "accept", "human_disposed": false, "verdict_class": "errored"},
			"effect":      effect,
		}
	}
	for _, tc := range []struct {
		name    string
		members map[string]any
		sha384  bool
		finding string // Class 1's error; empty where the signature check refuses
	}{
		{"digest_alg SHA-256 spelled out", map[string]any{"digest_alg": "SHA-256"}, false, "digest_alg_unsupported"},
		{"digest_alg SHA-512", map[string]any{"digest_alg": "SHA-512"}, false, "digest_alg_unsupported"},
		{"digest_alg null", map[string]any{"digest_alg": nil}, false, "digest_alg_unsupported"},
		{"SHA-384 with an Ed25519 signature over SHA-384", map[string]any{"digest_alg": "SHA-384"}, true, ""},
		{"SHA-384 with an Ed25519 signature over SHA-256", map[string]any{"digest_alg": "SHA-384"}, false, ""},
		{"SHA-384 reference with a short digest", map[string]any{"references": []any{
			map[string]any{"type": "agent-action-capsule", "digest_alg": "SHA-384", "digest": "abc"}}}, false, "reference_malformed"},
		{"errored verdict with a planned effect", errored("planned"), false, "verdict_effect_conflict"},
		{"errored verdict with a confirmed effect", errored("confirmed"), false, "verdict_effect_conflict"},
		{"provenance source_ref digest of the wrong length", map[string]any{"provenance_mode": backfilled(map[string]any{
			"source_ref": map[string]any{"type": "agent-action-capsule", "digest_alg": "SHA-384", "digest": digest}})}, false, "provenance_mode_source_ref_malformed"},
		{"witnessed time rung corroborated by a short digest", map[string]any{
			"provenance_mode": backfilled(map[string]any{"time_rung": "witnessed"}),
			"references": []any{map[string]any{"type": "x-external-ledger-entry", "digest_alg": "SHA-256",
				"digest": "abc", "citation_purpose": "corroborates_source_time"}}}, false, "provenance_time_rung_overclaim"},
		{"provenance time that is a date only", map[string]any{"provenance_mode": backfilled(map[string]any{
			"source_asserted_at": "2026-01-01"})}, false, "provenance_mode_time_malformed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := testHalfBody(ad, "buyer")
			for k, v := range tc.members {
				body[k] = v
			}
			half := sealByHand(t, body, buyerPriv, tc.sha384)
			var codes []string
			for _, f := range verify.Verify(body, nil, nil).Findings {
				if f.Severity == "error" {
					codes = append(codes, f.Code)
				}
			}
			if tc.finding != "" && !slices.Contains(codes, tc.finding) {
				t.Fatalf("Class 1 errors %v, want %s", codes, tc.finding)
			}
			var refused *Error
			if err := bind(half); !errors.As(err, &refused) || refused.Code != CodeHalfUnverified {
				t.Fatalf("BindOpenings = %v, want %s", err, CodeHalfUnverified)
			}
		})
	}
}

// A Result whose reconcile sufficiency disagrees with its tallies verified
// before the raise (actionstate#3517). The document is agent-action-capsule
// v0.39.0's vectors/evidence-result/neg-reconcile-sufficiency-gap-as-satisfied.json.
func TestResultWithAssertedSufficiencyRefusedSinceTheRaise(t *testing.T) {
	doc, err := os.ReadFile("testdata/reconcile-sufficiency-gap-as-satisfied.json")
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := decode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkResult(v.(object)); err == nil || !strings.Contains(err.Error(), "sufficiency is asserted") {
		t.Fatalf("checkResult = %v, want a refusal of the asserted sufficiency", err)
	}
}
