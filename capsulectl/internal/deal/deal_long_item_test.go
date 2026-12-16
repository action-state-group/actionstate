package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 24 characters or more: long enough that every committed text is kept out of
// every record (dealLocalValues).
const (
	longChosen = "Sleepy Fox vinyl sticker"
	longOther  = "Dancing Otter vinyl sticker"
)

// longItemDeal is an errand that hands the agent the choice of item, with two
// options shown and the first chosen.
func longItemDeal(t *testing.T, chosen string) string {
	t.Helper()
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"any fox sticker, you choose","max_total_minor":200,"allowed":["pay"],"delegated":["item"],"delegated_said":"you choose"},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	note(t, id, "options", `{"options":[{"item":"`+chosen+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}},{"item":"`+longOther+`","price_minor":90,"who":{"name":"Stickershop","domain":"stickershop.example"}}]}`)
	note(t, id, "chose", `{"item":"`+chosen+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}}`)
	return id
}

func longPayInput(item string) string {
	return `{"action":"pay","amount_minor":80,"authorized_max_minor":80,"terms":{"item":"` + item + `","price_minor":80},"recourse":{"rail":"card","refundable":true}}`
}

func payRefused(t *testing.T, id, input string) {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t, input))
	require.ErrorIs(t, err, cli.ErrInput, out)
	assert.Contains(t, out+err.Error(), "refusing to seal")
}

// A pay check does not refuse because the item the agent chose has a long
// name (evidencebook#1067).
func TestAPayCheckTakesTheLongItemNameTheAgentChose(t *testing.T) {
	dealFixture(t)
	id := longItemDeal(t, longChosen)
	pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(longChosen)))
	bodies := checkBodies(t, id)
	require.Len(t, bodies, 1)
	assert.Equal(t, longChosen, bodies[0]["terms"].(map[string]any)["item"])
	if pay["verdict"] == "pause" {
		_, err := answer(t, id, pay["check_id"].(string), "ok", shownCard(t, pay["card"].(string)))
		require.NoError(t, err)
	}
	note(t, id, "act", `{"action":"pay","amount_minor":80,"payee":"Stickershop","rail":"card","reference":"S-1"}`)
	dealRun(t, "report", "--deal", id)
}

// Every record that states the chosen thing in terms.item takes its long
// name: whoever bought it can confirm it, cancel it (a refund rests on the
// cancel check) and note a changed detail of it.
func TestEveryRecordOfTheChosenThingTakesItsLongName(t *testing.T) {
	check := func(action string) func(t *testing.T, id string) {
		return func(t *testing.T, id string) {
			got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"`+action+`","terms":{"item":"`+longChosen+`"},"recourse":{"rail":"card","refundable":true}}`))
			assert.NotEmpty(t, got["check_id"])
		}
	}
	for name, step := range map[string]func(t *testing.T, id string){
		"confirm": check("commit"),
		"cancel":  check("cancel"),
		"cancel, the name as the shop's page writes it": func(t *testing.T, id string) {
			got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"cancel","terms":{"item":"`+strings.ToUpper(longChosen)+`"},"recourse":{"rail":"card","refundable":true}}`))
			assert.NotEmpty(t, got["check_id"])
		},
		"close as received": func(t *testing.T, id string) {
			dealRun(t, "close", "--deal", id, "--input", writeJSON(t, `{"status":"received","delivered":{"item":"`+longChosen+`"}}`))
		},
		"a changed detail": func(t *testing.T, id string) {
			note(t, id, "change", `{"source":"counterparty_message","terms":{"item":"`+longChosen+`"}}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			id := longItemDeal(t, longChosen)
			pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(longChosen)))
			if pay["verdict"] == "pause" {
				_, err := answer(t, id, pay["check_id"].(string), "ok", shownCard(t, pay["card"].(string)))
				require.NoError(t, err)
			}
			note(t, id, "act", `{"action":"pay","amount_minor":80,"payee":"Stickershop","rail":"card","reference":"S-1"}`)
			step(t, id)
		})
	}
}

// The user picking one of the options by its long name is recorded: the pick
// is the selection from then on.
func TestAUsersPickOfALongOptionIsRecorded(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	shop := `{"name":"Stickershop","domain":"stickershop.example"}`
	note(t, id, "options", `{"options":[{"item":"`+longChosen+`","price_minor":80,"who":`+shop+`},{"item":"`+longOther+`","price_minor":90,"who":`+shop+`}]}`)
	note(t, id, "intent", `{"verbatim":"get the first one","asked":{"item":"`+longChosen+`"},"who":`+shop+`,"allowed":["pay"]}`)
}

// The user's exact words never enter a record in the clear, even when they are
// only the item's name (evidencebook#1573): where options were shown the
// record carries the picked option's place, and where none were, a commitment
// to the name.
func TestAPickInOnlyTheItemsNameIsRecorded(t *testing.T) {
	shop := `{"name":"Stickershop","domain":"stickershop.example"}`
	open := func(t *testing.T) string {
		dealFixture(t)
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
			"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
			"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	}
	intents := func(t *testing.T, id string) []map[string]any {
		var out []map[string]any
		for _, b := range recordBodies(t, id, "intent") {
			out = append(out, b)
		}
		return out
	}
	t.Run("an option shown: its place", func(t *testing.T) {
		id := open(t)
		note(t, id, "options", `{"options":[{"item":"`+longOther+`","price_minor":90,"who":`+shop+`},{"item":"`+longChosen+`","price_minor":80,"who":`+shop+`}]}`)
		note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"who":`+shop+`,"allowed":["pay"]}`)
		got := intents(t, id)
		require.NotEmpty(t, got)
		last := got[len(got)-1]
		assert.EqualValues(t, 2, last["asked_option"], "the second option shown")
		assert.NotContains(t, last, "asked_item_commitment")
		assert.Nil(t, last["asked"], "no item text in the clear")
	})
	t.Run("no list: a commitment", func(t *testing.T) {
		id := open(t)
		note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"allowed":["pay"]}`)
		got := intents(t, id)
		last := got[len(got)-1]
		assert.Regexp(t, `^[0-9a-f]{64}$`, last["asked_item_commitment"])
		assert.NotContains(t, last, "asked_option")
		assert.Nil(t, last["asked"], "no item text in the clear")
	})
	t.Run("the place is the tool's, never the input's", func(t *testing.T) {
		id := open(t)
		note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"asked_option":7,"allowed":["pay"]}`)
		last := intents(t, id)
		assert.NotContains(t, last[len(last)-1], "asked_option")
	})
}

// The opening words of a deal that are only an item's name: the baseline
// carries a commitment to the name, never the name (evidencebook#1573).
func TestAnOpeningInOnlyTheItemsNameIsRecorded(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"max_total_minor":200,"allowed":[]},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	bodies := recordBodies(t, id, "baseline")
	require.Len(t, bodies, 1)
	intent := bodies[0]["intent"].(map[string]any)
	assert.Regexp(t, `^[0-9a-f]{64}$`, intent["asked_item_commitment"])
	assert.NotContains(t, intent, "asked_option", "no list was shown before the opening")
	assert.Nil(t, intent["asked"], "no item text in the clear")
}

// A sale's log opens with no deal state to read: nothing is exempt, and its
// records still seal.
func TestASaleStillSealsItsRecords(t *testing.T) {
	dealFixture(t)
	out := dealRun(t, "sale", "new", "--input", repFile("sale.json"))
	assert.NotEmpty(t, out["task_authority_digest"], "the record after the sale's root")
}

// An option listed in capitals and then chosen as normally written is the
// same name: the scan reads it in any letter case.
func TestAPayCheckTakesTheChosenNameListedInCapitals(t *testing.T) {
	for listed, chosen := range map[string]string{
		strings.ToUpper(longChosen):       longChosen,
		"STRASSE FOX VINYL STICKER SHEET": "Straße Fox vinyl sticker sheet",
	} {
		t.Run(chosen, func(t *testing.T) { takesListedName(t, listed, chosen) })
	}
}

func takesListedName(t *testing.T, listed, chosen string) {
	t.Helper()
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"any fox sticker, you choose","max_total_minor":200,"allowed":["pay"],"delegated":["item"],"delegated_said":"you choose"},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	note(t, id, "options", `{"options":[{"item":"`+listed+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}}]}`)
	note(t, id, "chose", `{"item":"`+chosen+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}}`)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(chosen)))
}

// The exemption is one name in one place: nothing else gets looser.
func TestALongItemNameIsStillRefusedEverywhereElse(t *testing.T) {
	t.Run("an option that was not chosen", func(t *testing.T) {
		dealFixture(t)
		payRefused(t, longItemDeal(t, longChosen), longPayInput(longOther))
	})
	t.Run("the chosen name in another field", func(t *testing.T) {
		dealFixture(t)
		payRefused(t, longItemDeal(t, longChosen), `{"action":"pay","amount_minor":80,"authorized_max_minor":80,"terms":{"item":"`+longChosen+`","price_minor":80,"conditions":{"note":"`+longChosen+`"}},"recourse":{"rail":"card","refundable":true}}`)
	})
	t.Run("an option that was not chosen, in a cancel check", func(t *testing.T) {
		dealFixture(t)
		payRefused(t, longItemDeal(t, longChosen), `{"action":"cancel","terms":{"item":"`+longOther+`"},"recourse":{"rail":"card","refundable":true}}`)
	})
	t.Run("an option that was not chosen, in a changed detail", func(t *testing.T) {
		dealFixture(t)
		noteRefused(t, longItemDeal(t, longChosen), "change", `{"source":"counterparty_message","terms":{"item":"`+longOther+`"}}`, "refusing to seal")
	})
	t.Run("a longer text that contains the chosen name", func(t *testing.T) {
		dealFixture(t)
		payRefused(t, longItemDeal(t, longChosen), longPayInput(longChosen+" gift edition"))
	})
	t.Run("the same words in another deal, where they were not chosen", func(t *testing.T) {
		dealFixture(t)
		dealRun(t, "check", "--deal", longItemDeal(t, longChosen), "--input", writeJSON(t, longPayInput(longChosen)))
		// The second deal offers the same name but chooses the other one.
		other := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
			"intent":{"verbatim":"any sticker, you choose","max_total_minor":200,"allowed":["pay"],"delegated":["item"],"delegated_said":"you choose"},
			"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
		shop := `"who":{"name":"Stickershop","domain":"stickershop.example"}`
		note(t, other, "options", `{"options":[{"item":"`+longOther+`","price_minor":80,`+shop+`},{"item":"`+longChosen+`","price_minor":80,`+shop+`}]}`)
		note(t, other, "chose", `{"item":"`+longOther+`","price_minor":80,`+shop+`}`)
		payRefused(t, other, longPayInput(longChosen))
	})
	t.Run("a condition the caller names item", func(t *testing.T) {
		dealFixture(t)
		payRefused(t, longItemDeal(t, longChosen), `{"action":"pay","amount_minor":80,"authorized_max_minor":80,"terms":{"item":"`+longChosen+`","price_minor":80,"conditions":{"item":"`+longChosen+`"}},"recourse":{"rail":"card","refundable":true}}`)
	})
	t.Run("a name that holds the shop's domain", func(t *testing.T) {
		dealFixture(t)
		name := "Sleepy Fox from stickershop.example"
		payRefused(t, longItemDeal(t, name), longPayInput(name))
	})
	t.Run("a name that holds a phone number", func(t *testing.T) {
		dealFixture(t)
		name := "Sleepy Fox sticker call +1 415 555 0134"
		payRefused(t, longItemDeal(t, name), longPayInput(name))
	})
}

// A pick made in only the item's name carries on to the pay check that names
// it: the name is the selection's, which a later record states in the clear
// (evidencebook#1067), and the scan keeps it out of every other place.
func TestAPayCheckTakesTheNameTheUserPickedInOnlyThatName(t *testing.T) {
	for name, listed := range map[string]bool{"a listed option": true, "no list shown": false} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
				"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
				"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
			shop := `{"name":"Stickershop","domain":"stickershop.example"}`
			if listed {
				note(t, id, "options", `{"options":[{"item":"`+longOther+`","price_minor":90,"who":`+shop+`},{"item":"`+longChosen+`","price_minor":80,"who":`+shop+`}]}`)
			}
			note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"who":`+shop+`,"allowed":["pay"]}`)
			got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(longChosen)))
			assert.NotEmpty(t, got["check_id"])
			if listed {
				// The other listed option was not the pick: its name stays out.
				payRefused(t, id, longPayInput(longOther))
			}
		})
	}
}

// An item's name that is the user's words is recorded by a place in the
// options last shown whatever the intent's move, folded as the scan folds it;
// the fields are the tool's, never the input's; a step sealed without them
// keeps the shape it was sealed in.
func TestMarkNamedItem(t *testing.T) {
	shop := dealWho{Name: "Stickershop", Domain: "stickershop.example"}
	other := dealWho{Name: "Other Shop", Domain: "other.example"}
	state := dealState{options: []dealOptionShown{
		{Item: "Straße Fox vinyl sticker sheet", Who: &other},
		{Item: longChosen, Who: &shop},
	}}
	t.Run("a place, whatever the move", func(t *testing.T) {
		i := dealIntent{Verbatim: longChosen, Asked: dealTerms{Item: longChosen}, Who: &shop}
		markNamedItem(&i, &state)
		assert.EqualValues(t, 2, i.AskedOption)
		assert.False(t, i.AskedItemCommitted)
	})
	t.Run("another merchant's option, the name folded", func(t *testing.T) {
		i := dealIntent{Verbatim: "STRASSE FOX VINYL STICKER SHEET", Asked: dealTerms{Item: "Straße Fox vinyl sticker sheet"}, Who: &other}
		markNamedItem(&i, &state)
		assert.EqualValues(t, 1, i.AskedOption)
	})
	t.Run("a name no option shows: a commitment", func(t *testing.T) {
		i := dealIntent{Verbatim: "Mystery vinyl sticker pack", Asked: dealTerms{Item: "Mystery vinyl sticker pack"}}
		markNamedItem(&i, &state)
		assert.EqualValues(t, 0, i.AskedOption)
		assert.True(t, i.AskedItemCommitted)
	})
	t.Run("an option listed with no merchant, the intent names one", func(t *testing.T) {
		st := dealState{options: []dealOptionShown{{Item: longChosen}}}
		i := dealIntent{Verbatim: longChosen, Asked: dealTerms{Item: longChosen}, Who: &shop}
		markNamedItem(&i, &st)
		assert.EqualValues(t, 1, i.AskedOption)
		two := dealState{options: []dealOptionShown{{Item: longChosen}, {Item: longChosen, Who: &other}}}
		j := dealIntent{Verbatim: longChosen, Asked: dealTerms{Item: longChosen}, Who: &shop}
		markNamedItem(&j, &two)
		assert.EqualValues(t, 0, j.AskedOption, "two of that name, neither the merchant named: a commitment")
		assert.True(t, j.AskedItemCommitted)
	})
	t.Run("the opening has no list", func(t *testing.T) {
		i := dealIntent{Verbatim: longChosen, Asked: dealTerms{Item: longChosen}}
		markNamedItem(&i, nil)
		assert.True(t, i.AskedItemCommitted)
	})
	t.Run("input cannot set the fields", func(t *testing.T) {
		i := dealIntent{Verbatim: "buy a sticker", Asked: dealTerms{Item: longChosen}, AskedOption: 5, AskedItemCommitted: true}
		markNamedItem(&i, &state)
		assert.EqualValues(t, 0, i.AskedOption)
		assert.False(t, i.AskedItemCommitted)
		i.AskedOption = -1
		markNamedItem(&i, nil)
		assert.EqualValues(t, 0, i.AskedOption)
	})
	t.Run("a step sealed before keeps its shape", func(t *testing.T) {
		i := dealIntent{Verbatim: "Desk lamp", Asked: dealTerms{Item: "Desk lamp"}}
		body, err := intentBody(i, func(string) (string, error) { return strings.Repeat("a", 64), nil })
		require.NoError(t, err)
		assert.Equal(t, map[string]interface{}{"item": "Desk lamp"}, body["asked"])
		assert.NotContains(t, body, "asked_item_commitment")
		assert.NotContains(t, dealTexts(dealEvent{Intent: &i}), "asked_item")
	})
}

// A name written with spaces round it still reaches the pay check that states it.
func TestAPayCheckTakesTheSelectionsNameWithSpacesRoundIt(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"  `+longChosen+` "},"who":{"name":"Stickershop","domain":"stickershop.example"},"allowed":["pay"]}`)
	got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, strings.Replace(longPayInput(longChosen), `"item":"`+longChosen+`"`, `"item":" `+longChosen+`  "`, 1)))
	assert.NotEmpty(t, got["check_id"])
}

// The name is the selection's whichever way it is written: an option listed as
// Straße and named as STRASSE with no merchant is the pick, and the pay check
// takes it; a copy of the name in another field is refused, spaces round it or not.
func TestAPickByAFoldedNameReachesThePayCheck(t *testing.T) {
	dealFixture(t)
	shop := `{"name":"Stickershop","domain":"stickershop.example"}`
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
		"who":`+shop+`,"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	listed, named := "Straße Fox vinyl sticker sheet", "STRASSE FOX VINYL STICKER SHEET"
	note(t, id, "options", `{"options":[{"item":"`+listed+`","price_minor":80,"who":`+shop+`}]}`)
	note(t, id, "intent", `{"verbatim":"`+named+`","asked":{"item":"`+named+`"},"allowed":["pay"]}`)
	intents := recordBodies(t, id, "intent")
	last := intents[len(intents)-1]
	assert.Equal(t, "picked", last["move"], "the recorded place is the pick")
	assert.EqualValues(t, 1, last["asked_option"])
	got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(listed)))
	assert.NotEmpty(t, got["check_id"])
}

func TestAPickedNameWithSpacesRoundItIsRefusedInAnotherField(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	note(t, id, "intent", `{"verbatim":" `+longChosen+` ","asked":{"item":" `+longChosen+` "},"who":{"name":"Stickershop","domain":"stickershop.example"},"allowed":["pay"]}`)
	payRefused(t, id, `{"action":"pay","amount_minor":80,"authorized_max_minor":80,"terms":{"item":"`+longChosen+`","price_minor":80,"conditions":{"note":"`+longChosen+`"}},"recourse":{"rail":"card","refundable":true}}`)
}

// A name two options share, with no merchant to tell them apart, is committed
// and picks neither: the selection takes no price from the first.
func TestANameTwoOptionsShareIsNoPick(t *testing.T) {
	st := dealState{options: []dealOptionShown{{Item: longChosen, PriceMinor: ptrInt64(80)}, {Item: longChosen, PriceMinor: ptrInt64(90)}}}
	i := dealIntent{Verbatim: longChosen, Asked: dealTerms{Item: longChosen}}
	markNamedItem(&i, &st)
	assert.True(t, i.AskedItemCommitted)
	_, ok := st.pickedOption(i)
	assert.False(t, ok)
}
