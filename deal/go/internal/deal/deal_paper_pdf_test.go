package deal

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makePDF is a PDF with one page for each text.
func makePDF(pages ...string) []byte {
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"}
	var kids []string
	for _, text := range pages {
		stream := ""
		if text != "" {
			stream = "BT /F1 12 Tf 72 700 Td (" + text + ") Tj ET"
		}
		page := len(objects) + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", page+1),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids))
	return pdfOf(objects...)
}

// pdfOf is a PDF of objects, numbered from 1, the first its catalog.
func pdfOf(objects ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, at := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", at)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

func TestAPDFsTextLayerIsReadWholeOrNot(t *testing.T) {
	text, ok := pdfText(makePDF("Account 99998888", "Thank you"))
	require.True(t, ok)
	assert.Contains(t, text, "99998888")
	whole := makePDF("Account 99998888")
	for name, raw := range map[string][]byte{
		"a page with no text": makePDF("Account 99998888", ""),
		"too many pages":      makePDF(strings.Split(strings.Repeat("x ", maxPDFPages+1), " ")[:maxPDFPages+1]...),
		"cut off":             whole[:len(whole)/2],
		"not a PDF":           []byte("%PDF-1.7 ..."),
		"encrypted":           bytes.Replace(whole, []byte("/Root 1 0 R"), []byte("/Root 1 0 R /Encrypt 3 0 R"), 1),
		"too large":           append(makePDF("x"), make([]byte, maxPDFOctets)...),
	} {
		_, ok := pdfText(raw)
		assert.False(t, ok, name)
	}
	was := pdfTimeout
	pdfTimeout = time.Nanosecond
	t.Cleanup(func() { pdfTimeout = was })
	_, ok = pdfText(whole)
	assert.False(t, ok, "out of time")
}

// A broken file is never a crash. CI runs the seeds only.
func FuzzPDFText(f *testing.F) {
	f.Add(makePDF("Account 99998888"))
	f.Add([]byte("%PDF-1.7\n1 0 obj << >> endobj"))
	f.Fuzz(func(_ *testing.T, raw []byte) {
		defer func() { _ = recover() }() // the child's end, in a run
		_, _ = extractPDF(raw)
	})
}

// A PDF's text can show a difference; it never says something is the same, and
// a payment is asked about either way.
func TestAPDFNeverSaysSame(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "11112222"}`))
	ask := func(text string) map[string]any {
		return dealRun(t, "check", "--paper", paperFile(t, string(makePDF(text))), "--about-to", "agree", "--deal", h.dealID)
	}
	other := ask("Account 99998888")
	assert.Equal(t, "differs", other["answer"], "%v", other)
	agreed := ask("Account 11112222")
	assert.Equal(t, "reading_fits_paper_not_checked", agreed["answer"], "%v", agreed)
	assert.NotContains(t, fmt.Sprint(agreed["fields"]), "same_as_agreed")
	assert.Contains(t, fmt.Sprint(agreed["why"]), "text layer")
}

// One mail with a PDF attached is one call: the PDF's difference is found, and
// nothing of such a mail is said to be the same.
func TestAMailWithAPDFIsOneCall(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "11112222"}`))
	ask := func(account string) map[string]any {
		mail := "From: a@shop.example\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nAccount 11112222\r\n" +
			"--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
			base64.StdEncoding.EncodeToString(makePDF("Account "+account)) + "\r\n--b--\r\n"
		return dealRun(t, "check", "--paper", paperFile(t, mail), "--about-to", "agree", "--deal", h.dealID)
	}
	other := ask("99998888")
	assert.Equal(t, "differs", other["answer"], "%v", other)
	agreed := ask("11112222")
	assert.NotContains(t, fmt.Sprint(agreed["fields"]), "same_as_agreed")
	got := readPaperText("m.eml", []byte("From: a@shop.example\r\nContent-Type: application/pdf\r\n\r\n%PDF-broken"))
	assert.Positive(t, got.attached)
}

// onePage is a one-page PDF with font and content, and more streams from
// object 6.
func onePage(font, content string, more ...string) []byte {
	stream := func(s string) string { return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(s), s) }
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", font, stream(content)}
	for _, m := range more {
		objects = append(objects, stream(m))
	}
	return pdfOf(objects...)
}

// A small file that exhausts memory ends the child, not the command: the paper
// is recorded as not read and the payment asks.
func TestAPDFThatExhaustsMemoryIsStillAskedAbout(t *testing.T) {
	cmap := "1 begincodespacerange <00> <ff> endcodespacerange 1 beginbfchar <01> <" +
		strings.Repeat("0041", 1<<18) + "> endbfchar"
	raw := onePage("<< /Type /Font /ToUnicode 6 0 R >>", "BT /F1 12 Tf <"+strings.Repeat("01", 1<<20)+"> Tj ET", cmap)
	require.Less(t, len(raw), maxPDFOctets)
	_, ok := pdfText(raw)
	require.False(t, ok)
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "11112222"}`))
	got := dealRun(t, "check", "--paper", paperFile(t, string(raw)), "--about-to", "agree", "--deal", h.dealID)
	assert.Equal(t, "reading_fits_paper_not_checked", got["answer"], "%v", got)
	paid := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"payment_ref":"`+v1LnHash+`"}`))
	assert.Equal(t, "pause", paid["verdict"], "%v", paid)
}

func TestPDFTextKeepsCellsAndPagesApart(t *testing.T) {
	const font = "<< /Type /Font /Encoding /WinAnsiEncoding >>"
	text, ok := pdfText(onePage(font, "BT /F1 12 Tf 72 700 Td (Account) Tj 100 0 Td (11112222) Tj 100 0 Td (12.50) Tj ET"))
	require.True(t, ok)
	accounts, _ := paperAccounts(text)
	assert.Equal(t, []string{"11112222"}, accounts)
	got := readPaperText("m.eml", append([]byte("From: a@shop.example\r\nContent-Type: application/pdf\r\n\r\n"), makePDF("Account 99998888")...))
	assert.True(t, got.readable && got.layer)
	_, ok = pdfText(bytes.Replace(makePDF("Thank you", "Account 99998888"), []byte("/Count 2"), []byte("/Count 1"), 1))
	assert.False(t, ok, "a page past the file's own count")
}

func TestAMailsPDFsAndAccountsAreCapped(t *testing.T) {
	mail := "From: a@shop.example\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n"
	for range 5 {
		mail += "--b\r\nContent-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
			base64.StdEncoding.EncodeToString([]byte("%PDF-broken")) + "\r\n"
	}
	assert.Equal(t, 5, readPaperText("m.eml", []byte(mail+"--b--\r\n")).attached)
	var b strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&b, "account %d\n", 100000+i)
	}
	accounts, others := paperAccounts(b.String())
	assert.Len(t, accounts, maxPaperAccounts)
	assert.True(t, others)
}

// The paper is written down before it is read: a command that ends during the
// reading still leaves the payment asking.
func TestAPaperIsWrittenDownBeforeItIsRead(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "11112222"}`))
	dealRun(t, "check", "--paper", paperFile(t, "Thank you for your order, we enjoyed helping you."), "--about-to", "agree", "--deal", h.dealID)
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), h.dealID)
		require.NoError(t, err)
		at := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Event.Evidence != nil && se.Event.Evidence.Paper != nil })
		require.GreaterOrEqual(t, at, 0)
		assert.Equal(t, paperArrived, events[at].Event.Evidence.Paper.Answer)
		cut, err := foldDeal(events[:at+1])
		require.NoError(t, err)
		assert.Len(t, cut.paperOpen, 1, "ended while reading")
		whole, err := foldDeal(events)
		require.NoError(t, err)
		assert.Empty(t, whole.paperOpen, "read, and it states neither")
	})
}
