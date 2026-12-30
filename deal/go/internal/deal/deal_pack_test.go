// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// retailPackPath is the compiled retail pack as published in this repository.
func retailPackPath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "packs", "admission-retail", "compiled", "pack-definition.json"))
	require.NoError(t, err)
	return path
}

// The embedded retail pack ids and digests are the catalog's, and the
// compiled pack hashes to its digest.
func TestRetailPacksAreTheCatalogs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "catalog.json"))
	require.NoError(t, err)
	var catalog struct {
		Packs []struct {
			PackID           string `json:"id"`
			DefinitionDigest string `json:"definition_digest"`
		} `json:"packs"`
	}
	require.NoError(t, json.Unmarshal(raw, &catalog))
	found := map[string]string{}
	for _, p := range catalog.Packs {
		if strings.HasPrefix(p.PackID, retailPackPrefix) {
			found[p.PackID] = p.DefinitionDigest
		}
	}
	assert.Equal(t, found, retailPacks, "every retail pack of the catalog is embedded, at its digest")
	compiled, err := os.ReadFile(retailPackPath(t))
	require.NoError(t, err)
	sum := sha256.Sum256(compiled)
	assert.Equal(t, retailPacks["asg/admission_retail/1.0.0"], hex.EncodeToString(sum[:]))
}

// pinApprover pins a check plugin with the person's approver key: the
// profile setting an approval needs.
func pinApprover(t *testing.T) contractKeys {
	t.Helper()
	stub := homeStub(t, "approve-stub", "echo '{}'")
	trustRoots(t, filepath.Dir(stub))
	keys := newContractKeys(t)
	pinChecker(t, map[string]any{"command": []string{stub}, "protocol": cli.CheckProtocol, "approver_keys": []string{pubHex(keys.person)}})
	return keys
}

// approveRetail runs `deal pack approve` both ways with the person's answer
// (allow or refuse), and returns the second run's output and error.
func approveRetail(t *testing.T, keys contractKeys, decision string) (string, error) {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", retailPackPath(t))
	require.ErrorIs(t, err, cli.ErrPaused, out)
	assertRetailCard(t, out)
	assert.Contains(t, out, `"check_answer"`)
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	require.Equal(t, "check-answer/v0", answer.Kind)
	approval := humanAnswer(t, keys.person, answer.Payload, answer.ID, decision)
	return invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", retailPackPath(t), "--approval", approval)
}

func TestThePersonApprovesTheRetailPackOnce(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	out, err := approveRetail(t, keys, "allow")
	require.NoError(t, err, out)
	var res map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &res))
	id := res["approval"].(string)
	require.NotEmpty(t, id)

	// Approving again prints the standing approval and seals nothing.
	n := len(checkLogCapsules(t))
	again := dealRun(t, "pack", "approve", "--pack", retailPackPath(t))
	assert.Equal(t, id, again["approval"])
	assert.Len(t, checkLogCapsules(t), n)

	// Withdrawn, it no longer stands, and withdrawing twice is refused.
	w := dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
	assert.Equal(t, id, w["withdrawn"])
	assert.Contains(t, v1Err(t, "pack", "withdraw", "--pack", retailPackPath(t)), "nothing to withdraw")
}

func TestARefusedOrStrangersAnswerApprovesNothing(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	out, err := approveRetail(t, keys, "refuse")
	require.ErrorIs(t, err, cli.ErrRefused, out)
	assert.Contains(t, v1Err(t, "pack", "withdraw", "--pack", retailPackPath(t)), "nothing to withdraw")

	// A key the pin does not list is not the person's.
	stranger := contractKeys{person: keys.stranger}
	_, err = approveRetail(t, stranger, "allow")
	require.Error(t, err)
	assert.Contains(t, v1Err(t, "pack", "withdraw", "--pack", retailPackPath(t)), "nothing to withdraw")
}

func TestNoApproverKeyMeansNoRetailApproval(t *testing.T) {
	newV1Side(t)
	_, err := invoke(t, "", "--profile", "deal", "deal", "pack", "approve", "--pack", retailPackPath(t))
	require.ErrorIs(t, err, cli.ErrRefused)
	assert.Contains(t, err.Error(), "no approver key")
}

func TestOnlyThePublishedRetailPackIsPutToThePerson(t *testing.T) {
	newV1Side(t)
	raw, err := os.ReadFile(retailPackPath(t))
	require.NoError(t, err)
	edited := filepath.Join(t.TempDir(), "pack.json")
	require.NoError(t, os.WriteFile(edited, []byte(strings.Replace(string(raw), "The shop is not on", "The shop is perhaps not on", 1)), 0o600))
	assert.Contains(t, v1Err(t, "pack", "approve", "--pack", edited), "not the published pack")

	future := filepath.Join(t.TempDir(), "future.json")
	require.NoError(t, os.WriteFile(future, []byte(strings.NewReplacer("asg/admission_retail/1.0.0", "asg/admission_retail/9.0.0", `"pack_version":"1.0.0"`, `"pack_version":"9.0.0"`).Replace(string(raw))), 0o600))
	assert.Contains(t, v1Err(t, "pack", "approve", "--pack", future), "does not carry")
	assert.Contains(t, v1Err(t, "pack", "approve"), "--pack is required")
}

func TestTheDenyList(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	added := dealRun(t, "pack", "deny", "--domain", "shop.kettle.example")
	id := added["denied"].(string)
	require.NotEmpty(t, id)
	// The same shop again (its registrable domain) is already on it.
	again := dealRun(t, "pack", "deny", "--domain", "kettle.example")
	assert.Equal(t, id, again["denied"])
	assert.Contains(t, v1Err(t, "pack", "deny", "--domain", "ebay.com"), "name the shop", "a marketplace's domain names no one shop")
	assert.Contains(t, v1Err(t, "pack", "deny", "--domain", "kettle.example", "--approval", "x"), "--approval goes with --remove")

	// Removing takes the person's answer.
	out, err := invoke(t, "", "--profile", "deal", "deal", "pack", "deny", "--domain", "kettle.example", "--remove")
	require.ErrorIs(t, err, cli.ErrPaused, out)
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	withSession(t, func(s *dealSession) {
		c, err := s.packChecker(t.Context())
		require.NoError(t, err)
		entries, err := s.packEntries(t.Context(), c)
		require.NoError(t, err)
		assert.True(t, s.readDenyList(t.Context(), c, entries).denies([]string{"domain:kettle.example"}), "still listed until the person answers")
	})
	approval := humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow")
	removed := dealRun(t, "pack", "deny", "--domain", "kettle.example", "--remove", "--approval", approval)
	assert.Equal(t, []any{id}, removed["removed"])
	assert.Contains(t, v1Err(t, "pack", "deny", "--domain", "kettle.example", "--remove"), "not on your deny list")
}

// assertRetailCard checks the card a person is shown and signs: addressed to
// them, with what a shop that shows no card means (Sherlock2's review of
// PR 2606).
func assertRetailCard(t *testing.T, out string) {
	t.Helper()
	var shown struct {
		Card string `json:"card"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &shown), out)
	// Sherlock's card, word for word (d69f126f, dfa73808); the pack's digest is in the request, not in the words.
	assert.Equal(t, `Approve the shopping rules asg/admission_retail/1.0.0?
Once approved, your agent may place an order with a shop under these rules, until you withdraw them:
- The shop is not on your deny list.
- No ruling in your own records went against the shop in the last 180 days.
- You have no deal with the shop where your records and the shop's disagree.
- The order is within the limit you stated for it, in the same currency. If you stated no limit, the order is not allowed.
- If the shop shows a History card, the card verifies.
- If the shop shows a History card, a witness you trust time-stamped the shop's records behind it at most 7 days ago.
- If the shop shows a History card, it reports the shop's disputes, and none was decided against the shop.
- At $10 or more, the order is paid by a card payment recorded as refundable.
A shop that shows no History card can still be allowed. Its record is then not checked.
An order priced in dollars and paid by a refundable card is allowed up to the limit you stated. Any other payment, or one not recorded as refundable, is allowed only under $10. An order priced in bitcoin is allowed only under 0.0001 BTC (10,000 sat), however it is paid. An order in any other currency always needs a refundable card.
Before each payment, your agent is told to show you how it pays, whether that is refundable, and the limit it checked. If the order is within these rules and your other limits, it may then pay without asking you again.`, shown.Card)
	for _, not := range []string{"the person", "buyer", "CONFLICTING", "digest", "checkpoint"} {
		assert.NotContains(t, shown.Card, not)
	}
}

// Each line of the card is tied to its row of the pack and the figure it states, so a pack change cannot
// leave a false line: the 180 days, the 7 days, the tiers' $10 and 10,000 sat, and the dispute and
// limit rows the card names.
func TestEachRetailCardLineIsTiedToItsPackRow(t *testing.T) {
	raw, err := os.ReadFile(retailPackPath(t))
	require.NoError(t, err)
	var def struct {
		Rows []struct {
			ID     string         `json:"id"`
			Check  string         `json:"check"`
			From   string         `json:"from"`
			OnFail any            `json:"on_fail"`
			Params map[string]any `json:"params"`
		} `json:"rows"`
		Tiers []struct {
			ID        string         `json:"id"`
			MaxDecade map[string]int `json:"max_decade"`
		} `json:"tiers"`
	}
	require.NoError(t, json.Unmarshal(raw, &def))
	row := map[string]int{}
	for i, r := range def.Rows {
		row[r.ID] = i
	}
	p, err := loadRetailPack(retailPackPath(t))
	require.NoError(t, err)
	card := retailPackCard(p)
	for id, line := range retailCardRows {
		require.Contains(t, row, id, "a card line for a row the pack no longer has")
		assert.Contains(t, card, line)
	}
	require.Len(t, retailCardRows, len(def.Rows), "every row has its line, and only those")
	checks := map[string]string{"deny-list": "operator.not_deny_listed", "adverse-adjudication": "own.no_adverse_adjudication",
		"no-conflicting-deal": "own.no_conflicting", "buyer-limit": "deal.within_buyer_limit", "card-verified": "card.verified",
		"card-fresh": "card.fresh", "disputes-against": "card.disputes_against", "refundable-card": "deal.refundable_card"}
	for id, check := range checks {
		assert.Equal(t, check, def.Rows[row[id]].Check, id)
	}
	assert.EqualValues(t, 180, def.Rows[row["adverse-adjudication"]].Params["window_days"], "the card says 180 days")
	assert.EqualValues(t, 7*24*3600, def.Rows[row["card-fresh"]].Params["max_age_s"], "the card says 7 days")
	assert.EqualValues(t, 0, def.Rows[row["disputes-against"]].Params["max"], "the card says none decided against the shop")
	assert.Equal(t, "T2", def.Rows[row["refundable-card"]].From, "the card ties the refundable card to the larger orders")
	assert.Equal(t, "LIMIT", def.Rows[row["buyer-limit"]].OnFail, "an order beyond the stated limit is held")
	for _, tier := range def.Tiers {
		switch tier.ID {
		case "T1":
			assert.Equal(t, map[string]int{"USD": 0, "sat": 3}, tier.MaxDecade, "under $10 and under 10,000 sat, and no other currency")
		case "T2":
			assert.Contains(t, tier.MaxDecade, "USD")
			assert.NotContains(t, tier.MaxDecade, "sat", "bitcoin never passes 10,000 sat, however it is paid")
		}
	}
	for _, want := range []string{"under $10", "0.0001 BTC (10,000 sat)", "within the limit you stated", "180 days", "7 days"} {
		assert.Contains(t, card, want)
	}
}

// Every row of every retail pack this plugin carries has the card's words.
func TestEveryRetailRowHasCardWords(t *testing.T) {
	p, err := loadRetailPack(retailPackPath(t))
	require.NoError(t, err)
	for _, r := range p.Rows {
		assert.Contains(t, retailCardRows, r.ID)
	}
}

// deal admit --help names each flag's value, not the text of a command.
func TestDealAdmitHelpNamesTheFlagValues(t *testing.T) {
	out, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "--pack PACK")
	assert.Contains(t, out, "--input FILE")
	assert.NotContains(t, out, "--pack deal")
	for _, sub := range []string{"approve", "withdraw"} {
		out, err := invoke(t, "", "--profile", "deal", "deal", "pack", sub, "--help")
		require.NoError(t, err)
		assert.Contains(t, out, "--pack PACK", sub)
	}
}

// Denying a listed shop again with a new identity seals that identity, so
// an opening that names it alone is still denied (Codex on PR 2606).
func TestADenyWithANewIdentityIsSealed(t *testing.T) {
	approvedRetail(t)
	first := dealRun(t, "pack", "deny", "--domain", "kettle.example")
	again := dealRun(t, "pack", "deny", "--domain", "kettle.example")
	assert.Equal(t, first["denied"], again["denied"], "nothing new: nothing sealed")
	more := dealRun(t, "pack", "deny", "--domain", "kettle.example", "--email", "orders@kettle.example")
	assert.NotEqual(t, first["denied"], more["denied"], "the email is new: sealed")
	assert.NotContains(t, more, "note")
	byEmail := packDeal(t, 4000, 5000, strings.Replace(v1Opening, `"domain": "kettle.example"`, `"domain": "kettle-outlet.example", "email": "orders@kettle.example"`, 1))
	out, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", byEmail, "--pack", retailPackPath(t))
	require.ErrorIs(t, err, cli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"NO"`)
}

// The embedded selling pack ids and digests are the catalog's.
func TestSellerPacksAreTheCatalogs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "catalog.json"))
	require.NoError(t, err)
	var catalog struct {
		Packs []struct {
			PackID string `json:"id"`
			Digest string `json:"definition_digest"`
		} `json:"packs"`
	}
	require.NoError(t, json.Unmarshal(raw, &catalog))
	found := map[string]string{}
	for _, p := range catalog.Packs {
		if strings.HasPrefix(p.PackID, "asg/admission_seller/") {
			found[p.PackID] = p.Digest
		}
	}
	assert.Equal(t, found, sellerPacks, "every selling pack of the catalog is embedded, at its digest")
}
