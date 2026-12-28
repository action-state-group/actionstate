package admission

import "testing"

// A payment term of another type than a string is refused, never read as
// absent (actionstate#3836).
func TestWrongTypeTermIsRefused(t *testing.T) {
	for _, raw := range []string{
		`{"payment":{"rail":"invoice","term":30}}`,
		`{"payment":{"rail":"invoice","term":["30 days"]}}`,
		`{"payment":{"rail":"invoice","term":true}}`,
	} {
		if _, err := DecodeInputs([]byte(raw)); err == nil {
			t.Errorf("%s decoded", raw)
		}
	}
}
