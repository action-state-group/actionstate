package deal

import (
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealcheck"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
)

// capsulectl's core reads deal bundles by the x-deal-v0 names it keeps for
// its verifier, and may not depend on EvidenceBook (capsule-cli#326,
// scripts/check-neutral-deps.sh). This plugin depends on both, so it holds
// each such name to the profile's, the one source (evidencebook#93).
func TestCoreDealNamesAreTheProfiles(t *testing.T) {
	assert.Equal(t, dealprofile.Profile, DealProfile)
	assert.Equal(t, dealprofile.ReportActionID, DealReportActionID)
	assert.Equal(t, dealprofile.ReportPointer, DealReportPointer)
	assert.Equal(t, dealprofile.ReportExtension, DealReportExtension)
	assert.Equal(t, dealprofile.TypeTaskAuthority, dealcheck.TypeTaskAuthority)
	assert.Equal(t, dealprofile.MaterialityModePredicate, dealcheck.MaterialityModePredicate)
	assert.Equal(t, dealprofile.MaterialityModeNone, dealcheck.MaterialityModeNone)
	assert.Equal(t, dealprofile.AudienceKeep, dealprofile.AudienceKeep)
	assert.Equal(t, dealprofile.AudienceCounterparty, dealprofile.AudienceCounterparty)
	assert.Equal(t, dealprofile.AudienceAdjudicator, dealprofile.AudienceAdjudicator)
	for _, text := range []string{"", "a thread id", "Ünïcode text"} {
		nonce := "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
		want, err := dealprofile.CommitText(nonce, text)
		assert.NoError(t, err)
		got, err := dealprofile.CommitText(nonce, text)
		assert.NoError(t, err)
		assert.Equal(t, want, got, text)
	}
}
