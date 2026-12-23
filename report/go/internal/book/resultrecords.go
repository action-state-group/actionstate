package book

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// The core's gate (capsule-cli resultplugin.CheckResult, capsule-cli#473) checks a Result's close
// and calibration claims against the records they cite, and the caller
// supplies them: here, the book's. A record is keyed by the digest the claim
// cites it by. Its payload is what a bundle over the book discloses of it
// (section 4.1): the record's header, with book_id and links at the top and
// the statement under "statement", so `result build` and `report build` read
// one thing: a record that carries a published capsule is its capsule's
// agent_input (withheld when none is retained), any other record its header.
// A record with no statement is withheld. A judge record sealed as a statement has no top-level
// record_version, so the gate refuses a calibration claim over it
// (agent-action-capsule#751).

// needsRecords reports whether doc carries a close or calibration claim, the
// two whose rules read the records they cite.
func needsRecords(doc map[string]interface{}) bool {
	claims, _ := doc["claims"].([]interface{})
	for _, raw := range claims {
		claim, _ := raw.(map[string]interface{})
		if t := claim["type"]; t == evidenceresult.TypeClose || t == evidenceresult.TypeCalibration {
			return true
		}
	}
	return false
}

// citedDigests is every digest a close or calibration claim of doc cites, in
// order, each once.
func citedDigests(doc map[string]interface{}) (digests []string, closes map[string]bool) {
	seen := make(map[string]bool)
	closes = make(map[string]bool)
	// A citation is an object whose digest member is the digest
	// (evidence[], close_ref, peer_close_ref).
	digestOf := func(v interface{}) string {
		object, _ := v.(map[string]interface{})
		s, _ := object["digest"].(string)
		return s
	}
	add := func(v interface{}) {
		if s := digestOf(v); s != "" && !seen[s] {
			seen[s] = true
			digests = append(digests, s)
		}
	}
	claims, _ := doc["claims"].([]interface{})
	for _, raw := range claims {
		claim, _ := raw.(map[string]interface{})
		if t := claim["type"]; t != evidenceresult.TypeClose && t != evidenceresult.TypeCalibration {
			continue
		}
		evidence, _ := claim["evidence"].([]interface{})
		for _, d := range evidence {
			add(d)
		}
		if body, ok := claim["close"].(map[string]interface{}); ok {
			add(body["close_ref"])
			add(body["peer_close_ref"])
			if ref := digestOf(body["close_ref"]); ref != "" {
				closes[ref] = true
			}
		}
	}
	return digests, closes
}

// bookGateRecords builds the records the gate checks doc's close and
// calibration claims against: every record they cite that the book holds,
// and every record linking to a cited Close (its state is read from the
// links of every record). A cited digest the book does not hold is left out;
// the gate then refuses the claim as naming no record.
func bookGateRecords(ctx context.Context, book *evidencebook.Book, artifacts cli.BundleArtifacts, doc map[string]interface{}) ([]evidenceresult.Record, error) {
	digests, closes := citedDigests(doc)
	// The links of a record name its target by record id; a claim may cite
	// the same record by its capsule id, so a link to a cited Close is
	// written under the digest the claim cites.
	cited := make(map[string]string)
	resolved := make(map[string]evidencebook.Record)
	var records []evidenceresult.Record
	for _, digest := range digests {
		record, ok, err := resolveRecord(ctx, book, digest)
		var sealed *sealedIDError
		if err != nil && !asSealedID(err, &sealed) {
			return nil, err
		}
		if !ok {
			continue
		}
		resolved[digest] = record
		cited[record.RecordID] = digest
	}
	supplied := make(map[string]bool)
	for _, digest := range digests {
		record, ok := resolved[digest]
		if !ok {
			continue
		}
		supplied[digest] = true
		gate, err := gateRecord(ctx, book, artifacts, digest, record, cited)
		if err != nil {
			return nil, err
		}
		records = append(records, gate)
	}
	for digest := range closes {
		closeRecord, ok := resolved[digest]
		if !ok {
			continue
		}
		for _, typ := range []evidencebook.LinkType{evidencebook.Rebuts, evidencebook.Acknowledges} {
			linking, err := book.Query(ctx, evidencebook.Filter{LinkType: typ, LinkTarget: closeRecord.RecordID})
			if err != nil {
				return nil, err
			}
			for _, record := range linking {
				if supplied[record.RecordID] {
					continue
				}
				supplied[record.RecordID] = true
				gate, err := gateRecord(ctx, book, artifacts, record.RecordID, record, cited)
				if err != nil {
					return nil, err
				}
				records = append(records, gate)
			}
		}
	}
	return records, nil
}

// gateRecord is one book record as the gate reads it, keyed by digest. A
// record that carries a published capsule is read as a bundle discloses it:
// the capsule's agent_input, when the book retains an original that hashes to
// the capsule's commitment, else withheld (the retention rules inputOriginals
// applies to a bundle). Any other record is its header, when it has a
// statement.
func gateRecord(ctx context.Context, book *evidencebook.Book, artifacts cli.BundleArtifacts, digest string, record evidencebook.Record, cited map[string]string) (evidenceresult.Record, error) {
	withheld := evidenceresult.Record{Digest: digest, Withheld: true}
	if capsuleID, carries := capsuleIDOf(record); carries {
		_, original, err := retainedInput(ctx, book, artifacts, record, capsuleID)
		if err != nil {
			return withheld, err
		}
		if original == nil {
			return withheld, nil
		}
		var payload interface{}
		if err := cli.DecodeJSONPreserveNumbers("the stored agent_input original", original, &payload); err != nil {
			return withheld, err
		}
		return evidenceresult.Record{Digest: digest, Payload: payload}, nil
	}
	statement := bytes.TrimSpace(record.Header.Statement)
	if len(statement) == 0 || string(statement) == "null" {
		return withheld, nil
	}
	// A bundle discloses a book record as its header, so the gate reads the
	// header: book_id and links at the top, the statement under "statement".
	encoded, err := json.Marshal(record.Header)
	if err != nil {
		return withheld, nil
	}
	var payload interface{}
	if err := cli.DecodeJSONPreserveNumbers("the record header", encoded, &payload); err != nil {
		return withheld, nil
	}
	if object, ok := payload.(map[string]interface{}); ok {
		links, _ := object["links"].([]interface{})
		for _, item := range links {
			link, _ := item.(map[string]interface{})
			if d, ok := cited[fmt.Sprint(link["target"])]; ok {
				link["target"] = d
			}
		}
	}
	return evidenceresult.Record{Digest: digest, Payload: payload}, nil
}

func asSealedID(err error, target **sealedIDError) bool {
	s, ok := err.(*sealedIDError)
	if ok {
		*target = s
	}
	return ok
}

// checkResultInBook is the whole document gate for a Result with a close or
// calibration claim: the records it cites are the book's.
func checkResultInBook(ctx context.Context, book *evidencebook.Book, artifacts cli.BundleArtifacts, doc map[string]interface{}, contract string) (resultDocument, error) {
	if !needsRecords(doc) {
		return checkResult(doc, contract, nil)
	}
	records, err := bookGateRecords(ctx, book, artifacts, doc)
	if err != nil {
		return resultDocument{}, err
	}
	checked, err := checkResult(doc, contract, records)
	if claims := claimsMissingRecords(doc, err); len(claims) > 0 {
		return checked, cli.Hint(err, missingRecordRefusal(claims))
	}
	return checked, err
}

// missingRecordRefusal is the line `result build` prints when all the gate
// found is that claims cite records this book does not hold. The gate's own
// line only counts its findings, and judge/run_case_set.py reads this one to
// say a window rolled (testdata/missing-record-refusal.txt pins it). It names
// the claims by position, the first five.
func missingRecordRefusal(claims []int) string {
	const most = 5
	named := make([]string, 0, most)
	for _, index := range claims[:min(len(claims), most)] {
		named = append(named, fmt.Sprintf("claims[%d]", index))
	}
	list := strings.Join(named, ", ")
	if len(claims) > most {
		list += fmt.Sprintf(" and %d more", len(claims)-most)
	}
	return fmt.Sprintf("the Result does not cross-check: %d claim(s) cite a record that is not in this book (%s)", len(claims), list)
}

// missingRecordFinding is a gate finding of a citation no supplied record
// answers; noSummaryFinding is what then follows for a calibration claim.
var (
	missingRecordFinding = regexp.MustCompile(`^(claims\[\d+\])(?: cites [0-9a-f.]+, which|\.close\.close_ref) names no record among the records supplied; `)
	noSummaryFinding     = regexp.MustCompile(`^(claims\[\d+\]) cites 0 `)
)

// claimsMissingRecords is the claims, in document order, that lack a record,
// when every finding of the refusal is a missing record or follows from one of
// the same claim's; else none, since the book lacking a record does not then
// explain the refusal.
func claimsMissingRecords(doc map[string]interface{}, err error) []int {
	var refused *evidenceresult.Error
	if !errors.As(err, &refused) || refused.Schema {
		return nil
	}
	missing := make(map[string]bool)
	for _, finding := range refused.Findings {
		if m := missingRecordFinding.FindStringSubmatch(finding); m != nil {
			missing[m[1]] = true
		}
	}
	for _, finding := range refused.Findings {
		if missingRecordFinding.MatchString(finding) {
			continue
		}
		if m := noSummaryFinding.FindStringSubmatch(finding); m == nil || !missing[m[1]] {
			return nil
		}
	}
	// A position is the claim's own in the document, never read out of a
	// finding's text.
	all, _ := doc["claims"].([]interface{})
	var claims []int
	for index := range all {
		if missing[fmt.Sprintf("claims[%d]", index)] {
			claims = append(claims, index)
		}
	}
	return claims
}
