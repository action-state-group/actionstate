package xdealv1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// TermsPack is the deal terms pack a signed offer names in its rows' owed
// (evidencebook#1727): the pack's id, version and definition digest, as the
// ARD example's delivery row carries them (terms_pack_id (a pack folder name), terms_pack_version,
// terms_pack_digest). It is read from the rows both sides signed, so a report
// that shows it shows what was agreed, not a file someone passed afterwards.
type TermsPack struct {
	ID               string `json:"id"`
	Version          string `json:"version"`
	DefinitionDigest string `json:"definition_digest"`
}

var (
	termsPackDigest  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	termsPackVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	// termsPackID is a pack folder name, as compiler/pack_compile.py and
	// examples/ard/cast.py take it: it is the id of contract_ref
	// (<id>@<version>), so it holds no "@" or space.
	termsPackID = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
)

// TermsPackOf reads the terms pack the rows name. It returns nil when no row
// names one. A row that names it partly or with a malformed value, or two rows
// that name different packs, is an error: the report must not show a pack the
// offer did not state.
func TermsPackOf(rows []Row) (*TermsPack, error) {
	var found *TermsPack
	for _, r := range rows {
		if len(r.Owed) == 0 || r.Owed[0] != '{' {
			continue
		}
		var owed map[string]json.RawMessage
		if json.Unmarshal(r.Owed, &owed) != nil {
			continue
		}
		var got [3]string
		n := 0
		for i, k := range [3]string{"terms_pack_id", "terms_pack_version", "terms_pack_digest"} {
			raw, ok := owed[k]
			if !ok {
				continue
			}
			n++
			if json.Unmarshal(raw, &got[i]) != nil {
				return nil, fmt.Errorf("xdealv1: row %q: %s is not a string", r.ID, k)
			}
		}
		if n == 0 {
			continue
		}
		if n != 3 || !termsPackID.MatchString(got[0]) || !termsPackVersion.MatchString(got[1]) || !termsPackDigest.MatchString(got[2]) {
			return nil, fmt.Errorf("xdealv1: row %q names a terms pack without all of terms_pack_id (a pack folder name), terms_pack_version (x.y.z) and terms_pack_digest (64 lowercase hex)", r.ID)
		}
		tp := &TermsPack{ID: got[0], Version: got[1], DefinitionDigest: got[2]}
		if found != nil && *found != *tp {
			return nil, fmt.Errorf("xdealv1: rows %q and an earlier row name different terms packs", r.ID)
		}
		found = tp
	}
	return found, nil
}

// CheckCompiled checks a deal pack's compiled.json against the pack the offer
// names: scope deal, the same id@version and the same definition digest. A
// nil receiver (the offer names no pack) refuses: the file would be checked
// against nothing.
func (t *TermsPack) CheckCompiled(compiled []byte) error {
	if t == nil {
		return fmt.Errorf("the offer names no deal terms pack, so there is nothing to check this file against")
	}
	var c struct {
		ContractRef      string `json:"contract_ref"`
		Scope            string `json:"scope"`
		DefinitionDigest string `json:"definition_digest"`
	}
	dec := json.NewDecoder(bytes.NewReader(compiled))
	if err := dec.Decode(&c); err != nil {
		return fmt.Errorf("the terms pack file is not compiled.json: %v", err)
	}
	if dec.More() {
		return fmt.Errorf("the terms pack file is not compiled.json: it holds more than one JSON value")
	}
	id, version, _ := strings.Cut(c.ContractRef, "@")
	switch {
	case c.Scope != "deal":
		return fmt.Errorf("the terms pack file is not a deal pack (scope %q)", c.Scope)
	case id != t.ID || version != t.Version:
		return fmt.Errorf("the terms pack file is %s@%s, not the %s@%s the offer names", id, version, t.ID, t.Version)
	case c.DefinitionDigest != t.DefinitionDigest:
		return fmt.Errorf("the terms pack file's definition digest %s is not the %s the offer names", c.DefinitionDigest, t.DefinitionDigest)
	}
	return nil
}
