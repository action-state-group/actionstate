package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/signal"
	"syscall"

	"github.com/action-state-group/actionstate/engine/go/guard/external"
	"github.com/action-state-group/actionstate/engine/go/pack"
)

// ownStep is a failure of the engine's own step (reading stdin, writing its
// output, drawing a nonce), as against a command line, pack or input it
// refuses. Its message is the wrapped error's.
type ownStep struct{ error }

func (e ownStep) Unwrap() error { return e.error }

// failed marks err as a failure of the engine's own step; nil stays nil.
func failed(err error) error {
	if err == nil {
		return nil
	}
	return ownStep{err}
}

// counted is a writer that remembers how much reached it.
type counted struct {
	w io.Writer
	n int
}

func (c *counted) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += n
	return n, err
}

// failureObject is the capsule-cli-result/v1 object exit 2 prints on stdout
// (actionstate#3141). Every string is fixed, the ones of
// python/evidencebook/failure.py: none comes from the error or the request.
type failureObject struct {
	SpecVersion      string     `json:"spec_version"`
	Requirement      string     `json:"requirement"`
	Reason           string     `json:"reason"`
	Retryable        bool       `json:"retryable"`
	AvailableActions []struct{} `json:"available_actions"`
	ErrorClass       string     `json:"error_class"`
}

// refusedInput is the object for what a command was given.
func refusedInput() failureObject {
	return failureObject{SpecVersion: "capsule-cli-result/v1", AvailableActions: []struct{}{},
		Requirement: "input", ErrorClass: "invalid_input", Reason: "Something in the request was not right."}
}

// refusalJSON is pack.ValidationJSON's refusal with the failure object's members
// in the same object, as compiler/pack_compile.py prints it (actionstate#3181).
func refusalJSON(issues []string) ([]byte, error) {
	members, err := json.MarshalIndent(refusedInput(), "", "  ")
	if err != nil {
		return nil, err
	}
	out := bytes.TrimSuffix(pack.ValidationJSON(issues), []byte("\n}\n"))
	out = append(append(out, ','), members[1:]...)
	return append(out, '\n'), nil
}

func writeFailure(stdout io.Writer, err error) {
	o := refusedInput()
	var own ownStep
	if errors.As(err, &own) || errors.Is(err, external.ErrDefect) {
		o.Requirement, o.ErrorClass = "other", "operation_failed"
		o.Reason = "That step didn't finish. I'll check what happened before I try it again."
	}
	// The status and the stderr line stand if stdout cannot be written: a reader
	// that closed the pipe must not turn exit 2 into death by SIGPIPE.
	signal.Ignore(syscall.SIGPIPE)
	_ = json.NewEncoder(stdout).Encode(o)
}
