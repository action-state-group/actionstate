//go:build !errand_surface

package deal

import "github.com/spf13/cobra"

// Surface is root as this build shows it: everything.
func Surface(root *cobra.Command) *cobra.Command { return root }
