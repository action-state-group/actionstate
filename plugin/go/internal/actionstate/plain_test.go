package actionstate

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTheDoctorsPlainFormKeepsEveryIssue(t *testing.T) {
	assert.Equal(t, "Nothing wrong found.\n", plainDoctor(map[string]any{"ok": true, "issues": []any{}}))
	assert.Equal(t, "Problems found: 2.\n- no skill\n- wrong version\n", plainDoctor(map[string]any{"ok": false, "issues": []any{
		map[string]any{"code": "a", "message": "no skill"}, map[string]any{"code": "b", "message": "wrong version"}}}))
}
