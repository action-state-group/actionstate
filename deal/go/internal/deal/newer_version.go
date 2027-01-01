// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// stepRefusal refuses a step whose record is not what this version would write
// for it (actionstate#4506). A record whose bytes match the digest it was
// sealed under, and whose only fault against its profile is members this
// version does not know, is most likely from a newer version, and is said so;
// every other one is refused as changed. Neither gives a payment check a
// verdict.
func stepRefusal(dealID, recordID, recordType string, sealed []byte, digest string) error {
	names := newerMembers(sealed, digest)
	if len(names) == 0 {
		return altered(dealID, recordID, recordType)
	}
	said := fmt.Sprintf("This version can't read record %s in deal %s: it holds something this version doesn't know%s. "+
		"The record still matches its seal, so it was probably made with a newer version. Update capsulectl and its plugins, then run this again. "+
		"If you already have the newest version, don't rely on this deal here until this is solved. Nothing was paid or recorded by this.",
		recordID, dealID, shownNames(names))
	return &newerRefusal{said: said}
}

// newerRefusal is the refusal of a record from a newer version, which a caller
// can tell from a changed record's.
type newerRefusal struct{ said string }

func (e *newerRefusal) Error() string { return e.said }

// Unwrap shows it as an input refusal: the sentence stands alone, as
// receivedRefusal's does.
func (e *newerRefusal) Unwrap() error { return cli.InputError(e.said) }

// newerMembers are the members of the record sealed that no schema of this
// version holds, when they are its only fault and it is the record sealed
// under digest; nil otherwise.
func newerMembers(sealed []byte, digest string) []string {
	var head struct {
		V0, V1 json.RawMessage
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(sealed, &top) != nil {
		return nil
	}
	head.V0, head.V1 = top[dealprofile.Profile], top[xdealv1.Profile]
	if got, err := dealprofile.Digest(json.RawMessage(sealed)); err != nil || got != digest {
		return nil
	}
	if head.V1 != nil {
		var se *dealprofile.StageError
		if !errors.As(xdealv1.Check(json.RawMessage(sealed)), &se) {
			return nil
		}
		return se.Unknown
	}
	return newerMembersV0(sealed)
}

// newerMembersV0 is newerMembers for an x-deal-v0 record: the members its
// closed schema refused, when the record passes every check without them.
func newerMembersV0(sealed []byte) []string {
	var se *dealprofile.StageError
	if !errors.As(dealprofile.Check(json.RawMessage(sealed), nil), &se) || se.Stage != dealprofile.StageSchema || len(se.Refused) == 0 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(sealed))
	d.UseNumber()
	var doc map[string]any
	if d.Decode(&doc) != nil {
		return nil
	}
	var names []string
	for _, path := range se.Refused {
		at := doc
		for _, part := range path[:len(path)-1] {
			next, ok := at[part].(map[string]any)
			if !ok {
				return nil
			}
			at = next
		}
		name := path[len(path)-1]
		delete(at, name)
		names = append(names, strings.Clone(name))
	}
	if dealprofile.Check(doc, nil) != nil {
		return nil
	}
	slices.Sort(names)
	return slices.Compact(names)
}
