package deal

import (
	"context"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// pageKeysContext carries the ML-DSA public keys a page is built with: the
// profile's trusted_cose_keys, as the hex strings `verify --trusted-cose-key`
// takes. A page over ML-DSA records needs them twice: for the verify run whose
// report it carries, and for its own check in the reader's browser, which says
// the page's writer supplied the key (actionstate#2566).
type pageKeysContext struct{}

func withPageKeys(ctx context.Context, trusted []string) context.Context {
	return context.WithValue(ctx, pageKeysContext{}, trusted)
}

func pageKeyHex(ctx context.Context) []string {
	trusted, _ := ctx.Value(pageKeysContext{}).([]string)
	return trusted
}

func pageKeys(ctx context.Context) ([]cosekey.Key, error) {
	return cli.ParseCOSEKeys(pageKeyHex(ctx))
}

// refuseMLDSAPage refuses a page over records signed with ML-DSA unless every
// producer signature verifies under the page's keys: without them the page
// could only say the bundle did not verify. Every writer of a page calls it.
func refuseMLDSAPage(ctx context.Context, value map[string]interface{}) error {
	if !hasMLDSARecord(value) {
		return nil
	}
	keys, err := pageKeys(ctx)
	if err != nil {
		return err
	}
	for _, claim := range aacbundle.VerifyStrict(value, aacbundle.StrictOptions{Options: aacbundle.Options{CandidateKeys: keys}}).Claims {
		if claim.Name == "signatures" && claim.Status == "pass" {
			return nil
		}
	}
	return cli.Hint(cli.ErrInput, "no page can be made: an ML-DSA record names no key in the profile's trusted_cose_keys: list its public key there, or write the bundle with --bundle and check it with `capsulectl deal verify --bundle`")
}
