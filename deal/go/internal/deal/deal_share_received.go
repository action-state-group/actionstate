package deal

import (
	"bytes"
	"encoding/json"
)

// withoutReceivedOperators is a copy's bytes, for the share gate to read, with
// the operator label blanked in the records the other side signed
// (book.received). The other side chose the label and nobody here can take it
// out, so it is not a private value of this party's, also when it holds the
// other side's name (a shop "Tallbrook" whose profile is "ard-tallbrook").
// Only the operator member is blanked: the same text anywhere else is read as
// before.
func withoutReceivedOperators(data []byte) []byte {
	type extensions map[string]struct {
		Book struct {
			Received struct {
				Records map[string]struct {
					Record struct {
						Operator string `json:"operator"`
					} `json:"record"`
				} `json:"records"`
			} `json:"received"`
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
			for _, r := range ext.Book.Received.Records {
				if label, err := json.Marshal(r.Record.Operator); err == nil {
					data = bytes.ReplaceAll(data, append([]byte(`"operator":`), label...), []byte(`"operator":""`))
				}
			}
		}
	}
	return data
}
