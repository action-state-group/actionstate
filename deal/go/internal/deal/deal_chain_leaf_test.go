package deal

import (
	"testing"

	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/assert"
)

// A chain that names no leaf is on an older log, and one that names a leaf
// this verifier does not know, null included, is never read as either.
func TestAChainsLeafIsTheOneItNames(t *testing.T) {
	for name, tc := range map[string]struct {
		inner map[string]interface{}
		want  mmr.LeafFormat
		known bool
	}{
		"none":    {map[string]interface{}{}, mmr.LeafFormatCLL02, true},
		"older":   {map[string]interface{}{"leaf": "cll-02"}, mmr.LeafFormatCLL02, true},
		"newer":   {map[string]interface{}{"leaf": "mmr-profile-01"}, mmr.LeafFormatMMR01, true},
		"unknown": {map[string]interface{}{"leaf": "mmr-profile-02"}, "", false},
		"empty":   {map[string]interface{}{"leaf": ""}, "", false},
		"null":    {map[string]interface{}{"leaf": nil}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			got, known := chainLeafFormat(tc.inner)
			assert.Equal(t, tc.known, known)
			if tc.known {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}
