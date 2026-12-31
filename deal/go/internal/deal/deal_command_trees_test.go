package deal

import (
	"runtime"
	"testing"
	"weak"

	"github.com/stretchr/testify/require"
)

// A command tree nobody holds is collected (actionstate#4550): a test process
// builds many thousands, and one that stays takes its whole tree with it.
func TestACommandTreeIsNotKept(t *testing.T) {
	// The plugin's one tree takes the forms, and is kept; no later one is.
	EnablePlainForms()
	DealGroup()
	root := weak.Make(testCommand())
	group := weak.Make(DealGroup())
	runtime.GC()
	runtime.GC()
	require.Nil(t, root.Value(), "a tree of the test's commands is still held")
	require.Nil(t, group.Value(), "a deal group is still held")
}
