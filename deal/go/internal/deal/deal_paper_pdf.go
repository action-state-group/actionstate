package deal

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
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

// A PDF is read by this program run again as a child with this variable set:
// a file built to exhaust memory or the stack, or to loop, ends the child and
// never the command, so the paper is still recorded and asked about.
const (
	pdfChildEnv  = "CAPSULECTL_DEAL_PDF_TEXT"
	maxPDFHeap   = 384 << 20 // all the child holds, the stack with it
	maxPDFStack  = 64 << 20
	pdfHeapEvery = 5 * time.Millisecond
)

// RunPDFChild is that child: it reads a PDF on standard input, writes its text
// and exits. It returns at once in any other run; every main that runs these
// commands calls it first.
func RunPDFChild() {
	if os.Getenv(pdfChildEnv) != "1" {
		return
	}
	debug.SetMaxStack(maxPDFStack)
	go func() {
		var m runtime.MemStats
		for range time.Tick(pdfHeapEvery) {
			if runtime.ReadMemStats(&m); m.Sys-m.HeapReleased > maxPDFHeap {
				os.Exit(1)
			}
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxPDFOctets+1))
	if err != nil {
		os.Exit(1)
	}
	text, err := extractPDF(raw)
	if err != nil {
		os.Exit(1)
	}
	if _, err = os.Stdout.WriteString(text); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// pdfText is the text layer of a PDF, and whether it was read: every page of
// it, within the limits. An encrypted file, a page with no text (a scan) and
// anything the reader cannot follow are not read. The text layer is not what
// the page shows, so it can show a difference and never that something is the
// same.
func pdfText(raw []byte) (string, bool) {
	self, err := os.Executable()
	if err != nil || len(raw) > maxPDFOctets {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), pdfTimeout)
	defer cancel()
	child := exec.CommandContext(ctx, self)
	child.Env = []string{pdfChildEnv + "=1"}
	child.Stdin = bytes.NewReader(raw)
	child.WaitDelay = time.Second
	out := &cappedText{}
	child.Stdout = out
	if err := child.Run(); err != nil || out.Len() == 0 {
		return "", false
	}
	return out.String(), true
}

// cappedText is the child's output: more than a PDF's text may be ends it.
type cappedText struct{ strings.Builder }

func (t *cappedText) Write(b []byte) (int, error) {
	if t.Len()+len(b) > maxPDFText+maxPDFPages {
		return 0, errPDFNotRead
	}
	return t.Builder.Write(b)
}

var errPDFNotRead = errors.New("this PDF's text was not read")

// extractPDF reads in the child only: a fault in it is the child's end.
func extractPDF(raw []byte) (string, error) {
	r, err := pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	// The page count is the file's own word: a page past it is not skipped.
	pages := r.NumPage()
	if pages < 1 || pages > maxPDFPages || !r.Page(pages+1).V.IsNull() || !r.Trailer().Key("Encrypt").IsNull() {
		return "", errPDFNotRead
	}
	var all strings.Builder
	for n := 1; n <= pages; n++ {
		before := all.Len()
		if err := writePDFPage(&all, r.Page(n)); err != nil {
			return "", err
		}
		if strings.TrimSpace(all.String()[before:]) == "" {
			return "", errPDFNotRead
		}
		all.WriteByte('\n')
	}
	return all.String(), nil
}

// writePDFPage writes a page's text, keeping apart what the page sets apart:
// a new line where the text moves down, a bar where it moves along.
func writePDFPage(to *strings.Builder, page pdf.Page) error {
	contents := page.V.Key("Contents")
	if contents.IsNull() {
		return nil
	}
	var enc pdf.TextEncoding
	var err error
	y := 0.0
	write := func(s string) {
		if to.Len()+len(s) > maxPDFText {
			err = errPDFNotRead
			return
		}
		to.WriteString(s)
	}
	show := func(raw string) {
		if enc != nil {
			raw = enc.Decode(raw)
		}
		write(raw)
	}
	pdf.Interpret(contents, func(stk *pdf.Stack, op string) {
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		if err != nil {
			return
		}
		last := pdf.Value{}
		if len(args) > 0 {
			last = args[len(args)-1]
		}
		switch op {
		case "Tf":
			if len(args) == 2 {
				font := page.Font(args[0].Name())
				enc = font.Encoder()
			}
		case "T*":
			write("\n")
		case "Td", "TD":
			if len(args) == 2 && args[1].Float64() == 0 {
				write(" | ")
			} else {
				write("\n")
			}
		case "Tm":
			if len(args) == 6 && args[5].Float64() == y {
				write(" | ")
			} else if len(args) == 6 {
				y = args[5].Float64()
				write("\n")
			}
		case "Tj":
			show(last.RawString())
		case "'", `"`:
			write("\n")
			show(last.RawString())
		case "TJ":
			for i := 0; i < last.Len(); i++ {
				switch x := last.Index(i); {
				case x.Kind() == pdf.String:
					show(x.RawString())
				case x.Float64() < -200: // a gap as wide as a space
					write(" ")
				}
			}
		}
	})
	return err
}
