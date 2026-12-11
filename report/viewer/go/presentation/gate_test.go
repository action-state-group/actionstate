// SPDX-License-Identifier: Apache-2.0

package presentation

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func fixtureBundle(t *testing.T, path, member string) map[string]interface{} {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]interface{}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	if member != "" {
		value = value[member].(map[string]interface{})
	}
	return value
}

// An ML-DSA record whose key the caller did not give is not checked, never
// failed, so the bundle is still described (capsule-viewer#1066).
func TestDescribeMLDSAWithoutKey(t *testing.T) {
	bundle := fixtureBundle(t, "../../tests/testdata/verifier/mldsa-record.json", "bundle")
	if d, _ := DescribeBundle(bundle); !d.Verified {
		t.Fatalf("an unchecked ML-DSA signature closed the gate: %+v", d)
	}
}

// A Mesh receipt whose checkpoint is not signed is described, as the page
// draws it (capsule-viewer#1399).
func TestDescribeUncheckedCheckpoint(t *testing.T) {
	bundle := fixtureBundle(t, "../../tests/testdata/receipt/mesh-provider-selected.bundle.json", "")
	delete(bundle["checkpoint"].(map[string]interface{}), "cose")
	if d, _ := DescribeBundle(bundle); !d.Verified {
		t.Fatalf("an unchecked checkpoint closed the gate: %+v", d)
	}
}
