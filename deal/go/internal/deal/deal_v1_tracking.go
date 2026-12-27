package deal

import (
	"encoding/base64"
	"encoding/json"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

const includeTrackingFlag = "include-tracking-numbers"

const trackingNotShared = "This copy was not written. A record in it holds a tracking number, which can identify a person, and records travel whole. Tell the person this, and if they agree run it again with --" + includeTrackingFlag + "."

// v1GateTracking refuses a copy for someone other than the other side that
// carries a tracking number a record holds, unless the person said yes. It
// reads the bytes that would be written, by structure, wherever a record sits
// in them and however it is carried.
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

// holdsTracking is whether v holds a perform record that states a tracking
// number. A bundle carries its
// records' payloads as base64url, so a string that decodes to JSON is read
// too. A member of that name anywhere else is someone's own word.
func holdsTracking(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		// A record is known by its profile block, not by the names in it.
		if block, ok := t[xdealv1.Profile].(map[string]any); ok && block["record_type"] == xdealv1.TypePerform {
			body, _ := t["body"].(map[string]any)
			if number, _ := body["tracking"].(string); number != "" {
				return true
			}
		}
		for _, member := range t {
			if holdsTracking(member) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(t, holdsTracking)
	case string:
		raw, err := base64.RawURLEncoding.DecodeString(t)
		var inner any
		if err == nil && json.Unmarshal(raw, &inner) == nil {
			return holdsTracking(inner)
		}
	}
	return false
}
