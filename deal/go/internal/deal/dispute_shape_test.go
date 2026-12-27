// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	xdealv1files "github.com/action-state-group/actionstate/deal/go/dealprofile/x-deal-v1"
)

// The report writer's pair and the book pairs of its bundle are read by the
// closed shapes a dispute copy gives them (PROFILE §10, rule 12).
func TestDisputeCopyShapesReadTheReportWritersBundle(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	file := filepath.Join(t.TempDir(), "bundle.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)

	const id = "https://agentactioncapsule.org/profiles/x-deal-v1/dispute-copy.schema.json"
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(xdealv1files.DisputeCopySchema))
	require.NoError(t, err)
	c := jsonschema.NewCompiler()
	require.NoError(t, c.AddResource(id, doc))
	check := func(shape string, v any) {
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		s, err := c.Compile(id + "#/$defs/" + shape)
		require.NoError(t, err)
		value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		require.NoError(t, err)
		assert.NoError(t, s.Validate(value), "%s", raw)
	}
	exts := readBundleFile(t, file)["extensions"].(map[string]interface{})
	check("report_pair", exts["x-deal-report/v0"])
	book := exts["x-deal-v1"].(map[string]interface{})["book"].(map[string]interface{})
	check("book_pair", book["agreement"])
	check("sent_pair", book["offer"])
	reliedOn, _ := book["relied_on"].(map[string]interface{})
	for _, pair := range reliedOn {
		check("book_pair", pair)
	}
}
