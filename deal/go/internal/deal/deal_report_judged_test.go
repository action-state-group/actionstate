package deal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const judgedPackJSON = `{"contract_ref":"asg/everyday-rules@0.2.0","clauses":[{"id":"a.one","label":"One"},{"id":"a.two","label":"Two"},{"id":"a.three","label":"Three"}]}`

func judgedBundle() map[string]interface{} {
	return map[string]interface{}{"records": []interface{}{map[string]interface{}{"capsule_id": "abc"}}, "extensions": map[string]interface{}{
		"x-deal-report/v0": map[string]interface{}{"agent_input": map[string]interface{}{"settled": true}}}}
}

func judgedClaim(id, tier, record, extra string) string {
	return `{"requirement_ref":"` + id + `","contract_ref":"asg/everyday-rules@0.2.0","tier":"` + tier + `","verdict":"met","evidence":[{"digest":"` + record + `"}]` + extra + `}`
}

func TestAJudgedRowIsNamedByWhoAnsweredIt(t *testing.T) {
	b := judgedBundle()
	result := `{"claims":[` + judgedClaim("a.one", "judged", "abc", `,"x-judge-pin":{"pin_digest":"d","pin":{"model_id":"claude-cli:m"}}`) +
		`,` + judgedClaim("a.two", "recomputed", "abc", "") + `,` + judgedClaim("a.three", "judged", "abc", `,"x-judge-pin":{"pin_digest":"d","rule_id":"3"}`) + `]}`
	section, err := judgedSection(b, []byte(result), []byte(judgedPackJSON))
	require.NoError(t, err)
	assert.Equal(t, "claude-cli:m", section["model"])
	by := []string{}
	for _, row := range section["rows"].([]interface{}) {
		by = append(by, row.(map[string]interface{})["answered_by"].(string))
	}
	assert.Equal(t, []string{judgedByModel, judgedByCode, judgedByNone}, by)
}

func TestJudgedRowsOfAnotherBundleOrPackAreRefused(t *testing.T) {
	for name, result := range map[string]string{
		"another bundle": `{"claims":[` + judgedClaim("a.one", "judged", "other", "") + `]}`,
		"another row":    `{"claims":[` + judgedClaim("a.nine", "judged", "abc", "") + `]}`,
		"no claims":      `{"claims":[]}`,
		"two models": `{"claims":[` + judgedClaim("a.one", "judged", "abc", `,"x-judge-pin":{"pin_digest":"d","pin":{"model_id":"m1"}}`) +
			`,` + judgedClaim("a.two", "judged", "abc", `,"x-judge-pin":{"pin_digest":"e","pin":{"model_id":"m2"}}`) + `]}`,
		"not json": `x`,
	} {
		section, err := judgedSection(judgedBundle(), []byte(result), []byte(judgedPackJSON))
		assert.Error(t, err, name)
		assert.Nil(t, section, name)
	}
}

func TestNothingIsAttachedToAnOpenDeal(t *testing.T) {
	b := map[string]interface{}{"records": []interface{}{map[string]interface{}{"capsule_id": "abc"}}, "extensions": map[string]interface{}{}}
	_, err := judgedSection(b, []byte(`{"claims":[`+judgedClaim("a.one", "judged", "abc", "")+`]}`), []byte(judgedPackJSON))
	assert.ErrorContains(t, err, "settled")
}

func TestTheJudgedSectionIsOnYourOwnPageOnly(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	file := filepath.Join(t.TempDir(), "keep.bundle.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", file)
	bundle, err := os.ReadFile(file)
	require.NoError(t, err)
	judged := map[string]interface{}{"model": "claude-cli:m", "rows": []interface{}{}, "same_book": true}
	for own, want := range map[bool]bool{true: true, false: false} {
		page, err := v1ReportPageJudged(t.Context(), judged, nil, bundle, "capsulectl deal verify --bundle keep.json", nil, "", nil, false, own, nil, false, nil)
		require.NoError(t, err)
		assert.Equal(t, want, strings.Contains(string(page), `"judged":{`), "own %v", own)
		// What the page's own check answered goes with it, and the book answer as given.
		for _, said := range []string{`"records":"valid"`, `"same_book":true`} {
			assert.Equal(t, want, strings.Contains(string(page), said), "own %v %s", own, said)
		}
	}
}

func TestTheSectionSaysWhetherTheResultNamesThisCopysBook(t *testing.T) {
	book := map[string]interface{}{"deal_id": "d"}
	b := judgedBundle()
	b["extensions"].(map[string]interface{})["x-deal-v1"] = map[string]interface{}{"book": book}
	digest, err := canonical.JSONDigest(book)
	require.NoError(t, err)
	for named, want := range map[string]bool{`,"x-judged-book":"` + digest + `"`: true, `,"x-judged-book":"00"`: false, "": false} {
		section, err := judgedSection(b, []byte(`{"claims":[`+judgedClaim("a.one", "judged", "abc", named)+`]}`), []byte(judgedPackJSON))
		require.NoError(t, err)
		assert.Equal(t, want, section["same_book"], named)
	}
}
