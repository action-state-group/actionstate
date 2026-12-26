// SPDX-License-Identifier: Apache-2.0

package v1body

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAs(t *testing.T) {
	pb := xdealv1.ProposeBody{Role: xdealv1.RoleBuyer}
	got, ok := As[xdealv1.ProposeBody](xdealv1.Record{Body: &pb})
	require.True(t, ok)
	assert.Equal(t, xdealv1.RoleBuyer, got.Role)

	got, ok = As[xdealv1.ProposeBody](xdealv1.Record{Body: pb})
	require.True(t, ok)
	assert.Equal(t, xdealv1.RoleBuyer, got.Role)

	got, ok = As[xdealv1.ProposeBody](xdealv1.Record{Body: nil})
	assert.False(t, ok)
	assert.Nil(t, got)

	got, ok = As[xdealv1.ProposeBody](xdealv1.Record{Body: &xdealv1.AgreeBody{}})
	assert.False(t, ok)
	assert.Nil(t, got)
}
