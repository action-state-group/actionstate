package book

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/internal/plugin/recordkey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A book whose records an ML-DSA-65 key signs: `report check` reads a sealed
// page's ML-DSA records under the profile's trusted COSE keys, and a profile
// that does not list the key does not get them verified (AAC -07).
func TestReportCheckReadsMLDSARecordsUnderTheProfilesKeys(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	set := bookClock(t, day0)
	p, keys := bookProfile(t, "a")
	_, err := invoke(t, "", "book", "window", "init", "--profile", p.Name, "--period", "none", "--record-key", "ml-dsa-65")
	require.NoError(t, err)
	held, err := recordkey.PublicKey(p.Connection.Database)
	require.NoError(t, err)
	public := held.Bytes()
	listed := p
	listed.TrustedCOSEKeys = []string{coseKeyHex(t, public)}
	require.NoError(t, cli.SaveProfile(listed, true))
	_, err = invoke(t, "", "store", "init", "--profile", p.Name)
	require.NoError(t, err)
	key, err := cli.PrivateKey(listed.Signing)
	require.NoError(t, err)
	b := resultBook{profile: listed, keys: keys, key: key, set: set}
	for _, action := range []string{"day-1", "day-2"} {
		b.capsules = append(b.capsules, publishCapsule(t, listed, key, action))
	}
	built, _, err := runResultBuild(t, b.profile, resultDoc(testClaim("claim-1", "met", b.capsules[0]), testClaim("claim-2", "not_evaluable", b.capsules[1])))
	require.NoError(t, err)
	bundle := filepath.Join(t.TempDir(), "bundle.json")
	_, err = invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "selected", "--out", bundle)
	require.NoError(t, err)
	_, page, err := runReportBuild(t, bundle, "--card", "outcome", "--profile", p.Name, "--seal")
	require.NoError(t, err)

	// Without a sealing profile the key comes from --candidate-key-file;
	// with none the page is refused, never written as if verified.
	raw, err := hex.DecodeString(coseKeyHex(t, public))
	require.NoError(t, err)
	keyFile := filepath.Join(t.TempDir(), "record-key.cbor")
	require.NoError(t, os.WriteFile(keyFile, raw, 0o600))
	_, _, err = runReportBuild(t, bundle, "--card", "outcome")
	require.Error(t, err)
	_, _, err = runReportBuild(t, bundle, "--card", "outcome", "--candidate-key-file", keyFile)
	require.NoError(t, err)

	// Sealing judges the page under the keys the build used, the candidate
	// files included (a store that signs with ML-DSA lists its own key to
	// write the seal at all, so the file adds to the profile's keys here).
	sealed, _, err := runReportBuild(t, bundle, "--card", "outcome", "--profile", p.Name, "--seal", "--candidate-key-file", keyFile)
	require.NoError(t, err)
	require.NotNil(t, sealed.PageSeal)

	result, err := checkPageFile(t, listed, page)
	require.NoError(t, err)
	assert.Equal(t, "VALID", result.Verification)

	// The same book under a profile that lists no ML-DSA key: the records
	// are not checked, so the page is not called VALID.
	require.NoError(t, cli.SaveProfile(p, true))
	result, err = checkPageFile(t, p, page)
	require.Error(t, err)
	assert.NotEqual(t, "VALID", result.Verification)
	assert.Equal(t, "INCOMPLETE", result.Verification)
}
