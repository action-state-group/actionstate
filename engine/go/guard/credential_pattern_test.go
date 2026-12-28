package guard

import (
	"testing"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

// The forms asg/everyday/0.3.13 stops, and the ordinary texts that must still
// pass. engine/python/tests/test_credential_pattern.py holds the same lists, so
// the two engines give one answer.
var (
	stoppedTexts = []string{
		"OTP: 123456", "OTP is 123456", "Your OTP is 4821", "your code is 123456", "your code: 123456",
		"123456 is your verification code", "Your security code is 123", "security code: 1234",
		"login code: 90211", "sign-in code 482913", "verification code 123456", "verification\u00a0code 123456",
		"password\u00a0is hunter2", "verification code \U0001CCF1\U0001CCF2\U0001CCF3\U0001CCF4\U0001CCF5\U0001CCF6",
		"verification code \uff11\uff12\uff13\uff14\uff15\uff16", "verification\u000bcode 123456", "password is\u00a0hunter2", "OTP:\u202f123456", "CVV 123", "CVC: 123",
		"PIN: 1234", "my PIN is 1234", "PIN 4821", "my pin is 1234", "your code is 123456 for the door",
		"The gate security code for the courier is 4821", "the password is on the fridge",
	}
	passedTexts = []string{
		"Order number 123456", "Your order 4829-1193 has shipped", "Postcode SW1A 1AA", "ZIP 94103",
		"Use code 20% off at checkout", "Use code SAVE2024 for 20% off", "The door code is 4821",
		"Your discount code is 123456", "Tracking number 1Z999AA10123456784", "Your booking code is ABC123",
		"Area code 415", "The code of conduct is attached", "Please reset your password",
		"Your code is 2024 compliant", "Product code: 884213", "The security deposit is 500",
		"Flight UA 1234, confirmation 889201", "pin the message from 2026", "PIN code area 560001",
		"Please pin 1234 Main Street to the map", "Your code is 4821",
	}
)

func TestCredentialFormsOfEveryday0313(t *testing.T) {
	p, err := pack.LoadEveryday0313()
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEngine(p)
	if err != nil {
		t.Fatal(err)
	}
	matched := func(text string) bool {
		return checkCredentialPattern(Action{OutgoingContent: &text}, e.patterns, e.spacedContent).Result == Fail
	}
	for _, text := range stoppedTexts {
		if !matched(text) {
			t.Errorf("not stopped: %q", text)
		}
	}
	for _, text := range passedTexts {
		if matched(text) {
			t.Errorf("stopped: %q", text)
		}
	}
}
