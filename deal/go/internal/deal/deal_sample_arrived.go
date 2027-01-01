// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// `deal sample never-arrived` plays one lamp purchase that is paid and never
// arrives (actionstate#3587), with the same `deal` verbs an agent uses, in a
// store that is deleted afterwards. The shop keeps no records of its own. The
// money is simulated. It ends once with the shop silent, once with the shop
// refusing and once with a refund, and every step says what it recorded and what
// it did not.

const (
	arrivedPrice    = 6000
	arrivedRow      = "delivered"
	arrivedShop     = "Lamp Shop"
	endingSilence   = "silence"
	endingRefund    = "refund"
	endingRefusal   = "refusal"
	arrivedRefundRf = "sample-refund-1"
)

// arrivedNoted is given the file the shop's refusal was kept from and the result
// of keeping it; a test reads them, since the copy for the shop does not hold
// that note.
var arrivedNoted = func(string, map[string]any) {}

func neverArrivedCommand() *cobra.Command {
	var ending, out string
	cmd := &cobra.Command{Use: "never-arrived", Short: "A scripted lamp that is paid and never arrives, to the file about it (simulated money)", Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			endings := []string{endingSilence, endingRefusal, endingRefund}
			switch ending {
			case "":
			case endingSilence, endingRefusal, endingRefund:
				endings = []string{ending}
			default:
				return cli.InputError("--ending must be silence, refusal or refund")
			}
			var keep string
			if out != "" {
				abs, err := filepath.Abs(out) // before the sample moves to its own directories
				if err != nil {
					return err
				}
				for _, e := range endings {
					for _, name := range []string{arrivedFile(e), arrivedClaim(e)} {
						if _, err := os.Lstat(filepath.Join(abs, name)); err == nil {
							return cli.InputError("--out already holds " + name + "; the sample never writes over a file")
						}
					}
				}
				keep = abs
			}
			var text strings.Builder
			text.WriteString("DEMO SAMPLE: the money is simulated; no real payment is made and nothing is sent to anyone.\n")
			now := time.Now().UTC() // one clock for both endings: "1 to 4: as above" states the first one's times
			for i, e := range endings {
				if err := playNeverArrived(c.Context(), e, keep, i > 0, now, &text); err != nil {
					return err
				}
			}
			text.WriteString("\nThis is one staged case, not all of it: there is no file for a bank here.\n")
			_, err := io.WriteString(c.OutOrStdout(), text.String())
			return err
		}}
	cmd.Flags().StringVar(&ending, "ending", "", "silence, refusal or refund; default all three")
	cmd.Flags().StringVar(&out, "out", "", "keep each ending's copy for the shop and statement file in this folder (default: nothing is kept)")
	return cmd
}

func arrivedFile(ending string) string  { return "lamp-" + ending + ".bundle.json" }
func arrivedClaim(ending string) string { return "lamp-" + ending + ".claim.json" }

// arrivedTime is a record's time as a person reads it.
func arrivedTime(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.UTC().Format("Jan 2, 2006, 15:04 UTC")
}

// arrivedOffer is the canary's lamp offer with a delivery row whose date has
// passed and whose window is still open.
func arrivedOffer(now time.Time) (string, string, string, error) {
	due := now.Add(-48 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	end := now.Add(12 * 24 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	row, err := json.Marshal(map[string]any{"id": arrivedRow, "kind": "delivery", "owed_by": "seller", "owed": map[string]any{"item": "desk lamp"},
		"due": map[string]string{"at": due}, "window_end": map[string]string{"at": end}})
	if err != nil {
		return "", "", "", err
	}
	offer := strings.Replace(canaryOffer, `"window_end": {"at": "2099-12-05T00:00:00Z"}}]`, `"window_end": {"at": "2099-12-05T00:00:00Z"}}, `+string(row)+`]`, 1)
	offer = strings.Replace(offer, `"currency": "USD"}`, `"currency": "USD", "price_minor": 6000}`, 1)
	return offer, due, end, nil
}

// playNeverArrived plays one ending in its own store. After the first ending
// played, steps 1 to 4 are the same and are not said again.
func playNeverArrived(ctx context.Context, ending, keep string, again bool, now time.Time, all *strings.Builder) error {
	return inSampleStore(ctx, func(s *sampleStore) error {
		var steps strings.Builder // steps 1 to 4
		text := &steps
		offer, due, end, err := arrivedOffer(now)
		if err != nil {
			return err
		}
		admission, err := canaryFreshAdmission()
		if err != nil {
			return err
		}
		in := map[string]string{}
		for name, body := range map[string]string{
			"offer.json": offer, "admission.json": admission,
			"intent.json":  `{"verbatim":"Sample: buy the desk lamp by card, at most 70 dollars (demo)","max_total_minor":7000}`,
			"opening.json": canaryOpening, "check.json": canaryCheck,
		} {
			if in[name], err = s.file(name, body); err != nil {
				return err
			}
		}
		path := func(name string) string { return filepath.Join(s.dir, name) }
		offered, err := s.step("offer", "--input", in["offer.json"], "--out", path("offer.sent.json"))
		if err != nil {
			return err
		}
		dealID, _ := offered["deal_id"].(string)
		digest, _ := offered["offer"].(string)
		for _, args := range [][]string{
			{"admit", "--deal", dealID, "--input", in["admission.json"]},
			{"note", "--deal", dealID, "--kind", "intent", "--input", in["intent.json"], "--opening", in["opening.json"]},
			{"agree", digest, "--out", path("agreement.json")},
		} {
			if _, err := s.step(args...); err != nil {
				return err
			}
		}
		fmt.Fprintf(text, "1 Agreed: $60 for a desk lamp from %s, a shop you have not bought from before. The shop keeps no signed records, so this is your side alone.\n", arrivedShop)

		checked, err := s.step("check", "--deal", dealID, "--input", in["check.json"])
		if err != nil {
			return err
		}
		checkID, _ := checked["check_id"].(string)
		if verdict, _ := checked["verdict"].(string); verdict == "pause" {
			card, _ := checked["card"].(string)
			cardPath, err := s.file("card", card)
			if err != nil {
				return err
			}
			if _, err := s.step("note", "--deal", dealID, "--kind", "approval", "--check", checkID, "--choice", "proceed", "--said", "yes", "--shown-card", cardPath); err != nil {
				return err
			}
			text.WriteString("2 Checked before paying: the check asked first. The yes recorded here is the sample's, not a person's.\n")
		} else {
			fmt.Fprintf(text, "2 Checked before paying: %s.\n", verdict)
		}
		ref := []string{"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://lamp.example"}
		if _, err := s.step(append([]string{"settle", "--deal", dealID, "--sent", "--check", checkID}, ref...)...); err != nil {
			return err
		}
		paid, err := s.step(append([]string{"settle", "--deal", dealID, "--check", checkID, "--status", "settled", "--rail", "simulated", "--out", path("paid.json")}, ref...)...)
		if err != nil {
			return err
		}
		text.WriteString("3 Paid, on the simulated rail: recorded as your payment. No money moved.\n")

		if _, err := s.step("statement", "--deal", dealID, "--statement", arrivedRow+"=not_met", "--reached-by", "email", "--out", path("claim.json")); err != nil {
			return err
		}
		fmt.Fprintf(text, "4 The lamp was due %s and did not arrive: your statement is recorded, with a file of it for you to email to the shop. It is not recorded as sent. There is no referee in this deal, so no dispute can be opened.\n", arrivedTime(due))

		fmt.Fprintf(all, "\n== Ending: %s\n", map[string]string{endingSilence: "the shop says nothing", endingRefusal: "the shop refuses", endingRefund: "the shop refunds"}[ending])
		if again {
			all.WriteString("1 to 4: as above\n")
		} else {
			all.WriteString(steps.String())
		}
		text = all
		if ending == endingRefund {
			leg, _ := paid["digest"].(string)
			if leg == "" {
				return cli.Hint(cli.ErrPartial, "the sample stopped: the payment gave no record to refund")
			}
			if _, err := s.step("settle", "--deal", dealID, "--received", fmt.Sprint(arrivedPrice), "--receive-fee", "0", "--status", "settled",
				"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref", arrivedRefundRf, "--payment-ref-origin", "https://lamp.example",
				"--reverses", leg, "--out", path("refund.json")); err != nil {
				return err
			}
			// When a refund can name the payment it answers (actionstate#3565), this line and the record change here.
			text.WriteString("5 The shop's refund: recorded as money you say you received back, pointing at your payment's record. The shop recorded nothing, and nothing shows the shop named that payment.\n")
		} else if ending == endingRefusal {
			refusal, err := s.file("refusal.json", `{"from":"counterparty","text":"We will not refund this order. (demo sample)"}`)
			if err != nil {
				return err
			}
			noted, err := s.step("note", "--deal", dealID, "--kind", "message", "--input", refusal)
			if err != nil {
				return err
			}
			arrivedNoted(refusal, noted)
			text.WriteString("5 The shop refuses. What it wrote is kept as your note of it: the shop signed nothing, and nothing shows the note is the shop's own words.\n")
		} else {
			fmt.Fprintf(text, "5 The shop says nothing. Silence is not recorded as a refusal. The dispute window of your agreement for this delivery ends %s.\n", arrivedTime(end))
		}

		if _, err := s.step("tick", "--now"); err != nil {
			return err
		}
		bundle := path(arrivedFile(ending))
		if _, err := s.step("report", "--deal", dealID, "--share", "counterparty", "--to", arrivedShop, "--bundle", bundle); err != nil {
			return err
		}
		// A card issuer's own copy and reader (actionstate#3687) and your own words in the copy (actionstate#3475) change here.
		held := "your payment record and your statement"
		if ending == endingRefund {
			held = "your payment record, your statement and your record of the refund"
		}
		fmt.Fprintf(text, "6 The file: a copy made for the shop. It holds the offer, your agreement, %s; not the words of your request or your yes. It is not a bank's or card issuer's copy.\n", held)
		if keep == "" {
			text.WriteString("  Nothing is kept: run with --out DIR to keep the files.\n")
			return nil
		}
		if err := os.MkdirAll(keep, 0o700); err != nil {
			return err
		}
		for from, name := range map[string]string{bundle: arrivedFile(ending), path("claim.json"): arrivedClaim(ending)} {
			if err := copyNew(from, filepath.Join(keep, name)); err != nil {
				return err
			}
		}
		fmt.Fprintf(text, "  Kept: the shop's copy %s\n  Kept: your statement to email %s\n",
			filepath.Join(keep, arrivedFile(ending)), filepath.Join(keep, arrivedClaim(ending)))
		return nil
	})
}

// copyNew copies from to a new file, never over one that is there.
func copyNew(from, to string) (err error) {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = f.Write(data)
	return err
}
