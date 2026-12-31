// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
)

var checkout = regexp.MustCompile(`file:///[^'#]*/`)

// The refusals of the checks whose code the typing changed (actionstate#4053),
// written by the code before it: set PIN_PRINT=1 to print what this code says.
func TestRefusalsAreAsBefore(t *testing.T) {
	said := func(err error) string {
		if err == nil {
			return "accepted"
		}
		// The schema library names where this checkout sits.
		return checkout.ReplaceAllString(err.Error(), "file:///")
	}
	pin := func(name string, err error) {
		t.Helper()
		if os.Getenv("PIN_PRINT") != "" {
			fmt.Printf("PIN\t%q: %q,\n", name, said(err))
		}
		assert.Equal(t, fixedRefusals[name], said(err), name)
	}

	const block = `"x-deal-v1":{"profile":"x-deal-v1","canonicalization":"jcs","record_type":"ask","at":"2026-11-01T09:00:00Z"}`
	for name, record := range map[string]string{
		"no block":            `{"body":{}}`,
		"canonicalization":    `{"x-deal-v1":{"canonicalization":"JCS"},"body":{"n":1.5}}`,
		"float before schema": `{` + block + `,"body":{"n":1.5}}`,
		"schema":              `{` + block + `,"body":{"n":1}}`,
		"schema two members":  `{` + block + `,"body":{"b":1,"a":2},"z":3}`,
		"twice":               `{` + block + `,"body":{},"body":{}}`,
		"trailing":            `{` + block + `,"body":{}} 1`,
		"not an object":       `[1]`,
	} {
		pin("check "+name, Check([]byte(record)))
		pin("check raw "+name, Check(json.RawMessage(record)))
	}
	pin("check a value", Check(struct {
		Body int `json:"body"`
	}{1}))
	pin("check unmarshalable", Check(func() {}))

	pin("v0 body", checkV0Body(struct {
		Nope int `json:"nope"`
	}{1}, "body_check"))
	pin("v0 body unmarshalable", checkV0Body(func() {}, "body_check"))

	for name, pair := range map[string]string{
		"case":  `{"record":{},"header":{},"payload":{},"Record":{}}`,
		"extra": `{"record":{},"header":{},"payload":{},"other":1}`,
		"parts": `{"record":{}}`,
		"shape": `{"record":1,"header":{},"payload":{}}`,
	} {
		_, err := VerifyBook([]byte(pair))
		pin("pair "+name, err)
	}
	for name, capsule := range map[string]string{
		"case":   `{"action_id":"a","Action_ID":"b"}`,
		"nested": `{"model_attestation":{"Compute_Attestation":{}}}`,
		"open":   `{"other":1}`,
	} {
		_, err := readCapsule([]byte(capsule))
		pin("capsule "+name, err)
	}
}

var fixedRefusals = map[string]string{
	"half bundle case":              "[counterparty_half] the half member \"Bundle\" is \"bundle\" spelled otherwise",
	"half extra":                    "[counterparty_half] not {bundle, stamp_proof}: json: unknown field \"other\"",
	"half nested case":              "[canonicalization] EOF",
	"half no bundle":                "[counterparty_half] not {bundle, stamp_proof}: <nil>",
	"half not a object":             "[counterparty_half] not {bundle, stamp_proof}: json: cannot unmarshal array into Go value of type xdealv1.CounterpartyHalf",
	"capsule case":                  "the Capsule member \"Action_ID\" is \"action_id\" spelled otherwise",
	"capsule nested":                "the Capsule.model_attestation member \"Compute_Attestation\" is \"compute_attestation\" spelled otherwise",
	"capsule open":                  "accepted",
	"check a value":                 "[canonicalization] no x-deal-v1 block",
	"check canonicalization":        "[canonicalization] canonicalization must be exactly \"jcs\" (got JCS); fail closed",
	"check float before schema":     "[canonicalization] a float at $.body.n; numbers are integers",
	"check no block":                "[canonicalization] no x-deal-v1 block",
	"check not an object":           "[canonicalization] no x-deal-v1 block",
	"check raw canonicalization":    "[canonicalization] canonicalization must be exactly \"jcs\" (got JCS); fail closed",
	"check raw float before schema": "[canonicalization] a float at $.body.n; numbers are integers",
	"check raw no block":            "[canonicalization] no x-deal-v1 block",
	"check raw not an object":       "[canonicalization] no x-deal-v1 block",
	"check raw schema two members":  "[schema] /: additional properties 'z' not allowed",
	"check raw schema":              "[schema] /body: missing properties 'request', 'to'",
	"check raw trailing":            "[canonicalization] not one JSON value: trailing data after the JSON value",
	"check raw twice":               "[canonicalization] member \"body\" given twice",
	"check schema two members":      "[schema] /: additional properties 'z' not allowed",
	"check schema":                  "[schema] /body: missing properties 'request', 'to'",
	"check trailing":                "[canonicalization] not one JSON value: trailing data after the JSON value",
	"check twice":                   "[canonicalization] member \"body\" given twice",
	"check unmarshalable":           "json: unsupported type: func()",
	"pair case":                     "[book] not a book pair {record, header, payload}: the pair member \"Record\" is \"record\" spelled otherwise",
	"pair extra":                    "[book] not a book pair {record, header, payload}: json: unknown field \"other\"",
	"pair parts":                    "[book] not a book pair {record, header, payload}: <nil>",
	"pair shape":                    "[book] not a book pair {record, header, payload}: json: cannot unmarshal number into Go struct field .record of type map[string]jsontext.Value",
	"v0 body unmarshalable":         "json: unsupported type: func()",
	"v0 body":                       "[schema] the check body is not v0's body_check: jsonschema validation failed with 'file:///x-deal-v0.schema.json#/$defs/body_check'\n- at '': missing property 'action'\n- at '': additional properties 'nope' not allowed\n- at '': 'allOf' failed\n  - at '': missing property 'representing'\n  - at '': missing property 'posting'",
}

// A half's members are held to their exact names as before.
func TestHalfMembersAreRefusedAsBefore(t *testing.T) {
	for name, half := range map[string]string{
		"bundle case":  `{"Bundle":{},"stamp_proof":null}`,
		"nested case":  `{"bundle":{"Bundle_Version":"1"}}`,
		"extra":        `{"bundle":{},"other":1}`,
		"no bundle":    `{}`,
		"not a object": `[]`,
	} {
		_, err := VerifyCounterpartyHalf(nil, []byte(half))
		got := "accepted"
		if err != nil {
			got = err.Error()
		}
		if os.Getenv("PIN_PRINT") != "" {
			fmt.Printf("PIN\t%q: %q,\n", "half "+name, got)
		}
		assert.Equal(t, fixedRefusals["half "+name], got, name)
	}
}

// A settlement member states its leg and status only as text, under those
// exact names (actionstate#4053).
func TestALegAndStatusAreStatedAsText(t *testing.T) {
	for pair, want := range map[string]bool{
		`{"record":{"settlement":{"leg":"payment","status":"completed"}}}`: true,
		`{"record":{"settlement":{"leg":"","status":""}}}`:                 true,
		`{"Record":{"settlement":{"leg":"a","status":"b"}}}`:               true,
		`{"record":{"settlement":{"leg":null,"status":"b"}}}`:              false,
		`{"record":{"settlement":{"leg":"a","status":1}}}`:                 false,
		`{"record":{"settlement":{"LEG":"a","status":"b"}}}`:               false,
		`{"record":{"SETTLEMENT":{"leg":"a","status":"b"}}}`:               false,
		`{"record":{"settlement":{"leg":"a"}}}`:                            false,
		`{"record":{"settlement":["leg","status"]}}`:                       false,
		`{"record":{"settlement":null}}`:                                   false,
		`{"record":[]}`:                                                    false,
		`{"record":null}`:                                                  false,
		`{}`:                                                               false,
		`not JSON`:                                                         false,
	} {
		assert.Equal(t, want, statesLegAndStatus([]byte(pair)), pair)
	}
}
