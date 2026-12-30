// SPDX-License-Identifier: Apache-2.0

package v1body

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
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

// fill gives every exported field it can reach in v a value other than the
// zero one, and reports whether it set any.
func fill(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
	case reflect.Struct:
		set := false
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				set = fill(f) || set
			}
		}
		return set
	default:
		return false
	}
	return true
}

// asEvery holds As to one body type: the pointer form is the record's own
// body, the value form a copy of it, and a record with no body or a body of
// another type, in either form, gives nothing. It writes the zero body's
// bytes, as As returns it, to out.
func asEvery[T any](t *testing.T, out *bytes.Buffer) {
	t.Helper()
	zero := new(T)
	name := fmt.Sprintf("%T", *zero)
	pointer, ok := any(zero).(xdealv1.Body)
	require.True(t, ok, name)
	value, ok := any(*zero).(xdealv1.Body)
	require.True(t, ok, name)

	got, ok := As[T](xdealv1.Record{Body: pointer})
	require.True(t, ok, name)
	assert.Same(t, zero, got, name)
	copied, ok := As[T](xdealv1.Record{Body: value})
	require.True(t, ok, name)
	assert.Equal(t, zero, copied, name)
	// A populated value comes back whole, not as a new zero one.
	filled := new(T)
	if reflect.TypeFor[T]().Size() > 0 {
		require.True(t, fill(reflect.ValueOf(filled).Elem()), "%s: no field to fill", name)
		full, ok := any(*filled).(xdealv1.Body)
		require.True(t, ok, name)
		got, ok = As[T](xdealv1.Record{Body: full})
		require.True(t, ok, name)
		assert.Equal(t, filled, got, name)
		assert.NotEqual(t, zero, got, name)
	}

	// Variables of a type with no size may share one address.
	if reflect.TypeFor[T]().Size() > 0 {
		assert.NotSame(t, zero, copied, name)
	}

	// Today's answer for a typed-nil pointer body is (nil, true): the type
	// matches, so ok is true and the pointer it returns is nil. It is pinned
	// as it is, not as it ought to be.
	got, ok = As[T](xdealv1.Record{Body: any((*T)(nil)).(xdealv1.Body)})
	assert.True(t, ok, name)
	assert.Nil(t, got, name)

	other := []xdealv1.Body{&xdealv1.ProposeBody{}, xdealv1.ProposeBody{}}
	if name == "xdealv1.ProposeBody" {
		other = []xdealv1.Body{&xdealv1.AgreeBody{}, xdealv1.AgreeBody{}}
	}
	for _, body := range append(other, nil) {
		got, ok = As[T](xdealv1.Record{Body: body})
		assert.False(t, ok, "%s from %T", name, body)
		assert.Nil(t, got, "%s from %T", name, body)
	}

	raw, err := json.Marshal(copied)
	require.NoError(t, err, name)
	fmt.Fprintf(out, "%s %s\n", name, raw)
}

// Every body type of an x-deal-v1 record.
func TestFixedBytesOfEveryBodyType(t *testing.T) {
	var out bytes.Buffer
	asEvery[xdealv1.ProposeBody](t, &out)
	asEvery[xdealv1.AgreeBody](t, &out)
	asEvery[xdealv1.PerformBody](t, &out)
	asEvery[xdealv1.SettleBody](t, &out)
	asEvery[xdealv1.StatementBody](t, &out)
	asEvery[xdealv1.DisputeBody](t, &out)
	asEvery[xdealv1.RulingBody](t, &out)
	asEvery[xdealv1.AskBody](t, &out)
	asEvery[xdealv1.AnswerBody](t, &out)
	asEvery[xdealv1.AdmitBody](t, &out)
	asEvery[xdealv1.ChallengeDecisionBody](t, &out)
	asEvery[xdealv1.CheckBody](t, &out)
	asEvery[xdealv1.IntentBody](t, &out)
	asEvery[xdealv1.VerdictBody](t, &out)
	asEvery[xdealv1.ApprovalBody](t, &out)
	asEvery[xdealv1.SentMessageBody](t, &out)
	asEvery[dealprofile.RulesVerdictBody](t, &out)
	asEvery[dealprofile.MessageBody](t, &out)
	asEvery[dealprofile.Claim](t, &out)
	asEvery[dealprofile.EvidenceBody](t, &out)
	asEvery[dealprofile.DetailChangeBody](t, &out)
	asEvery[dealprofile.AgentMoveBody](t, &out)
	asEvery[dealprofile.DisclosureBody](t, &out)
	asEvery[dealprofile.SaleBody](t, &out)
	asEvery[dealprofile.ThreadBody](t, &out)
	asEvery[dealprofile.ThreadOpenedBody](t, &out)
	asEvery[dealprofile.SaleUnpostBody](t, &out)
	asEvery[dealprofile.CounterpartyProfileBody](t, &out)
	fixed(t, "bodies.zero.txt", out.Bytes())
}
