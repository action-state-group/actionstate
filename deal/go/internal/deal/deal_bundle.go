package deal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

// `bundle --deal` and `disclose --deal` read a deal's own log through the
// same builder as `deal report` (dealReportBundle: the whole deal, its
// cadence chain and any witness receipt held).
//
//   - bundle --deal writes the user's own copy: nothing withheld, nothing put
//     on record, the same file as `deal report --bundle`.
//   - disclose --deal hands a copy to someone else, so it is a share:
//     --share counterparty|adjudicator and --to are required, the copy
//     withholds every record that audience may not see
//     (dealWithholdRecords), the final bytes pass the share gate and the
//     share is put on record (recordShare, on the deal's disclosure log,
//     deal/<deal_id>/disclosures) before the file is written.
//
// A deal is not shared as a link: the user hands over the report file, and
// a reader who would rather not take the page's word drops it into a
// verifier.
func dealBundleRun(c *cobra.Command, use string) error {
	if use == "permalink" {
		return cli.InputError("a deal is not shared as a link: hand over the report file instead, `deal report --deal ID --html FILE` or `--email FILE` (your own copy), or `deal report --deal ID --share counterparty|adjudicator --to WHO --html FILE` (a copy for someone else); for the other party to reconcile the deal, `disclose --deal ID --share counterparty --to WHO --out FILE`")
	}
	if c.Flags().Changed("root") || c.Flags().Changed("closure-depth") || c.Flags().Changed("log-id") {
		return cli.InputError("--deal takes the whole deal from its own log: --root, --closure-depth and --log-id do not apply")
	}
	if c.Flags().Changed("payloads") || c.Flags().Changed("suppress") {
		return cli.InputError("--deal discloses each step's x-deal-v0 record as the audience allows (--share): --payloads and --suppress do not apply")
	}
	if served, err := v1DealBundle(c, use); served || err != nil {
		return err
	}
	audience, _ := c.Flags().GetString("share")
	recipient, _ := c.Flags().GetString("to")
	recipient = strings.TrimSpace(recipient)
	switch use {
	case "bundle":
		if audience != dealprofile.AudienceKeep || recipient != "" {
			return cli.InputError("bundle --deal writes your own copy, with nothing withheld; to hand a copy to someone, use disclose --deal with --share counterparty|adjudicator --to WHO, or `deal report --share`")
		}
	default:
		if audience != dealprofile.AudienceCounterparty && audience != dealprofile.AudienceAdjudicator {
			return cli.InputError(use + " --deal hands a copy to someone else: it needs --share counterparty or adjudicator (what that reader may see) and --to WHO; your own copy is `bundle --deal`")
		}
		if recipient == "" {
			return cli.InputError(use + " --deal needs --to: who the shared copy is for, as sealed in the disclosure record")
		}
	}
	includeUnchecked, err := shareUncheckedFlag(c, audience)
	if err != nil {
		return err
	}
	out, _ := c.Flags().GetString("out")
	if use == "disclose" && out == "" {
		return cli.InputError("disclose --deal needs --out FILE: the shared bundle is written there after the share is on record")
	}
	return runDeal(c, true, func(ctx context.Context, s *dealSession, dealID string, events []sealedEvent) error {
		if err := refuseUncheckedOnABuyersDeal(includeUnchecked, events); err != nil {
			return err
		}
		s.shareUnchecked = includeUnchecked
		verify := dealVerifyCommand("bundle.json")
		if out != "" {
			verify = dealVerifyCommand(out)
		}
		report, err := s.dealReportFor(ctx, events)
		if err != nil {
			return err
		}
		b, err := s.dealReportBundle(ctx, events, report, audience, verify, true, dealRefereeOf(audience, recipient))
		if err != nil {
			return err
		}
		openingsNote := ""
		if use == "disclose" {
			// The user's own copy for the other party, or for an
			// adjudicator they name, carries the openings of the final
			// close's money terms, so its reader can recompute a terms
			// Result (note §2.10 Decision 3; capsule-cli#278 Decision 1).
			// They are in the bytes the gate reads and the share hashes.
			var openings map[string]map[string]evidencebook.Opening
			if openings, openingsNote, err = s.closeOpenings(ctx, dealID, b); err != nil {
				return err
			}
			if openings != nil {
				b["field_openings"] = openings
			}
		}
		encoded, err := json.Marshal(b)
		if err != nil {
			return err
		}
		if use == "bundle" {
			if out != "" {
				err = cli.AtomicFile(out, encoded, false)
			} else {
				_, err = c.OutOrStdout().Write(append(encoded, '\n'))
			}
			if err == nil {
				sayOlderReaders(c, encoded)
			}
			return err
		}
		// The gate reads the shared bundle's JSON, with the audience's
		// allow-list, before anything is on record or written.
		if err = dealShareGate(encoded, events, audience); err != nil {
			return err
		}
		share, err := s.recordShare(ctx, dealID, b, audience, recipient, events, encoded, "")
		if err != nil {
			return err
		}
		withItemNameNotice(share, itemInCopy(encoded, events), audience)
		if err = cli.AtomicFile(out, encoded, false); err != nil {
			return err
		}
		result := map[string]any{"deal_id": dealID, "bundle": out, "share": share}
		if openingsNote != "" {
			result["field_openings"] = openingsNote
		}
		addReaderNotice(c, result, encoded)
		return cli.Output(c, result)
	})
}

// olderReaderNotice is the core's notice for value: earlier releases call a
// bundle of a log in the newer format invalid. value is a bundle or holds some.
// A history of the older format can carry newer bundles, as JSON or as a record's
// base64 payload, so every bundle inside is asked about.
func olderReaderNotice(value any) string {
	var inside []any
	switch v := value.(type) {
	case map[string]any:
		if notice := cli.OlderReaderNotice(v); notice != "" {
			return notice
		}
		for _, member := range v {
			inside = append(inside, member)
		}
	case []any:
		inside = v
	case string:
		// The store's encoding of a payload; "eyJ" is how a JSON object starts in it.
		if raw, err := base64.RawURLEncoding.DecodeString(v); strings.HasPrefix(v, "eyJ") && err == nil {
			var decoded any
			if json.Unmarshal(raw, &decoded) == nil {
				inside = []any{decoded}
			}
		}
	}
	for _, member := range inside {
		if notice := olderReaderNotice(member); notice != "" {
			return notice
		}
	}
	return ""
}

// sayOlderReaders prints that notice, once a file with bundle is written, and
// returns it for the command's result.
func sayOlderReaders(c *cobra.Command, bundle []byte) string {
	var value any
	if json.Unmarshal(bundle, &value) != nil {
		return ""
	}
	notice := olderReaderNotice(value)
	if notice != "" {
		fmt.Fprintln(c.ErrOrStderr(), notice)
	}
	return notice
}

// addReaderNotice says the notice and puts it in the command's result, once
// however many files of the bundle the command writes.
func addReaderNotice(c *cobra.Command, result map[string]any, bundle []byte) {
	if result["reader_notice"] != nil {
		return
	}
	if notice := sayOlderReaders(c, bundle); notice != "" {
		result["reader_notice"] = notice
	}
}
