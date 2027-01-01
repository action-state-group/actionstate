// SPDX-License-Identifier: Apache-2.0

package unmatched

// NamedWereHeld tells an *xdealv1.StatusProvider that the holder's books name only
// received records that were held when they were sealed, as the deal tool writes
// them: one of them that is no longer held then refuses the deal (Error). Without
// it, a name of a record never held reads as it always did.
//
// xdealv1 sets it when it is loaded: only the packages of this module may say
// this, and a public name for it would be a promise to every host.
var NamedWereHeld func(statusProvider any)
