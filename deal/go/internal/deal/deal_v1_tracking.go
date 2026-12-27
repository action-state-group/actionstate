package deal

import (
	"encoding/base64"
	"encoding/json"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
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

// trackingNotAudited refuses an audit copy, which no yes of the holder
// overrides for the side the number does not lead to (actionstate#3482).
const trackingNotAudited = "This audit copy was not written: a record in it holds a tracking number, which can identify a person, and records travel whole. You can still write the signed report alone (--out without --bundle) or a copy for the adjudicator."

const trackingNotPaged = "No page was written: this audit copy holds a tracking number, which can identify a person."

// v1GateAuditTracking is v1GateTracking for an audit copy: a delivery's number
// leaves only with the buyer's own yes, in the buyer's own copy, and a number
// on a return or any other act refuses it. role is the holder's side on the agreement.
func v1GateAuditTracking(c *cobra.Command, data []byte, role string) error {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	delivery, other := trackingHeld(v)
	switch {
	case other, delivery && role != xdealv1.RoleBuyer:
		return cli.InputError(trackingNotAudited)
	case delivery:
		return v1GateTracking(c, data)
	}
	return nil
}

// v1GatePage refuses the page of an audit copy that holds a tracking number:
// drawing a page reads the file alone, so no yes can be asked for it
// (actionstate#3482).
func v1GatePage(audience string, bundle []byte) error {
	if audience != dealprofile.AudienceAudit {
		return nil
	}
	var v any
	if err := json.Unmarshal(bundle, &v); err != nil {
		return err
	}
	if holdsTracking(v) {
		return cli.InputError(trackingNotPaged)
	}
	return nil
}

// holdsTracking is whether v holds a perform record that states a tracking
// number.
func holdsTracking(v any) bool {
	delivery, other := trackingHeld(v)
	return delivery || other
}

// trackingHeld is whether v holds a perform record that states a tracking
// number, for a delivery and for any other act: an act is a word the writer
// chooses, so only the ones that say delivery count as one. A bundle carries its records'
// payloads as base64url, so a string that decodes to JSON is read too. A
// member of that name anywhere else is someone's own word.
func trackingHeld(v any) (delivery, other bool) {
	each := func(x any) {
		d, o := trackingHeld(x)
		delivery, other = delivery || d, other || o
	}
	switch t := v.(type) {
	case map[string]any:
		// A record is known by its profile block, not by the names in it.
		if block, ok := t[xdealv1.Profile].(map[string]any); ok && block["record_type"] == xdealv1.TypePerform {
			body, _ := t["body"].(map[string]any)
			if number, _ := body["tracking"].(string); number != "" {
				switch body["act"] {
				case "deliver", "redeliver", "ship":
					delivery = true
				default:
					other = true
				}
			}
		}
		for _, member := range t {
			each(member)
		}
	case []any:
		for _, member := range t {
			each(member)
		}
	case string:
		raw, err := base64.RawURLEncoding.DecodeString(t)
		var inner any
		if err == nil && json.Unmarshal(raw, &inner) == nil {
			each(inner)
		}
	}
	return delivery, other
}
