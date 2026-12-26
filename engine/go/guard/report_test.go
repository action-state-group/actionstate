package guard

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// A reason is read by the buyer in the chat question and by whoever reads the
// guard report, so the shared text names neither of them (actionstate#3376).
var namesAReader = regexp.MustCompile(`(?i)the user|operator`)

func TestFailReasonTexts(t *testing.T) {
	for id, want := range map[string]string{
		"counterparty_seen_before": "a first-time counterparty",
		"recipient_seen_before":    "a first-time recipient",
		"offer_fields_changed":     "the offer differs from what was asked for",
	} {
		if got := failReason(Constraint{ID: id}, nil); got != want {
			t.Errorf("failReason(%s) = %q, want %q", id, got, want)
		}
	}
}

// A new case of failReason, or of the helpers whose text it returns, cannot
// name a reader either.
func TestFailReasonNamesNoReader(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "report.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]bool{"failReason": true, "overReason": true, "merchantLimit": true, "perDealMerchant": true, "profileMerchant": true}
	seen := 0
	ast.Inspect(file, func(n ast.Node) bool {
		var name string
		switch d := n.(type) {
		case *ast.FuncDecl:
			name = d.Name.Name
		case *ast.ValueSpec:
			name = d.Names[0].Name
		default:
			return true
		}
		if !texts[name] {
			return true
		}
		seen++
		ast.Inspect(n, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				text, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				if namesAReader.MatchString(text) {
					t.Errorf("%s: %q names a reader", name, text)
				}
			}
			return true
		})
		return false
	})
	if seen != len(texts) {
		t.Fatalf("found %d of the %d declarations that hold reason texts", seen, len(texts))
	}
}

// failReason also passes on each check's own note, so every reason the shared
// vectors produce is read too. The one exception is a seller rule's, where "the
// user" is the seller's customer and not the reader (ruled on actionstate#3376).
func TestGoldenReasonsNameNoReader(t *testing.T) {
	attributedClaim := regexp.MustCompile(`^a claim attributed to the user \([a-z_]+\) passes only with its words, and none were given with the check$`)
	raw, err := os.ReadFile(filepath.Join("testdata", "report-goldens.json"))
	if err != nil {
		t.Fatal(err)
	}
	var goldens any
	if err := json.Unmarshal(raw, &goldens); err != nil {
		t.Fatal(err)
	}
	reasons := 0
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for key, member := range v {
				if text, ok := member.(string); ok && key == "reason" {
					reasons++
					if namesAReader.MatchString(text) && !attributedClaim.MatchString(text) {
						t.Errorf("reason %q names a reader", text)
					}
				}
				walk(member)
			}
		case []any:
			for _, member := range v {
				walk(member)
			}
		}
	}
	walk(goldens)
	if reasons == 0 {
		t.Fatal("the goldens hold no reason")
	}
}
