package xdealv1

import "encoding/json"

// An outside party's word (PROFILE, "An outside party's word"; proposed,
// actionstate#3559): a journal evidence record whose body names the party's
// role. It is shown with its name and never changes a row's status.

// OutsideWordBody is the body of such a record.
type OutsideWordBody struct {
	Source           string     `json:"source"`
	Verified         bool       `json:"verified"`
	Role             string     `json:"role"`
	Row              string     `json:"row,omitzero"`
	Basis            string     `json:"basis"`
	Checked          string     `json:"checked"`
	Tie              OutsideTie `json:"tie"`
	DetailCommitment string     `json:"detail_commitment"`
}

// OutsideTie is how the word is tied to the deal: Fields names the kinds of
// field that matched, never their values.
type OutsideTie struct {
	How    string   `json:"how"`
	Fields []string `json:"fields"`
}

// RecordType is evidence: the word is a journal evidence record.
func (OutsideWordBody) RecordType() string { return TypeEvidence }

// The basis and check of an outside word that the record rules read.
const (
	basisAPI           = "api"
	checkedHolderAlone = "holder_record_only"
)

// namesARole says whether an evidence body is an outside party's word.
func namesARole(body json.RawMessage) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(body, &m) != nil {
		return false
	}
	_, ok := m["role"]
	return ok
}

// checkOutsideWord holds the rules the schema cannot.
func checkOutsideWord(b *OutsideWordBody, refs []RelRef) error {
	switch {
	case refs != nil:
		return stageErr(StageRecord, "an outside party's word carries no refs: a ref would name a record the holder's yes may not list")
	case b.Basis == basisAPI && b.Checked != checkedHolderAlone:
		return stageErr(StageRecord, "an API answer is checked as %s only", checkedHolderAlone)
	}
	return nil
}
