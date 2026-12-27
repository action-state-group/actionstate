// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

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
func payloadsEntry(value map[string]interface{}) (map[string]any, []aacbundle.ClaimResult) {
	extensions, _ := value["extensions"].(map[string]interface{})
	payloads, isMap := extensions[evidencebook.ExtensionPayloads].(map[string]interface{})
	committed := map[string]string{} // payload digest -> a record that commits to it
	held := map[string]bool{}
	commit := func(id string, header map[string]interface{}) {
		commitments, _ := header["payload_commitments"].([]interface{})
		for _, c := range commitments {
			if digest, ok := c.(string); ok && committed[digest] == "" {
				committed[digest] = id
			}
		}
	}
	records, _ := value["records"].([]interface{})
	for _, raw := range records {
		record, _ := raw.(map[string]interface{})
		if id, _ := record["capsule_id"].(string); id != "" {
			held[id] = true
			// A record that is its own header (a book's newer leaf) carries it here.
			header, _ := record["evidence_record_header"].(map[string]interface{})
			commit(id, header)
		}
	}
	disclosures, _ := value["disclosures"].(map[string]interface{})
	for _, id := range slices.Sorted(maps.Keys(disclosures)) {
		if !held[id] {
			continue // a disclosure of no record in the copy commits to nothing
		}
		entry, _ := disclosures[id].(map[string]interface{})
		header, _ := entry["agent_input"].(map[string]interface{})
		commit(id, header)
	}
	var findings, unclaimed []string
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

// listedTwiceEntry is the failure of a file that lists contents under key
// twice. It is reported whatever the decoded copy still carries.
func listedTwiceEntry(key string) (map[string]any, aacbundle.ClaimResult) {
	findings := []string{"the file lists contents under " + shortID(key) + " twice." + doNotRely}
	return map[string]any{"kind": evidencebook.ExtensionPayloads + " (the file)", "status": "fail", "findings": findings},
		aacbundle.ClaimResult{Status: "fail", Findings: findings}
}

const doNotRely = " Do not rely on this file: ask whoever sent it for the original."

// shortID is a record id or digest as these sentences name it; another name is
// given whole.
func shortID(id string) string {
	if len(id) == 64 {
		return id[:8]
	}
	return id
}

// listedTwice is what a file, or the bundle inside a page, lists its carried
// contents under twice (a payload's digest, or the object that holds them), ""
// when nothing: decoding keeps only the last one, and another reader may keep
// the first. A file that cannot be read is left to verify, which says so.
func listedTwice(path string) string {
	raw, err := cli.ReadBundleInput(path)
	if err != nil {
		return ""
	}
	if bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\ufeff"))), []byte("<!")) {
		raw = pageBundle(raw)
	}
	return keyTwice(raw)
}

// pageBundle is the bundle in a page, as the core's verify picks it: the one
// HTML script of a bundle's type, outside any template; a packed one inflated.
// nil when there is not exactly one, which verify refuses itself.
func pageBundle(raw []byte) []byte {
	page, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Namespace == "" && n.DataAtom == atom.Template {
			return
		}
		if n.Type == html.ElementNode && n.Namespace == "" && n.DataAtom == atom.Script {
			if t := scriptType(n); strings.EqualFold(t, "application/json") || strings.EqualFold(t, packedBundleType) {
				found = append(found, n)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(page)
	if len(found) != 1 || found[0].FirstChild == nil {
		return nil
	}
	text := found[0].FirstChild.Data
	if !strings.EqualFold(scriptType(found[0]), packedBundleType) {
		return []byte(text)
	}
	compressed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return nil
	}
	inflated, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(compressed)), cli.MaxBundleInput))
	if err != nil {
		return nil
	}
	return inflated
}

// scriptType is a script's type as the core reads it: the first such attribute.
func scriptType(n *html.Node) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == "type" {
			return a.Val
		}
	}
	return ""
}

const packedBundleType = "application/x-aac-bundle-deflate"

// keyTwice is the first key the JSON gives twice where it matters here, in the
// bundle or one nested in it: "extensions", its "evidencebook/payloads", or a
// payload in that.
func keyTwice(raw []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	type object struct {
		keys  map[string]bool // nil for an array
		under string          // the key the next value is under
		value bool            // the next token is this object's value
		path  string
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
			if top.keys[key] && (key == "extensions" ||
				strings.HasSuffix(top.path, "/extensions") && key == evidencebook.ExtensionPayloads ||
				strings.HasSuffix(top.path, "/extensions/"+evidencebook.ExtensionPayloads)) {
				return key
			}
			top.keys[key], top.under, top.value = true, key, true
			continue
		}
		if token == json.Delim('}') || token == json.Delim(']') {
			open = open[:len(open)-1]
			continue
		}
		path := "/"
		if top != nil {
			top.value = false
			path = top.path + "/" + top.under
			if top.keys == nil {
				path = top.path + "/[]"
			}
		}
		switch token {
		case json.Delim('{'):
			open = append(open, &object{keys: map[string]bool{}, path: path})
		case json.Delim('['):
			open = append(open, &object{path: path})
		}
	}
}
