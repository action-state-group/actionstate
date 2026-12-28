package book

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTheDoctorsPlainFormKeepsEveryFinding(t *testing.T) {
	assert.Equal(t, "Findings: 0.\n", plainDoctor(map[string]any{}))
	assert.Equal(t, "Findings: 1.\n- witness: warn. no receipt yet\n", plainDoctor(map[string]any{"findings": []any{
		map[string]any{"check": "witness", "state": "warn", "detail": "no receipt yet"}}}))
}
