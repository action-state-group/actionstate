// SPDX-License-Identifier: Apache-2.0

package judge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinReadReportSetAndReadHumanRatings(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(p, []byte(body), 0o600))
		return p
	}

	t.Run("readReportSet validates missing, bad JSON, empty case_id, missing fields, duplicate case_id, and valid", func(t *testing.T) {
		_, err := readReportSet(filepath.Join(dir, "missing.json"))
		require.Error(t, err)

		_, err = readReportSet(write("bad-rep.json", `{not json`))
		require.Error(t, err)

		_, err = readReportSet(write("empty-id-rep.json", `[{"case_id":"","judge_pin_digest":"p1","verdict":"met"}]`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "every report record requires a non-empty case_id")

		_, err = readReportSet(write("no-pin-rep.json", `[{"case_id":"c1","verdict":"met"}]`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "report record c1 requires a non-empty judge_pin_digest")

		_, err = readReportSet(write("no-verdict-rep.json", `[{"case_id":"c1","judge_pin_digest":"p1"}]`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "report record c1 requires a non-empty verdict")

		_, err = readReportSet(write("dup-rep.json", `[{"case_id":"c1","judge_pin_digest":"p1","verdict":"met"},{"case_id":"c1","judge_pin_digest":"p1","verdict":"not_met"}]`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate case_id in report set: c1")

		recs, err := readReportSet(write("ok-rep.json", `[{"case_id":"c1","judge_pin_digest":"p1","verdict":"met"},{"case_id":"c2","judge_pin_digest":"p1","verdict":"not_met"}]`))
		require.NoError(t, err)
		require.Len(t, recs, 2)
		assert.Equal(t, "c1", recs[0].CaseID)
		assert.Equal(t, "not_met", recs[1].Verdict)
	})

	t.Run("readHumanRatings validates missing, bad JSON, empty case_id, missing rating/agrees, duplicate case_id, and valid", func(t *testing.T) {
		_, err := readHumanRatings(filepath.Join(dir, "missing-hr.json"))
		require.Error(t, err)

		_, err = readHumanRatings(write("bad-hr.json", `{not json`))
		require.Error(t, err)

		_, err = readHumanRatings(write("empty-id-hr.json", `[{"case_id":"","rating":"met"}]`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "every human-rating record requires a non-empty case_id")

		_, err = readHumanRatings(write("empty-val-hr.json", `[{"case_id":"c1"}]`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "human-rating record c1 needs either agrees_with_judge or rating")

		_, err = readHumanRatings(write("dup-hr.json", `[{"case_id":"c1","rating":"met"},{"case_id":"c1","agrees_with_judge":true}]`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate case_id in human-rating set: c1")

		recs, err := readHumanRatings(write("ok-hr.json", `[{"case_id":"c1","rating":"met"},{"case_id":"c2","agrees_with_judge":false}]`))
		require.NoError(t, err)
		require.Len(t, recs, 2)
		assert.Equal(t, "met", recs[0].Rating)
		require.NotNil(t, recs[1].AgreesWithJudge)
		assert.False(t, *recs[1].AgreesWithJudge)
	})
}
