package deal

import (
	"encoding/json"
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func foundAt(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestFoundLaterCardPerStatus(t *testing.T) {
	const approvalStatus = "Approval seen, payment not confirmed"
	for _, c := range []struct {
		source, observed, status string
		title, shown, amount     string
		date, standing           string
	}{
		{foundSourceMuse, "approval", "succeeded", "Approval found later", approvalStatus, "Approved up to $11.00 · amount charged not known", "Approved ", "shows this approval"},
		{foundSourceMuse, "approval", "unknown", "Purchase attempt found later", "Outcome not known", "Up to $11.00 · amount charged not known", "Muse's Stripe Link list gives the date ", "shows this purchase attempt"},
		{foundSourceMuse, "approval", "declined", "Purchase attempt found later", "Muse's Stripe Link list says: not paid (declined)", "Up to $11.00", "Muse's Stripe Link list gives the date ", "shows this purchase attempt"},
		{foundSourceMuse, "approval", "expired", "Purchase attempt found later", "Muse's Stripe Link list says: not paid (expired)", "Up to $11.00", "Muse's Stripe Link list gives the date ", "shows this purchase attempt"},
		{foundSourceMuse, "approval", "failed", "Purchase attempt found later", "Muse's Stripe Link list says: failed. Payment not confirmed.", "Up to $11.00 · amount charged not known", "Muse's Stripe Link list gives the date ", "shows this purchase attempt"},
		{foundSourceGoose, "action", "succeeded", "Purchase found later", "Goose's list says: paid", "Up to $11.00 · amount charged not known", "Goose's list gives the date ", "shows this purchase without the deal check"},
		{foundSourceGoose, "approval", "succeeded", "Approval found later", approvalStatus, "Approved up to $11.00 · amount charged not known", "Approved ", "shows this approval"},
		{foundSourceGoose, "action", "failed", "Purchase attempt found later", "Goose's list says: failed. Payment not confirmed.", "Up to $11.00 · amount charged not known", "Goose's list gives the date ", "shows this purchase attempt"},
	} {
		r := testFoundRecord(c.source, c.observed, c.status, "ceiling")
		// A card is made only of a record the decoder accepts.
		if err := r.validate(); err != nil {
			t.Fatal(err)
		}
		card := r.card()
		n := len(card.Lines)
		// Said on every row but a declined or expired one, among the unknowns.
		const order = "Whether the order went through: not known"
		if said := c.status != "declined" && c.status != "expired"; said != slices.Contains(card.Lines, order) || said && card.Lines[n-5] != order {
			t.Errorf("%s %s %s: order line %q", c.source, c.observed, c.status, card.Lines)
		}
		if card.Title != c.title || !strings.Contains(card.Lines[0], c.standing) || card.Lines[1] != "Shop: stickers.example" || card.Lines[2] != c.amount ||
			card.Lines[3] != c.shown || card.Lines[n-3] != c.date+"Oct 3, 2026 · found Dec 22, 2026" {
			t.Errorf("%s %s %s: %q %q", c.source, c.observed, c.status, card.Title, card.Lines)
		}
	}
}

func testFoundRecord(source, observed, status, kind string) foundRecord {
	amount := int64(1100)
	return foundRecord{Schema: foundLaterSchema, Source: source, SourceID: "lsr_1", SourceAt: "2026-10-03T18:01:00Z", FoundAt: "2026-12-22T10:00:00Z",
		MerchantDomain: "stickers.example", AmountMinor: &amount, AmountKind: kind, Currency: "USD", Status: status, Observed: observed}
}

func TestFoundLaterCardAmountsAndEarlierCheck(t *testing.T) {
	if got := testFoundRecord(foundSourceGoose, "action", "succeeded", "charged").card().Lines[2]; got != "Charged $11.00, from Goose's activity list" {
		t.Error(got)
	}
	// An expired row is the list's word too.
	for source, want := range map[string]string{
		foundSourceMuse:  "Muse's Stripe Link list says: not paid (expired)",
		foundSourceGoose: "Goose's list says: not paid (expired)",
	} {
		assert.Equal(t, want, testFoundRecord(source, "approval", "expired", "ceiling").card().Lines[3])
	}
	// A listed amount is not a charge, and says so unless the row was not paid.
	for _, c := range []struct{ observed, status, want string }{
		{"action", "failed", "Amount listed: $11.00 · amount charged not known"},
		{"action", "unknown", "Amount listed: $11.00 · amount charged not known"},
		{"approval", "succeeded", "Amount listed: $11.00 · amount charged not known"},
		{"action", "declined", "Amount listed: $11.00"},
		{"action", "expired", "Amount listed: $11.00"},
	} {
		r := testFoundRecord(foundSourceGoose, c.observed, c.status, "listed")
		require.NoError(t, r.validate())
		assert.Equal(t, c.want, r.card().Lines[2], "%s %s", c.observed, c.status)
	}
	r := testFoundRecord(foundSourceMuse, "approval", "unknown", "ceiling")
	r.AmountMinor, r.AmountKind, r.Currency, r.MerchantDomain = nil, "", "", ""
	r.EarlierCheck = &foundEarlierCheck{DealID: "deal-0123456789abcdef", Step: 3, At: "2026-10-01T00:00:00Z"}
	if err := r.validate(); err != nil {
		t.Fatal(err)
	}
	card := r.card()
	want := "An earlier deal check, on Oct 1, 2026, may have been for this purchase. I can't tell. This only records what Muse's list shows."
	if card.Lines[0] != want || card.Lines[1] != "Shop: not known" || card.Lines[2] != "Amount not known" {
		t.Errorf("%q", card.Lines)
	}
}

func TestFoundLaterDecoderRefuses(t *testing.T) {
	good, err := json.Marshal(testFoundRecord(foundSourceMuse, "approval", "unknown", "ceiling"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeFoundRecord(good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"unknown member":   {`"status"`, `"item":"x","status"`},
		"other case":       {`"status"`, `"STATUS":"succeeded","status"`},
		"null":             {`"status"`, `"reference_sha256":null,"status"`},
		"later check":      {`"status"`, `"earlier_check":{"deal_id":"deal-0123456789abcdef","step":1,"at":"2026-11-01T00:00:00Z"},"status"`},
		"charged approval": {`"ceiling"`, `"charged"`},
		"muse action":      {`"observed":"approval"`, `"observed":"action"`},
		"muse charged":     {`"ceiling"`, `"charged"`},
		"no currency":      {`,"currency":"USD"`, ``},
		"negative amount":  {`1100`, `-1`},
		"status":           {`"unknown"`, `"paid"`},
		"source":           {`muse_stripe_link`, `other`},
		"schema":           {`found-later/v0`, `found-later/v1`},
	} {
		bad := strings.Replace(string(good), change[0], change[1], 1)
		if _, err := decodeFoundRecord([]byte(bad)); err == nil || bad == string(good) {
			t.Errorf("%s: accepted %s", name, bad)
		}
	}
}

// What is sealed never says an amount was charged unless the row is a purchase.
func TestFoundLaterRecordOfARow(t *testing.T) {
	amount := int64(627)
	for _, c := range []struct{ source, observed, status, want string }{
		{foundSourceGoose, "action", "succeeded", "charged"},
		{foundSourceGoose, "approval", "succeeded", "listed"},
		{foundSourceGoose, "action", "failed", "listed"},
		{foundSourceGoose, "action", "unknown", "listed"},
	} {
		row := dealExecutionRecord{ID: "x", Status: c.status, Observed: c.observed, AmountMinor: &amount, Currency: "usd", at: foundAt("2026-10-03T12:00:00.25Z")}
		r := foundRecordOf(row, c.source, foundAt("2026-12-22T00:00:00Z"), nil)
		if err := r.validate(); err != nil || r.AmountKind != c.want || r.SourceAt != "2026-10-03T12:00:00.25Z" {
			t.Errorf("%s %s: %s %s %v", c.observed, c.status, r.AmountKind, r.SourceAt, err)
		}
	}
}

// The period an audit prints, given back, takes the same rows.
func TestAuditHostPrintsThePeriodWithItsFractions(t *testing.T) {
	from, to := foundAt("2026-10-03T00:00:00.5Z"), foundAt("2026-10-03T12:00:00.75Z")
	period := auditHostActions(nil, nil, nil, from, to, time.Minute)["period"].(map[string]any)
	if period["from"] != "2026-10-03T00:00:00.5Z" || period["to"] != "2026-10-03T12:00:00.75Z" {
		t.Error(period)
	}
}

// The line after the status says how to find an unknown charge out.
func TestFoundLaterSaysHowToFindTheCharge(t *testing.T) {
	const (
		muse   = "To see if you were charged, check your card statement or your Link account."
		goose  = "To see if you were charged, check the account you pay from."
		howFar = "To see how much you were charged, check the account you pay from."
	)
	noAmount := func(r foundRecord) foundRecord {
		r.AmountMinor, r.AmountKind, r.Currency = nil, "", ""
		return r
	}
	for name, c := range map[string]struct {
		record foundRecord
		want   string
	}{
		"muse approval seen":     {testFoundRecord(foundSourceMuse, "approval", "succeeded", "ceiling"), muse},
		"muse outcome not known": {testFoundRecord(foundSourceMuse, "approval", "unknown", "ceiling"), muse},
		"muse failed, no amount": {noAmount(testFoundRecord(foundSourceMuse, "approval", "failed", "ceiling")), muse},
		"goose approval seen":    {testFoundRecord(foundSourceGoose, "approval", "succeeded", "ceiling"), goose},
		"goose failed":           {testFoundRecord(foundSourceGoose, "action", "failed", "listed"), goose},
		"purchase, a ceiling":    {testFoundRecord(foundSourceGoose, "action", "succeeded", "ceiling"), howFar},
		"purchase, no amount":    {noAmount(testFoundRecord(foundSourceGoose, "action", "succeeded", "charged")), howFar},
		"purchase, charged":      {testFoundRecord(foundSourceGoose, "action", "succeeded", "charged"), ""},
		"declined":               {testFoundRecord(foundSourceMuse, "approval", "declined", "ceiling"), ""},
		"declined, no amount":    {noAmount(testFoundRecord(foundSourceMuse, "approval", "declined", "ceiling")), ""},
		"expired, no amount":     {noAmount(testFoundRecord(foundSourceGoose, "action", "expired", "listed")), ""},
		"expired":                {testFoundRecord(foundSourceGoose, "action", "expired", "listed"), ""},
	} {
		lines := c.record.card().Lines
		got := ""
		if strings.HasPrefix(lines[4], "To see ") {
			got = lines[4]
		}
		if got != c.want {
			t.Errorf("%s: %q", name, lines)
		}
	}
}

// Only a row that is not final is updated, to another outcome, at the same
// shop and in the same currency; the card then names the first outcome.
func TestFoundLaterUpdates(t *testing.T) {
	record := func(source, observed, status string) foundRecord {
		kind := "ceiling"
		if source == foundSourceGoose && status == "succeeded" && observed == "action" {
			kind = "charged"
		}
		return testFoundRecord(source, observed, status, kind)
	}
	unknown := record(foundSourceGoose, "action", "unknown")
	seen := record(foundSourceGoose, "approval", "succeeded")
	paid := record(foundSourceGoose, "action", "succeeded")
	declined := record(foundSourceGoose, "action", "declined")
	failed := record(foundSourceGoose, "action", "failed")
	expired := record(foundSourceGoose, "action", "expired")
	all := []foundRecord{unknown, seen, paid, declined, failed, expired}
	for _, from := range all {
		for _, to := range all {
			open := from.standing() == unknown.standing() || from.standing() == seen.standing()
			want := open && to.standing() != from.standing() && to.standing() != unknown.standing()
			if got := from.mayUpdate(to) == ""; got != want {
				t.Errorf("%s to %s: %v", from.standing(), to.standing(), got)
			}
		}
	}
	changed := func(r foundRecord, f func(*foundRecord)) foundRecord {
		f(&r)
		return r
	}
	amount := int64(940)
	for name, c := range map[string]struct {
		next foundRecord
		want string
	}{
		"another amount":   {changed(paid, func(r *foundRecord) { r.AmountMinor = &amount }), ""},
		"another shop":     {changed(paid, func(r *foundRecord) { r.MerchantDomain = "other.example" }), "the shop differs"},
		"another currency": {changed(paid, func(r *foundRecord) { r.Currency = "EUR" }), "the currency differs"},
		"no currency now":  {changed(paid, func(r *foundRecord) { r.AmountMinor, r.AmountKind, r.Currency = nil, "", "" }), "the currency differs"},
	} {
		if got := unknown.mayUpdate(c.next); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}

	// A row first listed with no amount takes the one learned later.
	bare := changed(unknown, func(r *foundRecord) { r.AmountMinor, r.AmountKind, r.Currency = nil, "", "" })
	if got := bare.mayUpdate(paid); got != "" {
		t.Error(got)
	}

	later := changed(declined, func(r *foundRecord) { r.FoundAt = "2026-12-30T00:00:00Z" })
	entries, err := foundEntries([]foundRecord{unknown, seen, later}, make([]evidencebook.Record, 3))
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	lines := entries[0].card().Lines
	want := "Updated Dec 30, 2026. First recorded Dec 22, 2026 as outcome not known."
	if lines[3] != "Goose's list says: not paid (declined)" || lines[4] != want {
		t.Errorf("%q", lines)
	}
	// A charge not known still says how to find it out, after the update line.
	entries, err = foundEntries([]foundRecord{unknown, seen}, make([]evidencebook.Record, 2))
	if err != nil {
		t.Fatal(err)
	}
	if lines = entries[0].card().Lines; !strings.HasPrefix(lines[4], "Updated ") || !strings.HasPrefix(lines[5], "To see if you were charged") {
		t.Errorf("%q", lines)
	}
}

func TestFoundLaterCountLine(t *testing.T) {
	paid := testFoundRecord(foundSourceGoose, "action", "succeeded", "ceiling")
	approval := testFoundRecord(foundSourceMuse, "approval", "succeeded", "ceiling")
	attempt := testFoundRecord(foundSourceMuse, "approval", "declined", "ceiling")
	for want, records := range map[string][]foundRecord{
		"":                        nil,
		"1 purchase found later":  {paid},
		"2 approvals found later": {approval, approval},
		"1 purchase, 2 approvals and 1 attempt found later": {paid, approval, approval, attempt},
		"1 approval and 2 attempts found later":             {approval, attempt, attempt},
	} {
		if got := foundCountLine(records); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func withDeal(r dealExecutionRecord) dealExecutionRecord {
	r.DealID = "deal-0123456789abcdef"
	return r
}

func noShop(r dealExecutionRecord) dealExecutionRecord {
	r.MerchantDomain = ""
	return r
}

func TestFoundLaterRowRules(t *testing.T) {
	from, to := foundAt("2026-10-03T00:00:00Z"), foundAt("2026-10-04T00:00:00Z")
	amount := int64(1100)
	row := func(id, at, status string) dealExecutionRecord {
		return dealExecutionRecord{ID: id, At: at, at: foundAt(at), Action: "pay", Status: status, AmountMinor: &amount,
			AmountKind: "ceiling", Currency: "USD", MerchantDomain: "stickers.example"}
	}
	step := func(kind, at string) *dealCoverStep {
		return &dealCoverStep{dealID: "deal-0123456789abcdef", kind: kind, action: "pay", domain: "stickers.example", n: 3, at: foundAt(at)}
	}
	const noon = "2026-10-03T12:00:00Z"
	other := row("b", "2026-10-03T12:01:00Z", "succeeded")
	for name, c := range map[string]struct {
		records []dealExecutionRecord
		steps   []*dealCoverStep
		refused string
	}{
		"unrecorded":                   {[]dealExecutionRecord{row("a", noon, "succeeded")}, nil, ""},
		"declined":                     {[]dealExecutionRecord{row("a", noon, "declined")}, nil, ""},
		"failed, check long before":    {[]dealExecutionRecord{row("a", noon, "failed")}, []*dealCoverStep{step("check", "2026-09-01T00:00:00Z")}, "noted"},
		"check after does not refuse":  {[]dealExecutionRecord{row("a", noon, "failed")}, []*dealCoverStep{step("check", "2026-10-03T13:00:00Z")}, ""},
		"check outside window":         {[]dealExecutionRecord{row("a", noon, "succeeded")}, []*dealCoverStep{step("check", "2026-09-01T00:00:00Z")}, "noted"},
		"check in window":              {[]dealExecutionRecord{row("a", noon, "succeeded")}, []*dealCoverStep{step("check", "2026-10-03T11:45:00Z")}, "already has"},
		"not a payment":                {[]dealExecutionRecord{{ID: "a", Action: "sign", Status: "succeeded", at: foundAt(noon)}}, nil, "only a payment"},
		"failed with an act in window": {[]dealExecutionRecord{row("a", noon, "failed")}, []*dealCoverStep{step("act", noon)}, "already has"},
		"declined, check just before":  {[]dealExecutionRecord{row("a", noon, "declined")}, []*dealCoverStep{step("check", "2026-10-03T11:55:00Z")}, "already has"},
		"expired, check just before":   {[]dealExecutionRecord{row("a", noon, "expired")}, []*dealCoverStep{step("check", "2026-10-03T11:55:00Z")}, "already has"},
		"failed, check just before":    {[]dealExecutionRecord{row("a", noon, "failed")}, []*dealCoverStep{step("check", "2026-10-03T11:55:00Z")}, "already has"},
		"declined, deal id":            {[]dealExecutionRecord{withDeal(row("a", noon, "declined"))}, []*dealCoverStep{step("check", "2026-10-01T00:00:00Z")}, "already has"},
		"expired, deal id":             {[]dealExecutionRecord{withDeal(row("a", noon, "expired"))}, []*dealCoverStep{step("check", "2026-10-01T00:00:00Z")}, "already has"},
		"failed, deal id":              {[]dealExecutionRecord{withDeal(row("a", noon, "failed"))}, []*dealCoverStep{step("act", "2026-10-01T00:00:00Z")}, "already has"},
		"no shop, old check":           {[]dealExecutionRecord{noShop(row("a", noon, "succeeded"))}, []*dealCoverStep{step("check", "2026-09-01T00:00:00Z")}, ""},
		"act in window":                {[]dealExecutionRecord{row("a", noon, "succeeded")}, []*dealCoverStep{step("act", noon)}, "already has"},
		"act outside window":           {[]dealExecutionRecord{row("a", noon, "succeeded")}, []*dealCoverStep{step("act", "2026-10-03T12:31:00Z")}, ""},
		"one step, the earlier takes":  {[]dealExecutionRecord{row("a", noon, "succeeded"), other}, []*dealCoverStep{step("act", noon)}, "already has"},
		"one step, the later is free":  {[]dealExecutionRecord{other, row("a", "2026-10-03T12:02:00Z", "succeeded")}, []*dealCoverStep{step("act", noon)}, ""},
		// The audit's period decides which row a step accounts for: a row
		// before it takes none.
		"earlier row outside period": {[]dealExecutionRecord{row("z", "2026-10-02T23:59:00Z", "succeeded"), row("a", "2026-10-03T00:01:00Z", "succeeded")}, []*dealCoverStep{step("act", "2026-10-03T00:00:00Z")}, "already has"},
		"outside period":             {[]dealExecutionRecord{row("a", "2026-10-05T00:00:00Z", "succeeded")}, nil, "outside the period"},
		"no such row":                {[]dealExecutionRecord{other}, nil, "no row"},
		"duplicate id":               {[]dealExecutionRecord{row("a", noon, "succeeded"), row("a", noon, "failed")}, nil, "two rows"},
	} {
		_, earlier, err := foundLaterRow(c.records, nil, c.steps, from, to, 30*time.Minute, "a")
		if (earlier != nil) != (c.refused == "noted") {
			t.Errorf("%s: earlier check %v", name, earlier)
		}
		if c.refused == "noted" {
			c.refused = ""
		}
		if c.refused == "" && err != nil || c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)) {
			t.Errorf("%s: %v", name, err)
		}
		for _, s := range c.steps {
			if s.used {
				t.Errorf("%s: the caller's step was marked used", name)
			}
		}
	}
}

func TestAuditHostListsDeclinedAndExpiredAsFailedAttempts(t *testing.T) {
	var records []dealExecutionRecord
	for i, status := range []string{"declined", "expired"} {
		r := dealExecutionRecord{ID: status, At: "2026-10-03T12:00:00Z", Tool: "t", Action: "pay", Status: status}
		if err := r.validate(); err != nil {
			t.Fatal(i, err)
		}
		records = append(records, r)
	}
	out := auditHostActions(records, nil, nil, foundAt("2026-10-03T00:00:00Z"), foundAt("2026-10-04T00:00:00Z"), time.Minute)
	if len(out["failed_attempts"].([]map[string]any)) != 2 || len(out["unrecorded"].([]map[string]any)) != 0 {
		t.Errorf("%v", out)
	}
}

var foundPageText = regexp.MustCompile(`<(h1|p)>(.*?)</(?:h1|p)>`)

// foundPageWords is the title and every line a page shows, in order, unescaped.
func foundPageWords(page string) []string {
	var words []string
	for _, m := range foundPageText.FindAllStringSubmatch(page, -1) {
		words = append(words, html.UnescapeString(m[2]))
	}
	return words
}

// assertFoundPage checks that a page says the card and nothing else, runs and
// fetches nothing, and does not pass for a checked receipt.
func assertFoundPage(t *testing.T, page string, card foundCard) {
	t.Helper()
	want := append(append([]string{card.Title}, card.Lines...), card.Details...)
	assert.Equal(t, want, foundPageWords(page))
	assert.Contains(t, page, "<title>"+html.EscapeString(card.Title)+"</title>")
	assert.Contains(t, card.Title, "found later")
	assert.Contains(t, page, "default-src 'none'")
	lower := strings.ToLower(page)
	for _, no := range []string{"<script", "<link", "<img", "<iframe", "<object", "<a ", "<form", "src=", "href=", "url(", "@import", "http://", "https://",
		"verified", "receipt", "seal", "✓", "✔", "✅"} {
		assert.NotContains(t, lower, no)
	}
}

func TestFoundLaterPageSaysTheCard(t *testing.T) {
	for _, source := range []string{foundSourceMuse, foundSourceGoose} {
		for _, observed := range []string{"approval", "action"} {
			if source == foundSourceMuse && observed == "action" {
				continue
			}
			for _, status := range []string{"succeeded", "failed", "declined", "expired", "unknown"} {
				full := testFoundRecord(source, observed, status, "ceiling")
				bare := full
				bare.MerchantDomain, bare.AmountMinor, bare.AmountKind, bare.Currency = "", nil, "", ""
				for _, r := range []foundRecord{full, bare} {
					require.NoError(t, r.validate())
					page, err := foundPageHTML(r.card())
					require.NoError(t, err)
					assertFoundPage(t, string(page), r.card())
					words := foundPageWords(string(page))
					assert.Contains(t, words, "Item: not known")
					if r.MerchantDomain == "" {
						assert.Contains(t, words, "Shop: not known")
						assert.Contains(t, words, "Amount not known")
					}
				}
			}
		}
	}
}

// What a row or the store gives is text on the page, never markup.
func TestFoundLaterPageEscapes(t *testing.T) {
	const hostile = `<script src="https://x.example/a.js">alert(1)</script>`
	r := testFoundRecord(foundSourceMuse, "approval", "unknown", "ceiling")
	r.SourceID = hostile
	page, err := foundPageHTML(r.card())
	require.NoError(t, err)
	assert.NotContains(t, string(page), "<script")
	assert.Contains(t, string(page), "&lt;script src=&#34;https://x.example/a.js&#34;&gt;")
	assert.Equal(t, "Muse's id: "+hostile, foundPageWords(string(page))[len(r.card().Lines)+1])
}
