package deal

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The deal skill is the one agent skill for the deal and book plugins.

const dealSkillDir = "../../../../skills/deal"

func readSkillText(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dealSkillDir, rel))
	require.NoError(t, err)
	return string(raw)
}

// section returns the text under a "## name" heading, up to the next "## ".
func section(t *testing.T, text, name string) string {
	t.Helper()
	_, tail, ok := strings.Cut(text, "\n## "+name+"\n")
	require.True(t, ok, "the %q section is missing", name)
	body, _, _ := strings.Cut(tail, "\n## ")
	return body
}

var mdLink = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// githubAnchor is the id GitHub gives a Markdown heading.
func githubAnchor(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func anchorsOf(text string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if h, ok := strings.CutPrefix(strings.TrimLeft(line, "#"), " "); ok && strings.HasPrefix(line, "#") {
			out[githubAnchor(h)] = true
		}
	}
	return out
}

// Every relative link in the skill's Markdown resolves inside the tree as
// released (deal-skill-$V.tar.gz is the skills/deal tree), anchors included.
func TestDealSkillRelativeLinksResolve(t *testing.T) {
	err := filepath.WalkDir(dealSkillDir, func(path string, d fs.DirEntry, err error) error {
		require.NoError(t, err)
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		for _, m := range mdLink.FindAllStringSubmatch(string(raw), -1) {
			target := m[1]
			if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			file, anchor, _ := strings.Cut(target, "#")
			dest := path
			if file != "" {
				dest = filepath.Join(filepath.Dir(path), file)
			}
			info, err := os.Stat(dest)
			if !assert.NoError(t, err, "%s links to %s", path, target) {
				continue
			}
			if anchor == "" || info.IsDir() || filepath.Ext(dest) != ".md" {
				continue
			}
			text, err := os.ReadFile(dest)
			require.NoError(t, err)
			assert.True(t, anchorsOf(string(text))[anchor], "%s links to %s: no such heading", path, target)
		}
		return nil
	})
	require.NoError(t, err)
}

// The skill's text as the agent may read it: SKILL.md, then every guide it
// opens.
func dealSkillProcedureText(t *testing.T) string {
	t.Helper()
	guides, err := filepath.Glob(filepath.Join(dealSkillDir, "references", "*.md"))
	require.NoError(t, err)
	require.NotEmpty(t, guides)
	text := readSkillText(t, "SKILL.md")
	for _, guide := range guides {
		raw, err := os.ReadFile(guide)
		require.NoError(t, err)
		text += "\n" + string(raw)
	}
	return text
}
