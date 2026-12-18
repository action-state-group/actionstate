// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hintView is what a drawn page shows of the host's re-check command: the
// text of its [data-verifier-hint] element and the title of the section that
// holds it.
type hintView struct {
	Hints   []string `json:"hints"`
	Holders []struct {
		Page    string `json:"page"`
		Checked bool   `json:"checked"`
		Title   string `json:"title"`
	} `json:"holders"`
	Errors []any `json:"errors"`
}

const hintViewScript = `(() => {
  const nodes = [...document.querySelectorAll("[data-verifier-hint]")];
  return {
    hints: nodes.map((n) => n.textContent),
    // The command sits in the core's Verification page, inside its
    // checked-by block (.cv-checked: a details with a summary, or on the v1
    // page a section with an h4), not under another page or block
    // (capsule-viewer#796, 145aadc5, removed the "Verification" heading).
    holders: nodes.map((n) => {
      const page = n.closest("[data-page]");
      const checked = n.closest(".cv-checked");
      const title = checked && checked.querySelector(":scope > summary, :scope > h4");
      return { page: page ? page.getAttribute("data-page") : "", checked: checked !== null, title: title ? title.tagName.toLowerCase() : "" };
    }),
    errors: window.__renderErrors || [],
  };
})()`

// Every page capsulectl draws with capsule-viewer passes the viewer core its
// host's re-check command as verifierHint (capsule-viewer#532, Sherlock2: the
// core names no command, the host does), so the page's Verification section
// names the command a reader runs to check the file. One page per kind
// capsulectl draws: an x-deal-v0 copy and an x-deal-v1 copy. The command is the page's own
// (dealVerifyCommand), naming the file the page is saved as.
func TestDrawnPagesNameTheReCheckCommand(t *testing.T) {
	chrome := chromeOrSkip(t)
	read := func(t *testing.T, page string) hintView {
		t.Helper()
		var got hintView
		chrome.open(t, "file://"+page, presentationViews[1]).eval(t, hintViewScript, &got)
		require.Empty(t, got.Errors)
		return got
	}
	assertHint := func(t *testing.T, got hintView, page string, titles ...string) {
		t.Helper()
		want := dealVerifyCommand(page)
		require.Equal(t, []string{want}, got.Hints, "the page names its re-check command once")
		require.Len(t, got.Holders, 1)
		assert.Equal(t, "verification", got.Holders[0].Page, "in the core's Verification page, the one that tells a checker what to run")
		assert.True(t, got.Holders[0].Checked, "inside its checked-by block")
		if len(titles) == 0 {
			titles = []string{"summary", "h4"}
		}
		assert.Contains(t, titles, got.Holders[0].Title, "under that block's own title")
	}

	t.Run("x-deal-v0 copy", func(t *testing.T) {
		dealFixture(t)
		id, _, _ := fawnDeal(t)
		page := filepath.Join(t.TempDir(), "page.html")
		dealRun(t, "report", "--deal", id, "--html", page)
		// The v0 receipt ends on the shared Technical details section as the v1
		// receipt does, so its section has no title of its own either
		// (capsule-viewer#1160, 0.33.0).
		assertHint(t, read(t, page), page, "")
	})

	t.Run("x-deal-v1 copy", func(t *testing.T) {
		usePluginVerify(t)
		h := agreedBoth(t, offerTo)
		h.buyer.act(t)
		page := filepath.Join(t.TempDir(), "receipt.html")
		dealRun(t, "report", "--deal", h.dealID, "--html", page)
		// The x-deal-v1 receipt's section has no title of its own: Technical
		// details is the disclosure around it (capsule-viewer 0.32.0).
		assertHint(t, read(t, page), page, "")
	})
}
