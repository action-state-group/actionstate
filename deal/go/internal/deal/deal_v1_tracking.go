package deal

import (
	"encoding/json"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

const includeTrackingFlag = "include-tracking-numbers"

const trackingNotShared = "This copy was not written. A record in it holds a tracking number, which can identify a person, and records travel whole. Tell the person this, and if they agree run it again with --" + includeTrackingFlag + "."

// v1GateTracking refuses a copy for someone other than the other side that
// carries a tracking number a record holds, unless the person said yes. It
// reads the bytes that would be written, by structure: a "tracking" member
// with a value, wherever a record sits in them.
func v1GateTracking(c *cobra.Command, data []byte) error {
	if with, _ := c.Flags().GetBool(includeTrackingFlag); with {
		return nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if holdsTracking(v) {
		return cli.InputError(trackingNotShared)
	}
	return nil
}

// holdsTracking is whether v has a "tracking" member with a value.
func holdsTracking(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		if s, ok := t["tracking"].(string); ok && s != "" {
			return true
		}
		for _, member := range t {
			if holdsTracking(member) {
				return true
			}
		}
	case []any:
		for _, member := range t {
			if holdsTracking(member) {
				return true
			}
		}
	}
	return false
}
