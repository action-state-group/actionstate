package pack

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

// noCapsulectl fails a test that asks a binary for what the host answers.
func noCapsulectl(t *testing.T) {
	t.Helper()
	t.Setenv("CAPSULECTL", filepath.Join(t.TempDir(), "absent"))
}

func TestAHostAnswersInsteadOfCapsulectl(t *testing.T) {
	noCapsulectl(t)
	var checked []string
	host := Host{
		Cards: func() ([]string, error) { return []string{"obligation-results"}, nil },
		CheckWording: func(pack []byte, digest string) error {
			if digest != digestHex(pack) {
				t.Errorf("digest %s", digest)
			}
			checked = append(checked, digest)
			return nil
		},
	}
	for _, pack := range []string{"eu-ai-act-obligations", "everyday-rules"} {
		if _, issues, err := ValidateSourceWith([]byte(readPackSource(t, pack)), host); err != nil || len(issues) > 0 {
			t.Fatalf("%s: %v %q", pack, err, issues)
		}
	}
	if len(checked) == 0 {
		t.Error("the wording was not checked")
	}
	refusing := host
	refusing.CheckWording = func([]byte, string) error { return errors.New("the views do not read it") }
	_, issues, err := ValidateSourceWith([]byte(readPackSource(t, "eu-ai-act-obligations")), refusing)
	if err != nil || !slices.Contains(issues, "the views do not read it") {
		t.Errorf("issues %q, %v", issues, err)
	}
}
