// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/action-state-group/actionstate/engine/go/negotiation"
)

// maxNegotiationBytes bounds a negotiation pack and an input.
const maxNegotiationBytes = 1 << 20

// negotiationCommand is `negotiation validate` and `negotiation evaluate`
// (actionstate#2167). validate loads the pack and decides nothing. evaluate
// answers one input: a buyer's counter, or the per-buyer terms of an opening
// offer. Its output is for the seller's host only; it states no bound of the
// pack. A pack or input it cannot hold to is refused (exit 2), and the host
// then declines.
func negotiationCommand(verb string, args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("negotiation "+verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("pack", "", "a compiled negotiation pack-definition.json")
	packID := fs.String("pack-id", "", "the pack_id the pack must have (with --digest)")
	digest := fs.String("digest", "", "the definition_digest the pack must have (with --pack-id)")
	var inputPath *string
	if verb == "evaluate" {
		inputPath = fs.String("input", "", "the input as JSON; stdin when empty or -")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %s", fs.Arg(0))
	}
	pinned := false
	fs.Visit(func(f *flag.Flag) { pinned = pinned || f.Name == "pack-id" || f.Name == "digest" })
	if pinned && (*packID == "" || *digest == "") {
		return errors.New("--pack-id and --digest go together, and neither is empty")
	}
	if *path == "" {
		return errors.New("--pack is required")
	}
	src, err := readBounded(*path, nil)
	if err != nil {
		return err
	}
	pack, err := negotiation.Load(src)
	if err != nil {
		return err
	}
	if pinned && (pack.ID != *packID || pack.Digest != *digest) {
		return fmt.Errorf("negotiation pack: pinned %s %s, loaded %s %s", *packID, *digest, pack.ID, pack.Digest)
	}
	if verb == "validate" {
		return json.NewEncoder(stdout).Encode(struct {
			Kind             string `json:"kind"`
			PackID           string `json:"pack_id"`
			DefinitionDigest string `json:"definition_digest"`
		}{"negotiation", pack.ID, pack.Digest})
	}
	raw, err := readBounded(*inputPath, stdin)
	if err != nil {
		return err
	}
	in, err := negotiation.ParseInput(raw)
	if err != nil {
		return err
	}
	head := struct {
		Kind             string `json:"kind"`
		PackID           string `json:"pack_id"`
		DefinitionDigest string `json:"definition_digest"`
	}{in.Kind, pack.ID, pack.Digest}
	if in.Kind == "offer" {
		return json.NewEncoder(stdout).Encode(struct {
			Kind             string `json:"kind"`
			PackID           string `json:"pack_id"`
			DefinitionDigest string `json:"definition_digest"`
			negotiation.Offer
		}{head.Kind, head.PackID, head.DefinitionDigest, pack.PerBuyer(in)})
	}
	return json.NewEncoder(stdout).Encode(struct {
		Kind             string `json:"kind"`
		PackID           string `json:"pack_id"`
		DefinitionDigest string `json:"definition_digest"`
		negotiation.Decision
	}{head.Kind, head.PackID, head.DefinitionDigest, pack.Counter(in)})
}

// readBounded reads the file at path, or stdin when path is empty or -, up to
// maxNegotiationBytes.
func readBounded(path string, stdin io.Reader) ([]byte, error) {
	if stdin == nil || (path != "" && path != "-") {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		stdin = f
	}
	b, err := io.ReadAll(io.LimitReader(stdin, maxNegotiationBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxNegotiationBytes {
		return nil, fmt.Errorf("over %d bytes", maxNegotiationBytes)
	}
	return b, nil
}
