package deal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/veraison/go-cose"
)

// pageKeysContext carries the ML-DSA public keys a page is built with: the
// profile's trusted_cose_keys, as the hex strings `verify --trusted-cose-key`
// takes. A page over ML-DSA records needs them twice: for the verify run whose
// report it carries, and for its own check in the reader's browser, which says
// the page's writer supplied the key (actionstate#2566).
type pageKeysContext struct{}

func withPageKeys(ctx context.Context, trusted []string) context.Context {
	return context.WithValue(ctx, pageKeysContext{}, trusted)
}

func pageKeyHex(ctx context.Context) []string {
	trusted, _ := ctx.Value(pageKeysContext{}).([]string)
	return trusted
}

func pageKeys(ctx context.Context) ([]cosekey.Key, error) {
	return cli.ParseCOSEKeys(pageKeyHex(ctx))
}

// refuseMLDSAPage refuses a page over records signed with ML-DSA unless every
// producer signature verifies under the page's keys: without them the page
// could only say the bundle did not verify. Every writer of a page calls it.
func refuseMLDSAPage(ctx context.Context, value map[string]interface{}) error {
	if !hasMLDSARecord(value) {
		return nil
	}
	keys, err := pageKeys(ctx)
	if err != nil {
		return err
	}
	for _, claim := range aacbundle.VerifyStrict(value, aacbundle.StrictOptions{Options: aacbundle.Options{CandidateKeys: keys}}).Claims {
		if claim.Name == "signatures" && claim.Status == "pass" {
			return nil
		}
	}
	return cli.Hint(cli.ErrInput, "no page can be made: the ML-DSA signatures on these records could not be verified with the keys in the profile's trusted_cose_keys. If the signer's key is missing, add its cose_key value with `capsulectl profile update --profile NAME --trusted-cose-key KEY`, and repeat the flag for every key already listed, because it replaces the list. For your own store, the value is in record-key.json")
}

// recordKeys keeps, of keys, those a signature in value names: a page carries
// the keys that check its own records, never the rest of the profile's trust
// list, and a page over Ed25519 records carries none (actionstate#2566). It
// reads every COSE_Sign1 in the value, those inside JSON held as text and
// inside a carried case bundle too (#3110).
func pageRecordKeys(keys []cosekey.Key, value any) []cosekey.Key {
	named := make([]bool, len(keys))
	cases := caseCommitments(value)
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for name, member := range v {
				// A case bundle is carried there, as base64url text.
				if name == "evidencebook/payloads" {
					carried, _ := member.(map[string]any)
					// Only those a case_bundle record commits to: an
					// attachment is carried there too.
					for commitment, payload := range carried {
						if !cases[commitment] {
							continue
						}
						text, _ := payload.(string)
						raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(text, "="))
						var inner any
						if err == nil && json.Unmarshal(raw, &inner) == nil {
							walk(inner)
						}
					}
					continue
				}
				walk(member)
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		case string:
			if strings.HasPrefix(v, "{") {
				var inner any
				if json.Unmarshal([]byte(v), &inner) == nil {
					walk(inner)
				}
				return
			}
			data, err := hex.DecodeString(v)
			if err != nil || len(data) == 0 {
				return
			}
			var message cose.Sign1Message
			if message.UnmarshalCBOR(data) != nil {
				return
			}
			kid, _ := message.Headers.Protected[cose.HeaderLabelKeyID].([]byte)
			if key, found := cosekey.Select(kid, keys); found {
				for i := range keys {
					if keys[i].Alg == key.Alg && bytes.Equal(keys[i].Pub, key.Pub) {
						named[i] = true
					}
				}
			}
		}
	}
	walk(value)
	var kept []cosekey.Key
	for i, key := range keys {
		if named[i] {
			kept = append(kept, key)
		}
	}
	return kept
}

// caseCommitments is the payload commitments of value's case_bundle records.
func caseCommitments(value any) map[string]bool {
	out := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if v["record_type"] == "case_bundle" {
				commitments, _ := v["payload_commitments"].([]any)
				for _, c := range commitments {
					if text, ok := c.(string); ok {
						out[text] = true
					}
				}
			}
			for _, member := range v {
				walk(member)
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(value)
	return out
}
