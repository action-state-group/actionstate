package deal

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
	"github.com/action-state-group/actionstate/deal/go/standardhistory"
	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The History card standard_history/3 (agent-action-capsule
// spec/standard-history-v0.md §11, cited as SH) over x-deal-v1 deal books
// (evidencebook-deal#213; evidencebook docs/design/461-deal-profile.md §10,
// cited as DP). A /3 card is counted from each book's latest fact on the
// shelf log as of a stamp, not from the deals' records, so the host reads the
// whole-shelf handover (Cadence.Handover, the replay VerifyHandover checks),
// takes each deal's status value from its latest fact's opening, resolves the
// times in it, computes each row's status with the library's rule
// (rowstatus.Compute) as of the anchor's time, reads its disputes as of that
// same time (SH §11.1 "One card, one time", rowsAndDisputes3), and gives the
// entries to AAC's standardhistory.DeriveAs. /1 and /2 are served as before for v0 deals.

// errNotMigratedForCard is an x-deal-v1 card asked of a store still in the old
// layout, which has no shelf log of book facts to count.
// errAnchorNotNewest is an x-deal-v1 card asked as of a checkpoint other
// than the newest one, or one a newer tick superseded while it was built.
var errAnchorNotNewest = errors.New("a standard_history/5 to /8 card is as of the newest checkpoint only")

var errNotMigratedForCard = errors.New("a standard_history/5 to /8 card needs a deal store in the new layout")

// standardHistory3 derives the /3 card as of tick n, or the newest finished
// tick when n is 0. The tick must be a stamp's: Handover refuses another.
func (s *dealSession) standardHistory3(ctx context.Context, tick uint64) (standardHistoryCard, error) {
	return s.standardHistoryV1(ctx, tick, standardhistory.Derivation3)
}

// standardHistoryV1 derives the card of x-deal-v1 deals under derivation:
// /3, /4 (SH §12), which is /3 except that it leaves no deal out for want
// of a witness time and discloses such a deal with no_witness_time
// (evidencebook-deal#230; Steven u616), or /5 (SH §14), which is /4 and also
// counts shop_preauth deals and tallies them (Steven u627).
func (s *dealSession) standardHistoryV1(ctx context.Context, tick uint64, derivation string) (standardHistoryCard, error) {
	settings, ok, err := readSHSettings(s.p)
	if err != nil {
		return standardHistoryCard{}, err
	}
	if !ok {
		return standardHistoryCard{}, errNoHolderKind()
	}
	policy, err := readSHPolicy(s.p)
	if err != nil {
		return standardHistoryCard{}, err
	}
	cadence, err := s.requireMigrated(ctx)
	if err != nil {
		if errors.Is(err, errNotMigratedSentinel) {
			return standardHistoryCard{}, shRefusal("a standard_history/5 to /8 card needs a deal store in the new layout: see `deal set-version --help`", errors.Join(errNotMigratedForCard, err))
		}
		return standardHistoryCard{}, err
	}
	anchor, err := cadence.StandardHistoryAnchor(ctx, tick)
	if errors.Is(err, evidencebook.ErrNotFound) {
		return standardHistoryCard{}, shNoTick(fmt.Errorf("%w (run `deal tick` first)", errNoTick))
	}
	if err != nil {
		return standardHistoryCard{}, err
	}
	if settings.changedAfter(cutOf(s.p, anchor.Tick.N, anchor.Tick.At)) {
		return standardHistoryCard{}, fmt.Errorf("%w: %w", cli.Hint(errCardNotYet{}, staleAnchorMessage(ctx, cadence)), errStaleAnchor)
	}
	// Stamp times are read from every checkpoint at or after a stamp, so they
	// agree with the handover (which holds none after its anchor) only for the
	// newest tick: an older anchor could resolve a time from a later receipt.
	if newest, err := cadence.StandardHistoryAnchor(ctx, 0); err != nil {
		return standardHistoryCard{}, err
	} else if newest.Tick.N != anchor.Tick.N {
		return standardHistoryCard{}, fmt.Errorf("%w: %w", cli.InputError("a standard_history/5 to /8 card is as of the newest checkpoint only"), errAnchorNotNewest)
	}
	// A /5 or /6 card the holder has answered with is the card of its anchor:
	// the export and every reply carry the one kept, with the deal entries
	// formed from the handover it was counted from (evidencebook#1600).
	if keptCard(derivation) {
		if kept, ok, err := s.storedV1Card(ctx, anchor.Tick, derivation); err != nil {
			return standardHistoryCard{}, err
		} else if ok {
			kept.NotStated, kept.MaybeStale, err = s.dealsNotStated(ctx, kept.Handover, kept.Deals, anchor.Tick.N)
			if err != nil {
				return kept, err
			}
			var stored bool
			kept.LaterRecords, stored, err = s.keptLaterRecords(ctx, anchor.Tick, derivation)
			if err != nil || stored {
				return kept, err
			}
			replay, err := s.replayHandover(ctx, kept.Handover)
			if err != nil {
				return kept, err
			}
			kept.LaterRecords, err = s.dealsWithLaterRecords(ctx, replay.Latest, kept.Deals, kept.AsOf.AnchorTime, derivation)
			return kept, err
		}
	}
	handover, err := cadence.Handover(ctx, anchor.Tick.N)
	if err != nil {
		return standardHistoryCard{}, err
	}
	replay, err := s.replayHandover(ctx, handover)
	if err != nil {
		return standardHistoryCard{}, err
	}
	coverage, err := s.coverageStartTime(ctx, cadence, anchor.Tick.N, replay.CoverageStart)
	if err != nil {
		return standardHistoryCard{}, err
	}
	asOf := standardhistory.AsOf{Anchor: anchor.Anchor, AnchorTime: anchor.AnchorTime, FirstCheckpointTime: anchor.FirstCheckpointTime}
	asOf.CoverageStartTime = coverage

	deals, err := s.dealEntries3(ctx, replay.Latest, asOf.AnchorTime, derivation)
	if err != nil {
		return standardHistoryCard{}, err
	}
	slices.SortFunc(deals, func(a, b standardhistory.Deal) int { return strings.Compare(a.Deal, b.Deal) })
	controller := map[string]string{"person": "person_declared", "node": "node_declared"}[settings.HolderKind]
	card, err := standardhistory.DeriveAs(derivation, settings.HolderKind, controller, asOf, policy, deals)
	if err != nil {
		return standardHistoryCard{}, fmt.Errorf("%w: standard history: %v", evidencebook.ErrInvalid, err)
	}
	card, err = canonicalCard(card)
	if err != nil {
		return standardHistoryCard{}, err
	}
	properties, err := standardhistory.CheckAs(derivation, card, &policy, &asOf, deals)
	if err != nil {
		return standardHistoryCard{}, fmt.Errorf("%w: standard history: %v", evidencebook.ErrInvalid, err)
	}
	for _, property := range standardhistory.Properties {
		// counts_recompute needs the handover a verifier is given (SH §11.7);
		// the host checks the other five against the very inputs it derived from.
		if property != "counts_recompute" && properties[property] != standardhistory.Pass {
			return standardHistoryCard{}, fmt.Errorf("%w: standard history: the card fails %s against its own inputs", evidencebook.ErrInvalid, property)
		}
	}
	notStated, maybeStale, err := s.dealsNotStated(ctx, handover, deals, anchor.Tick.N)
	if err != nil {
		return standardHistoryCard{}, err
	}
	later, err := s.dealsWithLaterRecords(ctx, replay.Latest, deals, asOf.AnchorTime, derivation)
	if err != nil {
		return standardHistoryCard{}, err
	}
	return standardHistoryCard{Card: card, Policy: policy, AsOf: asOf, Deals: deals, Tick: anchor.Tick, Derivation: derivation, Handover: handover, NotStated: notStated, MaybeStale: maybeStale, LaterRecords: later}, nil
}

// cardTimes is the record times of a deal's status value that a card under
// derivation reads, as dealEntry3 resolves them.
func cardTimes(v xdealv1.StatusValue, derivation string) []xdealv1.StatusTime {
	times := statusTimes(v)
	switch derivation {
	case standardhistory.Derivation8:
		return append(append(append(times, returnTimes(v)...), challengeTimes(v)...), answerTimes(v)...)
	case standardhistory.Derivation7:
		return append(append(times, returnTimes(v)...), challengeTimes(v)...)
	case standardhistory.Derivation6:
		return append(times, returnTimes(v)...)
	}
	return times
}

// leftOutByTime says whether a record the card reads is after its time at.
func leftOutByTime(v xdealv1.StatusValue, derivation, at string, stamps map[uint64]string) bool {
	return slices.ContainsFunc(cardTimes(v, derivation), func(t xdealv1.StatusTime) bool {
		return !heldAt(resolvedTime(t, stamps), at)
	})
}

// stampTime is the shelf's time of stamp n from a witness of keys. A test
// sets a time of its own.
var stampTime = func(ctx context.Context, s *dealSession, n uint64, keys []string) (time.Time, bool, error) {
	return s.shelf.StampTimeByKey(ctx, n, keys)
}

// replayHandover is a card's handover, verified under the profile's own
// checkpoint key and pinned witnesses.
func (s *dealSession) replayHandover(ctx context.Context, handover evidencebook.Handover) (evidencebook.HandoverResult, error) {
	_, p, err := s.cadenceOf(ctx)
	if err != nil {
		return evidencebook.HandoverResult{}, err
	}
	witnesses, err := pinnedWitnessDirectory(p)
	if err != nil {
		return evidencebook.HandoverResult{}, err
	}
	checkpointKey, err := cli.PrivateKey(p.Checkpoint.Signing)
	if err != nil {
		return evidencebook.HandoverResult{}, err
	}
	// The shelf log is the holder's: its checkpoints are signed by the
	// profile's own checkpoint key, whose key id is its lowercase hex.
	pinned := hex.EncodeToString(checkpointKey.Public().(ed25519.PublicKey))
	replay, err := evidencebook.VerifyHandover(handover, pinned, witnesses)
	if err != nil {
		return evidencebook.HandoverResult{}, err
	}
	return replay, nil
}

// dealsWithLaterRecords is the counted deals (ids, in order) with a record the
// card's time left out: covered by its checkpoint, its time after at, which is
// stated to the minute (SH §5.1). Never in the card (actionstate#3555).
func (s *dealSession) dealsWithLaterRecords(ctx context.Context, latest []evidencebook.HandoverLatest, deals []standardhistory.Deal, at, derivation string) ([]string, error) {
	later := map[string]bool{}
	for _, l := range latest {
		if l.Fact.Kind != evidencebook.FactKindBook || l.Fact.Profile != xdealv1.Profile {
			continue
		}
		var v xdealv1.StatusValue
		if err := cli.DecodeJSON(l.StatusOpening.Value, &v); err != nil {
			return nil, fmt.Errorf("%w: the status opening of book %s: %v", evidencebook.ErrCorrupt, l.Fact.BookID, err)
		}
		keys := make([]string, 0, len(v.Witnesses))
		for _, w := range v.Witnesses {
			keys = append(keys, w.KeyID)
		}
		stamps, asked := map[uint64]string{}, map[uint64]bool{}
		for _, t := range cardTimes(v, derivation) {
			if asked[t.Stamp] || t.Stamp == 0 || t.Known != "" {
				continue
			}
			asked[t.Stamp] = true
			when, ok, err := stampTime(ctx, s, t.Stamp, keys)
			if err != nil {
				return nil, err
			}
			if ok {
				stamps[t.Stamp] = when.UTC().Format(time.RFC3339)
			}
		}
		later[l.Fact.LogID] = leftOutByTime(v, derivation, at, stamps)
	}
	counted := map[string]bool{}
	for _, d := range deals {
		counted[d.Deal] = d.LeftOut == nil
	}
	ids, err := s.v1DealIDs(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range ids {
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			return nil, err
		}
		if d != nil && counted[d.OwnAgreementID] && later[d.OwnLogID] {
			out = append(out, id)
		}
	}
	return out, nil
}

// dealsNotStated sorts the holder's x-deal-v1 deals whose two agreements it holds (the ones that can have started) by what
// the tick the card is as of states of them (evidencebook#2597). missing: the card does not count the deal and its book has
// no fact, or the newest stamp kept it without a new one (capsule-evidence TickResult.Unstated): its status could not be read
// then, so the card may not count it for that reason alone. maybeStale: the card counts the deal but the newest stamp kept its
// older fact, so its status on the card may be out of date. A deal not started (the counterpart's agreement not held) and a
// deal the card lists as left out (not counted) are in neither. Ids in order.
func (s *dealSession) dealsNotStated(ctx context.Context, h evidencebook.Handover, deals []standardhistory.Deal, tickN uint64) (missing, maybeStale []string, err error) {
	hasFact := map[string]bool{}
	for _, d := range h.Documents {
		var f struct {
			Kind  string `json:"kind"`
			LogID string `json:"log_id"`
		}
		if json.Unmarshal(d.Doc, &f) == nil && f.Kind == "book_fact" && f.LogID != "" {
			hasFact[f.LogID] = true
		}
	}
	listed, counted := map[string]bool{}, map[string]bool{}
	for _, d := range deals {
		listed[d.Deal], counted[d.Deal] = true, d.LeftOut == nil
	}
	unstated := unstatedOf(s.p, tickN)
	ids, err := s.v1DealIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		d, err := s.v1DealOf(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		if d == nil || d.OwnLogID == "" || d.OwnAgreementID == "" || d.CounterpartyAgreement == "" {
			continue
		}
		kept := slices.Contains(unstated, d.OwnLogID)
		switch {
		case counted[d.OwnAgreementID] && kept:
			maybeStale = append(maybeStale, id)
		case !listed[d.OwnAgreementID] && (!hasFact[d.OwnLogID] || kept):
			missing = append(missing, id)
		}
	}
	return missing, maybeStale, nil
}

// canonicalCard is a derived card in its JCS octets.
func canonicalCard(derived []byte) ([]byte, error) {
	decoded, err := evidencerequest.DecodeJSON(derived)
	if err != nil {
		return nil, err
	}
	return evidencerequest.EncodeJCS(decoded)
}

// coverageStartTime is the time of the shelf checkpoint that ends the format
// switch's stamp (SH §11.5): the finished tick whose checkpoint covers
// exactly coverageEntries entries of the shelf log, in the card's time form.
func (s *dealSession) coverageStartTime(ctx context.Context, c *evidencebook.Cadence, last, coverageEntries uint64) (string, error) {
	for n := uint64(1); n <= last; n++ {
		t, err := c.Get(ctx, n)
		if errors.Is(err, evidencebook.ErrNotFound) {
			continue
		}
		if err != nil {
			return "", err
		}
		if t.CheckpointSize == 0 || mmrLeafCount(t.CheckpointSize) != coverageEntries {
			continue
		}
		a, err := c.StandardHistoryAnchor(ctx, n)
		if err != nil {
			return "", err
		}
		return a.AnchorTime, nil
	}
	return "", fmt.Errorf("%w: no finished checkpoint ends the format switch's stamp (shelf log entry %d)", evidencebook.ErrCorrupt, coverageEntries)
}

// dealEntries3 makes the /3 deal entry of each v1 deal book among the latest
// facts, as of the anchor's time at (SH §11.1, §11.2). A journal fact, a book
// of another profile, and a deal that has not started give no entry.
func (s *dealSession) dealEntries3(ctx context.Context, latest []evidencebook.HandoverLatest, at, derivation string) ([]standardhistory.Deal, error) {
	var deals []standardhistory.Deal
	for _, l := range latest {
		if l.Fact.Kind != evidencebook.FactKindBook || l.Fact.Profile != xdealv1.Profile {
			continue
		}
		var status xdealv1.StatusValue
		if err := cli.DecodeJSON(l.StatusOpening.Value, &status); err != nil {
			return nil, fmt.Errorf("%w: the status opening of book %s: %v", evidencebook.ErrCorrupt, l.Fact.BookID, err)
		}
		if status.CounterpartyLayer {
			refused, err := xdealv1.CounterpartyRefusedNow(ctx, s.shelf, l.Fact.LogID)
			if err != nil {
				return nil, err
			}
			if refused {
				// A value stored before the name was checked: read it as
				// it reads now, with nothing of theirs taken.
				status.CounterpartyProofHeld = false
				status.Start.CounterpartAgreementHeld, status.Start.AcceptorNamesOfferer = false, false
				status.Start.SameOfferAndRows, status.Start.OffererNamesAcceptor = nil, nil
			}
		}
		deal, started, err := s.dealEntry3(ctx, l.Fact.BookID, status, at, derivation)
		if err != nil {
			return nil, err
		}
		if started {
			deals = append(deals, deal)
		}
	}
	return deals, nil
}

// dealEntry3 is one book's entry and whether the deal has started at at.
func (s *dealSession) dealEntry3(ctx context.Context, bookID string, v xdealv1.StatusValue, at, derivation string) (standardhistory.Deal, bool, error) {
	keys := make([]string, 0, len(v.Witnesses))
	for _, w := range v.Witnesses {
		keys = append(keys, w.KeyID)
	}
	stamps := map[uint64]string{}
	resolve := func(t xdealv1.StatusTime) error {
		if t.Stamp == 0 || t.Known != "" {
			return nil
		}
		if _, done := stamps[t.Stamp]; done {
			return nil
		}
		when, ok, err := stampTime(ctx, s, t.Stamp, keys)
		if err != nil {
			return err
		}
		if ok {
			stamps[t.Stamp] = when.UTC().Format(time.RFC3339)
		}
		return nil
	}
	if err := checkStatusVersion(bookID, v.V, derivation); err != nil {
		return standardhistory.Deal{}, false, err
	}
	eight := derivation == standardhistory.Derivation8
	// /8 is /7 with the two seller tallies added (SH §17): it reads everything /7 does.
	seven := derivation == standardhistory.Derivation7 || eight
	times := statusTimes(v)
	if derivation == standardhistory.Derivation6 || seven {
		// Only /6 and /7 read returns; /3 to /5 resolve exactly the times they did.
		times = append(times, returnTimes(v)...)
	}
	if seven {
		times = append(times, challengeTimes(v)...)
	}
	if eight {
		times = append(times, answerTimes(v)...)
	}
	for _, t := range times {
		if err := resolve(t); err != nil {
			return standardhistory.Deal{}, false, err
		}
	}
	startIn := xdealv1.StartInput{
		At: at, Side: v.Start.Side, CounterpartyLayer: v.Start.CounterpartyLayer, AgreeBy: v.Start.AgreeBy,
		CounterpartAgreementHeld: v.Start.CounterpartAgreementHeld, SameOfferAndRows: v.Start.SameOfferAndRows,
		OffererNamesAcceptor: v.Start.OffererNamesAcceptor, AcceptorNamesOfferer: v.Start.AcceptorNamesOfferer,
		CancellationNamedFirst: v.Start.CancellationNamedFirst,
	}
	if t := v.Start.OffererAgreementTime; !t.IsNone() {
		if t.Known != "" {
			startIn.OffererAgreementTime = &t.Known
		} else if w, ok := stamps[t.Stamp]; ok {
			startIn.OffererAgreementTime = &w
		}
	}
	// A deal with a counterparty that runs no layer starts at the holder's
	// first act (xdealv1.Start, Steven u611): its time, known or stamped, or
	// none yet.
	if fa := v.Start.FirstAct; fa != nil {
		startIn.FirstAct = &xdealv1.FirstAct{}
		if t := fa.Time; t.Known != "" {
			startIn.FirstAct.Time = &t.Known
		} else if w, ok := stamps[t.Stamp]; ok && !t.IsNone() {
			startIn.FirstAct.Time = &w
		}
	}
	started, err := xdealv1.Start(startIn)
	if err != nil {
		return standardhistory.Deal{}, false, fmt.Errorf("%w: book %s: %v", evidencebook.ErrCorrupt, bookID, err)
	}
	if started.State != xdealv1.StateStarted {
		return standardhistory.Deal{}, false, nil
	}
	six := derivation == standardhistory.Derivation6 || seven
	rows, disputes, err := rowsAndDisputesFor(v, at, stamps, six, seven, eight)
	if err != nil {
		return standardhistory.Deal{}, false, fmt.Errorf("%w: book %s: %v", evidencebook.ErrCorrupt, bookID, err)
	}
	deal := standardhistory.Deal{
		Deal: bookID, AgreedAt: v.AgreedAt, CounterpartyClass: v.CounterpartyKind,
		Role: map[string]string{"seller": "provided", "buyer": "bought"}[v.Role], Rows: rows,
		Happened: happened3(v), Disputes: disputes,
	}
	if eight {
		// Always an array, so a deal naming no forum counts under none (SH §17.2).
		forums := append([]string{}, v.Forums...)
		deal.Forums = &forums
	}
	if six {
		returns := returns6(v.Returns, v.Role, at, stamps)
		deal.Returns = &returns
	}
	if a, ok := bandAmount(v.ValueBand); ok {
		deal.Amount = a
	} else {
		deal.Unpriced = true
	}
	if err := agreedNoLaterThanWitnessed(ctx, s.shelf.RecordTimeByKey, bookID, v.AgreedAt, keys); err != nil {
		return standardhistory.Deal{}, false, err
	}
	timed, err := s.witnessedTime(ctx, bookID, v, stamps, keys)
	if err != nil {
		return standardhistory.Deal{}, false, err
	}
	switch {
	case timed:
	case derivation == standardhistory.Derivation4 || derivation == standardhistory.Derivation5 || six:
		deal.NoWitnessTime = true
	case len(keys) > 0:
		// /3 leaves out a deal whose agreement names a witness that timed none
		// of its records (SH §11.2 left_out); /4 to /6 count it.
		none := "no_witness_time"
		deal.LeftOut = &none
	}
	return deal, true, nil
}

// agreedNoLaterThanWitnessed refuses the card when a deal's agreed_at is
// later than its first witnessed time by more than xdealv1.AgreedAtSkew (SH
// §11.2 "Agreed no later than witnessed", AAC#696). The first witnessed time
// is the record time of the holder's own book's first record, its agreement,
// which a stamp covering any later record covers too (recordTime is
// Shelf.RecordTimeByKey). The other side's times are not read: it may have
// agreed first. A deal whose agreement names no witness, or that no named
// witness timed, is not checked.
func agreedNoLaterThanWitnessed(ctx context.Context, recordTime func(context.Context, string, uint64, []string) (time.Time, bool, error), bookID, agreedAt string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	first, ok, err := recordTime(ctx, bookID, 1, keys)
	if err != nil || !ok {
		return err
	}
	if err := xdealv1.CheckAgreedAt(agreedAt, first); err != nil {
		return shRefusal(fmt.Sprintf("deal %s: its agreed_at is later than its first witnessed time, so its entry cannot be filled (SH §11.2)", bookID), err)
	}
	return nil
}

// witnessedTime is whether the deal holds a time from a witness its agreement
// names. The status times may miss the holder's own agreement, the book's first
// record, which has a time whenever any later record has one (a stamp that
// covers a record covers those before it).
func (s *dealSession) witnessedTime(ctx context.Context, bookID string, v xdealv1.StatusValue, stamps map[uint64]string, keys []string) (bool, error) {
	if len(keys) == 0 {
		return false, nil
	}
	if holdsWitnessTime(v, stamps) {
		return true, nil
	}
	_, ok, err := s.shelf.RecordTimeByKey(ctx, bookID, 1, keys)
	return ok, err
}

// statusTimes are the times a status value names, for the stamps to resolve.
func statusTimes(v xdealv1.StatusValue) []xdealv1.StatusTime {
	out := []xdealv1.StatusTime{v.Start.OffererAgreementTime}
	if v.Start.FirstAct != nil {
		out = append(out, v.Start.FirstAct.Time)
	}
	for _, r := range v.Rows {
		out = append(out, r.RemedyMade)
		out = append(out, r.StatementNamedByOther...)
		for _, n := range r.Input.Named {
			out = append(out, n.Time)
		}
		for _, st := range r.Input.Statements {
			out = append(out, st.Time)
		}
		for _, d := range r.Input.Disputes {
			out = append(out, d.Time)
		}
		for _, w := range r.Input.Withdrawals {
			out = append(out, w.Time)
		}
		for _, ru := range r.Input.Rulings {
			out = append(out, ru.Time)
		}
		for _, m := range r.Input.Remedies {
			out = append(out, m.Time)
		}
	}
	return out
}

// holdsWitnessTime is whether any record time of the deal is known from a
// witness the agreement names: a known time, or a stamp that resolved
// (SH §11.2 left_out).
func holdsWitnessTime(v xdealv1.StatusValue, stamps map[uint64]string) bool {
	for _, t := range statusTimes(v) {
		if t.Known != "" {
			return true
		}
		if _, ok := stamps[t.Stamp]; ok && t.Stamp != 0 {
			return true
		}
	}
	return false
}

// rowResult3 is a row's result (SH §11.2): who owed it, as holder or
// counterparty (DP §10); its status and value; and its remedy.
func rowResult3(role string, r xdealv1.StatusRow, res rowstatus.Result) standardhistory.Row {
	out := standardhistory.Row{OwedBy: "counterparty", Status: res.Status, Value: res.Value, Local: res.Local}
	if r.Input.Row.OwedBy == role {
		out.OwedBy = "holder"
	}
	switch {
	case res.Status == "ruled":
		out.Remedy = res.Remedy
	case res.Value == "not_met" && (res.Status == "agreed_so_far" || res.Status == "agreed" || res.Status == "uncontested"):
		// An unmet row that is not ruled: its remedy is the host profile's,
		// made when the owing side's book holds a remedy of the row (SH-16).
		out.Remedy = rowstatus.RemedyNone
		if out.OwedBy == "holder" && !r.RemedyMade.IsNone() {
			out.Remedy = rowstatus.RemedyMade
		}
	}
	return out
}

// happened3 is how the deal happened (SH §5.5) from the status value: the
// other side's half held under an accepted stamp proof is stamped by both,
// the holder's own record of the agreement otherwise (DP §10).
func happened3(v xdealv1.StatusValue) string {
	if v.CounterpartyLayer && v.CounterpartyProofHeld {
		return "stamped_by_both"
	}
	return "receipt_only"
}

// rowsAndDisputes3 is a deal's row results and its disputes as of at (SH
// §11.1 "One card, one time"): both read the same records, each row's input
// resolved once with the stamps' times (xdealv1.ResolveRow), so a record
// whose time is after at exists for neither.
func rowsAndDisputes3(v xdealv1.StatusValue, at string, stamps map[uint64]string, six bool) ([]standardhistory.Row, []standardhistory.Dispute, error) {
	return rowsAndDisputes(v, at, stamps, six, false)
}

// rowsAndDisputes is rowsAndDisputes3 that also fills each dispute's finality
// when seven (a /7 card, SH §16).
func rowsAndDisputes(v xdealv1.StatusValue, at string, stamps map[uint64]string, six, seven bool) ([]standardhistory.Row, []standardhistory.Dispute, error) {
	return rowsAndDisputesFor(v, at, stamps, six, seven, false)
}

// rowsAndDisputesFor is rowsAndDisputes that also fills each dispute's answer
// when eight (a /8 card, SH §17.1).
func rowsAndDisputesFor(v xdealv1.StatusValue, at string, stamps map[uint64]string, six, seven, eight bool) ([]standardhistory.Row, []standardhistory.Dispute, error) {
	v = countedRows(v)
	rows := make([]standardhistory.Row, 0, len(v.Rows))
	inputs := make([]rowstatus.Input, 0, len(v.Rows))
	kinds := make(map[string]string, len(v.Rows))
	for _, r := range v.Rows {
		in, err := xdealv1.ResolveRow(r, at, stamps)
		if err != nil {
			return nil, nil, fmt.Errorf("row %s: %v", r.ID, err)
		}
		res, err := rowstatus.Compute(in)
		if err != nil {
			return nil, nil, fmt.Errorf("row %s: %v", r.ID, err)
		}
		row := rowResult3(v.Role, r, res)
		if six {
			row.Kind = rowKind6(r.Kind)
			kinds[r.ID] = row.Kind
			if row.StatedBy, err = statedBy6(v.Role, in, res.Status); err != nil {
				return nil, nil, fmt.Errorf("row %s: %v", r.ID, err)
			}
		}
		rows = append(rows, row)
		inputs = append(inputs, in)
	}
	disputes, refs, err := disputesAsOfRefs(v, inputs, at)
	if err != nil {
		return nil, nil, err
	}
	out := disputes3(v.Role, disputes)
	if eight {
		for i, d := range disputes {
			out[i].Answer = answer8(v.Rows[refs[i].row], inputs[refs[i].row], refs[i].dispute, d.Outcome, at, stamps)
		}
	}
	if seven {
		for i, d := range disputes {
			if out[i].Finality, err = finality7(v, inputs, d, at, stamps); err != nil {
				return nil, nil, fmt.Errorf("row %s: %v", d.Row, err)
			}
		}
	}
	if six {
		for i, d := range disputes {
			out[i].RowKind = kinds[d.Row]
		}
	}
	return rows, out, nil
}

// checkStatusVersion refuses a status value of a version this reader does not
// know, for every card, and a /7 card over a version before challenge times
// (a final is never guessed, SH §16.1).
func checkStatusVersion(bookID string, v int, derivation string) error {
	if !xdealv1.StatusVersionKnown(v) {
		return fmt.Errorf("%w: book %s: a status value of version %d, which this reader does not know", evidencebook.ErrCorrupt, bookID, v)
	}
	if derivation == standardhistory.Derivation7 && v < xdealv1.StatusVersionChallenges {
		return fmt.Errorf("%w: book %s", errStatusVersion, bookID)
	}
	if derivation == standardhistory.Derivation8 && v < xdealv1.StatusVersionAnswers {
		return fmt.Errorf("%w: book %s", errStatusVersionAnswers, bookID)
	}
	return nil
}

// errStatusVersionAnswers says a /8 card was asked over a deal whose status
// value is of a version before the forums and answers it carries.
var errStatusVersionAnswers = errors.New("the deal's status value is of a version before agreed forums and dispute answers (a /8 card needs version 3)")

// responseWindow is the time the side that did not raise a dispute has to
// answer it (SH §17.1, Steven's ruling of 11-04: 72 hours). x-deal-v1 states
// no other window.
const responseWindow = 72 * time.Hour

// answerTimes are the times of the answers a status value carries.
func answerTimes(v xdealv1.StatusValue) []xdealv1.StatusTime {
	var out []xdealv1.StatusTime
	for _, r := range v.Rows {
		for _, d := range r.Input.Disputes {
			out = append(out, d.Answers...)
		}
	}
	return out
}

// answer8 is the answer of the j-th dispute of a row as of at (SH §17.1):
// answered when a valid answer is held, a late one included, whenever it was
// made; otherwise withdrawn when the dispute was withdrawn within its window
// (a withdrawal held, not before the dispute, with a known time not after the
// window's end); otherwise unanswered when the window has passed at at, the
// dispute has no time to measure it from, or it was withdrawn with no proof it
// was in time, so that leaving out a time never hides an unanswered dispute;
// otherwise waiting. An answer's record time after at does not yet exist; one
// with no time exists (SH §11.1).
func answer8(row xdealv1.StatusRow, in rowstatus.Input, j int, outcome, at string, stamps map[uint64]string) string {
	for _, a := range row.Input.Disputes[j].Answers {
		if heldAt(resolvedTime(a, stamps), at) {
			return "answered"
		}
	}
	d := in.Disputes[j]
	if d.Time == nil {
		return "unanswered"
	}
	start, err := time.Parse(time.RFC3339, *d.Time)
	if err != nil {
		return "unanswered"
	}
	end := start.Add(responseWindow)
	// The window's end can cross into a later year than the string form of a
	// time holds, so its comparisons are on instants, not strings.
	notAfterEnd := func(t string) bool {
		when, err := time.Parse(time.RFC3339, t)
		return err == nil && !when.After(end)
	}
	if outcome == xdealv1.OutcomeWithdrawn {
		for _, w := range in.Withdrawals {
			if w.Side == d.Side && w.Time != nil && heldAt(w.Time, at) && *w.Time >= *d.Time && notAfterEnd(*w.Time) {
				return "withdrawn"
			}
		}
		return "unanswered"
	}
	if now, err := time.Parse(time.RFC3339, at); err != nil || !now.Before(end) {
		return "unanswered"
	}
	return "waiting"
}

// errStatusVersion says a /7 card was asked over a deal whose status value is
// of a version before the one that carries challenge times.
var errStatusVersion = errors.New("the deal's status value is of a version before challenge times (a /7 card needs version 2)")

// challengeTimes are the times of the challenges a status value carries.
func challengeTimes(v xdealv1.StatusValue) []xdealv1.StatusTime {
	var out []xdealv1.StatusTime
	for _, r := range v.Rows {
		for _, ru := range r.Input.Rulings {
			out = append(out, ru.Challenges...)
		}
	}
	return out
}

// finality7 is a dispute's finality as of at (SH §16.1, §16.2): none when it
// is open or withdrawn, and otherwise that of the ruling the host chose, the
// row's first final ruling standing and held as of at (rowstatus rule 1), read
// by standardhistory.Finality. Only a challenge whose time is known and held
// as of at is passed: an untimed one, or one not yet made, never makes a
// ruling provisional; Finality itself leaves out one made after challenge_by.
// Each challenge carries its decision's time, none while undecided or
// untimed.
func finality7(v xdealv1.StatusValue, inputs []rowstatus.Input, d xdealv1.StatusDispute, at string, stamps map[uint64]string) (string, error) {
	if d.Outcome == xdealv1.OutcomeOpen || d.Outcome == xdealv1.OutcomeWithdrawn {
		return "none", nil
	}
	for k, row := range v.Rows {
		if row.ID != d.Row {
			continue
		}
		idx := firstHeldFinalRuling(inputs[k], at)
		if idx < 0 || idx >= len(row.Input.Rulings) {
			return "", fmt.Errorf("a ruled dispute has no held final ruling")
		}
		sr := row.Input.Rulings[idx]
		ruling := standardhistory.Ruling{Final: true}
		if sr.ChallengeBy != "" {
			ruling.ChallengeBy = &sr.ChallengeBy
		}
		for i, c := range sr.Challenges {
			t := resolvedTime(c, stamps)
			if t == nil || *t > at {
				continue
			}
			challenge := standardhistory.Challenge{At: *t}
			if i < len(sr.ChallengesDecided) {
				challenge.DecidedAt = sr.ChallengesDecided[i]
			}
			ruling.Challenges = append(ruling.Challenges, challenge)
		}
		asOf, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return "", err
		}
		return standardhistory.Finality(ruling, asOf)
	}
	return "", fmt.Errorf("a dispute names row %s, which the status value does not have", d.Row)
}

// countedRows is v without its sharing rows and their disputes, which a
// history card does not count (#3416).
func countedRows(v xdealv1.StatusValue) xdealv1.StatusValue {
	sharing := map[string]bool{}
	for _, r := range v.Rows {
		if r.Kind == xdealv1.RowKindSharing {
			sharing[r.ID] = true
		}
	}
	if len(sharing) == 0 {
		return v
	}
	v.Rows = slices.DeleteFunc(slices.Clone(v.Rows), func(r xdealv1.StatusRow) bool { return sharing[r.ID] })
	v.Disputes = slices.DeleteFunc(slices.Clone(v.Disputes), func(d xdealv1.StatusDispute) bool { return sharing[d.Row] })
	return v
}

// rowKind6 is a row's /6 kind (SH §15.1): the kind its agreed row states,
// not_stated when it states none.
func rowKind6(kind string) string {
	if kind == "" {
		return "not_stated"
	}
	return kind
}

// statedBy6 is whose statements a row's status rests on as of in.At (SH
// §15.2 stated_by), read the way rowstatus reads them: none for not_due and
// no_statement, both for agreed_so_far and agreed, and for waiting and
// uncontested the one side whose effective statement gives the value. A
// side's effective statement is its last statement held as of in.At that is
// not late (rowstatus's inTime), and it gives a value unless it is
// cannot_tell. SH §15.2 names stated_by for those six statuses only; the
// others follow the /6 vectors (python/scripts/
// generate_standard_history_v0_vectors.py stated_by): not_reached is none,
// and in_dispute, in_disagreement and ruled, which rest on both sides' acts,
// are both.
func statedBy6(role string, in rowstatus.Input, status string) (string, error) {
	switch status {
	case rowstatus.NotReached, rowstatus.NotDue, rowstatus.NoStatement:
		return "none", nil
	case rowstatus.Waiting, rowstatus.Uncontested:
	default:
		return "both", nil
	}
	late, err := rowstatus.ComputeLate(in)
	if err != nil {
		return "", err
	}
	isLate := make(map[int]bool, len(late.Statements))
	for _, i := range late.Statements {
		isLate[i] = true
	}
	effective := map[string]string{}
	floor := map[string]string{}
	for i, st := range in.Statements {
		// Held as of in.At as rowstatus reads it: a timed statement by its
		// time; an untimed one after a timed statement of its side dated
		// after in.At is itself after in.At.
		held := heldAt(st.Time, in.At) && (st.Time != nil || floor[st.Side] <= in.At)
		if st.Time != nil && *st.Time > floor[st.Side] {
			floor[st.Side] = *st.Time
		}
		if held && !isLate[i] {
			effective[st.Side] = st.Value
		}
	}
	var sides []string
	for side, value := range effective {
		if value != rowstatus.CannotTell {
			sides = append(sides, side)
		}
	}
	if len(sides) != 1 {
		return "", fmt.Errorf("a %s row with %d sides stating a value", status, len(sides))
	}
	if sides[0] == role {
		return "holder", nil
	}
	return "counterparty", nil
}

// returnTimes is the times of a deal's return records, which only /6 reads.
func returnTimes(v xdealv1.StatusValue) []xdealv1.StatusTime {
	var out []xdealv1.StatusTime
	for _, r := range v.Returns {
		for _, side := range []*xdealv1.StatusReturnSide{r.Buyer, r.Seller} {
			if side != nil {
				out = append(out, side.Time)
			}
		}
	}
	return out
}

// returns6 is a deal's /6 return results as of at (SH §15.2), for the holder
// of role: xdealv1.ReturnsAsOf pairs the records that exist as of at (§11.1
// "One card, one time": a record whose time is after at does not yet exist,
// one with no time exists), so a record a later one kept from pairing pairs
// in its place, and orders the results by the holder's book: those with a
// record of the holder's side at that record's place, then the other side's
// lone records in that side's book's order. Each result is at its earliest
// record's time, and a pair whose sides state different conditions differs.
func returns6(returns []xdealv1.StatusReturn, role, at string, stamps map[uint64]string) []standardhistory.Return {
	held := func(t xdealv1.StatusTime) bool { return heldAt(resolvedTime(t, stamps), at) }
	out := []standardhistory.Return{}
	for _, r := range xdealv1.ReturnsAsOf(returns, role, held) {
		var by, conditions []string
		var earliest *string
		for _, s := range []struct {
			name string
			side *xdealv1.StatusReturnSide
		}{{"buyer", r.Buyer}, {"seller", r.Seller}} {
			if s.side == nil {
				continue
			}
			by = append(by, s.name)
			conditions = append(conditions, s.side.Condition)
			if t := resolvedTime(s.side.Time, stamps); t != nil && (earliest == nil || *t < *earliest) {
				earliest = t
			}
		}
		res := standardhistory.Return{At: earliest, RecordedBy: by[0], Condition: conditions[0]}
		if len(by) == 2 {
			res.RecordedBy = "both"
			if conditions[0] != conditions[1] {
				res.Condition = "differs"
			}
		}
		out = append(out, res)
	}
	return out
}

// resolvedTime is a status time as rowstatus reads it: the known time, the
// stamp's resolved time, or nil when neither is held.
func resolvedTime(t xdealv1.StatusTime, stamps map[uint64]string) rowstatus.Time {
	if t.Known != "" {
		k := t.Known
		return &k
	}
	if w, ok := stamps[t.Stamp]; ok && t.Stamp != 0 {
		return &w
	}
	return nil
}

// disputesAsOf is the status value's disputes as they stand at at, from the
// rows' inputs resolved as of at (SH §11.1 "One card, one time"). The status
// value is written with its fact, before any anchor, so its disputes read
// every record the books held then; the card reads only those that exist as
// of at, by rowstatus's test: a record whose time is after at does not yet
// exist, and one with no time exists.
//
// The status value builds its disputes and each row's input.disputes in one
// loop and one order (per row, the buyer's book then the seller's, each in
// book order), so the k-th dispute of a row is its k-th input dispute, which
// carries the record's time; any other shape is a corrupt status value.
//
// A dispute whose time is after at is no entry. It is withdrawn as of at
// when a withdrawal of its claimant on the row exists by then and is not
// earlier than the dispute, read from the held records alone, never from the
// status value's outcome, which may rest on a withdrawal made after at. A
// book's times never decrease, so a withdrawal after the dispute in its book
// is never missed. The time cannot order a withdrawal and a dispute of the
// same time, or one with no time, so such a held withdrawal reads as
// withdrawing the dispute even where it came first in the book; that is how
// the row rule reads every held withdrawal of the claimant (rowstatus
// withdraws all its disputes on the row), so the tally and the row agree.
// Otherwise it is resolved by the ruling rowstatus's rule 1
// reads, the row's first final ruling held as of at, none while the case
// book forked: against whom is the row's ruling_against, the profile keeping
// one final ruling per row in an unforked case book (xdealv1.SealRuling);
// with none held, the dispute is open.
func disputesAsOf(v xdealv1.StatusValue, inputs []rowstatus.Input, at string) ([]xdealv1.StatusDispute, error) {
	out, _, err := disputesAsOfRefs(v, inputs, at)
	return out, err
}

// dispSrc is where an entry of disputesAsOf came from: the row's place in
// the status value and the dispute's in that row's input.
type dispSrc struct{ row, dispute int }

// disputesAsOfRefs is disputesAsOf and, for each entry, its dispSrc.
func disputesAsOfRefs(v xdealv1.StatusValue, inputs []rowstatus.Input, at string) ([]xdealv1.StatusDispute, []dispSrc, error) {
	if len(inputs) != len(v.Rows) {
		return nil, nil, fmt.Errorf("%d row inputs for %d rows", len(inputs), len(v.Rows))
	}
	out := []xdealv1.StatusDispute{}
	next := 0
	var refs []dispSrc
	for k, row := range v.Rows {
		in := inputs[k]
		ruled, err := heldFinalRuling(row.ID, in, at)
		if err != nil {
			return nil, nil, err
		}
		for j, d := range in.Disputes {
			if next >= len(v.Disputes) {
				return nil, nil, fmt.Errorf("row %s has more dispute records than the status value's disputes", row.ID)
			}
			sd := v.Disputes[next]
			next++
			if sd.Row != row.ID || sd.Claimant != d.Side {
				return nil, nil, fmt.Errorf("the status value's dispute %d (row %s, claimant %s) is not row %s's dispute by the %s", next-1, sd.Row, sd.Claimant, row.ID, d.Side)
			}
			if !heldAt(d.Time, at) {
				continue
			}
			outcome := xdealv1.OutcomeOpen
			switch {
			case withdrawnAt(in.Withdrawals, d, at):
				outcome = xdealv1.OutcomeWithdrawn
			case !ruled:
			case row.RulingAgainst == nil:
				outcome = xdealv1.OutcomeNoFinding
			case *row.RulingAgainst == d.Side:
				outcome = xdealv1.OutcomeAgainstClaimant
			default:
				outcome = xdealv1.OutcomeForClaimant
			}
			sd.Outcome = outcome
			out = append(out, sd)
			refs = append(refs, dispSrc{k, j})
		}
	}
	if next != len(v.Disputes) {
		return nil, nil, fmt.Errorf("the status value has %d disputes, its rows %d dispute records", len(v.Disputes), next)
	}
	return out, refs, nil
}

// heldAt says whether a record with time t exists as of at: times are in
// rowstatus's one form, YYYY-MM-DDTHH:MM:SSZ, so they compare as strings.
func heldAt(t rowstatus.Time, at string) bool {
	return t == nil || *t <= at
}

// heldFinalRuling says whether the row is resolved as of at by the ruling
// rowstatus's rule 1 reads: its first final ruling held then, none while its
// case book forked. A held final ruling that is not the row's first final one
// is refused: the status value's ruling_against is the first one's.
func heldFinalRuling(row string, in rowstatus.Input, at string) (bool, error) {
	if in.ConflictingFinalRulings {
		return false, nil
	}
	first := true
	for _, r := range in.Rulings {
		if !r.Final {
			continue
		}
		if heldAt(r.Time, at) {
			if !first {
				return false, fmt.Errorf("row %s: a final ruling held at %s follows one that is not, in an unforked case book", row, at)
			}
			return true, nil
		}
		first = false
	}
	return false, nil
}

// firstHeldFinalRuling is the index in in.Rulings of the ruling heldFinalRuling
// reads: the row's first final ruling held as of at, or -1.
func firstHeldFinalRuling(in rowstatus.Input, at string) int {
	if in.ConflictingFinalRulings {
		return -1
	}
	for i, r := range in.Rulings {
		if r.Final && heldAt(r.Time, at) {
			return i
		}
	}
	return -1
}

// withdrawnAt says whether a withdrawal of d's claimant on the row exists as
// of at and is not earlier than d.
func withdrawnAt(ws []rowstatus.Withdrawal, d rowstatus.Dispute, at string) bool {
	return slices.ContainsFunc(ws, func(w rowstatus.Withdrawal) bool {
		return w.Side == d.Side && heldAt(w.Time, at) && (w.Time == nil || d.Time == nil || *w.Time >= *d.Time)
	})
}

// disputes3 maps a deal's disputes to SH §5.4's entries with DP §10's words:
// the side is raised or received by the claimant's role (role is the
// holder's), and a ruling's outcome is for or against the holder.
func disputes3(role string, disputes []xdealv1.StatusDispute) []standardhistory.Dispute {
	out := []standardhistory.Dispute{}
	for _, d := range disputes {
		raised := d.Claimant == role
		side, outcome := "received", d.Outcome
		if raised {
			side = "raised"
		}
		switch d.Outcome {
		case xdealv1.OutcomeForClaimant:
			outcome = map[bool]string{true: "for", false: "against"}[raised]
		case xdealv1.OutcomeAgainstClaimant:
			outcome = map[bool]string{true: "against", false: "for"}[raised]
		}
		out = append(out, standardhistory.Dispute{Side: side, Outcome: outcome, Forum: forumClass(d.Forum)})
	}
	return out
}

// bandAmount is the band's floor as an amount, since a status value
// carries the band and no amount (DP §12 Q15): 10^decade of the currency's
// unit, whose decade is the band's (SH §5.3). The card shows the band only, so
// no other digit of the price is claimed or kept. The entry is NOT a price:
// the holder's own copy carries these entries beside the card, and a reader
// of them must not take the floor for what was paid. The deal entry has no
// member to say so, and none is invented here: until evidencebook design Q15
// rules (DP section 12), a /3 entry's amount is a band floor (Sherlock,
// evidencebook-deal#213), and this function is what Q15's ruling replaces.
// A status value has one null band for a zero or an unknown price, so a zero
// price is not told apart and is counted unpriced.
func bandAmount(b *xdealv1.ValueBand) (standardhistory.Amount, bool) {
	if b == nil {
		return standardhistory.Amount{}, false
	}
	if b.Decade >= 0 {
		return standardhistory.Amount{Value: "1" + strings.Repeat("0", b.Decade), AssetCode: b.Currency, AssetScale: 0}, true
	}
	return standardhistory.Amount{Value: "1", AssetCode: b.Currency, AssetScale: -b.Decade}, true
}

// forumClass is the class SH §5.4 counts a forum by: x-deal-v1 forums are
// auto:<x>, network:<id>, rail:<program> or external:<class>, and the card
// counts the prefix.
func forumClass(forum string) string {
	class, _, _ := strings.Cut(forum, ":")
	return class
}
