// SPDX-License-Identifier: Apache-2.0

package v1body

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The files of testdata/fixedbytes pin the bytes of the body As returns, for
// a fixed record (actionstate#3962). Its README says which release each came
// from. FIXEDBYTES_OUT=<dir> also writes what was got there, to make them from
// the released code; the comparison runs either way.
func fixed(t *testing.T, name string, got []byte) {
	t.Helper()
	// Read before writing, so that FIXEDBYTES_OUT naming the fixture folder
	// cannot make the comparison pass; a missing file is written, then fails.
	want, err := os.ReadFile(filepath.Join("testdata", "fixedbytes", name))
	if out := os.Getenv("FIXEDBYTES_OUT"); out != "" {
		to, err := os.Stat(out)
		require.NoError(t, err)
		fixtures, err := os.Stat(filepath.Join("testdata", "fixedbytes"))
		require.NoError(t, err)
		require.False(t, os.SameFile(to, fixtures), "FIXEDBYTES_OUT must not be the fixture folder")
		require.NoError(t, os.WriteFile(filepath.Join(out, name), got, 0o644))
	}
	assert.NoError(t, err)
	assert.Equal(t, string(want), string(got), name)
}

func TestFixedBytesOfTheBody(t *testing.T) {
	input, err := os.ReadFile("testdata/fixedbytes/propose.input.json")
	require.NoError(t, err)
	rec, err := xdealv1.Decode(input)
	require.NoError(t, err)

	byPointer, ok := As[xdealv1.ProposeBody](rec)
	require.True(t, ok)
	assert.Same(t, rec.Body, byPointer)
	byValue, ok := As[xdealv1.ProposeBody](xdealv1.Record{Block: rec.Block, Body: *byPointer})
	require.True(t, ok)

	// encoding/json's bytes of the body, members in the type's order, and
	// the record's payload and digest made from it.
	for _, body := range []*xdealv1.ProposeBody{byPointer, byValue} {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		fixed(t, "propose.body.json", raw)
		payload, digest, err := xdealv1.Encode(xdealv1.Record{Block: rec.Block, Body: body})
		require.NoError(t, err)
		fixed(t, "propose.payload.json", payload)
		fixed(t, "propose.digest.txt", []byte(digest))
	}

	other, ok := As[xdealv1.AgreeBody](rec)
	assert.False(t, ok)
	assert.Nil(t, other)

	// A body member the type does not name is refused, so As never sees it.
	_, err = xdealv1.Decode(bytes.Replace(input, []byte(`"role":`), []byte(`"x_unknown":1,"role":`), 1))
	assert.ErrorContains(t, err, `unknown field "x_unknown"`)
}
