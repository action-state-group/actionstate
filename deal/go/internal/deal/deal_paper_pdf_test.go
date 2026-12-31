package deal

import (
	"bytes"
	"encoding/base64"
	"fmt"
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
	f.Fuzz(func(_ *testing.T, raw []byte) { pdfText(raw) })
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
