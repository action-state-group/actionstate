package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A check that stops on a record it cannot read names that record (evidencebook#2842).
func TestAnUnreadableRecordIsNamed(t *testing.T) {
	old := dealNewDealsOnBooks
	dealNewDealsOnBooks = true
	t.Cleanup(func() { dealNewDealsOnBooks = old })
	dealID := stickerDeal(t, "card", false)
	dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, stickerPay))
	act := payNow(t, dealID, 454)["capsule_id"].(string)

	db := openWritableDB(t)
	_, err := db.Exec(`UPDATE capsule_store_artifacts SET content_bytes = X'7b7d' WHERE capsule_id = ? AND name = ?`, act, dealOpeningPrefix+dealprofile.LocalField)
	require.NoError(t, err)

	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, stickerPay))
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "record "+act+" of deal "+dealID+" cannot be read. Nothing can repair this record yet, and checks will keep stopping here until it can be read. Keep the folder as it is and don't send it to anyone (it holds your signing keys). Report only the record number, not the deal or anything from the folder, at https://github.com/action-state-group/actionstate/issues.\nRecord number: "+act)
}
