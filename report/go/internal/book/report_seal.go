package book

import (
	"context"
	"errors"

	"github.com/action-state-group/actionstate/report/go"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

type reportCheckResult struct {
	Page         string `json:"page"`
	PageDigest   string `json:"page_digest"`
	BundleDigest string `json:"bundle_digest"`
	RecordID     string `json:"record_id,omitempty"`
	// Verification is the embedded evidence's own check (the one report
	// build applies), kept apart from Page, which says only whether the
	// page's bytes are the bytes the book sealed.
	Verification string `json:"bundle_verification"` // named as the bundle's, so it is not read as the page's (#3310)
}

// reportCheckCommand is `report check`: whether a page file is the page the
// book sealed (report.CheckPage). The output always says both answers. The
// exit code is `verify --bundle`'s (1 INVALID, 3 INCOMPLETE) when the
// embedded evidence is not VALID, which comes first; else 0 for a match, 5
// (conflict) for a mismatch, and 3 (partial) when the book holds no seal, or
// one no checkpoint covers yet. A file that embeds no bundle is not a page:
// exit 2.
func reportCheckCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "check", Short: "Check a report page's bytes against the seal its book holds; the embedded evidence is verified separately", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, e := selectedProfile(c)
		if e != nil {
			return e
		}
		path, _ := c.Flags().GetString("page")
		page, e := cli.ReadBundleInput(path)
		if e != nil {
			return e
		}
		// The page's ML-DSA records are read under the profile's trusted
		// COSE keys (AAC -07: a bundle carries none).
		keys, e := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
		if e != nil {
			return e
		}
		// A file that is not a report page is refused before the book is
		// opened.
		if _, e = report.InspectPageWithKeys(page, keys); e != nil {
			return refused(e)
		}
		opened, e := openBookForReading(c.Context(), p)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, opened.release()) }()
		check, e := report.CheckPageWithKeys(c.Context(), opened.book, page, keys)
		if e != nil {
			return refused(e)
		}
		if opened.shelf != nil {
			// A page sealed in an earlier window: its seal is in that
			// window's book (evidencebook#689), even when a later window
			// sealed another page of the same bundle (evidencebook#1269).
			if check, _, e = checkPageInWindowsWithKeys(c.Context(), opened, page, check, keys); e != nil {
				return refused(e)
			}
		}
		if e = cli.Output(c, reportCheckResult{Page: check.Outcome, PageDigest: check.PageDigest, BundleDigest: check.BundleDigest, RecordID: check.RecordID, Verification: check.Verdict}); e != nil {
			return e
		}
		switch {
		case check.Refusal != nil:
			return check.Refusal
		case check.Outcome == report.PageMismatch:
			// A hint, so the error line names the cause after the class
			// (evidencebook#1267); the book may hold several seals for the
			// bundle, and none has this page's SHA-256.
			return cli.Hint(cli.ErrConflict, pageMismatchMessage)
		case check.Outcome != report.PageMatch:
			return errors.Join(cli.ErrPartial, errors.New("page: "+check.Outcome))
		}
		return nil
	}}
	cmd.Flags().String("page", "", "The report page file to check")
	_ = cmd.MarkFlagRequired("page")
	return cmd
}

// pageMismatchMessage is what `report check` says after the conflict class
// when the book sealed pages for the page's bundle and none of them is this
// page (wording confirmed by the product owner on evidencebook#1267).
const pageMismatchMessage = "this page matches no page the book sealed for this report (SHA-256 differs)"

// sealReport opens the profile's book and seals a written page.
func sealReport(ctx context.Context, p cli.Profile, page []byte) (report.Seal, error) {
	keys, err := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
	if err != nil {
		return report.Seal{}, err
	}
	return sealReportWithKeys(ctx, p, page, keys)
}

// sealReportWithKeys is sealReport judging the page's evidence under keys,
// the ML-DSA producer keys the caller accepts (evidencebook#1355).
func sealReportWithKeys(ctx context.Context, p cli.Profile, page []byte, keys []cosekey.Key) (sealed report.Seal, err error) {
	opened, err := openBook(ctx, p, false)
	if err != nil {
		return report.Seal{}, err
	}
	defer func() { err = errors.Join(err, opened.release()) }()
	sealed, err = report.SealPageWithKeys(ctx, opened.book, page, keys)
	if err != nil && sealed.RecordID == "" {
		err = bookError(err)
	}
	return sealed, err
}
