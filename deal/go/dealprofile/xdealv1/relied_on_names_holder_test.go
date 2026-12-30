package xdealv1

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A copy's relied_on may carry the other side's agreement only when it names
// the holder of the copy (#668 over #4400): matching terms are not enough.
func TestReportBundleReliedOnAgreementNamesTheHolder(t *testing.T) {
	d := newBundleDeal(t)
	ac := keepCopy(d.at)
	ac.Audience, ac.Referee = dealprofile.AudienceAdjudicator, "Lamp Court"
	_, pair, x := d.bundle(t, ac)

	other := d.seller.key()
	for name, edit := range map[string]func(*AgreeBody){
		"names another": func(a *AgreeBody) { a.CounterpartyKey.V = &other },
		"names no one": func(a *AgreeBody) {
			no := false
			a.CounterpartyLayer, a.CounterpartyKey.V = &no, nil
		},
	} {
		body, ok := asAgree(d.sellerAg.Body)
		require.True(t, ok)
		edit(&body)
		rec := d.sellerAg
		rec.Body = &body
		if body.CounterpartyKey.V == nil {
			rec.Block.Seen.V = nil
		}
		// Its own book: an adjudicator's copy names no counterparty prefix.
		id, agreement := d.seller.seal("deal/"+strings.ReplaceAll(name, " ", "-"), rec)
		y := x
		// Alone, so that it is the record the reader reaches first.
		y.Book.ReliedOn = map[string]json.RawMessage{id: agreement}
		_, err := VerifyReportBundle(pair, extJSON(t, y))
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "does not name the holder", name)
	}
}
