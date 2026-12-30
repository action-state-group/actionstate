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

// encodedMembers is parent/name of each such member; a list's items are
// parent/name[], and name * is any member of parent. A slash, so that no entry
// reads as a wording key.
var encodedMembers = map[string]*regexp.Regexp{
	"/root":           encodedDigest, // a bundle's
	"checkpoint/root": encodedDigest, "checkpoint/key_id": encodedDigest, "checkpoint/cose": encodedCose,
	"deal_checkpoint/root": encodedDigest,
	"records[]/capsule_id": encodedDigest, "records[]/key_id": encodedDigest, "records[]/signature": encodedSignature,
	"record/capsule_id": encodedDigest, "record/key_id": encodedDigest, "record/signature": encodedSignature,
	"compute_attestation/agent_input_digest":       encodedDigest,
	"evidence_record_header/payload_commitments[]": encodedDigest,
	"field_commitments/*":                          encodedDigest,
	"completeness_certificate/body_digests[]":      encodedDigest, "completeness_certificate/range_root": encodedDigest,
	"intent/verbatim_commitment": encodedDigest,
	"prev/digest":                encodedDigest, "agreement_ref/digest": encodedDigest,
	"materiality/digest": encodedDigest, "materiality/label_commitment": encodedDigest,
	"ids/domain": encodedDigest, "ids/name": encodedDigest, "ids/payee": encodedDigest,
	"materiality_openings[]/nonce": encodedDigest, "materiality_openings[]/step": encodedDigest,
	"journey[]/step": encodedDigest, "chain/parent_capsule_id": encodedDigest, "steps[]/step": encodedDigest, "steps[]/capsule_id": encodedDigest,
	"report/asked_step": encodedDigest, "asked_opening/nonce": encodedDigest, "agent_input/nonce": encodedDigest,
	"counterparty_openings/key": encodedDigest, "x-deal-v0/sealed_report": encodedDigest,
}

// A deal's id is random hex too. These members name it, alone, as its book's
// id or as one of its records. Only the id is left out: a record number after
// it is read.
var (
	encodedDealID = regexp.MustCompile(`^(deal/)?deal-[0-9a-f]{16}(/[0-9]+)?$`)
	dealIDWritten = regexp.MustCompile(`^(deal/)?deal-[0-9a-f]{16}`)
	dealIDMembers = map[string]bool{"deal_id": true, "action_id": true, "subject_ref": true, "book_id": true, "log_id": true}
)

// encodedKeys are the maps whose member names are record digests.
var encodedKeys = map[string]bool{"disclosures": true, "memberships": true}

var jsonScripts = regexp.MustCompile(`(?s)<script type="application/json"[^>]*>(.*?)</script>`)

// withoutEncoded is data with those values blanked, for the account read.
// Each is blanked where it stands, in a JSON document data holds (the file,
// or a page's data block): the same text anywhere else is read as before.
func withoutEncoded(data []byte) []byte {
	out := bytes.Clone(data)
	blankEncoded(out, 0, data)
	for _, m := range jsonScripts.FindAllSubmatchIndex(data, -1) {
		blankEncoded(out, m[2], data[m[2]:m[3]])
	}
	return out
}

// blankEncoded writes over out, from base on, each encoded value and digest
// member name of doc. Spaces keep every other byte where it was; a value's
// own quotes stay.
func blankEncoded(out []byte, base int, doc []byte) {
	// level is one open object or list: parent and name place its members,
	// key is the member being read.
	type level struct {
		parent, name, key string
		object, wantKey   bool
	}
	var open []level
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	// A blanked key stays its map's own: its last bytes count in two
	// characters that are no part of any number.
	keys := 0
	// blankAt blanks the first n bytes of the string value just read, size
	// bytes long.
	blankAt := func(size, n int) {
		start := int(dec.InputOffset()) - 1 - size
		for i := start; start > 0 && doc[start-1] == '"' && i < start+n; i++ {
			out[base+i] = '~'
		}
	}
	blank := func(value string, n int) {
		end := int(dec.InputOffset()) - 1
		start := end - len(value)
		// A value written with escapes is not in an encoded form.
		if start > 0 && string(doc[start:end]) == value {
			for i := start; i < end; i++ {
				out[base+i] = '~'
			}
			for i := end - 1; n > 0 && i >= start; i, n = i-1, n>>1 {
				if n&1 == 1 {
					out[base+i] = '^'
				}
			}
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		if tok == json.Delim('}') || tok == json.Delim(']') {
			open = open[:len(open)-1]
			continue
		}
		var parent, name string
		if n := len(open); n > 0 {
			top := &open[n-1]
			if k, ok := tok.(string); ok && top.object && top.wantKey {
				top.key, top.wantKey = k, false
				if encodedKeys[top.name] && encodedDigest.MatchString(k) {
					keys++
					blank(k, keys)
				}
				continue
			}
			if top.object {
				parent, name, top.wantKey = top.name, top.key, true
			} else {
				parent, name = top.parent, strings.TrimSuffix(top.name, "[]")+"[]"
			}
		}
		switch t := tok.(type) {
		case json.Delim:
			open = append(open, level{parent: parent, name: name, object: t == '{', wantKey: true})
		case string:
			shape := encodedMembers[parent+"/"+name]
			if shape == nil {
				shape = encodedMembers[parent+"/*"]
			}
			if shape == nil && dealIDMembers[name] {
				shape = encodedDealID
			}
			if shape == encodedDealID {
				// The id alone is left out.
				if shape.MatchString(t) {
					id := dealIDWritten.FindString(t)
					blankAt(len(t), len(id))
				}
			} else if shape != nil && shape.MatchString(t) {
				blank(t, 0)
			}
		}
	}
}
