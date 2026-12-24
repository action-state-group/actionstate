package external

import (
	"errors"
	"testing"
)

// The checker's own defect matches ErrDefect and keeps its message.
func TestADefectKeepsItsMessage(t *testing.T) {
	cause := errors.New("the result does not validate")
	var err error = defect{cause}
	if !errors.Is(err, ErrDefect) || !errors.Is(err, cause) || err.Error() != cause.Error() {
		t.Errorf("%v", err)
	}
}
