package deal

import (
	"encoding/base64"
	"math/rand"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The base64 of a checkpoint's signature or of a payload is random-looking: a short word turns up in it by
// chance between two of its "+", "/", "-" or "_", and must not refuse an honest copy (actionstate#2856).
func TestAWordSpeltByChanceInASignedFieldIsNotAPersonalDetail(t *testing.T) {
	pad := strings.Repeat("Qx7k", 12)
	cose := "0oRY" + pad + "+mall/" + pad + "Qx"
	_, err := gateBase64(cose)
	require.NoError(t, err)
	// A payload's encoding that happens to hold a short word between two separators, found with a fixed seed;
	// the person's name is then that word.
	r, payload, name := rand.New(rand.NewSource(1)), "", ""
	between := regexp.MustCompile(`[-_]([A-Za-z]{2,3})[-_]`)
	for tries := 0; name == ""; tries++ {
		require.Less(t, tries, 100_000, "no such payload with this seed")
		runes := make([]rune, 40)
		for i := range runes {
			runes[i] = rune(0x80 + r.Intn(0x700))
		}
		payload = base64.RawURLEncoding.EncodeToString([]byte(`{"k":"` + string(runes) + `"}`))
		if m := between.FindStringSubmatch(payload); m != nil {
			name = strings.ToLower(m[1])
		}
	}
	signed := `{"checkpoint":{"cose":"` + cose + `"},"extensions":{"evidencebook/payloads":{"d":"` + payload + `"}}}`
	for _, c := range []struct{ words, places []string }{{nil, []string{"Mall"}}, {[]string{name}, nil}} {
		assert.NoError(t, gateCheck([]byte(signed), nil, c.words, c.places, nil, 0), "%v %v", c.words, c.places)
	}
}

// Only those two fields, and only when well formed: the same word anywhere else still refuses.
func TestAShortWordOutsideTheSignedFieldsStillRefuses(t *testing.T) {
	long := strings.Repeat("Qx7k", 20) + "+mall/" + strings.Repeat("Qx7k", 20)
	spelt := "0oRY" + long
	for name, data := range map[string]string{
		"a text field":                   `{"note":"meet at the mall"}`,
		"a file name":                    `{"file":"receipt-mall.pdf"}`,
		"a URL":                          `{"url":"https://shop.example/mall/order"}`,
		"an unknown field":               `{"cose":"` + spelt + `"}`,
		"a signature field by name":      `{"signature":"` + long + `"}`,
		"a cose that is no COSE_Sign1":   `{"checkpoint":{"cose":"` + long + `"}}`,
		"a cose that is not base64":      `{"checkpoint":{"cose":"ask at the mall"}}`,
		"a payload that is not JSON":     `{"extensions":{"evidencebook/payloads":{"d":"` + long + `"}}}`,
		"a payload's own text":           `{"extensions":{"evidencebook/payloads":{"d":"` + base64.RawURLEncoding.EncodeToString([]byte(`{"note":"the mall"}`)) + `"}}}`,
		"text beside a well-formed cose": `{"checkpoint":{"cose":"0oRYQx7k"},"note":"the mall"}`,
		"not a bundle":                   `mall`,
	} {
		assert.Error(t, gateCheck([]byte(data), nil, nil, []string{"Mall"}, nil, 0), name)
	}
}
