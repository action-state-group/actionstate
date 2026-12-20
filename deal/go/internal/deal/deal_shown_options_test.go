package deal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func approvalWith(t *testing.T, check map[string]any, choice, shownOptions string) (map[string]any, error) {
	t.Helper()
	return approvalSaying(t, check, choice, "yes", shownOptions)
}

func approvalSaying(t *testing.T, check map[string]any, choice, said, shownOptions string) (map[string]any, error) {
	t.Helper()
	args := []string{"--profile", "deal", "deal", "note", "--deal", check["deal_id"].(string), "--kind", "approval",
		"--check", check["check_id"].(string), "--choice", choice, "--said", said}
	if shownOptions != "" {
		args = append(args, "--shown-options", shownOptions)
	}
	out, err := invoke(t, "", args...)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &m), out)
	return m, nil
}

// An approval seals the labels the host showed beside the card's option ids,
// each label resolving to an option the check offered (evidencebook#1569).
func TestAnApprovalSealsTheLabelsTheHostShowed(t *testing.T) {
	check := defenderShareCheck(t)
	offered := optionLabels(check)
	require.Len(t, offered, 2, "hold and share")
	_, err := approvalWith(t, check, "proceed", `{"hold":"Don't buy","proceed":"Buy anyway"}`)
	require.NoError(t, err)
	bodies := recordBodies(t, check["deal_id"].(string), "approval")
	require.Len(t, bodies, 1)
	shown := bodies[0]["shown_options"].(map[string]any)
	assert.Equal(t, map[string]any{"hold": "Don't buy", "proceed": "Buy anyway"}, shown)
	ids := map[string]bool{}
	for _, o := range check["options"].([]any) {
		ids[o.(map[string]any)["id"].(string)] = true
	}
	for id := range shown {
		assert.True(t, ids[id], "each shown label resolves to an option the check offered: %s", id)
	}
}

// Without --shown-options the record carries none: the card's labels are the
// default.
func TestAnApprovalWithNoShownOptionsSealsNone(t *testing.T) {
	check := defenderShareCheck(t)
	_, err := approvalWith(t, check, "proceed", "")
	require.NoError(t, err)
	assert.NotContains(t, recordBodies(t, check["deal_id"].(string), "approval")[0], "shown_options")
}

func TestShownOptionsAreHeldToWhatTheCheckOffered(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"a label for an option the check did not offer":  {`{"verify_contact":"Check first"}`, "keys are the option ids"},
		"the same label on two options":                  {`{"hold":"OK","proceed":"ok"}`, "the same label"},
		"an empty label":                                 {`{"hold":"  "}`, "empty or longer than 80"},
		"a label of 81 characters":                       {`{"hold":"` + strings.Repeat("é", 81) + `"}`, "empty or longer than 80"},
		"not an object":                                  {`["Buy anyway"]`, "JSON object of option id"},
		"an id written twice":                            {`{"proceed":"Don't buy","proceed":"Buy anyway"}`, "no id twice"},
		"an empty object":                                {`{}`, "JSON object of option id"},
		"null":                                           {`null`, "JSON object of option id"},
		"one label overriding to the other's card label": {`{"proceed":"Hold"}`, "the same label"},
		"something after the object":                     {`{"proceed":"Buy anyway"}]`, "JSON object of option id"},
		"a lone surrogate":                               {`{"proceed":"Buy \ud800"}`, "JSON object of option id"},
		"the mapping written the wrong way round":        {`{"Buy anyway":"proceed"}`, "keys are the option ids"},
	} {
		t.Run(name, func(t *testing.T) {
			check := defenderShareCheck(t)
			_, err := approvalWith(t, check, "proceed", tc.in)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.Empty(t, recordBodies(t, check["deal_id"].(string), "approval"), "nothing sealed")
		})
	}
	t.Run("an 80-character label", func(t *testing.T) {
		check := defenderShareCheck(t)
		_, err := approvalWith(t, check, "proceed", `{"proceed":"`+strings.Repeat("é", 80)+`"}`)
		assert.NoError(t, err)
	})
}

// The receipt says what the person chose in the words the host showed.
func TestTheReceiptNamesTheChoiceInTheHostsWords(t *testing.T) {
	check := defenderShareCheck(t)
	_, err := approvalWith(t, check, "proceed", `{"hold":"Don't buy","proceed":"Share anyway"}`)
	require.NoError(t, err)
	report := dealRun(t, "report", "--deal", check["deal_id"].(string))
	raw, err := json.Marshal(report)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "you chose Share anyway")
}

// The words of a tap are the label tapped: a label of 24 characters or more,
// the person's words and the record's shown label at once, is not read as a
// leak of the person's own words.
func TestATappedLongLabelSealsAsTheWordsAndTheShownLabel(t *testing.T) {
	check := defenderShareCheck(t)
	const label = "Yes, share my details now"
	_, err := approvalSaying(t, check, "proceed", label, `{"proceed":"`+label+`"}`)
	require.NoError(t, err)
	assert.Equal(t, label, recordBodies(t, check["deal_id"].(string), "approval")[0]["shown_options"].(map[string]any)["proceed"])
}

// An error names the options, never the label text, which has not been through
// the identifier scan.
func TestAShownOptionsErrorDoesNotEchoTheLabel(t *testing.T) {
	check := defenderShareCheck(t)
	_, err := approvalWith(t, check, "proceed", `{"hold":"call me at +1 415 555 0134","proceed":"CALL ME AT +1 415 555 0134"}`)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "555")
}

// What is sealed is what was given: a label with a leading space keeps it.
func TestAShownLabelIsSealedAsGiven(t *testing.T) {
	check := defenderShareCheck(t)
	_, err := approvalWith(t, check, "proceed", `{"proceed":" Share anyway"}`)
	require.NoError(t, err)
	assert.Equal(t, " Share anyway", recordBodies(t, check["deal_id"].(string), "approval")[0]["shown_options"].(map[string]any)["proceed"])
}

func TestAnAgentCardAnswerNamesTheShownLabelInTheReport(t *testing.T) {
	check := defenderShareCheck(t)
	_, err := approvalSaying(t, check, "proceed", "", `{"proceed":"Share anyway"}`)
	require.NoError(t, err)
	raw, err := json.Marshal(dealRun(t, "report", "--deal", check["deal_id"].(string)))
	require.NoError(t, err)
	assert.Contains(t, string(raw), "the card was answered Share anyway")
}

// --shown-options is refused on confirm_limits whatever its value, an empty
// one included, and nothing is sealed.
func TestShownOptionsAreRefusedOnConfirmLimitsEvenWhenEmpty(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"buy a fawn sticker, up to a dollar","max_total_minor":100,"allowed":["pay"]},
		"who":{"name":"eBay","domain":"ebay.com"},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	asked := note(t, id, "intent", `{"verbatim":"also cancel if needed","allowed":["pay","cancel"]}`)
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "approval", "--check", asked["capsule_id"].(string),
		"--choice", "confirm_limits", "--said", "yes", "--shown-options=")
	require.Error(t, err, out)
	assert.Contains(t, err.Error()+out, "not with confirm_limits")
	assert.Empty(t, recordBodies(t, id, "approval"))
}

// A card whose own wording gives two options one label can still be answered
// by id alone: the check is made only when the host passes labels.
func TestACardWithTheSameLabelTwiceIsStillAnsweredByIdAlone(t *testing.T) {
	assert.NoError(t, judgeShownOptions([]dealOption{{ID: "hold", Label: "OK"}, {ID: "proceed", Label: "OK"}}, nil))
	assert.Error(t, judgeShownOptions([]dealOption{{ID: "hold", Label: "OK"}, {ID: "proceed", Label: "OK"}}, map[string]string{"hold": "OK", "proceed": "ok"}), "the host passes the same label twice")
	assert.NoError(t, judgeShownOptions([]dealOption{{ID: "hold", Label: "OK"}, {ID: "proceed", Label: "OK"}}, map[string]string{"hold": "No"}), "the host fixes one of the two")
}

// A tapped label equal to the person's words is exempt only in its own
// record: the same text in another field is still refused.
func TestATappedLabelIsExemptOnlyInItsOwnApproval(t *testing.T) {
	check := defenderShareCheck(t)
	const label = "Yes, share my details now"
	_, err := approvalSaying(t, check, "proceed", label, `{"proceed":"`+label+`"}`)
	require.NoError(t, err)
	payRefused(t, check["deal_id"].(string), `{"action":"pay","amount_minor":80,"authorized_max_minor":80,"terms":{"item":"widget","place":"`+label+`","price_minor":80},"recourse":{"rail":"card","refundable":true}}`)
}

// A key written the wrong way round (a label where the id goes) is never echoed.
func TestAShownOptionsKeyIsNeverEchoed(t *testing.T) {
	check := defenderShareCheck(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", check["deal_id"].(string), "--kind", "approval",
		"--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-options", `{"call me at +1 415 555 0134":"proceed"}`)
	require.Error(t, err)
	assert.NotContains(t, err.Error()+out, "555")
}

// The replacement character is a legal label; a surrogate pair is one character;
// a half of a pair is refused.
func TestShownOptionsTellARealReplacementCharacterFromALoneSurrogate(t *testing.T) {
	for _, tc := range []struct {
		in string
		ok bool
	}{
		{`{"proceed":"Buy ` + "\xef\xbf\xbd" + `"}`, true},
		{`{"proceed":"Buy \ufffd"}`, true},
		{`{"proceed":"Buy \ud83d\ude00"}`, true},
		{`{"proceed":"Buy \ud83d"}`, false},
		{`{"proceed":"Buy \ude00"}`, false},
		{`{"proceed":"Buy \ud83d\ud83d\ude00"}`, false},
	} {
		_, err := parseShownOptions(tc.in)
		assert.Equal(t, tc.ok, err == nil, tc.in)
	}
}

// A shown label equal to another text the deal keeps private (here an earlier
// message of the user's) is refused: the identifier checks still scan labels,
// the exemption is only the approval's own said (evidencebook#1569).
func TestAShownLabelEqualToAnotherLocalValueIsRefused(t *testing.T) {
	check := defenderShareCheck(t)
	const earlier = "my daughter Mira Okonkwo's school"
	dealRun(t, "note", "--deal", check["deal_id"].(string), "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"`+earlier+`"}`))
	_, err := approvalSaying(t, check, "proceed", "yes", `{"proceed":"`+earlier+`"}`)
	require.Error(t, err, "the label is a private text of the deal")
	assert.Empty(t, recordBodies(t, check["deal_id"].(string), "approval"), "nothing sealed")
}

// --shown-options never reaches a standing-intent approval: a check that
// passed needs no answer, so the note is refused with a named error.
func TestShownOptionsOnAPassedCheckAreRefused(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"buy the Wichard shackle","allowed":["pay"],"max_total_minor":5000},
		"who":{"name":"Defender Marine","domain":"defender.com"},
		"terms":{"item":"Wichard shackle","price_minor":4437,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	checker := stubChecker(t, "rules", checkerPrints("allow", passFinding))
	pinChecker(t, map[string]any{"command": []string{checker}})
	passed := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4437,"authorized_max_minor":5000,
		"terms":{"item":"Wichard shackle","price_minor":4437},"recourse":{"rail":"card","refundable":true}}`))
	require.Equal(t, "pass", passed["verdict"], "the fixture's check passes")
	_, err := approvalWith(t, passed, "proceed", `{"proceed":"Buy anyway"}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "this check passed")
	bodies := recordBodies(t, id, "approval")
	require.Len(t, bodies, 1, "only the standing-intent approval the check itself sealed")
	assert.Equal(t, "standing_intent", bodies[0]["approver"])
	assert.NotContains(t, bodies[0], "shown_options")
}
