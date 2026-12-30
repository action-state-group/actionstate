package deal

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// A digest, a key, a signature or a checkpoint is random bytes written as
// text, so it holds any few digits by chance (actionstate#4275). The account
// read leaves one out only where the record's own shape says what it is: the
// whole value of a member named below under its own parent, in exactly the
// encoded form that member has. Every other string is read as before, and
// each form is longer than an account can be.
var (
	encodedDigest    = regexp.MustCompile(`^(sha256[:-])?[0-9a-f]{64}$`)
	encodedSignature = regexp.MustCompile(`^[0-9a-f]{128,}$`)
	encodedCose      = regexp.MustCompile(`^[A-Za-z0-9+/_-]{100,}={0,2}$`)
)

// encodedMembers is parent.name of each such member; a list's items are
// parent.name[], and name * is any member of parent.
var encodedMembers = map[string]*regexp.Regexp{
	"checkpoint.root": encodedDigest, "checkpoint.key_id": encodedDigest, "checkpoint.cose": encodedCose,
	"deal_checkpoint.root": encodedDigest,
	"records[].capsule_id": encodedDigest, "records[].key_id": encodedDigest, "records[].signature": encodedSignature,
	"record.capsule_id": encodedDigest, "record.key_id": encodedDigest, "record.signature": encodedSignature,
	"compute_attestation.agent_input_digest":       encodedDigest,
	"evidence_record_header.payload_commitments[]": encodedDigest,
	"field_commitments.*":                          encodedDigest,
	"completeness_certificate.body_digests[]":      encodedDigest, "completeness_certificate.range_root": encodedDigest,
	"intent.verbatim_commitment": encodedDigest,
	"prev.digest":                encodedDigest, "agreement_ref.digest": encodedDigest,
	"materiality.digest": encodedDigest, "materiality.label_commitment": encodedDigest,
	"ids.domain": encodedDigest, "ids.name": encodedDigest, "ids.payee": encodedDigest,
	"materiality_openings[].nonce": encodedDigest, "materiality_openings[].step": encodedDigest,
	"journey[].step": encodedDigest, "steps[].step": encodedDigest, "steps[].capsule_id": encodedDigest,
	"report.asked_step": encodedDigest, "asked_opening.nonce": encodedDigest, "agent_input.nonce": encodedDigest,
	"counterparty_openings.key": encodedDigest, "x-deal-v0.sealed_report": encodedDigest,
}

// encodedKeys are the maps whose member names are record digests.
var encodedKeys = map[string]bool{"disclosures": true, "memberships": true}

var jsonScripts = regexp.MustCompile(`(?s)<script type="application/json"[^>]*>(.*?)</script>`)

// dealIDWritten is the deal's id (random hex) as a whole string, alone or as
// its book's id or one of its records' names. A record number is at most
// three digits here, one fewer than an account can have.
func dealIDWritten(data []byte, dealID string) []byte {
	whole := regexp.MustCompile(`(^|[^\\])"(?:deal/)?` + regexp.QuoteMeta(dealID) + `(?:/[0-9]{1,3})?"`)
	return whole.ReplaceAll(data, []byte(`${1}"~"`))
}

// withoutEncoded is data with those values blanked, for the account read. A
// value is found by its place in a JSON document data holds (the file, or a
// page's data block), then blanked only where it is a whole quoted string:
// inside a longer text it is read as before.
func withoutEncoded(data []byte) []byte {
	found := map[string]bool{}
	collect := func(doc []byte) {
		var v any
		dec := json.NewDecoder(bytes.NewReader(doc))
		dec.UseNumber()
		if dec.Decode(&v) == nil {
			encodedIn(v, "", "", found)
		}
	}
	collect(data)
	for _, m := range jsonScripts.FindAllSubmatch(data, -1) {
		collect(m[1])
	}
	if len(found) == 0 {
		return data
	}
	values := make([]string, 0, len(found))
	for v := range found {
		values = append(values, regexp.QuoteMeta(v))
	}
	// Not after a backslash: an escaped quote is inside a longer string.
	whole := regexp.MustCompile(`(^|[^\\])"(?:` + strings.Join(values, "|") + `)"`)
	return whole.ReplaceAll(data, []byte(`${1}"~"`))
}

func encodedIn(v any, parent, name string, found map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if encodedKeys[name] && encodedDigest.MatchString(k) {
				found[k] = true
			}
			encodedIn(child, name, k, found)
		}
	case []any:
		for _, child := range t {
			encodedIn(child, parent, strings.TrimSuffix(name, "[]")+"[]", found)
		}
	case string:
		shape := encodedMembers[parent+"."+name]
		if shape == nil {
			shape = encodedMembers[parent+".*"]
		}
		if shape != nil && shape.MatchString(t) {
			found[t] = true
		}
	}
}
