// SPDX-License-Identifier: Apache-2.0

// Package knownterm says which value of one record is known to be what its
// name says, though its digits read as a phone number (actionstate#4389). It
// is internal so that only capsulectl's own deal commands can say so.
package knownterm

// Set is the known values of one record, by path. The zero Set knows none.
type Set struct{ at map[string]string }

// Of is the Set of at: the path of a member ("$.body.terms.conditions.shop_sku")
// and its exact value.
func Of(at map[string]string) Set { return Set{at} }

// Holds reports whether value is the known one at path.
func (s Set) Holds(path, value string) bool {
	known, ok := s.at[path]
	return ok && known == value
}
