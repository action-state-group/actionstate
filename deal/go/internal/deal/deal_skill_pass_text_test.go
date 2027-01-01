package deal

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The hand run's recipe (goose/recipe.py) reaches Claude Code ACP only through its first message, never its instructions
// (examples/ard/goose/open-windows.py, evidencebook#588): at c3975e01 and e0af2801 the agent never saw the skill and
// answered from its own tools. The message must name SKILL.md (a file that exists), the references directory and the
// order, in English, with the deal profile.
func TestHandRunRecipeFirstMessageLoadsTheSkill(t *testing.T) {
	script, err := filepath.Abs(filepath.Join(dealSkillDir, "goose", "recipe.py"))
	require.NoError(t, err)
	out, err := exec.Command("python3", "-I", script, "--profile-dir", "/scratch/deal", "--print-json").Output()
	require.NoError(t, err)
	var r struct {
		Prompt       string           `json:"prompt"`
		Instructions string           `json:"instructions"`
		Extensions   []map[string]any `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(out, &r))

	skill, err := filepath.Abs(filepath.Join(dealSkillDir, "SKILL.md"))
	require.NoError(t, err)
	if resolved, err := filepath.EvalSymlinks(skill); err == nil {
		skill = resolved
	}
	assert.FileExists(t, skill)
	assert.Contains(t, r.Prompt, "read the deal skill in full at "+skill)
	assert.Contains(t, r.Prompt, filepath.Join(filepath.Dir(skill), "references"))
	assert.Contains(t, r.Prompt, "--profile deal")
	assert.Contains(t, r.Prompt, "/scratch/deal")
	assert.True(t, strings.HasSuffix(r.Prompt, "Order the cat sticker in my cart at Example Stickers"), "the request ends the first message")
	assert.True(t, strings.HasPrefix(r.Prompt, "Reply in English."))
	assert.NotEmpty(t, r.Extensions)
}
