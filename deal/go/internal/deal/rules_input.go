// SPDX-License-Identifier: Apache-2.0

// What a deal check's rules checker read, kept for `deal rules-result`
// (evidencebook#1379). The payment path takes one append more than before, and
// nothing here can fail a check: a check whose input could not be kept is
// sealed as an ordinary verdict, without rules_input.

package deal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/action-state-group/actionstate/deal/go/agentact"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// rulesFileMax is the most bytes of a named file that are kept.
const rulesFileMax = 1 << 20

var errRulesFileLarge = errors.New("the file is larger than 1 MiB")

// keptArguments are the arguments a run is given and what it reads, when the
// pin is a check agentact.ParseGuardCheck supports: each file the arguments name is read once
// and the run is handed a private copy in dir, so the bytes kept are the bytes
// it read. Anything else (another pin, a file that cannot be read or copied)
// gives the original arguments and nothing kept.
func keptArguments(arguments []string, dir string, input []byte) ([]string, *agentact.RulesInput) {
	invocation, err := agentact.ParseGuardCheck(arguments)
	if err != nil {
		return arguments, nil
	}
	kept := &agentact.RulesInput{Input: input, Arguments: slices.Clone(arguments)}
	if invocation.Limits == "" {
		return arguments, kept
	}
	content, err := readRulesFile(invocation.Limits)
	if err != nil {
		return arguments, nil
	}
	// A new name: dir also holds the copy of the checker that is about to run.
	copied, err := writeTempCopy(dir, content)
	if err != nil {
		return arguments, nil
	}
	kept.Files = []agentact.RulesInputFile{{Flag: agentact.LimitsFlag, Bytes: content}}
	return withLimitsPath(arguments, invocation.Subcommand, copied), kept
}

func writeTempCopy(dir string, content []byte) (string, error) {
	f, err := os.CreateTemp(dir, "limits-*.json")
	if err != nil {
		return "", err
	}
	_, err = f.Write(content)
	return f.Name(), errors.Join(err, f.Close())
}

// withLimitsPath is a parsed check's arguments, whose flags start at from,
// with every value of its --limits flag replaced by path.
func withLimitsPath(arguments []string, from int, path string) []string {
	out := slices.Clone(arguments)
	for i := from; i < len(out); i++ {
		name, _, joined := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(out[i], "-"), "-"), "=")
		switch {
		case name == "limits" && joined:
			out[i] = agentact.LimitsFlag + "=" + path
		case name == "limits":
			i++
			out[i] = path
		case !joined:
			i++ // the other flag's value
		}
	}
	return out
}

// rulesFileWait is the most time the pre-read is given: the check holds the
// deal's lock while it waits, and a file system that does not answer must not
// hold it. The checker then reads the file itself, under its own timeout.
var rulesFileWait = 2 * time.Second // a test lengthens it

func readRulesFile(path string) ([]byte, error) {
	type read struct {
		content []byte
		err     error
	}
	done := make(chan read, 1)
	// Taken here: an abandoned read outlives the call.
	readFile := readNamedFile
	go func() {
		content, err := readFile(path)
		done <- read{content, err}
	}()
	select {
	case r := <-done:
		return r.content, r.err
	case <-time.After(rulesFileWait):
		return nil, errors.New("the file did not read in time")
	}
}

// readNamedFile is a test hook: a read that is slow to answer.
var readNamedFile = readRegularFile

// readRegularFile reads a file of at most rulesFileMax bytes. It never waits:
// a pipe or a device is refused, so only the checker, under its timeout, can
// block on one.
func readRegularFile(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if info.Size() > rulesFileMax {
		return nil, errRulesFileLarge
	}
	content, err := io.ReadAll(io.LimitReader(f, rulesFileMax+1))
	if err == nil && len(content) > rulesFileMax {
		err = errRulesFileLarge // it grew
	}
	return content, err
}

// sealRulesInput appends in to the deal's rules book and returns the record's
// id, or "" when it could not: the verdict then names no input, and the check
// has no Result. The append takes no report lock, so a Result being sealed on
// the same book never holds a check.
func (s *dealSession) sealRulesInput(ctx context.Context, dealID string, in agentact.RulesInput) string {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return ""
	}
	in.DealID, in.Nonce = dealID, hex.EncodeToString(nonce[:])
	if rulesInputSealing(&in) != nil {
		return ""
	}
	payload, err := in.Encode()
	if err != nil {
		return ""
	}
	book, err := s.shelf.Open(ctx, dealRulesLogID(dealID))
	if err != nil {
		return ""
	}
	record, err := book.Append(ctx, evidencebook.Entry{RecordType: agentact.RulesInputRecordType, EpistemicType: evidencebook.ProducerClaim, Payloads: [][]byte{payload}})
	if err != nil {
		return ""
	}
	return record.RecordID
}

// rulesInputSealing is a test hook: the input about to be sealed, or an error
// for one that cannot be.
var rulesInputSealing = func(*agentact.RulesInput) error { return nil }
