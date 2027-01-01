package deal

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/spf13/cobra"
)

func dealHistoryCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "history", Short: "Write one file holding the deals you pick, each with every record's payload withheld, checked by `deal verify --bundle`; seals the pick on your history log and never adds to a deal's records; a History for someone else is recorded on each picked deal's disclosure log", Long: "Write one file, a History, holding the deals you pick for someone who was in none of them. An x-deal-v0 deal is carried as its history copy, every record's payload withheld. An x-deal-v1 deal is carried as its deal book's withheld form at the book's latest checkpoint: each record's time and its header's digest, never a payload; its selection entry names the book and the header of your agreement, which a checker ties to the deal. A paid deal's copy, x-deal-v0 or x-deal-v1, also carries each payment's amount and payment reference: in a History for someone else (--audience history), a deal whose copy carries a payment is refused, and no file is written, unless you pass --with-payments. Tell the holder what the file would carry, and pass --with-payments only after they say yes. A deal whose payment reference names a shop (a merchant order: the shop's domain and order number) is refused. --audience keep is your own copy and carries the payments. --audience keep takes no x-deal-v1 deal: your own copy of one is `deal report --deal ID --bundle FILE`. Check a History with `capsulectl deal verify --bundle FILE`.", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		ids, _ := c.Flags().GetStringArray("deal")
		out, _ := c.Flags().GetString("out")
		html, _ := c.Flags().GetString("html")
		audience, _ := c.Flags().GetString("audience")
		recipient, _ := c.Flags().GetString("to")
		withPayments, _ := c.Flags().GetBool("with-payments")
		recipient = strings.TrimSpace(recipient)
		if len(ids) == 0 || out == "" {
			return cli.InputError("--deal (one per picked deal, ids as `deal list` prints them) and --out are required")
		}
		switch audience {
		case DealAudienceHistory, dealprofile.AudienceKeep:
		case dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator:
			return cli.InputError("--audience " + audience + " is a copy of one deal for someone in it (`deal report --share`); a History may be sent to anyone, so its copies are --audience history (the default), or keep for your own file")
		default:
			return cli.InputError("--audience must be history (the default: every record's payload withheld) or keep (your own copy, every private value in it: never one to send)")
		}
		switch {
		case audience == DealAudienceHistory && recipient == "":
			return cli.InputError("deal history needs --to: who the History is for, as sealed in its selection record")
		case audience == dealprofile.AudienceKeep && recipient != "":
			return cli.InputError("--to names who a History is for; --audience keep is your own copy, never one to send")
		}
		if html != "" && audience != DealAudienceHistory {
			return cli.InputError("--html draws the page of a History sent to someone: it goes with --audience history (the default), never with your own copy")
		}
		if html != "" {
			// Both files are new: refuse a collision before the selection is
			// sealed, so no failure of the second write leaves only the first.
			if filepath.Clean(html) == filepath.Clean(out) {
				return cli.InputError("--html and --out name the same file: the History and its page are two new files")
			}
			if _, statErr := os.Lstat(html); statErr == nil {
				return cli.InputError("--html " + html + " already exists: it names a new file")
			}
		}
		// Refused before anything is sealed: each History is recorded, and one
		// that is never written must not be (evidencebook#2781).
		if _, statErr := os.Lstat(out); statErr == nil {
			return cli.InputError(out + " already exists. Give --out the name of a file that doesn't exist yet.")
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if saleIDPattern.MatchString(id) {
				return cli.InputError("--deal " + id + " is a sale, not a deal: pick its buyers' threads, which `deal list` lists")
			}
			if !dealIDPattern.MatchString(id) {
				return cli.InputError("--deal must be a deal id as printed by `deal list`: deal- followed by 16 hex characters")
			}
			if seen[id] {
				return cli.InputError("--deal " + id + " is picked twice")
			}
			seen[id] = true
		}
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		s, err := openDealSession(c.Context(), p)
		if err != nil {
			return err
		}
		home := s
		defer func() { err = errors.Join(err, home.close()) }()
		if s, err = home.historyStore(c.Context(), ids); err != nil {
			return err
		}
		p = s.p
		b, summary, err := s.dealHistory(c.Context(), ids, audience, recipient, dealVerifyCommand(out), withPayments)
		if err != nil {
			return sayRulesRefusal(c, p, err)
		}
		for _, id := range ids {
			if line := s.sentMismatch(c.Context(), id); line != "" {
				if audience == DealAudienceHistory {
					line += copyIsSilent
				}
				fmt.Fprintln(c.ErrOrStderr(), line)
			}
		}
		encoded, err := json.Marshal(b)
		if err != nil {
			return err
		}
		var page string
		if html != "" {
			// Drawn before anything is written, so a page that cannot be
			// drawn leaves no half of the pair on disk.
			if page, err = historyPageHTML(withPageKeys(c.Context(), s.p.TrustedCOSEKeys), b, dealVerifyCommand(html)); err != nil {
				return err
			}
		}
		// A History for someone else is a share of each picked deal: each is
		// put on record before the file is written, as a report copy is
		// (actionstate#3188).
		if audience == DealAudienceHistory {
			if err = s.recordHistoryShare(c.Context(), p, ids, recipient, b, summary, encoded, []byte(page)); err != nil {
				return err
			}
		}
		if err = cli.AtomicFile(out, encoded, false); err != nil {
			return err
		}
		if html != "" {
			if err = cli.AtomicFile(html, []byte(page), false); err != nil {
				// The History was written by this call a moment ago: take it
				// back, so a retry with a corrected --html is not refused
				// for an --out that now exists.
				return errors.Join(err, os.Remove(out))
			}
		}
		result := map[string]any{"out": out, "audience": audience, "deals": summary}
		if html != "" {
			result["html"] = html
		}
		if recipient != "" {
			result["recipient"] = recipient
		}
		return cli.Output(c, speakFor(c, result, func(w cli.Wording) cli.Narration {
			if len(ids) == 1 {
				return cli.Narration{Voice: cli.VoiceReport, Say: w.Line("say.history.one", nil)}
			}
			return cli.Narration{Voice: cli.VoiceReport, Say: w.Line("say.history.other", cli.V{"count": fmt.Sprint(len(ids))})}
		}))
	}}
	cmd.Flags().StringArray("deal", nil, "A picked deal id from `deal list` (repeat for each deal); an x-deal-v0 or an x-deal-v1 deal of yours past your agreement")
	cmd.Flags().String("out", "", "New file for the History")
	cmd.Flags().String("html", "", "Also write the page of the History (drawn by capsule-viewer's History module) to this new file; its \"For checkers\" names the command that checks the page")
	cmd.Flags().String("audience", DealAudienceHistory, "Which copy of each deal: history (default: every record's payload withheld, for anyone) or keep (your own copy, never one to send)")
	cmd.Flags().String("to", "", "Who the History is for, as sealed in its selection record (required, except with --audience keep)")
	cmd.Flags().Bool("with-payments", false, "Write a History for someone else although a picked deal's copy carries a payment: the file then carries each payment's amount and payment reference. Tell the holder what the file would carry, and pass --with-payments only after they say yes.")
	return cmd
}

// recordHistoryShare puts one disclosure record on each picked deal's
// disclosure log: who the History is for, the digest of its file (and page)
// and the selection record that sealed the pick.
func (s *dealSession) recordHistoryShare(ctx context.Context, p cli.Profile, ids []string, recipient string, b map[string]interface{}, summary []map[string]any, file, page []byte) error {
	ext, _ := b["extensions"].(map[string]interface{})
	selected, _ := ext[HistorySelectionExtension].(map[string]interface{})
	picked := append([]string{}, ids...)
	sort.Strings(picked)
	if err := s.refuseAccounts(ctx, picked, file, page); err != nil {
		return err
	}
	if err := s.refuseAccountInName(ctx, picked, recipient); err != nil {
		return err
	}
	for _, id := range picked {
		nonce := make([]byte, 32)
		if _, err := rand.Read(nonce); err != nil {
			return err
		}
		sum := sha256.Sum256(file)
		paid := slices.ContainsFunc(summary, func(line map[string]any) bool { return line["deal_id"] == id && line["payments"] == true })
		record := map[string]interface{}{
			"kind": "history", "deal_id": id, "audience": DealAudienceHistory, "recipient": recipient,
			"receipt_sha256":   hex.EncodeToString(sum[:]),
			"selection_record": selected["selection_record"],
			"payments":         paid,
			"at":               cli.Clock().UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z"),
			"nonce":            hex.EncodeToString(nonce),
		}
		if len(page) > 0 {
			pageSum := sha256.Sum256(page)
			record["page_sha256"] = hex.EncodeToString(pageSum[:])
		}
		s.dp = p
		s.dp.LogID = dealLogID(id)
		if _, err := s.persistShare(ctx, id, record, DealAudienceHistory, recipient); err != nil {
			return err
		}
	}
	return nil
}

// dealHistory builds the History over the picked deals, in deal id order,
// and one summary line per deal: how many of its steps the copy shows and
// how many came after its latest checkpoint (not shown: no deal's log is
// written, so none is cut). That count is sealed in the deal's selection
// entry too, so a step left out (a refund, a dispute) is stated in the file,
// not only on the holder's screen. Every deal copy is built and checked before the
// selection is sealed; the selection record and its checkpoint are the only
// writes, and only to the History's own log.
func (s *dealSession) dealHistory(ctx context.Context, ids []string, audience, recipient, verify string, withPayments bool) (map[string]interface{}, []map[string]any, error) {
	listed, err := s.dealListings(ctx)
	if err != nil {
		return nil, nil, err
	}
	known := map[string]bool{}
	for _, l := range listed {
		known[l.DealID] = true
	}
	picked := append([]string{}, ids...)
	sort.Strings(picked)
	// The recipient is sealed in the selection record: read it first.
	if err := s.refuseAccounts(ctx, picked, []byte(recipient)); err != nil {
		return nil, nil, err
	}
	selection := make([]interface{}, 0, len(picked))
	deals := map[string]interface{}{}
	summary := make([]map[string]any, 0, len(picked))
	// Every pick is read before one is refused, so the holder hears how many.
	var paidDeals, shopDeals []string
	for _, id := range picked {
		// An x-deal-v1 deal is not in the v0 listings: the local version
		// table names it (docs/design/2568-v1-history.md section 4).
		v1, err := s.isV1Deal(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		if !known[id] && !v1 {
			return nil, nil, cli.InputError("unknown deal: " + id + " (pick from `deal list`)")
		}
		var (
			b            map[string]interface{}
			book         map[string]interface{}
			shown, after int
		)
		if v1 {
			b, book, shown, after, err = s.dealHistoryV1Member(ctx, id, audience)
		} else {
			b, shown, after, err = s.dealHistoryMember(ctx, id, audience, verify)
		}
		if errors.Is(err, errHistoryNamesShop) {
			shopDeals = append(shopDeals, id)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		// The bundle is decoded as the verifier decodes the file, so the
		// digest it recomputes, and the bytes checked here, are the file's.
		encoded, err := json.Marshal(b)
		if err != nil {
			return nil, nil, err
		}
		value, err := cli.DecodeBundleJSON(encoded)
		if err != nil {
			return nil, nil, err
		}
		if err = s.verifyProducedBundle(value, true); err != nil {
			return nil, nil, err
		}
		paid := false
		if audience == DealAudienceHistory {
			var shop bool
			paid, shop = historyPayments(value)
			switch {
			case shop:
				shopDeals = append(shopDeals, id)
			case paid && !withPayments:
				paidDeals = append(paidDeals, id)
			}
		}
		deals[id] = value
		entry := map[string]interface{}{"deal_id": id, "bundle_digest": JCSDigest(value), "steps_after_checkpoint": after}
		if v1 {
			// The entry names the deal's book and its first record's header,
			// which a reader ties to the member's first record Capsule
			// (section 3.3).
			entry["profile"], entry["book"] = historyProfileV1, book
		}
		selection = append(selection, entry)
		line := map[string]any{"deal_id": id, "steps_shown": shown, "steps_after_checkpoint": after}
		if paid {
			line["payments"] = true
		}
		summary = append(summary, line)
	}
	if err := s.refusedHistory(recipient, len(picked), paidDeals, shopDeals); err != nil {
		return nil, nil, err
	}
	b, recordID, err := s.historyBundle(ctx, audience, recipient, selection)
	if err != nil {
		return nil, nil, err
	}
	b["extensions"] = map[string]interface{}{HistorySelectionExtension: map[string]interface{}{
		"selection_record": recordID, "selection": selection, "deals": deals,
	}}
	return b, summary, nil
}

// errHistoryNamesShop is a copy whose payment reference is a merchant order;
// dealHistory says it (refusedHistory).
var errHistoryNamesShop = errors.New("the deal's payment reference names a shop")

// refusedHistory is the refusal of a History for someone else that would carry
// a payment the holder has not agreed to share, or a shop's name, with what the
// agent says about it (evidencebook#2714, Sherlock's words); nil when it
// carries neither. A shop's name is said first: no yes gets that deal in.
func (s *dealSession) refusedHistory(recipient string, picked int, paid, shop []string) error {
	w, _ := cli.ActiveWording(s.p)
	var msg, say string
	if n := len(shop); n > 0 {
		msg = "deal " + shop[0] + "'s payment reference names a shop"
		say = w.Line("say.history.shop.one", nil)
		if n > 1 {
			msg = "the payment references of deals " + strings.Join(shop, ", ") + " each name a shop"
			say = w.Line("say.history.shop.other", cli.V{"count": fmt.Sprint(n)})
		}
		if n < picked {
			say += " " + w.Line("say.history.shop.rest", nil)
		}
		msg += " (a merchant order: the shop's domain and order number): a History for someone else does not carry it; no file is written"
		if len(paid) == 0 {
			return &rulesRefusal{error: cli.InputError(msg), reason: say, requirement: historyRequirement}
		}
		// The payments of the other deals are asked about in the same answer,
		// so the person is asked once.
		msg += ". Leave out " + strings.Join(shop, ", ") + ". Of the others, "
		say += " "
	}
	n := len(paid)
	if n == 0 {
		return nil
	}
	who := cli.V{"who": checkerLine(recipient, 80), "count": fmt.Sprint(n)}
	names, key := "deal "+paid[0]+" records a payment", "say.history.paid.one"
	switch {
	case n > 1:
		names, key = "deals "+strings.Join(paid, ", ")+" each record a payment", "say.history.paid.other"
	case picked == 1:
		key = "say.history.paid.only"
	}
	msg += names
	say += w.Line(key, who)
	no := "say.history.paid.no"
	if n+len(shop) == picked {
		no = "say.history.paid.no_other" // no other deal is left for a file
	}
	return &rulesRefusal{
		error:  cli.InputError(msg + ": a History carries each payment's amount and payment reference; no file is written. Tell the holder what the file would carry, and pass --with-payments only after they say yes."),
		reason: say, requirement: historyRequirement,
		// The answer is the person's own words and no command seals it: a yes
		// runs this command again with --with-payments, without the deals that
		// name a shop; a no says HoldSay.
		ask: &cli.Ask{Tag: w.Line("card.tag.ask", nil), Question: say, Options: []cli.AskOption{}, Reply: "words", HoldSay: w.Line(no, nil)},
	}
}

// historyPayments reads a deal's History copy as the recipient will: paid
// is whether a record Capsule carries a settlement leg with an amount or a
// payment reference (they travel with the signed Capsule, evidencebook#2569;
// a delivered leg carries neither), shop
// whether a leg's payment reference is a merchant order, which names the
// shop's domain and order number. A History for someone else carries a
// payment only when the holder asked (--with-payments), and never a shop's
// name (Steven's answer on #2569).
func historyPayments(copy map[string]interface{}) (paid, shop bool) {
	records, _ := copy["records"].([]interface{})
	for _, raw := range records {
		capsule, _ := raw.(map[string]interface{})
		leg, ok := capsule["settlement"].(map[string]interface{})
		if !ok {
			continue
		}
		_, amount := leg["amount"]
		_, reference := leg["payment_ref"]
		if !amount && !reference {
			continue
		}
		paid = true
		if ref, _ := leg["payment_ref"].(map[string]interface{}); ref["type"] == xdealv1.MerchantOrderType {
			shop = true
		}
	}
	return paid, shop
}

// historyProfileV1 is the selection entry's profile member for an x-deal-v1
// deal; a v0 entry has none.
const historyProfileV1 = "x-deal-v1"

// dealHistoryV1Member is an x-deal-v1 deal's History copy: the deal book's
// withheld form at its latest checkpoint (v1WithheldBundle, the copy a
// countersigner sees), passed through the share gate for the audit audience
// over the deal's whole local step list, records after the checkpoint
// included. book is the selection entry's book member: the book's log id
// and the header of its first record, the holder's agreement. shown counts
// the records the copy holds, after the records past its checkpoint, which a
// cadence tick covers later and which the copy does not show.
//
// A paid deal's copy carries its settle records' legs, amount and payment
// reference; dealHistory refuses it unless the holder passed --with-payments
// (docs/design/2568-v1-history.md section 9, evidencebook#2569). An x-deal-v1 deal has no keep History: its own copy is
// `deal report`.
func (s *dealSession) dealHistoryV1Member(ctx context.Context, dealID, audience string) (_, book map[string]interface{}, shown, after int, err error) {
	if audience != DealAudienceHistory {
		return nil, nil, 0, 0, cli.InputError("deal " + dealID + " is an x-deal-v1 deal: your own copy of it is `deal report --deal " + dealID + " --bundle FILE`, not a keep History")
	}
	if _, err = s.requireMigrated(ctx); err != nil {
		return nil, nil, 0, 0, err
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	if d == nil {
		return nil, nil, 0, 0, cli.InputError("unknown deal: " + dealID + " (pick from `deal list`)")
	}
	if d.OwnAgreementID == "" {
		return nil, nil, 0, 0, cli.InputError("deal " + dealID + " has no deal book of yours yet: it opens at your agreement (`deal agree`)")
	}
	shelfBook, err := s.shelf.Open(ctx, d.OwnLogID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	records, err := shelfBook.Query(ctx, evidencebook.Filter{FromSeq: 1})
	if err != nil {
		return nil, nil, 0, 0, err
	}
	cps, err := shelfBook.Checkpoints(ctx)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	var latest *evidencebook.Checkpoint
	for i := range cps {
		if cps[i].LogID == d.OwnLogID && (latest == nil || cps[i].Entries > latest.Entries) {
			latest = &cps[i]
		}
	}
	// Sealing the agreement checkpoints the book, so this guards a book
	// written outside this plugin.
	if latest == nil || len(records) == 0 || records[0].Seq != 1 {
		return nil, nil, 0, 0, cli.InputError("deal " + dealID + " has no checkpoint yet, so no copy can prove its records; the next cadence tick covers it (`deal tick`)")
	}
	raw, err := s.v1WithheldBundle(ctx, s.p, d.OwnLogID, dealprofile.Checkpoint{LogID: d.OwnLogID, Root: latest.Root})
	if err != nil {
		return nil, nil, 0, 0, err
	}
	events, err := s.v1StoredEvents(ctx, dealID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	b, err := cli.DecodeBundleJSON(raw)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	// Ahead of the gate, which refuses such a copy too where the deal's notes
	// repeat the order number, without a reason the holder can use
	// (evidencebook#2717).
	if _, shop := historyPayments(b); shop {
		return nil, nil, 0, 0, errHistoryNamesShop
	}
	// The deal id and the book's log id are random hex every copy carries.
	if err = v1GateScrubbed(raw, events, dealprofile.AudienceAudit, dealID, d.OwnLogID); err != nil {
		return nil, nil, 0, 0, err
	}
	encoded, err := json.Marshal(records[0].Header)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	// Numbers stay as written (UseNumber): the header's digest is what the
	// first record commits.
	var header map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.UseNumber()
	if err = dec.Decode(&header); err != nil {
		return nil, nil, 0, 0, err
	}
	book = map[string]interface{}{"log_id": d.OwnLogID, "agreement_header": header}
	return b, book, int(latest.Entries), len(records) - int(latest.Entries), nil
}

// historyBundle opens the History's own log, named by a fresh 256-bit nonce
// the selection record also holds, seals the record (with recipient, when
// given) as its only entry, cuts its checkpoint and assembles its Evidence
// Bundle around the record, disclosed.
func (s *dealSession) historyBundle(ctx context.Context, audience, recipient string, selection []interface{}) (_ map[string]interface{}, _ string, err error) {
	if !s.hasCheckpointKey() {
		return nil, "", cli.InputError("a History needs the profile's checkpoint key (see `deal init`)")
	}
	nonce := make([]byte, 32)
	if _, err = rand.Read(nonce); err != nil {
		return nil, "", err
	}
	record := map[string]interface{}{
		"type": "history_selection", "profile": HistorySelectionExtension, "audience": audience,
		"nonce": hex.EncodeToString(nonce), "selection": selection,
	}
	if recipient != "" {
		record["recipient"] = recipient
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, "", err
	}
	generic, err := cli.DecodeBundleJSON(raw)
	if err != nil {
		return nil, "", err
	}
	payload, err := canonical.JCS(generic)
	if err != nil {
		return nil, "", err
	}
	request := cli.Request{
		Version: "capsule-seal-request/v1",
		Capsule: emit.Input{
			ActionID: HistoryActionID, ActionType: emit.ActionTypeFYI, Operator: s.operator(), Developer: "capsulectl-deal",
			Timestamp: cli.Clock().UTC().Truncate(time.Second),
		},
		Payload: payload,
	}
	s.dp = s.p
	s.dp.LogID = HistoryLogPrefix + hex.EncodeToString(nonce)
	if s.t, err = openOwnedTarget(ctx, s.dp, cli.UseInitialization, s); err != nil {
		return nil, "", err
	}
	defer func() {
		err = errors.Join(err, s.t.Close())
		s.t = nil
	}()
	pub, err := s.publishRecord(ctx, s.t, request)
	if err != nil {
		return nil, "", err
	}
	if _, err = cutCheckpoint(ctx, localOnly(s.dp), s.t.Log); err != nil {
		return nil, "", err
	}
	b, err := cli.AssembleBundle(ctx, s.t.Artifacts, s.t.Log, s.dp.LogID, cli.BundleOptions{CandidateKeys: s.coseKeys,
		Root: pub.CapsuleID, Payloads: "selected", WithDisclosure: true,
	})
	if err != nil {
		return nil, "", err
	}
	return b, pub.CapsuleID, nil
}

// dealHistoryMember is one picked deal's copy for audience, read from its log
// as it stands: through its latest checkpoint, with nothing sealed and no
// checkpoint cut. A step indexed but not yet on the log (an interrupted
// write) is refused rather than recovered, since recovery writes.
//
// A history copy withholds the payload of every record on the deal's log
// through the checkpoint (each step and each sealed report) through the
// bundle builder's withholding, the one shared copies use, carries a deal section with no report
// text ({"audience": "history", "deal_id": ...}), and passes the share gate
// for both shared audiences on its bytes.
//
// A keep copy is the user's own: it must name the deal's newest report
// sealed for keep within the checkpoint when it has any (a bundle holding a
// sealed report must), and only when that report covers every step shown,
// else the deal is refused, since its text would describe the deal before
// those steps.
func (s *dealSession) dealHistoryMember(ctx context.Context, dealID, audience, verify string) (_ map[string]interface{}, shown, after int, err error) {
	if err = s.db.QueryRowContext(ctx, `SELECT deal_key FROM deal_keys WHERE deal_id=?`, dealID).Scan(&s.dkey); err != nil {
		return nil, 0, 0, err
	}
	s.dp = s.p
	s.dp.LogID = dealLogID(dealID)
	// Whether the deal's reports are off its log is read from the store, as
	// a deal command reads it (reportsOffLog).
	savedOnBook := s.onBook
	defer func() { s.onBook = savedOnBook }()
	s.onBook = false
	if x, ok := s.index.(shelfDealIndex); ok {
		legacy, err := x.isLegacy(ctx, dealID)
		if err != nil {
			return nil, 0, 0, err
		}
		s.onBook = !legacy
	}
	if s.t, err = cli.OpenTarget(ctx, s.dp, cli.UseRead); err != nil {
		return nil, 0, 0, err
	}
	defer func() {
		err = errors.Join(err, s.t.Close())
		s.t = nil
	}()
	indexed, err := s.index.stepCount(ctx, dealID)
	if err != nil {
		return nil, 0, 0, err
	}
	entries, err := s.stepEntries(ctx, dealID)
	if err != nil {
		return nil, 0, 0, err
	}
	if indexed != len(entries) {
		return nil, 0, 0, cli.InputError("deal " + dealID + " has a step not yet on its log (an interrupted write, which the deal's next write such as `deal note` recovers): pick it again after that")
	}
	events, err := s.load(ctx, dealID)
	if err != nil {
		return nil, 0, 0, err
	}
	state, err := s.t.Log.LoadCLL(ctx)
	if err != nil {
		return nil, 0, 0, err
	}
	if state.Checkpoint == nil {
		return nil, 0, 0, cli.InputError("deal " + dealID + " has no checkpoint yet, so no copy can prove its steps")
	}
	covered := events
	for len(covered) > 0 && covered[len(covered)-1].Sequence > state.Checkpoint.IndexedSeq {
		covered = covered[:len(covered)-1]
	}
	// A deal whose reports are off its log has a checkpoint at every step;
	// a step without one is a write a crash interrupted, which the deal's
	// next command finishes (coverSteps). History writes nothing, so it
	// refuses rather than show the deal before that step.
	if offLog, err := s.reportsOffLog(ctx, dealID); err != nil {
		return nil, 0, 0, err
	} else if offLog && len(covered) < len(events) {
		return nil, 0, 0, cli.InputError("deal " + dealID + " has a step its checkpoint does not cover yet (an interrupted write, or a step an earlier capsulectl made), which the deal's next command, such as `deal tick`, covers: pick it again after that")
	}
	if len(covered) == 0 {
		return nil, 0, 0, cli.InputError("deal " + dealID + " has no step under its latest checkpoint")
	}
	if audience == DealAudienceHistory {
		// u597 (evidencebook-deal#218): no shared copy of a deal that holds the
		// holder's own outcome note, however its payloads are withheld.
		if holdsOutcomeNote(events) {
			return nil, 0, 0, cli.InputError("deal " + dealID + " holds your outcome note, which is never in a shared copy (u597), so it cannot be picked for a shared history while the note exists; your own copy is not affected")
		}
		all, err := s.logEntries(ctx)
		if err != nil {
			return nil, 0, 0, err
		}
		withhold := map[string]bool{}
		for _, e := range all {
			if e.Seq <= state.Checkpoint.IndexedSeq {
				withhold[hex.EncodeToString(e.Value)] = true
			}
		}
		b, _, err := s.dealAssembleAtCheckpoint(ctx, covered, withhold)
		if err != nil {
			return nil, 0, 0, err
		}
		extensions := map[string]interface{}{dealprofile.Profile: map[string]interface{}{"audience": DealAudienceHistory, "deal_id": dealID}}
		if dealRole(covered) == dealRoleSeller {
			extensions[dealSellerExtension] = map[string]interface{}{}
		}
		b["extensions"] = extensions
		encoded, err := json.Marshal(b)
		if err != nil {
			return nil, 0, 0, err
		}
		for _, gate := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
			if err = dealShareGate(encoded, covered, gate); err != nil {
				return nil, 0, 0, err
			}
		}
		return b, len(covered), len(events) - len(covered), nil
	}
	withhold, err := s.reportIDs(ctx, dealID)
	if err != nil {
		return nil, 0, 0, err
	}
	sealedReports, err := s.index.reportsThrough(ctx, dealID, state.Checkpoint.IndexedSeq)
	if err != nil {
		return nil, 0, 0, err
	}
	var pointer string
	if sealedReports > 0 {
		var reportSeq uint64
		if pointer, reportSeq, _, err = s.index.latestReport(ctx, dealID, dealprofile.AudienceKeep, state.Checkpoint.IndexedSeq); err != nil {
			return nil, 0, 0, err
		}
		if pointer == "" || reportSeq < covered[len(covered)-1].Sequence {
			return nil, 0, 0, cli.InputError("deal " + dealID + " has a sealed report but none of your own that covers its later steps, so your copy would show the deal as it stood then or as another reader sees it; seal a current one with `deal report --deal " + dealID + " --bundle FILE`, then pick it again")
		}
		delete(withhold, pointer)
	}
	b, _, err := s.dealAssembleAtCheckpoint(ctx, covered, withhold)
	if err != nil {
		return nil, 0, 0, err
	}
	if pointer != "" && sealedReportCarriesWitnessCoverage(b, pointer) {
		return nil, 0, 0, heldReportCoverageError(dealID)
	}
	ext := map[string]interface{}{dealprofile.ReportPointer: pointer}
	var standalone map[string]interface{}
	if pointer == "" {
		// A deal whose reports are off its log (capsule-cli#294) gets a
		// fresh keep report bound to the checkpoint this copy is at, and
		// computed at its time.
		offLog, err := s.reportsOffLog(ctx, dealID)
		if err != nil {
			return nil, 0, 0, err
		}
		if offLog {
			if s.reportAt, err = bundleCheckpointTime(b); err != nil {
				return nil, 0, 0, err
			}
			defer func() { s.reportAt = time.Time{} }()
		}
		report, err := s.dealReportFor(ctx, covered)
		if err != nil {
			return nil, 0, 0, err
		}
		if ext, err = s.dealReportExtension(covered, report, dealprofile.AudienceKeep, verify, dealPrivate{}, withhold); err != nil {
			return nil, 0, 0, err
		}
		if offLog {
			var id string
			if id, standalone, err = s.dealStandaloneReport(dealID, dealprofile.AudienceKeep, "", ext, b); err != nil {
				return nil, 0, 0, err
			}
			ext = map[string]interface{}{dealprofile.ReportPointer: id}
		}
	}
	extensions := map[string]interface{}{dealprofile.Profile: ext}
	if standalone != nil {
		extensions[dealprofile.ReportExtension] = standalone
	}
	defer func() {
		if err == nil && standalone != nil {
			err = checkProducedReport(b)
		}
	}()
	if dealRole(covered) == dealRoleSeller {
		extensions[dealSellerExtension] = map[string]interface{}{}
	}
	b["extensions"] = extensions
	return b, len(covered), len(events) - len(covered), nil
}
