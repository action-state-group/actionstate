package presentationplugin

import (
	"encoding/base64"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const newerFormatNotice = "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid. It is not: they need to update."

func TestOlderReaderNoticeAsksEveryBundleInside(t *testing.T) {
	stated := func(leaf string) map[string]any {
		return map[string]any{"completeness_certificate": map[string]any{"leaf": leaf}}
	}
	inside := func(leaf string) map[string]any {
		raw, err := json.Marshal(stated(leaf))
		require.NoError(t, err)
		b := stated("cll-02")
		b["extensions"] = map[string]any{"deals": []any{base64.RawURLEncoding.EncodeToString(raw)}}
		return b
	}
	assert.Equal(t, newerFormatNotice, olderReaderNotice(stated("mmr-profile-01")))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(inside("mmr-profile-01")))
	assert.Empty(t, olderReaderNotice(inside("cll-02")))
}

func TestPresentationBuildWarnsAboutOlderReaders(t *testing.T) {
	for bundle, want := range map[string]bool{presentationBuildBundle: false, "../../../report/go/testdata/derived-report/bundle.json": true} {
		out, err := invoke(t, "", "presentation", "build", "--bundle", bundle, "--out", filepath.Join(t.TempDir(), "page.html"))
		require.NoError(t, err, out)
		times := map[bool]int{true: 2}[want] // on stderr and in the result
		assert.Equal(t, times, strings.Count(out, newerFormatNotice), bundle)
	}
}

// fileWritersWithoutNotice are the functions that write a file or print bytes
// and say no notice, each with its reason. A new writer fails the test below
// until it says the notice or is listed here.
var fileWritersWithoutNotice = map[string]string{}

// Every function that writes bytes out says the older reader notice or states
// why its file needs none, so a new command cannot write a bundle silently.
func TestEveryFileWriterSaysTheNoticeOrWhyNot(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	excused := map[string]bool{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			writes, says := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch calledName(call.Fun) {
				case "AtomicFile", "WriteFile", "writeNewFile", "writeNewFileAfter", "OutOrStdout().Write":
					writes = true
				case "sayOlderReaders", "addReaderNotice", "olderReaderNotice":
					says = true
				}
				return true
			})
			name := path + " " + fn.Name.Name
			reason, listed := fileWritersWithoutNotice[name]
			excused[name] = listed && writes && !says
			if writes && !says {
				assert.NotEmpty(t, reason, "%s writes a file: say the older reader notice when it can hold a bundle, or list why not", name)
			}
		}
	}
	for name := range fileWritersWithoutNotice {
		assert.True(t, excused[name], "%s is listed and needs no excuse any more", name)
	}
}

// calledName is the function a call names, without its package or receiver;
// a Write is named only on the command's output.
func calledName(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		if on, ok := f.X.(*ast.CallExpr); ok && f.Sel.Name == "Write" {
			return calledName(on.Fun) + "().Write"
		}
		return f.Sel.Name
	}
	return ""
}
