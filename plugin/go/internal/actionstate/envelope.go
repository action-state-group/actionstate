// SPDX-License-Identifier: Apache-2.0

package actionstate

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

const (
	envelopeSchema = "CapabilityEnvelope/v0"
	openingsSchema = "CapabilityEnvelopeOpenings/v0"
)

// actionClasses are the eighteen classes an envelope must state, as the
// actionstate-rules skill lists them.
var actionClasses = []string{
	"money.purchase", "money.transfer", "money.subscription", "money.refund",
	"booking.create", "booking.modify", "booking.cancel",
	"communication.send", "communication.publish",
	"disclosure.personal", "disclosure.secret", "agreement.accept",
	"marketplace.offer", "marketplace.sale", "data.delete",
	"account.security_change", "background.schedule", "external_commitment.other",
}

var evidenceBases = map[string]bool{
	"directly_observed": true, "visible_in_settings": true, "documented_by_platform": true,
	"model_instruction": true, "platform_self_report": true, "inferred": true, "unknown": true,
}

var knowledgeValues = map[string]bool{"known": true, "known_with_material_unknowns": true, "completely_unknown": true}

// decodeEnvelope reads an envelope and refuses what is not a
// CapabilityEnvelope/v0 with all eighteen classes, each with a known
// knowledge value and evidence basis.
func decodeEnvelope(raw []byte, committed bool) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var env map[string]any
	if err := dec.Decode(&env); err != nil || env == nil {
		return nil, cli.InputError("the envelope is not a JSON object")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, cli.InputError("the envelope holds more than one JSON value, or trailing text")
	}
	if env["schema"] != envelopeSchema {
		return nil, cli.InputError("the envelope's schema is not " + envelopeSchema)
	}
	if _, ok := env["summary"]; ok && !committed {
		return nil, cli.InputError("the envelope states a summary: leave it out, the plugin computes it")
	}
	classes, _ := env["action_classes"].(map[string]any)
	for _, name := range actionClasses {
		c, ok := classes[name].(map[string]any)
		if !ok {
			return nil, cli.InputError("the envelope states no action class " + name + ": all eighteen are needed")
		}
		if k, _ := c["knowledge"].(string); !knowledgeValues[k] {
			return nil, cli.InputError("action class " + name + " has no valid knowledge value")
		}
		ev, _ := c["evidence"].(map[string]any)
		if b, _ := ev["basis"].(string); !evidenceBases[b] {
			return nil, cli.InputError("action class " + name + " has no valid evidence basis")
		}
	}
	if committed {
		if err := checkCommitted(env); err != nil {
			return nil, err
		}
	}
	if len(classes) != len(actionClasses) {
		return nil, cli.InputError("the envelope states an action class that is not one of the eighteen")
	}
	return env, nil
}

// checkCommitted refuses a "committed" envelope that still holds plaintext
// detail or an evidence object without a well-formed commitment.
func checkCommitted(v any) error {
	switch x := v.(type) {
	case map[string]any:
		if _, isEvidence := x["basis"]; isEvidence {
			if _, plain := x["detail"]; plain {
				return cli.InputError("the envelope still holds a plaintext detail: run `rules commit-envelope` and use its file")
			}
			d, _ := x["detail_commitment"].(string)
			if x["commit_alg"] != commitAlg || len(d) != 64 || strings.Trim(d, "0123456789abcdef") != "" {
				if _, has := x["detail_commitment"]; has || x["commit_alg"] != nil {
					return cli.InputError("the envelope has a detail_commitment that is not a " + commitAlg + " digest")
				}
			}
		}
		for _, e := range x {
			if err := checkCommitted(e); err != nil {
				return err
			}
		}
	case []any:
		for _, e := range x {
			if err := checkCommitted(e); err != nil {
				return err
			}
		}
	}
	return nil
}

const commitAlg = "sha256-jcs-nonce256"

type opening struct {
	Commitment string `json:"commitment"`
	Nonce      string `json:"nonce"`
	Text       string `json:"text"`
}

// commitDetails replaces the string `detail` of every evidence object (an
// object with a `basis`) in v with detail_commitment, the salted commitment
// SHA-256(JCS({"nonce","text"})) over a 32-byte nonce, and names the algorithm
// beside it. It returns the openings. An envelope that already holds a
// commitment is refused.
func commitDetails(v any, openings *[]opening) error {
	switch x := v.(type) {
	case map[string]any:
		if _, done := x["detail_commitment"]; done {
			return cli.InputError("the envelope is already committed: commit the file you wrote, not committed/envelope.json")
		}
		if _, isEvidence := x["basis"]; isEvidence {
			if text, ok := x["detail"].(string); ok {
				nonce := make([]byte, 32)
				if _, err := rand.Read(nonce); err != nil {
					return err
				}
				n := hex.EncodeToString(nonce)
				digest, err := canonical.JSONDigest(map[string]interface{}{"nonce": n, "text": text})
				if err != nil {
					return err
				}
				delete(x, "detail")
				x["detail_commitment"], x["commit_alg"] = digest, commitAlg
				*openings = append(*openings, opening{Commitment: digest, Nonce: n, Text: text})
			}
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := commitDetails(x[k], openings); err != nil {
				return err
			}
		}
	case []any:
		for _, e := range x {
			if err := commitDetails(e, openings); err != nil {
				return err
			}
		}
	}
	return nil
}

func marshalFile(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), err
}

// writeNew writes data to a new file, refusing one that exists.
func writeNew(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return cli.InputError(path + " already exists: it was left as it is")
		}
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err = f.Close(); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

func rulesCommitEnvelopeCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "commit-envelope",
		Short: "Replace each free-text detail of an envelope with a salted commitment, and write the openings beside it",
		Args:  cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			path, _ := c.Flags().GetString("envelope")
			dir, _ := c.Flags().GetString("out-dir")
			if path == "" || dir == "" {
				return cli.InputError("commit-envelope needs --envelope and --out-dir")
			}
			raw, err := cli.ReadInput(path)
			if err != nil {
				return err
			}
			env, err := decodeEnvelope(raw, false)
			if err != nil {
				return err
			}
			var openings []opening
			if err = commitDetails(env, &openings); err != nil {
				return err
			}
			committed, err := marshalFile(env)
			if err != nil {
				return err
			}
			opened, err := marshalFile(map[string]any{"schema": openingsSchema, "openings": append([]opening{}, openings...)})
			if err != nil {
				return err
			}
			if err = os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			envPath, openPath := filepath.Join(dir, "envelope.json"), filepath.Join(dir, "envelope.openings.json")
			// Both targets are checked first, so a refusal leaves nothing half written.
			for _, p := range []string{envPath, openPath} {
				if _, serr := os.Lstat(p); serr == nil {
					return cli.InputError(p + " already exists: it was left as it is")
				}
			}
			if err = writeNew(envPath, committed, 0o644); err != nil {
				return err
			}
			// The openings hold the plaintext and nonces: owner only.
			if err = writeNew(openPath, opened, 0o600); err != nil {
				_ = os.Remove(envPath)
				return err
			}
			sum := sha256.Sum256(committed)
			return cli.Output(c, map[string]any{"envelope": envPath, "openings": openPath, "envelope_sha256": hex.EncodeToString(sum[:]), "committed_details": len(openings)})
		},
	}
	cmd.Flags().String("envelope", "", "The CapabilityEnvelope/v0 file")
	cmd.Flags().String("out-dir", "", "A new folder for envelope.json and envelope.openings.json")
	cmd.Flags().Bool("json", false, "Print the result as one JSON object")
	return cmd
}
