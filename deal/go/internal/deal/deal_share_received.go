package deal

import (
	"bytes"
	"encoding/json"
)

// withoutReceivedOperators is a copy's bytes, for the share gate to read, with
// the operator label blanked in the records the other side signed
// (book.received and received_other). The other side chose the label and
// nobody here can take it out, so it is not a private value of this party's,
// also when it holds the other side's name (a shop "Tallbrook" whose profile
// is "ard-tallbrook"). Only that member of those records is blanked: the same
// text anywhere else, a record of this party's with the same label included,
// is read as before.
func withoutReceivedOperators(data []byte) []byte {
	type book struct {
		Records map[string]struct {
			Record json.RawMessage `json:"record"`
		} `json:"records"`
	}
	type extensions map[string]struct {
		Book struct {
			Received      book   `json:"received"`
			ReceivedOther []book `json:"received_other"`
		} `json:"book"`
	}
	// A shared copy is the bundle; the file for the adjudicator wraps it.
	var doc struct {
		Extensions extensions `json:"extensions"`
		Bundle     struct {
			Extensions extensions `json:"extensions"`
		} `json:"bundle"`
	}
	// A page, or an extension of another shape, holds no received records.
	_ = json.Unmarshal(data, &doc)
	for _, exts := range []extensions{doc.Extensions, doc.Bundle.Extensions} {
		for _, ext := range exts {
			for _, b := range append(ext.Book.ReceivedOther, ext.Book.Received) {
				for _, r := range b.Records {
					// The label's own bytes, however they are escaped.
					var header map[string]json.RawMessage
					if json.Unmarshal(r.Record, &header) != nil || header["operator"] == nil {
						continue
					}
					blank := bytes.ReplaceAll(r.Record, append([]byte(`"operator":`), header["operator"]...), []byte(`"operator":""`))
					data = bytes.ReplaceAll(data, r.Record, blank)
				}
			}
		}
	}
	return data
}
