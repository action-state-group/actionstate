package deal

import (
	"bytes"
	"context"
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

// encodedPaths are the places the formats put such a value, each a full path
// from the document's root: a member's own name says nothing about who wrote
// it, since a free value (a condition, a note, a notice) takes any name
// (actionstate#4385). "*" is a member named by a deal id or a digest, "~" any
// member of a record header's field commitments, and [] a list's items. A
// place not listed here is read.
var encodedPaths, dealIDPaths, encodedKeyPaths = buildEncodedPaths()

func buildEncodedPaths() (map[string]*regexp.Regexp, map[string]bool, map[string]bool) {
	paths, ids, keys := map[string]*regexp.Regexp{}, map[string]bool{}, map[string]bool{}
	add := func(prefix string, shape *regexp.Regexp, members ...string) {
		for _, m := range members {
			paths[prefix+m] = shape
		}
	}
	id := func(prefix string, members ...string) {
		for _, m := range members {
			ids[prefix+m] = true
		}
	}
	// A sealed record, wherever a format carries one.
	record := func(prefix string) {
		add(prefix, encodedDigest, "capsule_id", "key_id", "model_attestation/compute_attestation/agent_input_digest")
		add(prefix, encodedSignature, "signature")
	}
	// A record's x-deal payload, at the root of a record to send, disclosed
	// alone, or carried in a bundle's book.
	payload := func(prefix string) {
		for _, p := range []string{"x-deal-v0/", "x-deal-v1/"} {
			add(prefix+p, encodedDigest, "prev/digest", "agreement_ref/digest")
			id(prefix+p, "deal_id")
		}
	}

	record("record/")
	payload("payload/")
	payload("")
	id("", "header/subject_ref")

	// An evidence bundle.
	record("records[]/")
	add("", encodedDigest, "root", "checkpoint/root", "checkpoint/key_id",
		"completeness_certificate/body_digests[]", "completeness_certificate/range_root",
		"records[]/chain/parent_capsule_id", "records[]/evidence_record_header/payload_commitments[]",
		"records[]/evidence_record_header/field_commitments/~")
	add("", encodedCose, "checkpoint/cose")
	id("", "checkpoint/log_id", "completeness_certificate/log_id",
		"completeness_certificate/memberships/*/log_coordinates/log_id",
		"records[]/deal_id", "records[]/action_id",
		"records[]/evidence_record_header/subject_ref", "records[]/evidence_record_header/book_id")
	keys["completeness_certificate/memberships"], keys["disclosures"] = true, true

	// What a bundle discloses of a record.
	disclosed := "disclosures/*/agent_input/"
	payload(disclosed)
	add(disclosed, encodedDigest, "prev/digest")
	id(disclosed, "deal_id")
	id(disclosed, "subject_ref", "report/deal_id", "selection[]/deal_id", "selection[]/book/agreement_header/subject_ref")
	add(disclosed, encodedDigest, "nonce", "report/asked_step", "report/steps[]/capsule_id",
		"body/intent/verbatim_commitment", "body/materiality/digest", "body/materiality/label_commitment",
		"body/counterparty/ids/payee")
	add(disclosed+"x-deal-v0/counterparty/ids/", encodedDigest, "domain", "name", "payee")

	// A report, a History and an x-deal-v1 copy, in a bundle's extensions.
	for _, report := range []string{"extensions/x-deal-report|v0/", ""} {
		record(report + "record/")
		add(report+"agent_input/", encodedDigest, "nonce", "deal_checkpoint/root", "report/asked_step", "report/steps[]/capsule_id")
		id(report+"agent_input/", "deal_id", "deal_checkpoint/log_id", "report/deal_id")
	}
	add("extensions/x-deal-v0/", encodedDigest, "sealed_report")
	id("extensions/x-deal-v0/", "deal_id")
	id("extensions/x-history-selection|v0/", "selection[]/deal_id", "selection[]/book/agreement_header/subject_ref")
	book := "extensions/x-deal-v1/book/"
	// A full copy also carries the books' records (report_full.go).
	for _, r := range []string{"offer/", "agreement/", "relied_on/*/", "records/*/", "received/records/*/", "received_other[]/records/*/"} {
		record(book + r + "record/")
		payload(book + r + "payload/")
		payload(book + r + "agent_input/")
		id(book+r, "header/subject_ref")
	}
	return paths, ids, keys
}

// historyDeal is the path to one deal's own bundle in a History.
var historyDeal = regexp.MustCompile(`^extensions/x-history-selection\|v0/deals/\*/`)

// softwareNamed is a member name the formats make themselves.
var softwareNamed = regexp.MustCompile(`^(deal-[0-9a-f]{16}|(sha256[:-])?[0-9a-f]{64})$`)

// pathStep is a member name as a step of a path. A "/" in a name is written
// "|", and a name that holds a character a path uses itself, or that stands
// for a wildcard, matches nothing.
func pathStep(name string) string {
	switch {
	case softwareNamed.MatchString(name):
		return "*"
	case name == "*" || name == "~" || strings.ContainsAny(name, "|[]"):
		return "\x00"
	}
	return strings.ReplaceAll(name, "/", "|")
}

// A deal's id is random hex too: this store mints its own (Store.newDealID),
// and a received offer brings its sender's. An offer forged and signed under
// another key to choose one is a deliberate evasion this read does not cover,
// as a number split over two fields or written in words is not. At dealIDPaths
// it is named alone, as its book's id or as one of its records. Only the id is
// left out: a record number after it is read.
var (
	encodedDealID = regexp.MustCompile(`^(deal/)?deal-[0-9a-f]{16}(/[0-9]+)?$`)
	dealIDWritten = regexp.MustCompile(`^(deal/)?deal-[0-9a-f]{16}`)
)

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
	// level is one open object or list: path is its place, key the path of
	// the member being read.
	type level struct {
		path, key       string
		object, wantKey bool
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
		path := ""
		if n := len(open); n > 0 {
			top := &open[n-1]
			if k, ok := tok.(string); ok && top.object && top.wantKey {
				at := historyDeal.ReplaceAllString(top.path+"/", "")
				top.wantKey = false
				step := pathStep(k)
				if strings.HasSuffix(top.path, "evidence_record_header/field_commitments") {
					step = "~"
				}
				top.key = step
				if top.path != "" {
					top.key = top.path + "/" + step
				}
				if encodedKeyPaths[strings.TrimSuffix(at, "/")] && encodedDigest.MatchString(k) {
					keys++
					blank(k, keys)
				}
				continue
			}
			if top.object {
				path, top.wantKey = top.key, true
			} else {
				path = top.path + "[]"
			}
		}
		switch t := tok.(type) {
		case json.Delim:
			open = append(open, level{path: path, object: t == '{', wantKey: true})
		case string:
			at := historyDeal.ReplaceAllString(path, "")
			shape := encodedPaths[at]
			if shape == nil && dealIDPaths[at] {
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

// refuseAccountInName reads a recipient's name as written, leaving nothing
// out: its writer chooses every byte, a document's shape included
// (actionstate#4385). It refuses as refuseAccounts does.
func (s *dealSession) refuseAccountInName(ctx context.Context, dealIDs []string, name string) error {
	for _, id := range dealIDs {
		g, err := s.accountGateOf(ctx, id)
		if err != nil {
			return err
		}
		if g == nil {
			continue
		}
		if g.keyLost() {
			return g.check(nil)
		}
		if err := g.read(name, 0); err != nil {
			return err
		}
	}
	return nil
}
