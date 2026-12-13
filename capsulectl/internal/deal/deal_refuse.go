// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"slices"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/evidencerequest"
	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook"
	"github.com/spf13/cobra"
)

// refuseReasons are the reasons `deal refuse` signs, a closed set
// (evidencebook#1695): the ones a responder gives for a request it did not
// run, or holds no answer for.
var refuseReasons = []string{
	evidencerequest.ReasonRequestUnauthenticated,
	evidencerequest.ReasonCapacityExceeded,
	evidencebook.ReasonRequestMalformed,
	evidencebook.ReasonDerivationUnsupported,
	evidencebook.ReasonPolicyDeclined,
}

// dealRefuseCommand is `deal refuse`: the signed refusal `deal respond`
// writes for a request in evidence-interop's shape, for a request the
// responder never ran. It reads the profile and its signing key only: no deal
// store is opened, so it works while the store is locked or missing and
// records nothing.
func dealRefuseCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "refuse",
		Short: "Sign a refusal for a request you did not run (records nothing in the book)",
		Long: `Sign the refusal of an evidence request you did not run, with your profile's
key, in the form 'deal respond' writes: issued_at, key_id, reason,
request_digest and sig. It records nothing in the book: no deal store is
opened. To decline a request 'deal respond' held, use 'deal decline'.

--reason is one of: ` + strings.Join(refuseReasons, ", ") + `.`,
		Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			reason, _ := c.Flags().GetString("reason")
			if !slices.Contains(refuseReasons, reason) {
				return cli.InputError("--reason must be one of: " + strings.Join(refuseReasons, ", "))
			}
			digest, err := refusedDigest(c)
			if err != nil {
				return err
			}
			p, err := cli.Selected(c)
			if err != nil {
				return err
			}
			key, err := cli.PrivateKey(p.Signing)
			if err != nil {
				return err
			}
			if err = cli.RequirePublisherKey(p, key); err != nil {
				return err
			}
			signer, err := evidencebook.NewEd25519Signer(key)
			if err != nil {
				return err
			}
			refusal := evidencebook.Refusal{RequestDigest: digest, Reason: reason, IssuedAt: evidencerequest.ProfileTime(cli.Clock().UTC()), KeyID: evidencebook.KeyID(signer)}
			if refusal, err = refusal.Sign(c.Context(), signer); err != nil {
				return err
			}
			reply, err := evidencerequest.EncodeReply(evidencerequest.MediaTypeJSON, nil, &refusal)
			if err != nil {
				return err
			}
			path, _ := c.Flags().GetString("output")
			if path == "" {
				_, err = c.OutOrStdout().Write(append(reply.Octets, '\n'))
				return err
			}
			if err = cli.AtomicFile(path, reply.Octets, false); err != nil {
				return err
			}
			return cli.Output(c, map[string]any{"outcome": evidencebook.OutcomeRefusal, "reason": reason, "request_digest": digest, "key_id": refusal.KeyID, "output": path})
		},
	}
	cmd.Flags().String("request", "", "The request file, as received")
	cmd.Flags().String("request-digest", "", "The request's SHA-256 in hex, when you hold only that")
	cmd.Flags().String("reason", "", "Why: "+strings.Join(refuseReasons, ", "))
	cmd.Flags().String("output", "", "Where to write the signed refusal (default: standard output)")
	return cmd
}

// refusedDigest is the digest --request or --request-digest names; exactly one
// of them is given.
func refusedDigest(c *cobra.Command) (string, error) {
	file, _ := c.Flags().GetString("request")
	digest, _ := c.Flags().GetString("request-digest")
	switch {
	case (file == "") == (digest == ""):
		return "", cli.InputError("give one of --request FILE or --request-digest HEX")
	case digest != "":
		if !cli.Hex64.MatchString(digest) {
			return "", cli.InputError("--request-digest is 64 lowercase hex characters")
		}
		return digest, nil
	}
	raw, err := cli.ReadInput(file)
	if err != nil {
		return "", err
	}
	return evidencerequest.Digest(raw), nil
}
