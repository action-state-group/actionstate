package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// An approval whose shown label holds what a record may not carry is refused
// naming the option and the way out, and doing what it says records the answer
// (actionstate#4288).
func TestARefusedShownLabelSaysHowToGoOn(t *testing.T) {
	const addr = "1200 West Lakeshore Boulevard Apt 4B, Austin TX 78701"
	for name, held := range map[string]string{"a disclosed address": addr, "a phone number": "call +1 512 555 0142", "an email address": "mail buyer@example.com"} {
		t.Run(name, func(t *testing.T) {
			dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "GB29NWBK60161331926819"}`)).dealID
			share := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"share_contact","disclosing":["address"],"disclosing_to":"counterparty"}`))
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", share["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, share["card"].(string)))
			dealRun(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t, `{"channel":"web","fields":[{"class":"address","value":"`+addr+`"}]}`))
			check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"share_contact","disclosing":["phone"],"disclosing_to":"counterparty"}`))
			approve := []string{"note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string))}
			labels := func(proceed, hold string) []string {
				return append(append([]string{}, approve...), "--shown-options", `{"proceed":"Yes, `+proceed+`","hold":"No, `+hold+`"}`)
			}

			for option, args := range map[string][]string{"proceed": labels(held, "keep it"), "hold": labels("send it", held)} {
				refusal := v1Err(t, args...)
				assert.Contains(t, refusal, `the label of option "`+option+`" in --shown-options`)
				assert.Contains(t, refusal, "leave --shown-options out")
				assert.Contains(t, refusal, "show the card again with labels without that text, take a new answer")
				assert.NotContains(t, refusal, held)
			}

			// The person saw the host's labels: asked again with labels
			// without the text, the new answer is recorded.
			assert.Equal(t, true, dealRun(t, labels("send it", "keep it")...)["proceed"])
		})
	}
}
