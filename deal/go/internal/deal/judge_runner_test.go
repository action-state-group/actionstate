package deal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeJudge writes a shell script as the judge and pins it.
func fakeJudge(t *testing.T, script string) judgePin {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake judge is a shell script")
	}
	// One test may pin several judges: each root joins the trusted ones.
	trusted := os.Getenv("CAPSULECTL_PLUGIN_ROOTS")
	root := pluginRoot(t)
	t.Setenv("CAPSULECTL_PLUGIN_ROOTS", root+string(os.PathListSeparator)+trusted)
	path := filepath.Join(root, "judge")
	body := []byte("#!/bin/sh\n" + script + "\n")
	require.NoError(t, os.WriteFile(path, body, 0o700))
	sum := sha256.Sum256(body)
	return judgePin{Command: []string{path}, SHA256: hex.EncodeToString(sum[:]), Timeout: 10 * time.Second}
}

func says(answer string) string { return "cat >/dev/null; printf '%s' '" + answer + "'" }

func TestJudgeRows(t *testing.T) {
	row := judgedRow{ID: "r14", Question: "Does this message commit the user?"}
	for name, c := range map[string]struct{ script, outcome, cause string }{
		"yes":             {says(`{"answer":"yes","probability":0.9,"commits_to":" Friday "}`), judgedAsked, ""},
		"no":              {says(`{"answer":"no"}`), judgedPassed, ""},
		"out of range":    {says(`{"answer":"no","probability":2}`), judgedNoAnswer, "unreadable"},
		"another answer":  {says(`{"answer":"fine"}`), judgedNoAnswer, "unreadable"},
		"unknown member":  {says(`{"answer":"no","allow":true}`), judgedNoAnswer, "unreadable"},
		"two answers":     {says(`{"answer":"no"}{"answer":"no"}`), judgedNoAnswer, "unreadable"},
		"says nothing":    {"cat >/dev/null", judgedNoAnswer, "unreadable"},
		"fails after yes": {says(`{"answer":"no"}`) + "; exit 1", judgedNoAnswer, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			got := judgeRows(context.Background(), fakeJudge(t, c.script), []judgedRow{row}, "I can do Friday")
			require.Len(t, got, 1)
			assert.Equal(t, c.outcome, got[0].Outcome)
			assert.Equal(t, c.cause, got[0].Cause)
			assert.Equal(t, "r14", got[0].Rule)
		})
	}
}

func TestJudgeRowsSendsTheQuestionAndTheMessageOnly(t *testing.T) {
	sent := filepath.Join(t.TempDir(), "sent")
	pin := fakeJudge(t, "cat >'"+sent+"'; printf '%s' '{\"answer\":\"no\"}'")
	got := judgeRows(context.Background(), pin, []judgedRow{{ID: "r14", Question: "q"}}, "m")
	require.Len(t, got, 1)
	assert.Nil(t, got[0].Probability, "none is invented")
	body, err := os.ReadFile(sent)
	require.NoError(t, err)
	assert.JSONEq(t, `{"question":"q","message":"m"}`, string(body))
}

func TestJudgeRowsNoAnswer(t *testing.T) {
	row := judgedRow{ID: "r14", Question: "q"}
	good := says(`{"answer":"no"}`)
	changed := fakeJudge(t, good)
	changed.SHA256 = hex.EncodeToString(make([]byte, sha256.Size))
	gone := fakeJudge(t, good)
	require.NoError(t, os.Remove(gone.Command[0]))
	slow := fakeJudge(t, "sleep 30; "+good)
	slow.Timeout = 100 * time.Millisecond
	for cause, pin := range map[string]judgePin{
		"not_configured": {}, "judge_changed": changed, "judge_unavailable": gone, "timeout": slow,
	} {
		got := judgeRows(context.Background(), pin, []judgedRow{row}, "m")
		require.Len(t, got, 1)
		assert.Equal(t, judgedNoAnswer, got[0].Outcome, cause)
		assert.Equal(t, cause, got[0].Cause)
	}
}

func TestJudgeRowsWithNoJudgedRowStartsNoJudge(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	pin := fakeJudge(t, "touch '"+marker+"'")
	assert.Nil(t, judgeRows(context.Background(), pin, nil, "m"))
	assert.NoFileExists(t, marker)
}
