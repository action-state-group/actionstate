// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	aacbundle "github.com/action-state-group/agent-action-capsule/go/bundle"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// payloadsEntry checks the payloads a copy carries (actionstate#3799). Each is
// filed under the sha256 of its bytes, as base64url without padding, and a
// record's header commits to that digest. Bytes that do not hash to their name
// fail the copy. One no disclosed record commits to is named and keeps the
// verdict from VALID; one a record commits to and the copy leaves out is
// withheld, as before.
func payloadsEntry(value map[string]interface{}, listedTwice string) (map[string]any, []aacbundle.ClaimResult) {
	extensions, _ := value["extensions"].(map[string]interface{})
	payloads, isMap := extensions[evidencebook.ExtensionPayloads].(map[string]interface{})
	committed := map[string]string{} // payload digest -> a record that commits to it
	held := map[string]bool{}
	records, _ := value["records"].([]interface{})
	for _, raw := range records {
		record, _ := raw.(map[string]interface{})
		if id, _ := record["capsule_id"].(string); id != "" {
			held[id] = true
		}
	}
	disclosures, _ := value["disclosures"].(map[string]interface{})
	for _, id := range slices.Sorted(maps.Keys(disclosures)) {
		if !held[id] {
			continue // a disclosure of no record in the copy commits to nothing
		}
		entry, _ := disclosures[id].(map[string]interface{})
		header, _ := entry["agent_input"].(map[string]interface{})
		commitments, _ := header["payload_commitments"].([]interface{})
		for _, c := range commitments {
			if digest, ok := c.(string); ok && committed[digest] == "" {
				committed[digest] = id
			}
		}
	}
	var findings, unclaimed []string
	if listedTwice != "" {
		findings = append(findings, "the file lists contents under "+shortID(listedTwice)+" twice."+doNotRely)
	}
	if !isMap {
		findings = append(findings, "the file's carried contents are not readable. Ask whoever sent it for the file again.")
	}
	for _, digest := range slices.Sorted(maps.Keys(payloads)) {
		record := committed[digest]
		text, isText := payloads[digest].(string)
		data, err := base64.RawURLEncoding.Strict().DecodeString(text)
		switch {
		case isText && err == nil && !strings.ContainsAny(text, "\r\n") && cli.BytesDigest(data) == digest:
			if record == "" {
				unclaimed = append(unclaimed, "no record in this file names the contents filed as "+shortID(digest))
			}
		case record != "":
			findings = append(findings, "the contents this file carries for record "+shortID(record)+" are not what the record sealed."+doNotRely)
		default:
			findings = append(findings, "the contents filed as "+shortID(digest)+" do not match that fingerprint."+doNotRely)
		}
	}
	status := "pass"
	if len(findings) > 0 {
		status = "fail"
	}
	findings = append(findings, unclaimed...)
	entry := map[string]any{"status": status}
	claim := aacbundle.ClaimResult{Status: status}
	if len(findings) > 0 {
		entry["findings"], claim.Findings = findings, findings
	}
	return entry, []aacbundle.ClaimResult{claim}
}

const doNotRely = " Do not rely on this file: ask whoever sent it for the original."

// shortID is a record id or digest as these sentences name it.
func shortID(id string) string { return id[:min(8, len(id))] }

var payloadDigestKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

// listedTwice is the first digest a file, or the bundle inside a page, lists
// contents under twice, "" when none: decoding keeps only the last one, and
// another reader may keep the first. A file that cannot be read is left to
// verify, which says so.
func listedTwice(path string) string {
	raw, err := cli.ReadBundleInput(path)
	if err != nil {
		return ""
	}
	if !bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\ufeff"))), []byte("<")) {
		return keyTwice(raw)
	}
	page := html.NewTokenizer(bytes.NewReader(raw))
	page.SetMaxBuf(len(raw) + 1)
	for script := false; ; {
		switch page.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken:
			name, _ := page.TagName()
			script = string(name) == "script"
		case html.TextToken:
			if script {
				if key := keyTwice(page.Text()); key != "" {
					return key
				}
			}
		default:
			script = false
		}
	}
}

// keyTwice is the first payload digest one object of the JSON names twice.
func keyTwice(raw []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	type object struct {
		keys  map[string]bool // nil for an array
		value bool            // the next token is this object's value
	}
	var open []*object
	for {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		var top *object
		if len(open) > 0 {
			top = open[len(open)-1]
		}
		if key, ok := token.(string); ok && top != nil && top.keys != nil && !top.value {
			if top.keys[key] && payloadDigestKey.MatchString(key) {
				return key
			}
			top.keys[key], top.value = true, true
			continue
		}
		if token == json.Delim('}') || token == json.Delim(']') {
			open = open[:len(open)-1]
			continue
		}
		if top != nil {
			top.value = false
		}
		switch token {
		case json.Delim('{'):
			open = append(open, &object{keys: map[string]bool{}})
		case json.Delim('['):
			open = append(open, &object{})
		}
	}
}
