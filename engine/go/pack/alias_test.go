package pack

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/canon"
)

func TestASourceExpandedByItsAliasesIsRefused(t *testing.T) {
	text := "scope: {kind: after_the_fact}\nx0: &a0 [x,x,x,x,x,x,x,x,x]\n"
	for i := 1; i < 20; i++ {
		text += fmt.Sprintf("x%d: &a%d [%s*a%d]\n", i, i, strings.Repeat(fmt.Sprintf("*a%d,", i-1), 8), i-1)
	}
	if _, _, err := ValidateSource([]byte(text)); !errors.Is(err, canon.ErrExpansion) {
		t.Errorf("got %v", err)
	}
}
