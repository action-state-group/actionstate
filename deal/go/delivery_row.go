// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"regexp"
	"strconv"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// deliveryName is the shape of a line, a unit, a destination class and a
// destination label in a delivery row (PROFILE.md section 5).
var deliveryName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// maxQuantity is the largest integer every reader of a record holds exactly.
const maxQuantity = 1<<53 - 1

// checkDeliveryRows refuses, before an offer is sealed, a delivery row whose
// line, quantity or destination has the wrong shape. A row that states none
// of them passes. It is the writer's rule only: no reader or verifier checks
// it, and a destination class it does not know is accepted.
func checkDeliveryRows(rows []xdealv1.Row) error {
	for _, row := range rows {
		if row.Kind != xdealv1.RowKindDelivery {
			continue
		}
		var owed map[string]json.RawMessage
		if json.Unmarshal(row.Owed, &owed) != nil {
			continue // the record check refuses an owed that is no object
		}
		bad := func(reason string) error { return fieldError("terms_rows", " row "+row.ID+": "+reason) }
		for _, name := range []string{"line", "unit", "destination_class", "destination_ref"} {
			raw, ok := owed[name]
			if !ok {
				continue
			}
			var value string
			if json.Unmarshal(raw, &value) != nil || !deliveryName.MatchString(value) {
				return bad("owed." + name + " is a lower-case name of letters, digits and _, starting with a letter, 64 at most")
			}
		}
		quantity, hasQuantity := owed["quantity"]
		if hasQuantity {
			if n, err := strconv.ParseInt(string(quantity), 10, 64); err != nil || n < 1 || n > maxQuantity {
				return bad("owed.quantity is a whole number from 1; a part of a unit is written in a smaller unit")
			}
		}
		if _, hasUnit := owed["unit"]; hasUnit != hasQuantity {
			return bad("owed.quantity and owed.unit come together")
		}
		_, hasClass := owed["destination_class"]
		if _, hasRef := owed["destination_ref"]; hasRef != hasClass {
			return bad("owed.destination_class and owed.destination_ref come together")
		}
	}
	return nil
}
