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
	"materiality.digest":         encodedDigest, "materiality.label_commitment": encodedDigest,
	"ids.domain": encodedDigest, "ids.name": encodedDigest, "ids.payee": encodedDigest,
	"materiality_openings[].nonce": encodedDigest, "materiality_openings[].step": encodedDigest,
	"journey[].step": encodedDigest, "steps[].step": encodedDigest, "steps[].capsule_id": encodedDigest,
	"report.asked_step": encodedDigest, "asked_opening.nonce": encodedDigest, "agent_input.nonce": encodedDigest,
	"counterparty_openings.key": encodedDigest, "x-deal-v0.sealed_report": encodedDigest,
}

// encodedKeys are the maps whose member names are record digests.
var encodedKeys = map[string]bool{"disclosures": true, "memberships": true}

var jsonScripts = regexp.MustCompile(`(?s)<script type="application/json"[^>]*>(.*?)</script>`)

// withoutEncoded is data with those values blanked, for the account read. A
// value is found by its place in a JSON document data holds (the file, or a
// page's data block), then blanked wherever it is written.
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
	pairs := make([]string, 0, 2*len(found))
	for v := range found {
		pairs = append(pairs, v, "~")
	}
	return []byte(strings.NewReplacer(pairs...).Replace(string(data)))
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
