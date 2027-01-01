package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// What the notice says follows the approval that authorized the payment and
// the limit in force then: nothing about a limit unless one covers it.
func TestWhatAnApprovalNoticeSays(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	for name, c := range map[string]struct {
		approver, limitCur, cur string
		limit, bound            *int64
		amount                  int64
		want                    string
	}{
		"the person's yes, within":     {"user", "USD", "USD", n(500), n(500), 500, xdealv1.SaysApprovedWithinLimit},
		"the card's yes, within":       {"agent_card", "USD", "USD", n(500), n(400), 400, xdealv1.SaysApprovedWithinLimit},
		"allowed before, within":       {"standing_intent", "USD", "USD", n(500), n(400), 400, xdealv1.SaysAllowedWithinLimit},
		"no limit":                     {"user", "USD", "USD", nil, n(400), 400, xdealv1.SaysApprovedOrAllowed},
		"no total":                     {"user", "USD", "USD", n(500), nil, 400, xdealv1.SaysApprovedOrAllowed},
		"another currency":             {"user", "EUR", "USD", n(500), n(400), 400, xdealv1.SaysApprovedOrAllowed},
		"no currency on the limit":     {"user", "", "USD", n(500), n(400), 400, xdealv1.SaysApprovedOrAllowed},
		"may take more than the limit": {"standing_intent", "USD", "USD", n(500), n(954), 454, xdealv1.SaysApprovedOrAllowed},
		"pays more than the limit":     {"user", "USD", "USD", n(500), n(400), 501, xdealv1.SaysApprovedOrAllowed},
		"another approver":             {"evaluator", "USD", "USD", n(500), n(400), 400, xdealv1.SaysApprovedOrAllowed},
	} {
		assert.Equal(t, c.want, noticeSays(c.approver, c.limit, c.limitCur, c.bound, c.amount, c.cur), name)
	}
}

// checkedOffer is an offer whose payment row is marked recomputed, as the
// offer help's example is: only then does the seller's page read the payment.
func checkedOffer(key string) string {
	return strings.Replace(offerTo(key), `"owed": {"amount_minor": 6000, "currency": "USD"},`,
		`"owed": {"amount_minor": 4500, "currency": "USD"}, "recomputed": true,`, 1)
}

// `deal settle --sent --out` writes the notice for the seller once the payment
// is admitted; the seller keeps it and matches it to the payment, and each
// page says what was prepared or received (#4283).
func TestSettleSentWritesTheApprovalNotice(t *testing.T) {
	for name, c := range map[string]struct{ intent, says, buyerPage, sellerPage string }{
		// The person raised their limit for this order (#4675): their page says
		// it was above it; the statement and the seller's page are as before.
		"raised for this order": {`{"verbatim":"buy the lamp, at most 40 dollars","max_total_minor":4000}`, xdealv1.SaysAllowedWithinLimit,
			"Your agent prepared a statement for the seller. It says you had allowed your agent to buy, and that this payment of $45.00 is within your limit. It does not give the limit. This page can't tell whether it was sent.",
			"and that this payment is within their limit."},
		"within the limit": {v1BuyerIntent, xdealv1.SaysAllowedWithinLimit,
			"Your agent prepared a statement for the seller. It says you had allowed your agent to buy, and that this payment of $45.00 is within your limit. It does not give the limit. This page can't tell whether it was sent.",
			"and that this payment is within their limit."},
		"no limit": {`{"verbatim":"buy the lamp"}`, xdealv1.SaysApprovedOrAllowed,
			"Your agent prepared a statement for the seller about this payment of $45.00. This record does not show whether you approved the payment itself or had allowed it beforehand. This page can't tell whether it was sent.",
			"says the person approved this payment or had allowed it."},
	} {
		t.Run(name, func(t *testing.T) {
			usePluginVerify(t)
			h := agreedBoth(t, checkedOffer)
			h.buyer.act(t)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, c.intent), "--opening", writeJSON(t, v1Opening))
			page := func() string {
				path := filepath.Join(t.TempDir(), "page.html")
				dealRun(t, "report", "--deal", h.dealID, "--html", path)
				return withoutViewerRuntime(mustRead(t, path))
			}
			if name == "raised for this order" {
				asked := dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"up to 45","max_total_minor":4500}`))
				dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
			}
			check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
			require.Equal(t, "pass", check["verdict"], "%v", check)
			var digest string
			withSession(t, func(s *dealSession) {
				journal, err := s.v1DealJournal(t.Context(), h.dealID)
				require.NoError(t, err)
				digest = checkDigest(t, journal)
			})
			assert.Contains(t, page(), "This record shows no statement about your approval prepared for the seller.")

			notice := filepath.Join(t.TempDir(), "notice.json")
			out := settledWith(t, "settle", "--deal", h.dealID, "--check", digest, "--sent", "--payment-ref-type", "ln.payment_hash", "--out", notice)
			require.Equal(t, notice, out["statement"], "%v", out)
			read, err := xdealv1.VerifySent([]byte(mustRead(t, notice)), nil)
			require.NoError(t, err)
			body, ok := read.Record.Body.(*xdealv1.ApprovalNoticeBody)
			require.True(t, ok, "%T", read.Record.Body)
			assert.Equal(t, c.says, body.Says)
			assert.Equal(t, digest, body.Check.Digest)
			// The closed body: the payment's amount, never the limit.
			assert.Equal(t, int64(4500), body.AmountMinor)
			assert.Contains(t, out["reader_notice"], "does not know this statement", "%v", out)
			assert.Contains(t, page(), c.buyerPage)
			// Said on the person's own page only, and no copy for someone else
			// holds the earlier limit because of it (#4675).
			raisedLine := "Your limit was $40.00. You raised it to $45.00 for this order, and that is the limit the statement means."
			if name == "raised for this order" {
				assert.Contains(t, page(), raisedLine)
				for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAudit} {
					shared := filepath.Join(t.TempDir(), "shared.json")
					dealRun(t, "report", "--deal", h.dealID, "--share", audience, "--bundle", shared, "--to", "a referee")
					assert.NotContains(t, mustRead(t, shared), "Your limit was", audience)
				}
			} else {
				assert.NotContains(t, page(), "Your limit was")
			}
			// Asked again for the check, the store gives the same record,
			// written or not.
			withSession(t, func(s *dealSession) {
				store, err := s.dealStore(t.Context())
				require.NoError(t, err)
				again, made, err := store.SendApprovalNotice(t.Context(), h.dealID, digest)
				require.NoError(t, err)
				require.True(t, made)
				assert.Equal(t, strings.TrimSpace(string(mustRead(t, notice))), string(again.Pair))
				first, err := xdealv1.Digest(read.Record)
				require.NoError(t, err)
				assert.Equal(t, first, again.Digest)
				notices, err := store.ApprovalNotices(t.Context(), h.dealID)
				require.NoError(t, err)
				assert.Len(t, notices, 1)
			})

			leg := filepath.Join(t.TempDir(), "leg.json")
			dealRun(t, "settle", "--deal", h.dealID, "--check", digest, "--status", "settled", "--out", leg)
			// The payment record names the check the notice names.
			paid, err := xdealv1.VerifyBook(readPush(t, leg).Record)
			require.NoError(t, err)
			settled, ok := settleOf(paid.Record)
			require.True(t, ok)
			require.NotNil(t, settled.Check)
			assert.Equal(t, body.Check, *settled.Check)

			h.seller.act(t)
			got := dealRun(t, "receive", notice)
			assert.Equal(t, "kept, and counted", got["record"], "%v", got)
			dealRun(t, "receive", leg)
			sellers := page()
			assert.Contains(t, sellers, c.sellerPage)
			assert.Contains(t, sellers, "Payment of $45.00: the buyer's agent recorded this payment.")
			assert.NotContains(t, sellers, "Your agent prepared a statement")
		})
	}
}

// A notice that cannot be written never stops the payment, and the run says
// why it was not.
func TestSettleSentGoesOnWhenTheNoticeIsNotWritten(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	var digest string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		digest = checkDigest(t, journal)
	})
	// A pipe nobody writes to: opening it would hold the payment.
	taken := filepath.Join(t.TempDir(), "pipe")
	require.NoError(t, syscall.Mkfifo(taken, 0o600))
	out := settledWith(t, "settle", "--deal", h.dealID, "--check", digest, "--sent", "--payment-ref-type", "ln.payment_hash", "--out", taken)
	assert.NotEmpty(t, out["sent"], "%v", out)
	assert.Nil(t, out["statement"], "%v", out)
	assert.Contains(t, out["statement_error"], "the statement could not be written to "+taken+": ", "%v", out)
}

// A file that cannot be written loses nothing: the notice is kept with the
// send, and --sent --out on the check writes the same signed bytes again,
// without reading as a go to pay.
func TestTheApprovalNoticeIsKeptAndWrittenAgain(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	var digest string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		digest = checkDigest(t, journal)
	})
	send := func(out string) []string {
		return []string{"settle", "--deal", h.dealID, "--check", digest, "--sent", "--payment-ref-type", "ln.payment_hash", "--out", out}
	}
	// A directory that is a file: nothing can be written under it.
	blocked := filepath.Join(t.TempDir(), "a-file")
	require.NoError(t, os.WriteFile(blocked, nil, 0o600))
	first := settledWith(t, send(filepath.Join(blocked, "notice.json"))...)
	require.NotEmpty(t, first["sent"], "%v", first)
	require.NotEmpty(t, first["statement_error"], "%v", first)

	path := filepath.Join(t.TempDir(), "notice.json")
	again := settledWith(t, send(path)...)
	assert.Equal(t, path, again["statement"], "%v", again)
	assert.NotContains(t, again, "sent", "not the result of a send")
	assert.NotContains(t, again, "next", "no hand-off line")
	assert.Contains(t, again["note"], "do not make the payment")
	written := mustRead(t, path)
	assert.Equal(t, path, settledWith(t, send(path)...)["statement"], "the same command again")

	// After the leg is sealed too.
	dealRun(t, "settle", "--deal", h.dealID, "--check", digest, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	later := filepath.Join(t.TempDir(), "later.json")
	settledWith(t, send(later)...)
	assert.Equal(t, string(written), string(mustRead(t, later)), "never a second signature")
}

// A send whose check record was not sealed (exit 4) made no notice; the run
// that recovers it, or any later one with --out, writes it.
func TestTheApprovalNoticeAfterARecoveredSend(t *testing.T) {
	usePluginVerify(t)
	for name, c := range map[string]struct{ finish bool }{"the same command": {false}, "--finish-check-record": {true}} {
		t.Run(name, func(t *testing.T) {
			mark := filepath.Join(t.TempDir(), "runs")
			h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), `echo run >> "`+mark+`"; `+checkerPrints("allow", passFinding), nil)
			failPublish(t, "check-action-record/v0")
			path := filepath.Join(t.TempDir(), "notice.json")
			_, err := invoke(t, "", sentArgs(h, check, "--out", path)...)
			require.ErrorIs(t, err, cli.ErrPending)
			checkPublishHook = nil //nolint:antislop // the existing publish seam, cleared for the retry
			assert.NoFileExists(t, path)

			if c.finish {
				out, err := invoke(t, "", finishArgs(h, check)...)
				require.NoError(t, err, out)
				assert.Contains(t, decodeOut(t, out)["statement_note"], "--sent --out", out)
			}
			out, err := invoke(t, "", sentArgs(h, check, "--out", path)...)
			require.NoError(t, err, out)
			got := decodeOut(t, out[strings.Index(out, "{"):])
			assert.Equal(t, path, got["statement"], out)
			assert.NotContains(t, got, "sent")
			assert.FileExists(t, path)
		})
	}
}

// An offer whose price no payment check reads says so: the seller's page could
// not read the payment a statement is about.
func TestAnOfferSaysWhenTheSellerCannotReadThePayment(t *testing.T) {
	usePluginVerify(t)
	h := &handshakeV1{}
	h.seller = newV1Side(t)
	h.buyer = newV1Side(t)
	offer := func(input string) map[string]any {
		return dealRun(t, "offer", "--input", writeJSON(t, input), "--out", filepath.Join(t.TempDir(), "offer.json"))
	}
	assert.Contains(t, offer(offerTo(h.seller.party.signer))["statement_note"], `"recomputed": true`)
	assert.NotContains(t, offer(checkedOffer(h.seller.party.signer)), "statement_note")
}

// The owed amount is read by its member name, however it is written.
func TestAnUnreadPaymentIsFoundByItsMember(t *testing.T) {
	rows := func(owed string) xdealv1.TermsRows {
		return xdealv1.TermsRows{Rows: []xdealv1.Row{{ID: "paid", OwedBy: xdealv1.RoleBuyer, Owed: []byte(owed)}}}
	}
	assert.NotEmpty(t, unreadPayment(rows(`{"amount\u005fminor":6000,"currency":"USD"}`)))
	// A marked line is never told it is not marked, whatever else keeps it unread.
	marked := rows(`{"amount_minor":6000}`)
	marked.Rows[0].Recomputed = true
	two := rows(`{"amount_minor":6000,"currency":"USD"}`)
	two.Rows[0].Recomputed = true
	two.Rows = append(two.Rows, two.Rows[0])
	two.Rows[1].ID = "second"
	noCurrency := rows(`{"amount_minor":6000,"note":"x"}`)
	noCurrency.Rows[0].Recomputed = true
	assert.NotContains(t, unreadPayment(noCurrency), "holds more than")
	for _, r := range []xdealv1.TermsRows{marked, two, noCurrency} {
		assert.NotContains(t, unreadPayment(r), "doesn't mark")
		assert.Contains(t, unreadPayment(r), "can't match your payment to this offer.")
	}
	assert.Empty(t, unreadPayment(rows(`{"item":"amount_minor"}`)))
}

// loseStatementFile leaves the store as a run leaves it that died between
// sealing the statement and keeping the file to send.
func loseStatementFile(t *testing.T) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		res, err := s.db.ExecContext(t.Context(), `UPDATE deal_sent SET pair=NULL, state='sealing', written=0 WHERE kind=?`, xdealv1.TypeApprovalNotice)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	})
}

// A statement whose file was lost that way cannot be made again, and every
// later run on the check says so and what to do.
func TestALostStatementFileIsSaid(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	var digest string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		digest = checkDigest(t, journal)
	})
	send := []string{"settle", "--deal", h.dealID, "--check", digest, "--sent", "--payment-ref-type", "ln.payment_hash"}
	dealRun(t, send...)
	loseStatementFile(t)

	path := filepath.Join(t.TempDir(), "statement.json")
	got := dealRun(t, append(send, "--out", path)...)
	assert.Equal(t, "The statement for the seller is lost: a run stopped while making it, and it can't be made again for this payment. That changes nothing about your approval or your limits. Whether the payment went out is a separate question: check your payment account or ask the shop before you pay again.", got["statement_note"])
	assert.Contains(t, got["note"], "ask the person first", "%v", got)
	assert.NotContains(t, got, "sent")
	assert.NotContains(t, got, "statement")
	assert.NoFileExists(t, path)

	// Without --out the send is refused as it is, and the loss is said.
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, send...)...)
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "The statement for the seller is lost")
	assert.Contains(t, err.Error(), "ask the person first")
}

// The same after the recovery of a send's check record.
func TestALostStatementFileIsSaidOnRecovery(t *testing.T) {
	usePluginVerify(t)
	mark := filepath.Join(t.TempDir(), "runs")
	h, check, _ := contractChecked(t, checkerPrints("allow", passFinding), `echo run >> "`+mark+`"; `+checkerPrints("allow", passFinding), nil)
	failPublish(t, "check-action-record/v0")
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrPending)
	checkPublishHook = nil //nolint:antislop // the existing publish seam, cleared for the retry
	path := filepath.Join(t.TempDir(), "statement.json")
	out, err := invoke(t, "", sentArgs(h, check, "--out", path)...)
	require.NoError(t, err, out)
	loseStatementFile(t)
	for name, args := range map[string][]string{
		"--finish-check-record": finishArgs(h, check),
		"--sent --out":          sentArgs(h, check, "--out", filepath.Join(t.TempDir(), "again.json")),
	} {
		out, err := invoke(t, "", args...)
		require.NoError(t, err, out)
		got := decodeOut(t, out)
		assert.Contains(t, got["statement_note"], "The statement for the seller is lost", "%s: %s", name, out)
		assert.Regexp(t, "ask the person first|do not hand it over on your own", got["note"], "%s: %s", name, out)
	}
}

// settledWith is a settle whose answer may follow the older-reader notice on
// stderr, which the test's output holds too.
func settledWith(t *testing.T, args ...string) map[string]any {
	t.Helper()
	out := dealRunRaw(t, args...)
	i := strings.Index(out, "{")
	require.GreaterOrEqual(t, i, 0, out)
	return decodeOut(t, out[i:])
}

// A marked price row that holds more than an amount and a currency is not told
// that nothing marks the price.
func TestAnOfferSaysWhatKeepsItsPriceRowUnread(t *testing.T) {
	usePluginVerify(t)
	h := &handshakeV1{}
	h.seller = newV1Side(t)
	h.buyer = newV1Side(t)
	note := func(input string) string {
		out := dealRun(t, "offer", "--input", writeJSON(t, input), "--out", filepath.Join(t.TempDir(), "offer.json"))
		said, _ := out["statement_note"].(string)
		return said
	}
	unmarked := note(offerTo(h.seller.party.signer))
	assert.Contains(t, unmarked, "because the offer doesn't mark which line is the price.")
	assert.NotContains(t, unmarked, "amount_minor")
	extra := strings.Replace(checkedOffer(h.seller.party.signer), `"currency": "USD"}, "recomputed": true,`, `"currency": "USD", "note": "x"}, "recomputed": true,`, 1)
	assert.Equal(t, "The seller's page can't match your payment to this offer, because the price line holds more than an amount and a currency. If your agent sends the seller a statement about your approval, it will still show there, but the page will not read the payment.", note(extra))
}

// The buyer's page names an earlier limit only for a raise over the amount,
// confirmed before it was sent, and the limit in force at the payment; a
// statement kept by an earlier version is read the same way (#4675).
func TestTheLimitAPaymentWasRaisedOver(t *testing.T) {
	raise := func(from, to int64, proceed bool) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "approval", Approval: &dealApproval{Choice: "confirm_limits", Proceed: proceed, Limits: &dealLimits{
			Previous: dealLimitSet{MaxTotalMinor: &from}, New: dealLimitSet{MaxTotalMinor: &to},
		}}}}
	}
	lower := func(to int64) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "intent", Intent: &dealIntent{Verbatim: "less", MaxTotalMinor: &to}}}
	}
	amount := int64(24000)
	approval := sealedEvent{CapsuleID: "ap", Digest: "d"}
	paid := sealedEvent{Event: dealEvent{Act: &dealAct{AuthorizedBy: "ap", AmountMinor: &amount}}}
	for name, c := range map[string]struct {
		currency string
		limit    int64
		events   []sealedEvent
		from, to int64
	}{
		"raised for this order":    {"USD", 22000, []sealedEvent{approval, raise(22000, 24000, true), paid}, 22000, 24000},
		"raised twice":             {"USD", 22000, []sealedEvent{approval, raise(22000, 24000, true), raise(24000, 25000, true), paid}, 22000, 25000},
		"raised then lowered":      {"USD", 22000, []sealedEvent{approval, raise(22000, 30000, true), lower(25000), paid}, 0, 0},
		"send not in the record":   {"USD", 22000, []sealedEvent{approval, raise(22000, 24000, true)}, 0, 0},
		"lowered below it":         {"USD", 22000, []sealedEvent{approval, raise(22000, 24000, true), lower(20000), paid}, 0, 0},
		"raised after the payment": {"USD", 22000, []sealedEvent{approval, paid, raise(22000, 24000, true)}, 0, 0},
		"inside the usual limit":   {"USD", 30000, []sealedEvent{approval, raise(30000, 40000, true), paid}, 0, 0},
		"another currency":         {"EUR", 22000, []sealedEvent{approval, raise(22000, 24000, true), paid}, 0, 0},
		"the raise was declined":   {"USD", 22000, []sealedEvent{approval, raise(22000, 24000, false), paid}, 0, 0},
		"no raise":                 {"USD", 22000, []sealedEvent{approval, paid}, 0, 0},
	} {
		opened := sealedEvent{Event: dealEvent{Kind: "open", Open: &dealOpen{Intent: dealIntent{MaxTotalMinor: &c.limit}, Terms: dealTerms{Currency: c.currency}}}}
		n := xdealv1.ApprovalNoticeBody{AmountMinor: amount, Currency: "USD", Approval: xdealv1.RefTo("d")}
		from, to, ok, err := raisedFor(n, append([]sealedEvent{opened}, c.events...))
		require.NoError(t, err, name)
		assert.Equal(t, c.from != 0, ok, name)
		assert.Equal(t, [2]int64{c.from, c.to}, [2]int64{from, to}, name)
	}
}
