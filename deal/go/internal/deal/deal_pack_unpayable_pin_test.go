// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only a check-adapter pin with send_payload true can pass a deal's payment (#2682): each pin that
// the by-hand run found refusing every payment is named, the working pin is not.
func TestOnlyACheckAdapterPinWithSendPayloadCanPay(t *testing.T) {
	plugin := []string{"/bin/capsulectl-actionstate", "check-plugin"}
	custom := []string{"/bin/own-plugin", "check-plugin"}
	adapter := []string{"/bin/capsulectl-deal", checkAdapterName, "--inner-pin", "inner.json"}
	for _, c := range []struct {
		name  string
		pin   cli.ProfileRulesChecker
		fault string
	}{
		{"a direct check-plugin, no send_payload", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: plugin}, "the pinned command is capsulectl-actionstate check-plugin, which does not read a deal's payload (only check-adapter does)"},
		{"a direct check-plugin, send_payload true", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: plugin, SendPayload: true}, "the pinned command is capsulectl-actionstate check-plugin, which does not read a deal's payload (only check-adapter does)"},
		{"the adapter, no send_payload", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: adapter}, "send_payload is not true"},
		{"the adapter with send_payload", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: adapter, SendPayload: true}, ""},
		{"a person's own plugin whose name starts like the core's", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: []string{"/opt/shop/capsulectl-actionstate-custom", "check-plugin"}}, ""},
		{"a person's own plugin named as a second version of the core's", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: []string{"/opt/shop/capsulectl-actionstate-v2-retail", "check-plugin"}}, ""},
		{"a person's own plugin with a subcommand named check-plugin", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: custom}, ""},
		{"another plugin is not judged", cli.ProfileRulesChecker{Protocol: cli.CheckProtocol, Command: []string{"/bin/own-plugin", "serve"}}, ""},
	} {
		assert.Equal(t, c.fault, payablePinFault(c.pin), c.name)
	}
	assert.Contains(t, unpayablePinStop("send_payload is not true", sideOf(false), false), "The retail rules were not approved")
	assert.Contains(t, unpayablePinStop("x", sideOf(false), true), "references/setup.md")
}

// The refusal comes before the person is asked: `deal pack approve` with each pin that can never pay seals
// nothing and says the rules were not approved; the check-adapter pin with send_payload is still asked.
func TestApproveRefusesAPinThatCanNeverPayBeforeAskingThePerson(t *testing.T) {
	for name, pin := range map[string]func(stub string, key string) map[string]any{
		"check-plugin without send_payload": func(stub, key string) map[string]any {
			return map[string]any{"command": []string{stub, "check-plugin"}, "protocol": cli.CheckProtocol, "approver_keys": []string{key}}
		},
		"check-plugin with send_payload true": func(stub, key string) map[string]any {
			return map[string]any{"command": []string{stub, "check-plugin"}, "protocol": cli.CheckProtocol, "approver_keys": []string{key}, "send_payload": true}
		},
		"check-adapter without send_payload": func(stub, key string) map[string]any {
			return map[string]any{"command": []string{stub, checkAdapterName}, "protocol": cli.CheckProtocol, "approver_keys": []string{key}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			newV1Side(t)
			stub := homeStub(t, "capsulectl-actionstate", "echo '{}'")
			trustRoots(t, filepath.Dir(stub))
			keys := newContractKeys(t)
			pinChecker(t, pin(stub, pubHex(keys.person)))
			n := len(checkLogCapsules(t))
			for what, ask := range map[string][]string{"retail": {retailPackPath(t)}, "selling": {testSellerPack(t)}, "retail ": {retailPackPath(t), "--show-card"}, "selling ": {testSellerPack(t), "--show-card"}} {
				out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "pack", "approve", "--pack"}, ask...)...)
				require.ErrorIs(t, err, cli.ErrRefused, out)
				assert.Contains(t, out, "The "+strings.TrimSpace(what)+" rules were not approved")
				assert.Contains(t, out, "references/setup.md")
				assert.NotContains(t, out, `"card"`)
			}
			assert.Len(t, checkLogCapsules(t), n, "nothing was asked or sealed")
		})
	}
}

// Rules approved earlier under a pin that is later one that can never pay get the same words at the
// admit, not first at the payment (#2682).
func TestAdmitSaysAPinThatCanNeverPayInTheSameWords(t *testing.T) {
	keys := approvedRetail(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	stub := homeStub(t, "capsulectl-actionstate", "echo '{}'")
	trustRoots(t, filepath.Dir(stub))
	pinChecker(t, map[string]any{"command": []string{stub, "check-plugin"}, "protocol": cli.CheckProtocol, "approver_keys": []string{pubHex(keys.person)}})
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, cli.ErrRefused, out)
	assert.Contains(t, out+err.Error(), "check plugin pin can never send a payment")
	assert.Contains(t, out+err.Error(), "The retail rules were approved earlier")
	assert.Contains(t, out, "Nothing was ordered or paid", "the admit form of the person's words")

	// A new pin that works needs no new approval: the standing approval is read from the check log, by the approver keys.
	pinChecker(t, map[string]any{"command": []string{stub, checkAdapterName}, "protocol": cli.CheckProtocol, "approver_keys": []string{pubHex(keys.person)}, "send_payload": true})
	again := dealRun(t, "pack", "approve", "--pack", retailPackPath(t))
	assert.Contains(t, again["note"], "already approved")
	assert.Empty(t, admissionEvents(t, dealID), "nothing was admitted")
}

// The fix setup.md gives (the check-adapter pin with send_payload: true and the old rules checker as
// its inner pin) lets the payment pass from a pin that refused it (#2682): from the adapter without
// send_payload the send refuses with payload_required, and after the person replaces the pin as the
// page says, the same payment is sent.
func TestReplacingAFaultyPinAsSetupSaysLetsThePaymentPass(t *testing.T) {
	good := checkerPrints("allow", passFinding)
	h, check, _ := contractChecked(t, good, good, func(pin map[string]any) { delete(pin, "send_payload") })
	assert.NotEmpty(t, payablePinFault(sessionPinOf(t)), "the profile's pin is the faulty one")
	_, err := invoke(t, "", sentArgs(h, check)...)
	require.ErrorIs(t, err, cli.ErrRefused, "the faulty pin refuses the payment")

	pinAdapter(t, good, good, nil) // the pin setup.md writes: check-adapter, send_payload true, the inner pin kept
	assert.Empty(t, payablePinFault(sessionPinOf(t)))
	out, err := invoke(t, "", sentArgs(h, check)...)
	require.NoError(t, err, out)
	require.NotNil(t, sendRow(t, h.dealID, check), "the payment was sent")
}

// sessionPinOf is the profile's check plugin pin as the session reads it.
func sessionPinOf(t *testing.T) cli.ProfileRulesChecker {
	t.Helper()
	var pin cli.ProfileRulesChecker
	withSession(t, func(s *dealSession) {
		require.NotNil(t, s.contract)
		pin = s.contract.pin
	})
	return pin
}
