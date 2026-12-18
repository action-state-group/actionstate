// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"time"
)

// ownCheckProgram is the program token a stamped check carries as `by`: what
// capsule-viewer's receipt reads as "checked by your capsulectl" (capsule-viewer
// ts/src/verifier-report.ts ReportedCheck, docs/design/history-view.md,
// #790): lower-case, at most 32 characters.
const ownCheckProgram = "capsulectl"

// stampedChecks are the record checks of a verify report that capsulectl's
// own run can name itself as the checker of, in the viewer's order. The
// witnesses entry is left out: the witness is a separate proof, not one of the
// record checks the viewer's rows name, so this stamp does not cover it.
var stampedChecks = []string{"producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint"}

// stampOwnChecks adds `by` and `at` to each of the report's stampedChecks that
// ran (status pass or fail), as the History card does for its own checks
// (evidencebook-skills demo/ard/pages.py): both or neither. A check that did
// not run (withheld, or any other status) or is missing carries neither, so
// the holder's page never claims a run capsulectl did not make. `at` is the
// UTC time of the run the report came from. Only the holder's own copy is
// stamped: the viewer draws the line on the owner's page alone, and a shared
// copy's report is read as reported (v1ReportPage).
func stampOwnChecks(report []byte, ranAt time.Time) ([]byte, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(report, &top); err != nil {
		return nil, fmt.Errorf("stamping the page's checks: %w", err)
	}
	at, err := json.Marshal(ranAt.UTC().Format("2006-01-02T15:04:05Z"))
	if err != nil {
		return nil, err
	}
	by, err := json.Marshal(ownCheckProgram)
	if err != nil {
		return nil, err
	}
	for _, name := range stampedChecks {
		raw, ok := top[name]
		if !ok {
			continue
		}
		var check map[string]json.RawMessage
		if json.Unmarshal(raw, &check) != nil {
			continue
		}
		var status string
		if json.Unmarshal(check["status"], &status) != nil || (status != "pass" && status != "fail") {
			continue
		}
		check["by"], check["at"] = by, at
		if top[name], err = json.Marshal(check); err != nil {
			return nil, err
		}
	}
	return json.Marshal(top)
}
