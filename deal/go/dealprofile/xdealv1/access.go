// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"fmt"

	"github.com/action-state-group/actionstate/deal/go/internal/unmatched"
)

// What the other packages of this module reach here without a public name.
func init() {
	unmatched.NamedWereHeld = func(provider any) {
		p, ok := provider.(*StatusProvider)
		if !ok { // never passed over: a missing record would go unnoticed
			panic(fmt.Sprintf("xdealv1: NamedWereHeld of a %T", provider))
		}
		p.namedWereHeld = true
	}
}
