// SPDX-License-Identifier: BSD-3-Clause

package presentation

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinPresentationMembershipAndFrameParts(t *testing.T) {
	t.Run("contains handles nil empty present absent and case", func(t *testing.T) {
		assert.False(t, contains(nil, "a"))
		assert.False(t, contains([]string{}, "a"))
		assert.True(t, contains([]string{"a", "b", "c"}, "b"))
		assert.False(t, contains([]string{"a", "b", "c"}, "B"))
		assert.False(t, contains([]string{"a", "b", "c"}, ""))
	})

	t.Run("CheckLayout refuses unknown frame level and view", func(t *testing.T) {
		cat := InternalLayoutCatalog()
		base := func(frame, levels, views string) string {
			v := ""
			if views != "" {
				v = `,"views":` + views
			}
			return `{"layout_version":"` + LayoutVersion + `","id":"test/v1","blocks_api":"` + cat.BlocksAPI + `","frame":"` + frame + `","levels":` + levels + v + `}`
		}
		_, ref := CheckLayout(base("no-such-frame", `{}`, ""), cat, LayoutOptions{})
		require.NotNil(t, ref)
		assert.Equal(t, LayoutBadShape, ref.Code)
		assert.Equal(t, "/frame", ref.Pointer)

		_, ref = CheckLayout(base("generic", `{"L9":[]}`, ""), cat, LayoutOptions{})
		require.NotNil(t, ref)
		assert.Equal(t, LayoutUnsupportedMember, ref.Code)
		assert.Equal(t, "/levels/L9", ref.Pointer)

		_, ref = CheckLayout(base("generic", `{}`, `{"no-view":[]}`), cat, LayoutOptions{})
		require.NotNil(t, ref)
		assert.Equal(t, LayoutUnsupportedMember, ref.Code)
		assert.Equal(t, "/views/no-view", ref.Pointer)
	})

	t.Run("genericPart outcomesPart and euPart construct exact BlockSpec shapes", func(t *testing.T) {
		gNil := genericPart("g.one", []string{"L1"}, nil, true)
		assert.Equal(t, BlockSpec{
			Name: "g.one", Levels: []string{"L1"}, Views: []string{}, Frames: []string{"generic"},
			Single: true, Homes: true, Parameters: map[string]ParamSpec{}, Requires: []string{}, Satisfies: []string{},
		}, gNil)
		assert.NotNil(t, gNil.Satisfies)
		assert.NotNil(t, gNil.Requires)

		gSet := genericPart("g.two", []string{"L2"}, []string{"sat.a"}, false, "req.a", "req.b")
		assert.Equal(t, BlockSpec{
			Name: "g.two", Levels: []string{"L2"}, Views: []string{}, Frames: []string{"generic"},
			Single: true, Homes: false, Parameters: map[string]ParamSpec{}, Requires: []string{"req.a", "req.b"}, Satisfies: []string{"sat.a"},
		}, gSet)

		oNil := outcomesPart("o.one", []string{"L0"}, []string{"day"}, nil, true)
		assert.Equal(t, BlockSpec{
			Name: "o.one", Levels: []string{"L0"}, Views: []string{"day"}, Frames: []string{"outcomes"},
			Single: true, Homes: true, Parameters: map[string]ParamSpec{}, Requires: []string{}, Satisfies: []string{},
		}, oNil)
		assert.NotNil(t, oNil.Satisfies)
		assert.NotNil(t, oNil.Requires)

		eSet := euPart("eu.one", []string{"L1"}, []string{"obligation"}, []string{"sat.eu"}, false, "req.eu")
		assert.Equal(t, BlockSpec{
			Name: "eu.one", Levels: []string{"L1"}, Views: []string{"obligation"}, Frames: []string{"eu-ai-act"},
			Single: true, Homes: false, Parameters: map[string]ParamSpec{}, Requires: []string{"req.eu"}, Satisfies: []string{"sat.eu"},
		}, eSet)

		eNil := euPart("eu.nil", []string{}, []string{}, nil, false)
		assert.NotNil(t, eNil.Satisfies)
		assert.NotNil(t, eNil.Requires)
	})
}
