// SPDX-License-Identifier: Apache-2.0

// Package v1body extracts typed x-deal-v1 record bodies from pointer or value forms.
package v1body

import "github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"

// As returns r.Body as *T whether it is held as *T or T.
func As[T any](r xdealv1.Record) (*T, bool) {
	if b, ok := held[*T](r.Body); ok {
		return b, true
	}
	if b, ok := held[T](r.Body); ok {
		return &b, true
	}
	return nil, false
}

// held is body as a V, when that is what it holds. V is a type parameter here
// so that Go allows the assertion for a body type and for a pointer to one.
func held[V any](body xdealv1.Body) (V, bool) {
	b, ok := body.(V)
	return b, ok
}
