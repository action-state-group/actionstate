//go:build errand_surface

package deal

import "github.com/spf13/cobra"

// Surface is root as this build shows it: the buyer's set (actionstate#4567).
func Surface(root *cobra.Command) *cobra.Command {
	cutSurface(root)
	return root
}
