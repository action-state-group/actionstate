// SPDX-License-Identifier: Apache-2.0

package dealprofile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/action-state-group/actionstate/deal/go/internal/knownterm"
	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// The record-level stages a record must pass, in the order the reference
// checker (x-deal-v0/check_profile.py, check_record) runs them, and the
// digest stage a claimed digest is checked at. The chain stage, which reads
// a record against the records before it, is CheckChain (StageChain).
const (
	StageCanonicalization = "canonicalization"
	StagePersonalData     = "personal_data"
	StageWording          = "wording"
	StageSchema           = "schema"
	StageDigest           = "digest"
)

// StageError is a record refused at one stage.
type StageError struct {
	Stage  string
	Detail string
	// Causes are, at the schema stage, every failed leaf of the validation
	// ("/location: why"); Detail is the first.
	Causes []string
	// Refused are, at the schema stage, the paths of the members a closed
	// schema refused, whatever else failed. In a oneOf they may be another
	// branch's members.
	Refused [][]string
	// Undecoded is the member name the strict decoder refused, when that is
	// what failed.
	Undecoded string
	// Unknown are the members that are the record's only fault and that no
	// schema of this version holds anywhere (xdealv1.Check sets it): a record
	// of a newer version. The names are the sender's text.
	Unknown []string
}

func (e *StageError) Error() string { return "[" + e.Stage + "] " + e.Detail }

func stageErr(stage, format string, args ...any) *StageError {
	return &StageError{Stage: stage, Detail: fmt.Sprintf(format, args...)}
}

// typedActionTypes are the typed records a chain may hold (PROFILE.md §9),
// and the x-deal-v0 record type each stands for.
var typedActionTypes = map[string]string{
	TypeTaskAuthority: "task_authority", TypeProposedAction: TypeCheck, TypeActionEvaluation: TypeVerdict,
	TypeActionApproval: TypeApproval, TypeActionRecord: TypeAction, TypeActionOutcome: TypeOutcome, TypeActionReport: "report",
}

// Encode is a record's payload, the JCS bytes a step seals, and its digest,
// once the record passes Check. record is the record's JSON text ([]byte or
// json.RawMessage, read as written), or any other value, which is marshaled
// with encoding/json first (that replaces invalid UTF-8 in Go strings).
// localValues are the raw local-store values the record must
// not carry (every identifier seen in the deal, and every committed text
// long enough not to collide with a token); they are used only for that
// scan and never sealed.
func Encode(record any, localValues []string) (payload []byte, digest string, err error) {
	doc, err := decode(record)
	if err != nil {
		return nil, "", err
	}
	if err = checkDoc(doc, localValues); err != nil {
		return nil, "", err
	}
	if payload, err = canonical.JCS(doc); err != nil {
		return nil, "", err
	}
	digest, err = canonical.JSONDigest(doc)
	return payload, digest, err
}

// Check runs the record-level stages over record (canonicalization,
// personal_data, wording, schema) and returns the first refusal as a
// *StageError.
func Check(record any, localValues []string) error {
	return CheckKnown(record, localValues, knownterm.Set{})
}

// CheckText runs only the personal_data and wording stages over record, of
// any profile (an x-deal-v1 record included): no raw phone number, email
// address or local-store value, and no prohibited word, anywhere in it. It
// returns the first refusal as a *StageError. localValues are as for
// Encode.
func CheckText(record any, localValues []string) error {
	return CheckTextKnown(record, localValues, knownterm.Set{})
}

// CheckKnown is Check, except that the phone number test is not run on the
// values known holds. Only this module can make a Set that holds one.
func CheckKnown(record any, localValues []string, known knownterm.Set) error {
	doc, err := decode(record)
	if err != nil {
		return err
	}
	return checkDoc(doc, localValues, known)
}

// CheckTextKnown is CheckText with known as for CheckKnown.
func CheckTextKnown(record any, localValues []string, known knownterm.Set) error {
	doc, err := decode(record)
	if err != nil {
		return err
	}
	if err := stagePersonalData(doc, localValues, known); err != nil {
		return err
	}
	return stageWording(doc)
}

// Digest is a record's digest: lowercase hex SHA-256 over its JCS bytes
// (PROFILE.md §5).
func Digest(record any) (string, error) {
	doc, err := decode(record)
	if err != nil {
		return "", err
	}
	return canonical.JSONDigest(doc)
}

// CheckDigest refuses, at the digest stage, a claimed digest that is not
// the record's.
func CheckDigest(record any, claimed string) error {
	d, err := Digest(record)
	if err != nil {
		return err
	}
	if d != claimed {
		return stageErr(StageDigest, "claimed digest is not SHA-256 over the JCS bytes")
	}
	return nil
}

// decode reads record as generic JSON with numbers kept as written
// (json.Number), as a verifier reads the sealed bytes. JSON text must be
// valid UTF-8 with no lone surrogate escape, which a decoder would replace
// unseen; such text is refused at the canonicalization stage.
func decode(record any) (any, error) { //nolint:antislop // it reads any record form into decoded JSON, which the schema validator and the chain rules take
	var raw []byte
	switch r := record.(type) { //nolint:antislop // a record is its JSON bytes or any value that marshals to them
	case []byte:
		raw = r
	case json.RawMessage:
		raw = r
	default:
		var err error
		if raw, err = json.Marshal(record); err != nil {
			return nil, err
		}
	}
	if err := checkText(raw); err != nil {
		return nil, err
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(raw))
}

// checkText refuses JSON text that is not valid UTF-8, or whose strings
// escape a lone surrogate (RFC 8785 §3.2.2.2: every string is valid
// Unicode).
func checkText(raw []byte) error {
	if !utf8.Valid(raw) {
		return stageErr(StageCanonicalization, "not JCS-serializable: the JSON text is not valid UTF-8")
	}
	inString := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !inString {
			inString = c == '"'
			continue
		}
		switch c {
		case '"':
			inString = false
		case '\\':
			if i+1 < len(raw) && raw[i+1] == 'u' && i+5 < len(raw) {
				u, err := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
				if err == nil && u >= 0xD800 && u <= 0xDFFF {
					low := u >= 0xDC00
					paired := false
					if !low && i+11 < len(raw) && raw[i+6] == '\\' && raw[i+7] == 'u' {
						l, err := strconv.ParseUint(string(raw[i+8:i+12]), 16, 16)
						paired = err == nil && l >= 0xDC00 && l <= 0xDFFF
					}
					if !paired {
						return stageErr(StageCanonicalization, "not JCS-serializable: lone surrogate")
					}
					i += 11
					continue
				}
				i += 5
				continue
			}
			i++ // the escaped character
		}
	}
	return nil
}

func checkDoc(doc any, localValues []string, known ...knownterm.Set) error {
	if err := stageCanonicalization(doc); err != nil {
		return err
	}
	if err := stagePersonalData(doc, localValues, known...); err != nil {
		return err
	}
	if err := stageWording(doc); err != nil {
		return err
	}
	return stageSchema(doc)
}

func isTyped(rec map[string]any) bool { //nolint:antislop // a record as received, before any stage has held it to a type
	_, hasType := rec["type"].(string)
	_, hasBlock := rec[Profile]
	return hasType && !hasBlock
}

func stageCanonicalization(doc any) error {
	rec, _ := doc.(map[string]any)
	var blk map[string]any
	if rec != nil && isTyped(rec) {
		blk = rec
	} else if rec != nil {
		blk, _ = rec[Profile].(map[string]any)
	}
	if blk == nil {
		return stageErr(StageCanonicalization, "no x-deal-v0 block")
	}
	if c := blk["canonicalization"]; c != Canonicalization {
		return stageErr(StageCanonicalization, `canonicalization must be exactly "jcs" (got %v); fail closed`, c)
	}
	// A float is refused by name first, as the reference checker words it;
	// JCS would refuse it too, less plainly.
	if err := noFloats(doc, "$"); err != nil {
		return err
	}
	if _, err := canonical.JCS(doc); err != nil {
		return stageErr(StageCanonicalization, "not JCS-serializable: %v", err)
	}
	return nil
}

func noFloats(v any, path string) error {
	switch x := v.(type) { //nolint:antislop // it walks every value of a record, whatever JSON it holds
	case json.Number:
		if strings.ContainsAny(string(x), ".eE") {
			return stageErr(StageCanonicalization, "floating-point value at %s; money is integer minor units", path)
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if err := noFloats(x[k], path+"."+k); err != nil {
				return err
			}
		}
	case []any:
		for i, e := range x {
			if err := noFloats(e, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// recordString is one string a record carries, a value or a member name,
// and where.
type recordString struct{ path, s string }

func recordStrings(v any, path string, out *[]recordString) {
	switch x := v.(type) { //nolint:antislop // it walks every value of a record, whatever JSON it holds
	case string:
		*out = append(*out, recordString{path, x})
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			*out = append(*out, recordString{path + ".<key>", k})
			// A name holding "." or "[" is bracketed, so it never reads
			// as the path of a nested member.
			member := path + "." + k
			if strings.ContainsAny(k, ".[") {
				member = path + `["` + k + `"]`
			}
			recordStrings(x[k], member, out)
		}
	case []any:
		for i, e := range x {
			recordStrings(e, fmt.Sprintf("%s[%d]", path, i), out)
		}
	}
}

// The scans read digits and white space as the reference checker's Python
// patterns do, in Unicode: \d is any decimal digit (Nd), and \s any white
// space. Python's $ also matches before one final newline.
const (
	pyDigit = `\p{Nd}`
	pySpace = `\t\n\v\f\r \x{1c}-\x{1f}\x{85}\p{Z}`
)

const scanDigestLen = len("sha256:") + 64

var (
	scanExempt = regexp.MustCompile(`^([0-9a-f]{16,}|(deal|sale)-[0-9a-f]+|` + pyDigit + `{4}-` + pyDigit + `{2}-` + pyDigit + `{2}(T` + pyDigit + `{2}:` + pyDigit + `{2}:` + pyDigit + `{2}Z)?|[a-z0-9-]+/[a-z0-9-]+/` + pyDigit + `+\.` + pyDigit + `+\.` + pyDigit + `+)\n?$`)
	scanPhone  = regexp.MustCompile(`\+?\(?` + pyDigit + `[` + pyDigit + pySpace + `().-]{6,}` + pyDigit)
	// scanDigest is a prefixed hex digest; only one of scanDigestLen bytes,
	// sha256 and exactly 64 hex digits, is hidden from the phone scan.
	scanDigest = regexp.MustCompile(`sha256[-:][0-9A-Fa-f]+`)
	// scanDateToken is one white-space-separated piece of a phone match that
	// is an ISO date, with the opening bracket a date in brackets leaves.
	scanDateToken = regexp.MustCompile(`^\(?` + pyDigit + `{4}-` + pyDigit + `{2}-` + pyDigit + `{2}$`)
	scanSpace     = regexp.MustCompile(`[` + pySpace + `]+`)
	scanNonDigit  = regexp.MustCompile(`\P{Nd}`)
	scanEmail     = regexp.MustCompile(`[^` + pySpace + `@]+@[^` + pySpace + `@]+\.[^` + pySpace + `@]+`)
	// scanAtToken is the run after an "@" up to white space, the next "@" or
	// the end; scanModelRef is the shape of one that is a model reference.
	scanAtToken  = regexp.MustCompile(`@[^` + pySpace + `@]+`)
	scanModelRef = regexp.MustCompile(`^@[A-Za-z0-9_-]+/(?:[A-Za-z0-9._-]+/)*[A-Za-z0-9._-]+\.[A-Za-z0-9._-]+$`)
	scanWords    = regexp.MustCompile(`[^a-z]+`)
	// bannedWords label or grade a counterparty; a record never carries them.
	bannedWords = map[string]bool{
		"scam": true, "scams": true, "scammer": true, "scammers": true, "scammy": true, "fraud": true, "frauds": true,
		"fraudster": true, "fraudulent": true, "score": true, "scores": true, "scored": true, "scoring": true,
		"rating": true, "ratings": true, "reputation": true, "reputational": true, "blacklist": true,
		"blacklisted": true, "blocklist": true, "trustworthiness": true,
	}
)

// versionPaths hold a build's own version, and paymentRefPaths the other
// payment system's reference: a run of digits there is no phone number
// (actionstate#4158). A path is matched whole, so a member of the same name
// elsewhere is scanned as free text.
var (
	versionPaths    = map[string]bool{"$.x-deal-v0.producer.version": true, "$.x-deal-v1.producer.version": true, "$.producer.version": true, "$.block.producer.version": true}
	paymentRefPaths = map[string]bool{"$.body.payment_ref": true, "$.settlement.payment_ref.value": true}
	// An identifier is one token; a telephone URI is not one.
	scanToken  = regexp.MustCompile(`^[A-Za-z0-9._:/#-]+$`)
	scanLetter = regexp.MustCompile(`[A-Za-z]`)
	scanDigit  = regexp.MustCompile(`[0-9]`)
	// scanTelephone is a telephone URI, or "tel" set straight before digits.
	scanTelephone = regexp.MustCompile(`^[Tt][Ee][Ll][._:/#-]?[0-9]`)
)

// isIdentifierAt reports whether the phone test is not run over s: a build's
// version, or a payment reference that is plainly an identifier, letters and
// digits mixed. Digits alone there are tested as anywhere else.
func isIdentifierAt(path, s string) bool {
	if versionPaths[path] {
		return true
	}
	return paymentRefPaths[path] && scanToken.MatchString(s) && scanLetter.MatchString(s) && scanDigit.MatchString(s) &&
		!scanTelephone.MatchString(s)
}

// A shop's refund and return sentences, copied into the offer
// (actionstate#4323): in that one member a phone number, an email address and
// any word are the shop's own and pass, within maxShopTerms characters. The
// person's own known values are refused there as anywhere. Someone else's
// number or address passes too: the reader cannot tell whose it is.
const (
	shopTermsPath = "$.body.terms.conditions.refund_terms"
	maxShopTerms  = 2000
)

// stagePersonalData refuses a raw phone number, email address or local-store
// value anywhere in the record, a member name included. A value known holds is
// not tested as a phone number, and is as everything else.
func stagePersonalData(doc any, localValues []string, known ...knownterm.Set) error {
	var strs []recordString
	recordStrings(doc, "$", &strs)
	for _, rs := range strs {
		s := rs.s
		shop := rs.path == shopTermsPath
		if shop && utf8.RuneCountInString(s) > maxShopTerms {
			return stageErr(StagePersonalData, "refund terms longer than %d characters at %s", maxShopTerms, rs.path)
		}
		if !shop && scanExempt.MatchString(s) {
			continue
		}
		hidden, refs := hideDigests(s), refCursor{spans: modelRefSpans(s)}
		var phones [][]int
		if !shop && !isIdentifierAt(rs.path, s) && !slices.ContainsFunc(known, func(k knownterm.Set) bool { return k.Holds(rs.path, s) }) {
			phones = scanPhone.FindAllStringIndex(hidden, -1)
		}
		for _, loc := range phones {
			if refs.inside(loc) {
				continue
			}
			m := hidden[loc[0]:loc[1]]
			if onlyDates(m) {
				continue
			}
			if utf8.RuneCountInString(scanNonDigit.ReplaceAllString(m, "")) >= 7 {
				return stageErr(StagePersonalData, "raw phone number at %s", rs.path)
			}
		}
		if !shop && scanEmail.MatchString(hideModelRefs(s)) {
			return stageErr(StagePersonalData, "raw email address at %s", rs.path)
		}
		low := foldCase.String(s)
		for _, raw := range localValues {
			if raw != "" && strings.Contains(low, foldCase.String(raw)) {
				return stageErr(StagePersonalData, "raw local-store identifier at %s", rs.path)
			}
		}
	}
	return nil
}

// hideDigests replaces each sha256 digest in s, written sha256- or sha256:
// and 64 lowercase hex digits, with as many "_" (so offsets in s still hold), which no phone match crosses: digits
// inside a digest are not a phone number. A longer or shorter hex run, or one
// with an upper case digit, is left as it is.
func hideDigests(s string) string {
	if !strings.Contains(s, "sha256") {
		return s
	}
	return scanDigest.ReplaceAllStringFunc(s, func(m string) string {
		if len(m) != scanDigestLen || m != strings.ToLower(m) {
			return m
		}
		return strings.Repeat("_", len(m))
	})
}

// modelRefSpans returns the byte spans in s of each model reference (the
// "@revision/path/file.ext" token, see hideModelRefs). A phone match wholly
// inside one is digits of a revision or file name; a match that starts before
// the "@" or runs past the token is scanned like any other.
func modelRefSpans(s string) [][]int {
	if !strings.Contains(s, "@") {
		return nil
	}
	var out [][]int
	for _, loc := range scanAtToken.FindAllStringIndex(s, -1) {
		if scanModelRef.MatchString(s[loc[0]:loc[1]]) {
			out = append(out, loc)
		}
	}
	return out
}

// refCursor answers, for phone matches taken in order of position, whether
// each lies wholly inside one of the (ordered, disjoint) model reference
// spans, moving forward only so the whole scan is linear.
type refCursor struct {
	spans [][]int
	i     int
}

func (c *refCursor) inside(loc []int) bool {
	for c.i < len(c.spans) && c.spans[c.i][1] < loc[1] {
		c.i++
	}
	return c.i < len(c.spans) && c.spans[c.i][0] <= loc[0] && loc[1] <= c.spans[c.i][1]
}

// hideModelRefs replaces the "@revision/path/file.ext" of each model reference
// in s, as in "Qwen/Qwen2.5-0.5B-Instruct-GGUF@9217f5db/qwen2.5-0.5b-q4.gguf",
// with "_", so the email scan does not read it as an address (the phone scan uses
// modelRefSpans). The whole run
// after the "@" must have the shape: a revision of letters, digits, "_" and
// "-" (no dot, so "a@gmail.com/x.y" stays an address), then "/" and non-empty
// path segments of letters, digits, ".", "_" and "-" (so no "+", bracket or
// space joins a phone number to the file name), the last with a dot between text. Text outside the token, a phone number
// before the "@" included, is scanned as before.
func hideModelRefs(s string) string {
	if !strings.Contains(s, "@") {
		return s
	}
	return scanAtToken.ReplaceAllStringFunc(s, func(m string) string {
		if scanModelRef.MatchString(m) {
			return "_"
		}
		return m
	})
}

// onlyDates reports whether a phone-shaped match is nothing but ISO dates
// (YYYY-MM-DD) set apart by white space, as in "2 nights from 2026-12-10".
// Any other token, a digit run or a sign or bracket glued to a date
// included, keeps the match a phone number.
func onlyDates(m string) bool {
	for _, tok := range scanSpace.Split(m, -1) {
		if !scanDateToken.MatchString(tok) {
			return false
		}
	}
	return true
}

func stageWording(doc any) error {
	var strs []recordString
	recordStrings(doc, "$", &strs)
	for _, rs := range strs {
		if rs.path == shopTermsPath {
			continue
		}
		for _, tok := range scanWords.Split(strings.ToLower(rs.s), -1) {
			if bannedWords[tok] {
				return stageErr(StageWording, "prohibited word %q at %s", tok, rs.path)
			}
		}
	}
	return nil
}

func stageSchema(doc any) error {
	rec, _ := doc.(map[string]any)
	schema, err := profileSchema()
	if rec != nil && isTyped(rec) {
		// isTyped holds only for a record whose type is a string.
		t := rec["type"].(string)
		if _, ok := typedActionTypes[t]; !ok {
			return stageErr(StageSchema, "type: %q is not a typed action record", t)
		}
		schema, err = RecordSchema(t)
	}
	if err != nil {
		return err
	}
	if err := schema.Validate(doc); err != nil {
		var v *jsonschema.ValidationError
		if !errors.As(err, &v) {
			return err
		}
		var leaves []string
		schemaLeaves(v, &leaves)
		return &StageError{Stage: StageSchema, Detail: leaves[0], Causes: leaves, Refused: RefusedMembers(v)}
	}
	return nil
}

// RefusedMembers are the paths, from the validated value, of the members a
// validation error's closed schemas refused.
func RefusedMembers(v *jsonschema.ValidationError) [][]string {
	if k, ok := v.ErrorKind.(*kind.AdditionalProperties); ok && len(v.Causes) == 0 {
		var paths [][]string
		for _, n := range k.Properties {
			paths = append(paths, append(slices.Clone(v.InstanceLocation), n))
		}
		return paths
	}
	var names [][]string
	for _, c := range v.Causes {
		names = append(names, RefusedMembers(c)...)
	}
	return names
}

var schemaPrinter = message.NewPrinter(language.English)

// schemaLeaves are a validation error's failed leaves, depth first: where,
// and why.
func schemaLeaves(v *jsonschema.ValidationError, out *[]string) {
	if len(v.Causes) == 0 {
		*out = append(*out, "/"+strings.Join(v.InstanceLocation, "/")+": "+v.ErrorKind.LocalizedString(schemaPrinter))
		return
	}
	for _, c := range v.Causes {
		schemaLeaves(c, out)
	}
}
