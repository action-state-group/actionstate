package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/actionstate/engine/go/guard/external"
)

const (
	inputFailure = `{"spec_version":"capsule-cli-result/v1","requirement":"input","reason":"Something in the request was not right.",` +
		`"retryable":false,"available_actions":[],"error_class":"invalid_input"}` + "\n"
	ownFailure = `{"spec_version":"capsule-cli-result/v1","requirement":"other",` +
		`"reason":"That step didn't finish. I'll check what happened before I try it again.",` +
		`"retryable":false,"available_actions":[],"error_class":"operation_failed"}` + "\n"
)

// Every command's exit 2 prints exactly the input failure object and keeps its
// one stderr line.
func TestEveryCommandFailsWithTheObject(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"nothing"},
		{"admission", "evaluate"},
		{"admission", "validate", "--pack", "no-such-file"},
		{"admission", "pack"},
		{"guard", "check", "--no-such-flag"},
		{"guard", "check"},
		{"outcomes", "check"},
		{"pack", "validate"},
		{"pack", "validate", "no-such-file"},
		{"pack", "compile", "no-such-file", "--out", "x"},
	} {
		var out, errs bytes.Buffer
		code := run(args, strings.NewReader("{}"), &out, &errs)
		if code != exitUnusable || out.String() != inputFailure || strings.Count(strings.TrimSpace(errs.String()), "\n") != 0 || errs.Len() == 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out.String(), errs.String())
		}
	}
}

// A step of the engine's own that fails is not the caller's input.
func TestAFailedOwnStepIsOperationFailed(t *testing.T) {
	for _, args := range [][]string{{"guard", "check"}, {"outcomes", "check"},
		{"admission", "evaluate", "--pack", filepath.Join(vectorDir, "admission-retail-1.0.0", "pack-definition.json")}} {
		var out, errs bytes.Buffer
		code := run(args, iotest.ErrReader(io.ErrUnexpectedEOF), &out, &errs)
		if code != exitUnusable || out.String() != ownFailure || !strings.Contains(errs.String(), io.ErrUnexpectedEOF.Error()) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out.String(), errs.String())
		}
	}
	var out bytes.Buffer
	writeFailure(&out, errors.Join(external.ErrDefect))
	if out.String() != ownFailure {
		t.Errorf("a checker's defect: %q", out.String())
	}
}

// shortOnce takes n bytes of the first write and fails it, then takes the rest.
type shortOnce struct {
	n, writes int
	got       bytes.Buffer
}

func (w *shortOnce) Write(p []byte) (int, error) {
	w.writes++
	if w.writes > 1 {
		return w.got.Write(p)
	}
	k := min(len(p), w.n)
	w.got.Write(p[:k])
	return k, io.ErrShortWrite
}

// Output that fails part way takes no second object; output that never began
// gets the operation_failed one only if a later write reaches the reader.
func TestAFailedWriteAppendsNothingToHalfAnAnswer(t *testing.T) {
	pack := []string{"admission", "validate", "--pack", filepath.Join(vectorDir, "admission-retail-1.0.0", "pack-definition.json")}
	var errs bytes.Buffer
	half := &shortOnce{n: 10}
	if code := run(pack, strings.NewReader(""), half, &errs); code != exitUnusable || half.writes != 1 || half.got.Len() != 10 {
		t.Errorf("exit %d, %d writes, stdout %q, stderr %q", code, half.writes, half.got.String(), errs.String())
	}
	once := &failOnce{}
	if code := run(pack, strings.NewReader(""), once, &errs); code != exitUnusable || once.got.String() != ownFailure {
		t.Errorf("exit %d, stdout %q", code, once.got.String())
	}
}

// failOnce refuses the first write whole and takes the rest.
type failOnce struct {
	failed bool
	got    bytes.Buffer
}

func (w *failOnce) Write(p []byte) (int, error) {
	if !w.failed {
		w.failed = true
		return 0, io.ErrShortWrite
	}
	return w.got.Write(p)
}

// A reader that has closed stdout still gets exit 2 and the stderr line, not a
// SIGPIPE death.
func TestAClosedStdoutKeepsExit2(t *testing.T) {
	if os.Getenv("CAPSULE_ENGINE_TEST_MAIN") == "1" {
		os.Args = []string{"capsule-engine", "guard", "check", "--no-such-flag"}
		main()
		return
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	defer w.Close()
	var errs bytes.Buffer
	cmd := exec.Command(os.Args[0], "-test.run=^TestAClosedStdoutKeepsExit2$")
	cmd.Env = append(os.Environ(), "CAPSULE_ENGINE_TEST_MAIN=1")
	cmd.Stdout, cmd.Stderr = w, &errs
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != exitUnusable || !strings.Contains(errs.String(), "usage") {
		t.Errorf("%v, stderr %q", err, errs.String())
	}
}

// A decision whose output cannot be built is the engine's own failure; refs
// the caller got wrong are not.
func TestEncodeMarksOnlyItsOwnFailures(t *testing.T) {
	var own ownStep
	huge := int64(1 << 60)
	unbuildable := admission.Decision{Rows: []admission.RowResult{{Count: &huge}}}
	if _, err := encode(unbuildable, nil); !errors.As(err, &own) {
		t.Errorf("a value JCS refuses: %v", err)
	}
	if _, err := encode(admission.Decision{}, &admission.AdmitRefs{Asks: []string{"not a digest"}}); err == nil || errors.As(err, &own) {
		t.Errorf("refused refs: %v", err)
	}
}

// A compiled pack that cannot be written is the engine's own failure.
func TestACompileThatCannotWriteIsOperationFailed(t *testing.T) {
	source, err := filepath.Abs("../../../../packs/inference-deals/pack-source.yaml")
	if err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(t.TempDir(), "capsulectl") // the pack's report cards, as in TestPackCommands
	if err := os.WriteFile(stub, []byte("#!/bin/sh\necho '{\"cards\":[\"settlement\"]}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAPSULECTL", stub)
	t.Chdir(t.TempDir())
	if err := os.Mkdir("a", 0o500); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	code := run([]string{"pack", "compile", source, "--out", "a/b"}, strings.NewReader(""), &out, &errs)
	if code != exitUnusable || out.String() != ownFailure {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errs.String())
	}
}

// The strings are the ones of python/evidencebook/failure.py.
func TestTheObjectSaysWhatThePythonSurfacesSay(t *testing.T) {
	src, err := os.ReadFile("../../../../python/evidencebook/failure.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"input": (None, "invalid_input", "input", "Something in the request was not right.", False)`,
		`_OTHER = "That step didn't finish. I'll check what happened before I try it again."`,
		`"other": (None, "operation_failed", "other", _OTHER, False)`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("failure.py no longer has %s", want)
		}
	}
}
