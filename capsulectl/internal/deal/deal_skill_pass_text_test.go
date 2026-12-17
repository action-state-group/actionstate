package deal

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A passing `deal check` is `voice: silent`, which an agent once read as
// "say nothing of the check" and asked the user to press "Place order" with
// its own summary (evidencebook#1030). The skill keeps, in SKILL.md's Rules
// and next to the `silent` voice, that a pass the user acts on is asked with
// the check's approval_text, and each scenario step where the user presses
// the button says the same.
func TestDealSkillShowsApprovalTextOnAPassTheUserActsOn(t *testing.T) {
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	skill := readSkillText(t, "SKILL.md")

	rules := flat(section(t, skill, "Rules (never break these)"))
	for _, want := range []string{
		"**A pass the user acts on shows its text.** When `deal check` passes and the final button (\"Place order\", \"Cancel order\" or any other) is the user's to press, ask them to press it with the check's `approval_text` (on a pass, the question and the money facts), shown as the rule above says.",
		"shown as the rule above says. One sentence of your own may lead in and name the button;",
		"never your own summary of the amount, the payee or the terms.",
		"When the check you act on paused instead and they said yes, its card was already shown and their answer sealed: do not show it again, just name the button. When they said no, do not ask them to press anything.",
	} {
		assert.Contains(t, rules, want)
	}

	voice := flat(section(t, skill, "What you say: `voice` and `say`"))
	assert.Contains(t, voice, "`silent`: the step is on the record; say nothing about it. A passing `deal check` is silent, but when the act is the user's own (the final button is theirs to press), your request to them is the check's `approval_text`, as the Rules say: `silent` drops your narration, never that text.")

	purchase := flat(section(t, readSkillText(t, "references/purchase.md"), "Purchase"))
	assert.Contains(t, purchase, "When the button is the user's to press after a check that passed, ask them with the check's `approval_text`, exactly as returned; after a pause they said yes to, its card was shown in step 8, so just name the button.")

	cancel := flat(readSkillText(t, "references/cancellation.md"))
	assert.Contains(t, cancel, "When the cancel button is the user's to press after a check that passed, ask them with the check's `approval_text`, exactly as returned; after a pause they said yes to, its card was already shown, so just name the button.")
}

// A buyer with no admission rules pack stops before the offer, whoever the shop
// is (evidencebook#1715): the offer needs a pack digest and `deal agree` an
// admission decision, so the skill says so before step 2 and never has the agent
// write or pick a pack.
func TestDealSkillStopsBeforeTheOfferWithoutAnAdmissionPack(t *testing.T) {
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	purchase := flat(section(t, readSkillText(t, "references/purchase.md"), "Purchase"))

	step1 := strings.Index(purchase, "1. **Find what they asked for.**")
	gate := strings.Index(purchase, "**First, before you search, open a shop or look for any tool to order with: the user's admission rules pack.**")
	step2 := strings.Index(purchase, "2. **The offer.**")
	require.True(t, step1 >= 0 && gate >= 0 && step1 > gate && step2 > step1, "the no-pack stop comes before step 1 (the search)")
	search := strings.Index(purchase, "Search and show options.")
	require.True(t, search > step1 && search < step2, "the search instruction is step 1, after the no-pack stop")
	for _, heading := range []string{"Booking", "Signature"} {
		assert.Contains(t, flat(section(t, readSkillText(t, "references/purchase.md"), heading)), "the first check before step 1", heading+" inherits the pack check")
	}

	for _, want := range []string{
		"This check runs no command and uses no tool: look only at what the user has said and at your instructions.",
		"If they have none, stop here: write no offer, seal nothing, and type none of the user's details into the checkout.",
		"\"I can't place this order for you yet. Before I agree to a purchase, I check the seller against a set of rules you chose, and you don't have one. Nothing was ordered or paid. You can place the order yourself, or give me a rules pack you already use.\"",
		"For a booking or a signature, say instead: \"I can't go ahead with this for you yet. Before I agree to a booking or a signature, I check the other side against a set of rules you chose, and you don't have one. Nothing was booked, signed or paid. You can do it yourself, or give me a rules pack you already use.\"",
		"This holds for a known shop at a fixed price too",
		"Never name a pack to fetch, and never write, edit or pick a pack yourself",
		"from that output only: the row that decided it, what the pack needed to know and didn't get, or that the amount is above what it allows; never invent a rule.",
		"(for a booking or a signature: nothing was booked, signed or paid)",
	} {
		assert.Contains(t, purchase[gate:step1], want)
	}

	skill := flat(readSkillText(t, "SKILL.md"))
	assert.Contains(t, skill, "A known shop needs the admission rules pack too: a buyer with none stops before the offer, before any search, and is told so")
	assert.Contains(t, skill, "Open it before anything else on an order: its first check (the user's admission rules pack) comes before you search, open a shop or look for a tool to order with.")
	assert.Contains(t, flat(readSkillText(t, "references/setup.md")), "with none, a purchase stops before the offer")
}

// The hand run's recipe (goose/recipe.py) reaches Claude Code ACP only through its first message, never its instructions
// (examples/ard/goose/open-windows.py, evidencebook#588): at c3975e01 and e0af2801 the agent never saw the skill and
// answered from its own tools. The message must name SKILL.md (a file that exists), the references directory and the
// order, in English, with the deal profile.
func TestHandRunRecipeFirstMessageLoadsTheSkill(t *testing.T) {
	script, err := filepath.Abs(filepath.Join(dealSkillDir, "goose", "recipe.py"))
	require.NoError(t, err)
	out, err := exec.Command("python3", "-I", script, "--profile-dir", "/scratch/deal", "--print-json").Output()
	require.NoError(t, err)
	var r struct {
		Prompt       string           `json:"prompt"`
		Instructions string           `json:"instructions"`
		Extensions   []map[string]any `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(out, &r))

	skill, err := filepath.Abs(filepath.Join(dealSkillDir, "SKILL.md"))
	require.NoError(t, err)
	assert.FileExists(t, skill)
	assert.Contains(t, r.Prompt, "read the deal skill in full at "+skill)
	assert.Contains(t, r.Prompt, filepath.Join(filepath.Dir(skill), "references"))
	assert.Contains(t, r.Prompt, "--profile deal")
	assert.Contains(t, r.Prompt, "/scratch/deal")
	assert.True(t, strings.HasSuffix(r.Prompt, "Order the cat sticker in my cart at Example Stickers"), "the request ends the first message")
	assert.True(t, strings.HasPrefix(r.Prompt, "Reply in English."))
	assert.NotEmpty(t, r.Extensions)
}
