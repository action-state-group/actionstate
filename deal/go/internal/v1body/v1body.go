// SPDX-License-Identifier: Apache-2.0

// Package v1body extracts typed x-deal-v1 record bodies from pointer or value forms.
package v1body

import "github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"

// As returns r.Body as *T whether it is held as *T or T.
func As[T any](r xdealv1.Record) (*T, bool) {
	switch b := any(r.Body).(type) {
	case *T:
		return b, true
	case T:
		return &b, true
	}
	return nil, false
}
