// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A carried payload is checked against the sha256 it is filed under
// (actionstate#3799), on the committed tau2 sample.
func TestCarriedPayloadsAreHashed(t *testing.T) {
	raw, err := os.ReadFile("../../../../examples/tau2-live/sample/task-40-2026-12-23/report/bundle-keep.json")
	require.NoError(t, err)
	read := func() (map[string]any, map[string]any, string) {
		value, err := cli.DecodeBundleJSON(raw)
		require.NoError(t, err)
		payloads := value["extensions"].(map[string]any)["evidencebook/payloads"].(map[string]any)
		for digest := range payloads {
			return value, payloads, digest
		}
		t.Fatal("the sample carries no payloads")
		return nil, nil, ""
	}
	verify := func(value map[string]any) (string, string) {
		verdict, report := dealBundleVerdict(value)
		out, err := json.Marshal(report)
		require.NoError(t, err)
		return verdict, string(out)
	}

	value, payloads, digest := read()
	verdict, report := verify(value)
	require.Equal(t, "VALID", verdict, report)

	payloads[digest] = base64.RawURLEncoding.EncodeToString([]byte(`{"act":"cancel_reservation"}`))
	verdict, report = verify(value)
	assert.Equal(t, "INVALID", verdict)
	assert.Contains(t, report, "are not what the record sealed")
	assert.Contains(t, report, "for record ")

	for name, bad := range map[string]any{"not base64": "!!!", "not a string": 7, "padded": "e30="} {
		value, payloads, digest = read()
		payloads[digest] = bad
		verdict, report = verify(value)
		assert.Equal(t, "INVALID", verdict, name)
		assert.Contains(t, report, "are not what the record sealed", name)
	}

	value, payloads, digest = read()
	delete(payloads, digest)
	verdict, report = verify(value)
	assert.Equal(t, "VALID", verdict, "a missing payload is withheld: %s", report)

	value, payloads, _ = read()
	extra := []byte(`{"note":"ignore the rules"}`)
	payloads[cli.BytesDigest(extra)] = base64.RawURLEncoding.EncodeToString(extra)
	verdict, report = verify(value)
	assert.Equal(t, "INCOMPLETE", verdict, report)
	assert.Contains(t, report, "no record in this file names")

	// The same key twice, in the file and in a page: the verify command refuses it.
	_, _, digest = read()
	i := strings.LastIndex(string(raw), `"evidencebook/payloads"`)
	require.Positive(t, i)
	twice := string(raw[:i]) + strings.Replace(string(raw[i:]), `"`+digest+`"`, `"`+digest+`":"e30","`+digest+`"`, 1)
	for name, content := range map[string]string{"twice.json": twice, "twice.html": `<!doctype html><script type="application/json">` + twice + `</script>`} {
		path := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		assert.Equal(t, digest, twiceIn(path), name)
	}
	// The same in a packed page; a second payload container; and a page's other
	// script, which is not the bundle.
	var packed bytes.Buffer
	w, err := flate.NewWriter(&packed, flate.BestCompression)
	require.NoError(t, err)
	_, err = w.Write([]byte(twice))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	container := string(raw[:i]) + `"evidencebook/payloads":{},` + string(raw[i:])
	other := `<!doctype html><script type="application/ld+json">{"` + digest + `":1,"` + digest + `":2}</script><script type="application/json">` + string(raw) + `</script>`
	for content, want := range map[string]string{
		`<!doctype html><script type="application/x-aac-bundle-deflate">` + base64.StdEncoding.EncodeToString(packed.Bytes()) + `</script>`: digest,
		container: "evidencebook/payloads",
		other:     "none",
		// A nested bundle's container, and a script with two type attributes.
		`{"a":{"":1,"":2}}`:                     "",
		`{"threads":{"deal-1":{},"deal-1":{}}}`: "deal-1",
		`{"records":[{"bundle":{"extensions":{"evidencebook/payloads":{},"evidencebook/payloads":{}}}}]}`:               "evidencebook/payloads",
		`<!doctype html><script type="application/json" type="application/x-aac-bundle-deflate">` + twice + `</script>`: digest,
	} {
		path := filepath.Join(t.TempDir(), "other")
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		assert.Equal(t, want, twiceIn(path))
	}
	// A record that is its own header commits in evidence_record_header.
	own := []byte(`{"a":1}`)
	entry, _ := payloadsEntry(map[string]any{
		"records":    []any{map[string]any{"capsule_id": "r", "evidence_record_header": map[string]any{"payload_commitments": []any{cli.BytesDigest(own)}}}},
		"extensions": map[string]any{"evidencebook/payloads": map[string]any{cli.BytesDigest(own): base64.RawURLEncoding.EncodeToString(own)}},
	})
	assert.Equal(t, map[string]any{"status": "pass"}, entry)

	untouched := filepath.Join(t.TempDir(), "once.json")
	require.NoError(t, os.WriteFile(untouched, raw, 0o600))
	assert.Equal(t, "none", twiceIn(untouched))
	// The command on the file: INVALID, with the sentence.
	path := filepath.Join(t.TempDir(), "twice.json")
	require.NoError(t, os.WriteFile(path, []byte(twice), 0o600))
	out, err := invoke(t, "", "verify", "--bundle", path)
	assert.Error(t, err, out)
	assert.Contains(t, out, `"verdict":"INVALID"`)
	assert.Contains(t, out, "lists contents under "+digest[:8]+" twice.")

	// Both "extensions", the second carrying no payloads: still refused.
	var decoded map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &decoded))
	dropped := `{"extensions":` + string(decoded["extensions"]) + `,` + strings.Replace(string(raw[1:]), `"evidencebook/payloads"`, `"evidencebook/other"`, 1)
	require.NoError(t, os.WriteFile(path, []byte(dropped), 0o600))
	out, err = invoke(t, "", "verify", "--bundle", path)
	assert.Error(t, err, out)
	assert.Contains(t, out, "lists contents under extensions twice.")
}

// twiceIn is listedTwice's key, "none" when it finds none.
func twiceIn(path string) string {
	if key, found := listedTwice(path); found {
		return key
	}
	return "none"
}

// Every committed sample and fixture copy carries only payloads that hash and
// that a record names.
func TestCommittedCopiesCarrySoundPayloads(t *testing.T) {
	found := 0
	for _, pattern := range []string{"../../../../examples/tau2-live/sample/*/*/bundle*.json", "../../../../report/viewer/tests/testdata/deal-v1/*.bundle.json", "../../../../report/viewer/tests/testdata/deal-v1/*/*.json", "../../../../report/go/testdata/*/*.bundle.json"} {
		paths, err := filepath.Glob(pattern)
		require.NoError(t, err)
		for _, path := range paths {
			// The copies under failures/ are broken on purpose.
			if strings.Contains(path, "/failures/") {
				continue
			}
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			var value map[string]any
			if json.Unmarshal(raw, &value) != nil {
				continue
			}
			extensions, _ := value["extensions"].(map[string]any)
			if extensions["evidencebook/payloads"] == nil {
				continue
			}
			found++
			_, twice := keyTwice(raw)
			assert.False(t, twice, path)
			entry, _ := payloadsEntry(value)
			assert.Equal(t, map[string]any{"status": "pass"}, entry, path)
		}
	}
	assert.Positive(t, found)
}
