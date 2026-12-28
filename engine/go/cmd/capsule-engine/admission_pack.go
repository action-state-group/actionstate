// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/actionstate/engine/go/canon"
)

// reservedOwner is the pack_id owner of the published packs: an own copy
// never takes it, so a reader never takes a copy for a published pack.
const reservedOwner = "asg/"

// ownPack is `admission pack`: it writes a copy of a compiled admission pack
// under the caller's own pack_id with the trust roots given, for a caller who
// holds no checkout and no pack compiler (actionstate#2881). Each of
// --witness, --controller and --judge, when given, replaces that list; a list
// not named is copied. The copy is canonical bytes that Load accepts, so its
// definition_digest differs from the source's. It approves nothing.
func ownPack(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("admission pack", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	from := fs.String("from", "", "the compiled admission pack-definition.json to copy")
	id := fs.String("id", "", "the copy's pack_id, owner/name/version")
	out := fs.String("out", "", "the file to write; it must not exist")
	roots := map[string]*packList{"witnesses": {}, "controllers": {}, "judges": {}}
	fs.Var(roots["witnesses"], "witness", "a trusted witness; repeatable")
	fs.Var(roots["controllers"], "controller", "a trusted controller; repeatable")
	fs.Var(roots["judges"], "judge", "a trusted judge; repeatable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch {
	case fs.NArg() > 0:
		return fmt.Errorf("unexpected argument %s", fs.Arg(0))
	case *from == "" || *id == "" || *out == "":
		return errors.New("--from, --id and --out are required")
	case strings.HasPrefix(*id, reservedOwner):
		return fmt.Errorf("--id %s: %s ids are the published packs'; give your own owner", *id, reservedOwner)
	}
	for list, names := range roots {
		for _, n := range *names {
			if n == "" || strings.HasPrefix(n, admission.PlaceholderPrefix) {
				return fmt.Errorf("%s: %q is not a name", list, n)
			}
		}
	}
	src, err := os.ReadFile(*from)
	if err != nil {
		return err
	}
	source, err := admission.Load(src)
	if err != nil {
		return fmt.Errorf("--from: %w", err)
	}
	def, err := withRoots(src, *id, roots)
	if err != nil {
		return err
	}
	copied, err := admission.Load(def)
	if err != nil {
		return fmt.Errorf("the copy would not load: %w", err)
	}
	if copied.Digest == source.Digest {
		return errors.New("the copy would be the source itself: give another --id or other names")
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(def)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return failed(errors.Join(err, os.Remove(*out)))
	}
	for _, l := range []struct {
		name  string
		roots []string
	}{{"witnesses", copied.TrustRoots.Witnesses}, {"controllers", copied.TrustRoots.Controllers}, {"judges", copied.TrustRoots.Judges}} {
		for _, n := range l.roots {
			if strings.HasPrefix(n, admission.PlaceholderPrefix) {
				fmt.Fprintf(stderr, "capsule-engine: the copy's %s still hold the placeholder %q\n", l.name, n)
			}
		}
	}
	type ref struct {
		PackID           string `json:"pack_id"`
		DefinitionDigest string `json:"definition_digest"`
	}
	line, err := json.Marshal(struct {
		Kind string `json:"kind"`
		ref
		From ref `json:"from"`
	}{"admission", ref{copied.ID, copied.Digest}, ref{source.ID, source.Digest}})
	if err != nil {
		return failed(err)
	}
	_, err = fmt.Fprintln(stdout, string(line))
	return failed(err)
}

// withRoots is the pack definition src under id, its pack_version id's last
// part, with each non-empty list of roots in place of src's, as JCS bytes.
func withRoots(src []byte, id string, roots map[string]*packList) ([]byte, error) {
	var def map[string]any
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	if err := dec.Decode(&def); err != nil {
		return nil, err
	}
	// A source without trust_roots gains the member only with a list to put in it.
	trust, _ := def["trust_roots"].(map[string]any)
	for list, names := range roots {
		if len(*names) == 0 {
			continue
		}
		if trust == nil {
			trust = map[string]any{}
			def["trust_roots"] = trust
		}
		trust[list] = []string(*names)
	}
	def["pack_id"] = id
	def["pack_version"] = id[strings.LastIndex(id, "/")+1:]
	raw, err := json.Marshal(def)
	if err != nil {
		return nil, err
	}
	v, err := canon.FromJSON(raw)
	if err != nil {
		return nil, err
	}
	jcs, err := canon.JCS(v)
	return []byte(jcs), err
}
