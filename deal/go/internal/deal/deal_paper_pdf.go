package deal

import (
	"bytes"
	"errors"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

// The limits of reading a PDF the other side sent.
const (
	maxPDFOctets = maxPaperOctets
	maxPDFPages  = 20
	maxPDFText   = 1 << 20
)

// pdfTimeout is the longest a PDF is read for.
var pdfTimeout = 5 * time.Second

// pdfText is the text layer of a PDF, and whether it was read: every page of
// it, within the limits. An encrypted file, a page with no text (a scan) and
// anything the reader cannot follow are not read. The text layer is not what
// the page shows, so it can show a difference and never that something is the
// same.
func pdfText(raw []byte) (string, bool) {
	if len(raw) > maxPDFOctets {
		return "", false
	}
	done := make(chan string, 1)
	// The reader is given a file that may be built to break it: on its own
	// goroutine, so a panic or a loop ends here.
	go func() {
		text := ""
		defer func() {
			if recover() != nil {
				text = ""
			}
			done <- text
		}()
		read, err := extractPDF(raw)
		if err == nil {
			text = read
		}
	}()
	select {
	case text := <-done:
		return text, text != ""
	case <-time.After(pdfTimeout):
		return "", false
	}
}

var errPDFNotRead = errors.New("this PDF's text was not read")

func extractPDF(raw []byte) (string, error) {
	r, err := pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	pages := r.NumPage()
	if pages < 1 || pages > maxPDFPages || !r.Trailer().Key("Encrypt").IsNull() {
		return "", errPDFNotRead
	}
	var all strings.Builder
	for n := 1; n <= pages; n++ {
		text, err := r.Page(n).GetPlainText(nil)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(text) == "" || all.Len()+len(text) > maxPDFText {
			return "", errPDFNotRead
		}
		all.WriteString(text)
		all.WriteByte('\n')
	}
	return all.String(), nil
}
