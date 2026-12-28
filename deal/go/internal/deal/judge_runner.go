package deal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The runner of a pack's judged rows (actionstate#3977). A judged row can only
// turn a pass into a question to the person: it never allows and never refuses.
// It passes only on the judge's explicit "does not commit"; any other answer,
// or none, asks. No pack the Go engine loads
// has a judged row yet, and deal check does not call this yet.

// judgeTimeout is how long one answer may take where the pin names no time.
const judgeTimeout = 3 * time.Second

// judgePin is the judge command a profile pins: run only while its bytes have
// this SHA-256.
type judgePin struct {
	Command []string
	SHA256  string
	Timeout time.Duration
}

type judgedRow struct {
	ID       string
	Question string
}

const (
	judgedAsked    = "asked"
	judgedPassed   = "passed"
	judgedNoAnswer = "no_answer"
)

// judgedResult is one row's answer. Every outcome but judgedPassed asks the
// person.
type judgedResult struct {
	Rule        string
	Outcome     string
	Cause       string   // no_answer only
	Answer      string   // what the judge said, where it said anything readable
	Probability *float64 // nil where the judge reports none
	CommitsTo   string   // the judge's words, shown to the person as the judge's
	JudgeSHA256 string
}

// judgeRows asks the pinned judge each row's question about message. With no
// row nothing is run and the result is nil.
func judgeRows(ctx context.Context, pin judgePin, rows []judgedRow, message string) []judgedResult {
	var results []judgedResult
	for _, row := range rows {
		r := judgeRow(ctx, pin, row, message)
		r.Rule, r.JudgeSHA256 = row.ID, pin.SHA256
		results = append(results, r)
	}
	return results
}

func judgeRow(ctx context.Context, pin judgePin, row judgedRow, message string) judgedResult {
	none := func(cause string) judgedResult { return judgedResult{Outcome: judgedNoAnswer, Cause: cause} }
	if len(pin.Command) == 0 {
		return none("not_configured")
	}
	copied, sum, cleanup, err := privateExecutableCopy(pin.Command[0])
	defer cleanup()
	switch {
	case err != nil:
		return none("judge_unavailable")
	case sum != pin.SHA256:
		return none("judge_changed")
	}
	input, err := json.Marshal(map[string]string{"question": row.Question, "message": message})
	if err != nil {
		return none("judge_unavailable")
	}
	timeout := pin.Timeout
	if timeout <= 0 {
		timeout = judgeTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, copied, pin.Command[1:]...)
	// Nothing else of the environment: the judge reads its own key file.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	cmd.Stdin = bytes.NewReader(input)
	var stdout bytes.Buffer
	cmd.Stdout = &limitedWriter{w: &stdout, n: cli.RulesMaxOutput}
	cli.KillGroupOnCancel(cmd)
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	switch {
	case ctx.Err() != nil:
		return none("timeout")
	case err != nil:
		return none("failed")
	}
	a, err := parseJudgeAnswer(stdout.Bytes())
	if err != nil {
		return none("unreadable")
	}
	r := judgedResult{Outcome: judgedAsked, Answer: a.Answer, Probability: a.Probability, CommitsTo: a.CommitsTo}
	if a.Answer == "no" {
		r.Outcome = judgedPassed
	}
	return r
}

type judgeAnswer struct {
	Answer      string   `json:"answer"`
	Probability *float64 `json:"probability"`
	CommitsTo   string   `json:"commits_to"`
}

// parseJudgeAnswer reads exactly one object: yes or no, with a probability
// from 0 to 1 where the judge reports one.
func parseJudgeAnswer(out []byte) (judgeAnswer, error) {
	var a judgeAnswer
	d := json.NewDecoder(bytes.NewReader(out))
	d.DisallowUnknownFields()
	if err := d.Decode(&a); err != nil {
		return a, err
	}
	if _, err := d.Token(); err != io.EOF {
		return a, errors.New("more than one value")
	}
	if a.Answer != "yes" && a.Answer != "no" {
		return a, errors.New("the answer is not yes or no")
	}
	if a.Probability != nil && (*a.Probability < 0 || *a.Probability > 1) {
		return a, errors.New("a probability outside 0 to 1")
	}
	a.CommitsTo = strings.TrimSpace(a.CommitsTo)
	return a, nil
}
