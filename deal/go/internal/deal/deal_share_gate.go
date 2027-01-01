package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/actionstate/report/viewer/go/receipt"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// dealPageGate is the last check before a shared copy is written. It reads
// the FINAL page bytes, and it is independent of the scrubber: it reads the
// deal's local steps itself and derives its own needles with its own
// detectors, so a gap in the scrubber is not also a gap here. The only things
// the two share are foldText, the written form both match in (format
// characters removed, NFKC, lookalike letters folded), applied to the page
// and the needles alike, and customerNames, the reading of a merchant email's
// recipient headers. Any hit refuses the copy: nothing is written and
// nothing is put on record.
//
//  1. Every private value of the deal (each place and its identifying
//     pieces, each counterparty identifier, each payment reference, and each
//     code, card, phone or email in any local text), in every form a page
//     could carry it: as is, any case, digits only, with separators removed,
//     JSON- and HTML-escaped, base64 (all four alphabets), hex, URL-escaped.
//  2. Generic patterns: a card number (a card network's prefix and the Luhn
//     checksum), and a code word (code, OTP, PIN, passcode) followed by a
//     number.
//
// The gate reads a page's text and data, never its code (dealGateText): the
// markup outside <script> and <style>, the bundle, and the page's data, but
// not the runtime, the presentation module or a stylesheet, whatever their
// bytes. A needle shorter than eight characters is not counted inside a
// digest or a signature (a run of 64 or more hex or base64 characters) or a
// deal book's log id, where a six-digit code occurs by chance. Anywhere else (G739142,
// ?order_ref=G739142, track/ABCDEFGHIJ739142) it counts.
//
// allowed are values the copy may carry although the local store holds them:
// the merchant's order id and tracking number, in the counterparty's copy,
// when shareableOrderID and shareableTracking allow them. (An x-deal-v1
// copy's payment references are blanked by structure before the gate reads
// it, scrubPaymentRefs.) Each is taken out of the page, as written and
// JSON-escaped, before any check, so it neither trips the checks nor hides
// anything else.
func dealPageGate(page []byte, events []sealedEvent, allowed ...string) error {
	data := dealGateText(page, nil)
	// Fold first, as the scan does, so the allowed values are taken out of the
	// same text the scan reads: a zero-width space, a soft hyphen or a
	// fullwidth or Arabic-Indic digit after an allowed id is then a digit or
	// nothing, not a boundary, and the id stays glued to what follows it.
	data = removeAllowed([]byte(foldText(string(data))), allowed)
	secrets, words, placeWords := gateSecrets(events)
	err := gateCheck(data, secrets, words, placeWords, allowed, 0)
	if err == nil {
		return nil
	}
	if names := gateRefusedTerms(data, events, secrets, words, placeWords, allowed); names != "" {
		return cli.InputError(err.Error() + " (" + names + ")")
	}
	if fields := gateRefusedFields(data, events, secrets, words, placeWords, allowed); fields != "" {
		return cli.InputError(gateRefusedSentence(fields))
	}
	return err
}

// gateRefusedTerms names the conditions the refused page holds whose own value
// the gate refuses, so the party can fix them; never a value. A condition the
// page does not hold is not blamed, and the refusal then stays unnamed.
func gateRefusedTerms(data []byte, events []sealedEvent, secrets, words, placeWords, allowed []string) string {
	page := strings.ToLower(foldText(string(data)))
	seen := map[string]bool{}
	var names []string
	for _, se := range events {
		for _, t := range eventTerms(se.Event) {
			for name, v := range t.Conditions {
				term := "terms.conditions." + printableTerm(name)
				key := term
				if !seen[key] && pageHolds(page, v) && gateCheck(removeAllowed([]byte(foldText(v)), allowed), secrets, words, placeWords, allowed, 0) != nil {
					seen[key] = true
					if amountConditionNames[name] && isDigits(v) && len(v) > 6 {
						term += " is an amount too long for this version (seven digits or more): write it with its currency, as \"$15,000.00\""
					}
					if name == shopSKUCondition {
						term += " is an article number no sealed cart of the shop gives for this item, or its digits are private elsewhere in this deal"
					}
					names = append(names, term)
				}
			}
		}
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// pageHolds reports that page, folded and lower-cased, holds value whole, as
// text or as a JSON string: no letter or digit stands against either end.
func pageHolds(page, value string) bool {
	forms := []string{value}
	if quoted, err := json.Marshal(value); err == nil {
		forms = append(forms, string(quoted[1:len(quoted)-1]))
	}
	for _, f := range forms {
		f = strings.ToLower(foldText(f))
		if f != "" && wholeWord(page, f) != nil {
			return true
		}
	}
	return false
}

// wholeWord is where text first holds word with no letter or digit against
// either end, the character on each side included, or nil. Case counts: the
// callers fold and lower-case both. The expression is compiled only for a word
// the text holds, since the gate asks for every kept word in every field and
// nearly all are absent. It matches word literally, so a word not in the text
// can't match, except that U+FFFD in it also matches a byte that is no UTF-8.
func wholeWord(text, word string) []int {
	if !strings.Contains(text, word) && !strings.ContainsRune(word, utf8.RuneError) {
		return nil
	}
	return regexp.MustCompile(`(?:^|[^\p{L}\p{N}])` + regexp.QuoteMeta(word) + `(?:$|[^\p{L}\p{N}])`).FindStringIndex(text)
}

// eventTerms are the terms a step carries.
func eventTerms(e dealEvent) []*dealTerms {
	var out []*dealTerms
	add := func(t *dealTerms) {
		if t != nil {
			out = append(out, t)
		}
	}
	if e.Open != nil {
		add(&e.Open.Terms)
		add(&e.Open.Intent.Asked)
	}
	if e.Intent != nil {
		add(&e.Intent.Asked)
	}
	if e.Change != nil {
		add(e.Change.Terms)
	}
	if e.Snapshot != nil {
		add(e.Snapshot.Terms)
	}
	if e.Outcome != nil {
		add(e.Outcome.Delivered)
	}
	if e.Close != nil {
		add(e.Close.Delivered)
	}
	return out
}

// removeAllowed takes each allowed value out of folded text as a whole
// token, as written and as JSON-escaped.
func removeAllowed(data []byte, allowed []string) []byte {
	for _, a := range allowed {
		if strings.TrimSpace(a) == "" {
			continue
		}
		forms := []string{foldText(a)}
		if quoted, err := json.Marshal(a); err == nil {
			forms = append(forms, foldText(string(quoted[1:len(quoted)-1])))
		}
		for _, f := range forms {
			data = removeWholeToken(data, []byte(f))
		}
	}
	return data
}

// gateJSONElement is the start tag of a JSON data element, which carries the
// bundle in a page built by capsule-viewer 0.4.0 or later.
var gateJSONElement = regexp.MustCompile(`(?is)^<script\b[^>]*\btype\s*=\s*["']?application/json["']?[^>]*>$`)

// gateDataPrefixes start the page's data scripts: the emitter's bundle, the
// render options emitter.BuildOfflineHTML writes (v1ReportPage,
// dealReportHTML, historyPageHTML), which carry the verifier report and command. Each is followed by one JSON value.
// A page built before 0.4.0 carries the bundle after window.__BUNDLE__ = and
// is still read.
var gateDataPrefixes = []string{
	"window.__BUNDLE__ =",
	`renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, `,
}

// dealGateText is what the gates read of a shared copy (capsule-cli#247).
// For a page, that is what a reader can be shown: the markup outside every
// <script> and <style>, which holds the title, and the JSON values of the
// bundle and the deal page's data. A script's code and a stylesheet are not
// read, so a refreshed runtime or module, whose bytes no longer match a
// pinned copy, cannot trip a value check with its own strings ("$8.00").
// A data script whose value does not decode is read whole. A page with no
// bundle script, and any copy that is not a page, is read whole, less the
// two vendored scripts where they are found byte for byte. A copy is a page
// only when it starts as the emitter's shell does, with an HTML doctype: a
// bundle's JSON whose text holds script-like markup is not one.
//
// jsonValue, when not nil, is applied to the raw bytes of each real JSON
// region: a data script's decoded value, and a copy that is not a page only
// when the whole copy (less the vendored scripts) is valid JSON. Markup, a
// data script that does not decode and a non-JSON copy never reach it.
func dealGateText(page []byte, jsonValue func([]byte) []byte) []byte {
	if jsonValue == nil {
		jsonValue = func(b []byte) []byte { return b }
	}
	if !bytes.HasPrefix(bytes.ToLower(bytes.TrimSpace(page[:min(len(page), 64)])), []byte("<!doctype html")) {
		whole := dealWithoutVendored(page)
		if json.Valid(whole) {
			return jsonValue(whole)
		}
		return whole
	}
	var out []byte
	last, bundle := 0, false
	for _, m := range gateElements(page) {
		out = append(append(out, page[last:m[0]]...), ' ')
		last = m[1]
		if m[2] < 0 {
			continue // a stylesheet
		}
		body := bytes.TrimSpace(page[m[2]:m[3]])
		if gateJSONElement.Match(page[m[0]:m[2]]) {
			// The emitter's bundle since capsule-viewer 0.4.0 (#109): the
			// element's text is the JSON, with no prefix. It is read as the
			// bundle, and whole when it does not decode, so it is never
			// skipped.
			bundle = true
			var value json.RawMessage
			if json.Unmarshal(body, &value) != nil {
				out = append(append(out, body...), ' ')
				continue
			}
			out = append(append(out, []byte("<script>window.__BUNDLE__ = ")...), bytes.TrimSpace(jsonValue(body))...)
			out = append(out, []byte(";</script> ")...)
			continue
		}
		for i, prefix := range gateDataPrefixes {
			rest, ok := bytes.CutPrefix(body, []byte(prefix))
			if !ok {
				continue
			}
			bundle = bundle || i == 0
			dec := json.NewDecoder(bytes.NewReader(rest))
			var value json.RawMessage
			if dec.Decode(&value) != nil {
				out = append(append(out, body...), ' ')
				break
			}
			value = jsonValue(rest[:dec.InputOffset()])
			if i == 0 {
				// As the page writes it, so gateUnits finds the bundle and
				// reads a place's words in its values only.
				value = slices.Concat([]byte("<script>window.__BUNDLE__ = "), bytes.TrimSpace(value), []byte(";</script>"))
			}
			out = append(append(out, value...), ' ')
			break
		}
	}
	if !bundle {
		return dealWithoutVendored(page)
	}
	return append(out, page[last:]...)
}

// dealWithoutVendored is a copy read whole, less the vendored scripts where
// they are found byte for byte: fixed code, pinned by digest. They are the
// page runtime and capsule-viewer's x-deal-v0 receipt modules a copy's page
// carries.
func dealWithoutVendored(page []byte) []byte {
	data := bytes.Replace(page, pageruntime.IIFE, nil, 1)
	for _, kind := range []string{receipt.Unilateral, receipt.Seller} {
		if module, err := receipt.Module(kind); err == nil {
			data = bytes.Replace(data, module.Code, nil, 1)
		}
	}
	return data
}

// removeWholeToken replaces each occurrence of value in data that stands as a whole
// token (no letter or digit right before or right after it) with one space. An
// allowed value glued to more letters or digits is left in place, so a card
// number that continues an allowed id ("deal-b16473025966" followed by
// "1136411111111112") is still read whole; the space keeps the text on either
// side from joining into a new run.
func removeWholeToken(data, value []byte) []byte {
	if len(value) == 0 {
		return data
	}
	alnum := func(c byte) bool {
		return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	var out []byte
	last := 0
	for from := 0; from <= len(data)-len(value); {
		i := bytes.Index(data[from:], value)
		if i < 0 {
			break
		}
		i += from
		end := i + len(value)
		if (i > 0 && alnum(data[i-1])) || (end < len(data) && alnum(data[end])) {
			from = i + 1
			continue
		}
		out = append(append(out, data[last:i]...), ' ')
		last, from = end, end
	}
	return append(out, data[last:]...)
}

// gateHit, when a test sets it, is told at each refusal of a private value
// which rule and needle matched, and the text where it did, so a chance refusal can be
// traced (evidencebook#2856). Nothing in the product sets it: the refusal
// itself never repeats the value.
var gateHit func(rule, needle string, matched []byte)

func gateRefused(rule, needle string, matched []byte) {
	if gateHit != nil {
		gateHit(rule, needle, matched)
	}
}

// gateAround is text[at:end] with a little of what is on each side.
func gateAround(text []byte, at, end int) []byte {
	const around = 80
	return text[max(0, at-around):min(len(text), end+around)]
}

// gateCheck runs every check on data, then again on the text inside any
// base64 or hex run of it that decodes to printable text (two levels deep),
// less the allowed values:
// a value encoded after it was rewritten is still read. A digest, a
// signature or a signed statement decodes to binary and is not text.
//
// words are one-word names, read only as whole words: Grace refuses, the
// "grace" inside "disgrace" does not.
//
// placeWords are the single words of a place ("Larkspur", "Juniper"): read
// as whole words, and only in the bundle's field values, never its keys or
// the page's fixed labels, so "side" is not found in an anomaly's "side" key
// or "station" in "attestation". The whole place string stays a needle
// everywhere.
func gateCheck(data []byte, secrets, words, placeWords, allowed []string, depth int) error {
	if depth < 2 {
		for _, run := range gateEncoded.FindAll([]byte(foldText(string(data))), -1) {
			if inner, ok := gateDecode(string(run)); ok {
				// The allowed values are taken out of decoded text too: a
				// bundle carries a record's payload as base64, and the deal's
				// own id inside it is not a card number (evidencebook#787).
				inner = string(removeAllowed([]byte(foldText(inner)), allowed))
				if err := gateCheck([]byte(inner), secrets, words, placeWords, allowed, depth+1); err != nil {
					return err
				}
			}
		}
	}
	text := []byte(strings.ToLower(foldText(string(data))))
	// The page with separators between digits removed, for "739 142" or
	// "4111-1111-1111-1111" against the digits-only value.
	squashed := text
	for {
		next := gateDigitSeparators.ReplaceAll(squashed, []byte("$1$2"))
		if bytes.Equal(next, squashed) {
			break
		}
		squashed = next
	}
	for _, secret := range secrets {
		for _, form := range gateForms(secret) {
			needle := []byte(strings.ToLower(form))
			scanned, at := text, gateIndex(text, needle)
			if at < 0 && isDigits(form) {
				scanned, at = squashed, gateIndex(squashed, needle)
			}
			if at >= 0 {
				gateRefused("private value", form, gateAround(scanned, at, at+len(needle)))
				return cli.InputError("refusing to write the shared copy: the page would carry a private value")
			}
		}
	}
	// Whole words are not read in the signed fields' encoded bytes (gateWithoutEncodedFields).
	// Only in the copy itself: the decoding that reads a payload's own text stops at a fixed depth.
	clean := data
	if depth == 0 {
		clean = gateWithoutEncodedFields(data)
	}
	wordText := strings.ToLower(foldText(string(clean)))
	for _, w := range words {
		low := strings.ToLower(foldText(w))
		for _, form := range []string{low, reverseString(low)} {
			if loc := wholeWord(wordText, form); loc != nil {
				gateRefused("word", form, gateAround([]byte(wordText), loc[0], loc[1]))
				return cli.InputError("refusing to write the shared copy: the page would carry a private value")
			}
		}
		b := []byte(w)
		for _, enc := range []string{hex.EncodeToString(b), base64.StdEncoding.EncodeToString(b), base64.RawStdEncoding.EncodeToString(b),
			base64.URLEncoding.EncodeToString(b), base64.RawURLEncoding.EncodeToString(b)} {
			if len(enc) < 8 {
				continue
			}
			if at := gateIndex(text, []byte(strings.ToLower(enc))); at >= 0 {
				gateRefused("encoded word", enc, gateAround(text, at, at+len(enc)))
				return cli.InputError("refusing to write the shared copy: the page would carry a private value")
			}
		}
	}
	// The same values read by their letters and digits alone, forwards and
	// backwards, with digits written as words read as digits: L-a-r-k-s-p-u-r,
	// 7/3/9/1/4/2, "seven three nine one four two" and rupskraL all spell a
	// secret. A number is read by its plain digits. Anything with a letter is
	// read character by character, each character in any of its readings:
	// its confusable skeleton as written, lower-cased and upper-cased (TR39
	// is case-sensitive: I reads l as written, i lower-cased). Digests and
	// signatures are left out, and each field of the bundle is read on its
	// own (gateUnits), so no spelling runs from one field into the next.
	for _, w := range placeWords {
		b := []byte(w)
		for _, enc := range []string{hex.EncodeToString(b), base64.StdEncoding.EncodeToString(b), base64.RawStdEncoding.EncodeToString(b),
			base64.URLEncoding.EncodeToString(b), base64.RawURLEncoding.EncodeToString(b)} {
			if len(enc) < 8 {
				continue
			}
			if at := gateIndex(text, []byte(strings.ToLower(enc))); at >= 0 {
				gateRefused("encoded place word", enc, gateAround(text, at, at+len(enc)))
				return cli.InputError("refusing to write the shared copy: the page would carry a private value")
			}
		}
	}
	// Each word's spelling skeleton, computed once for every unit.
	skeletons := func(ws []string) []string {
		out := make([]string, len(ws))
		for i, w := range ws {
			out[i] = gateLettersOf(w, true)
		}
		return out
	}
	wordSkeletons, placeSkeletons := skeletons(words), skeletons(placeWords)
	// Each place word, forwards and backwards.
	var placeForms []string
	for _, w := range placeWords {
		lw := strings.ToLower(foldText(w))
		placeForms = append(placeForms, lw, reverseString(lw))
	}
	for _, u := range gateUnits(clean) {
		unit := u.text
		folded := foldText(unit)
		plain := gateLetters([]byte(strings.ToLower(folded)), false)
		chars, isWord := gateChars(folded)
		unitWords := wordSkeletons
		if u.value {
			low := strings.ToLower(folded)
			for _, form := range placeForms {
				if loc := wholeWord(low, form); loc != nil {
					gateRefused("place word", form, gateAround([]byte(low), loc[0], loc[1]))
					return cli.InputError("refusing to write the shared copy: the page would carry a private value")
				}
			}
			unitWords = append(slices.Clone(wordSkeletons), placeSkeletons...)
		}
		for _, sk := range unitWords {
			if sk == "" {
				continue
			}
			for _, backwards := range []bool{false, true} {
				form := sk
				if backwards {
					form = reverseString(sk)
				}
				for j := range chars {
					if j > 0 && isWord[j-1] {
						continue
					}
					if end := gateSpellsFrom(chars, j, form, backwards); end > j && (end == len(chars) || !isWord[end]) {
						gateRefused("spelled word", form, []byte(unit))
						return cli.InputError("refusing to write the shared copy: the page would spell out a private value")
					}
				}
			}
		}
		for _, secret := range secrets {
			if digits := gateLettersOf(secret, false); isDigits(digits) {
				if len(digits) < 4 {
					continue
				}
				for _, form := range []string{digits, reverseString(digits)} {
					if gateSpells(plain, form) {
						gateRefused("spelled number", form, []byte(plain))
						return cli.InputError("refusing to write the shared copy: the page would spell out a private value")
					}
				}
				continue
			}
			sk := gateLettersOf(secret, true)
			if len(sk) < 5 {
				continue
			}
			for _, backwards := range []bool{false, true} {
				form := sk
				if backwards {
					form = reverseString(sk)
				}
				for j := range chars {
					if gateSpellsFrom(chars, j, form, backwards) >= 0 {
						gateRefused("spelled value", form, []byte(unit))
						return cli.InputError("refusing to write the shared copy: the page would spell out a private value")
					}
				}
			}
		}
	}
	if gateCardNumber(text) {
		return cli.InputError("refusing to write the shared copy: the page would carry a card number")
	}
	if gateCode.Match(text) {
		return cli.InputError("refusing to write the shared copy: the page would carry a code")
	}
	return nil
}

// monthName is an English month, in full or short.
const monthName = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`

var (
	gateDigitSeparators = regexp.MustCompile(`(\d)[ .-](\d)`)
	gatePAN             = regexp.MustCompile(`\d(?:[ -]?\d){12,18}`)
	gateCode            = regexp.MustCompile(`(?i)\b(?:code|otp|pin|passcode)\b\W{0,3}(?:(?:is|was)\W{1,3})?[A-Za-z-]{0,4}\d(?:[ .-]?\d){3,7}`)
	gateRun             = regexp.MustCompile(`[0-9A-Za-z]{4,}`)
	gateNumber          = regexp.MustCompile(`\d(?:[\s().-]*\d){3,}`)
	gateEmail           = regexp.MustCompile(`[^\s@"<>]+@[^\s@"<>]+\.[A-Za-z]{2,}`)
	gateDate            = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	gateAmount          = regexp.MustCompile(`^\d+\.\d{2}$`)
	// gateKept: dates ("09/27/2026", "October 3, 2026"), times and money
	// amounts ("$1,200.00").
	gateKept = regexp.MustCompile(`(?i)` + scaledAmount + `|` + lightningAmount + `|\b\d{4}[-/.]\d{1,2}[-/.]\d{1,2}\b|\b\d{1,2}[-/.]\d{1,2}[-/.](?:\d{4}|\d{2})\b` +
		`|\b(?:jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+\d{1,2}(?:st|nd|rd|th)?,?\s+\d{4}\b` +
		`|\b\d{1,2}(?:st|nd|rd|th)?\s+(?:jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?,?\s+\d{4}\b` +
		`|\b\d{1,2}:\d{2}(?::\d{2})?\b|[$€£¥]\s?\d[\d,]*(?:\.\d{2})?|\b\d{1,3}(?:,\d{3})+(?:\.\d{2})?\b`)
	// gateBareAmount is a money amount standing alone, "1200.00", with the
	// character on each side of it.
	gateBareAmount = regexp.MustCompile(`(?:^|[^\d.])\d+\.\d{2}(?:$|[^\d.]|\.(?:$|\D))`)
	// gateMonthDate is a date with the month's name in the forms gateKept does
	// not hold ("23-Dec-2026", "Dec 2026"), read after gateKept took the times
	// and amounts out, so it can't start inside one or reach across the ";" left
	// there. "may 1987" is not taken for a date: it can be words and a code.
	gateMonthDate = regexp.MustCompile(`(?i)\b\d{1,2}(?:st|nd|rd|th)?[\s.,/-]+` + monthName + `[\s.,/-]+(?:19|20)\d{2}\b` +
		`|\b` + monthName + `[\s.,/-]+\d{1,2}(?:st|nd|rd|th)?[\s.,/-]+(?:19|20)\d{2}\b` +
		`|\b(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)[\s.,/-]+(?:19|20)\d{2}\b`)
	gateWord   = regexp.MustCompile(`[0-9A-Za-z]+`)
	gateDigest = regexp.MustCompile(`^(?:[0-9a-f]{64,}|[0-9A-Za-z+/=_-]{64,}|deal/[0-9a-f]{32})$`)
)

// gateTimestamp is an RFC 3339 time as a machine writes it; time.Parse alone
// takes an offset such as +24:00.
var gateTimestamp = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d{1,9})?)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)?`)

// wholeTime reports a real RFC 3339 time, or one with no seconds or no zone,
// as writeTermTimes writes it (actionstate#3853).
func wholeTime(s string) bool {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02T15:04Z07:00"} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// gateBeforeTime and gateAfterTime are what may stand beside a timestamp that
// is a time: a space, with the brackets, quotes and punctuation of a sentence
// between, or the quotes of a JSON member ({"at":"..."}). Joined to anything else it may be part of an identifier
// ("ORD_2026-12-23T00:05:09Z", "ORD[2026-12-23T00:05:09Z]").
var (
	gateBeforeTime = regexp.MustCompile(`(?:^|\s)["'(\[{<]*$|":"$`)
	gateAfterTime  = regexp.MustCompile(`^["')\]}>.,;:!?]*(?:$|\s)|^"[,}]`)
)

// gateWithoutTimestamps is t with each whole, valid timestamp that stands
// alone taken out. Its pieces are not secrets: read as a
// letter-and-digit run, "2026-12-23T00:05:09Z" gave the needle "23T00", which
// every copy made with a time of that hour holds (evidencebook#2717). The same
// characters anywhere else still count, and a number written beside a time is
// read on its own, not as one number with the date.
func gateWithoutTimestamps(t string) string {
	var b strings.Builder
	last := 0
	// before is the few bytes ahead of a timestamp, marked when cut short, so
	// that a long text is not read again for each one.
	before := func(at int) string {
		if at > 8 {
			return "x" + t[at-8:at]
		}
		return t[:at]
	}
	for _, loc := range gateTimestamp.FindAllStringIndex(t, -1) {
		if !wholeTime(t[loc[0]:loc[1]]) || !gateBeforeTime.MatchString(before(loc[0])) || !gateAfterTime.MatchString(t[loc[1]:]) {
			continue
		}
		b.WriteString(t[last:loc[0]])
		b.WriteString(" ; ") // ends a number, a run and an email address
		last = loc[1]
	}
	b.WriteString(t[last:])
	return b.String()
}

var gateEncoded = regexp.MustCompile(`[A-Za-z0-9+/_-]{8,}={0,2}`)

// gateDecode reads run as base64 (any alphabet) or hex, and returns the text
// inside when it is printable.
func gateDecode(run string) (string, bool) {
	var tries [][]byte
	if b, err := hex.DecodeString(run); err == nil {
		tries = append(tries, b)
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(run); err == nil {
			tries = append(tries, b)
		}
	}
	// A JSON object or list is a payload whatever bytes its strings hold: a
	// DEL, a C1 control or mojibake pasted with the words must not leave the
	// whole of it unread, and an escape ("\n") must not glue its letter to
	// the next word, so its keys and values are read parsed as well
	// (actionstate#3027).
	for _, b := range tries {
		if text, ok := gatePayload(b); ok {
			return text, true
		}
	}
	for _, b := range tries {
		if len(b) < 4 || !utf8.Valid(b) {
			continue
		}
		// Text, not binary: valid UTF-8 with no control characters other
		// than whitespace. (Not IsPrint: that rejects characters newer than
		// Go's Unicode tables.)
		printable := true
		for _, r := range string(b) {
			if r == utf8.RuneError || unicode.Is(unicode.Cc, r) && !unicode.IsSpace(r) {
				printable = false
				break
			}
		}
		if printable {
			return string(b), true
		}
	}
	return "", false
}

// gatePayload reads b as a JSON object or list: its text as written, then
// each key and value parsed out of it.
func gatePayload(b []byte) (string, bool) {
	body := bytes.TrimLeft(b, " \t\r\n")
	if len(body) < 4 || body[0] != '{' && body[0] != '[' {
		return "", false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if !json.Valid(body) || decoder.Decode(&value) != nil {
		return "", false
	}
	var out strings.Builder
	readable := func(s string) {
		out.WriteString(strings.Map(func(r rune) rune {
			if r == utf8.RuneError || unicode.Is(unicode.Cc, r) && !unicode.IsSpace(r) {
				return ' '
			}
			return r
		}, strings.ToValidUTF8(s, " ")))
		// Ends a number, a word and an email address; the NUL keeps the
		// digits of two values from reading as one number.
		out.WriteString(" ;\x00; ")
	}
	readable(string(body))
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(x)) {
				readable(k)
				walk(x[k])
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		case string:
			readable(x)
		case json.Number:
			readable(x.String())
		}
	}
	walk(value)
	return out.String(), true
}

// gateStreetWords are address words too common to be needles on their own.
var gateStreetWords = map[string]bool{
	"street": true, "avenue": true, "road": true, "lane": true, "drive": true, "boulevard": true,
	"court": true, "place": true, "terrace": true, "circle": true, "highway": true, "parkway": true,
	"apartment": true, "unit": true, "suite": true, "floor": true,
}

// gateSecrets are the gate's own needles, read from the deal's local steps.
// gateEvidenceDetail is the text an evidence record's detail holds. A
// ruling's detail is its referee's name beside digests (the copies checked,
// the dispute it answers); the digests are random hex, so the digit runs in
// them are not secrets, and reading them as such once refused a page whose
// ruling id happened to hold one ("ruling ba0ce7155ca0").
func gateEvidenceDetail(ev *dealEvidence) string {
	if ev.Source == sourceRulingBuyer || ev.Source == sourceRulingSell {
		var b rulingBody
		if json.Unmarshal([]byte(ev.Detail), &b) == nil {
			return b.Referee
		}
	}
	return ev.Detail
}

func gateSecrets(events []sealedEvent) (secrets, words, placeWords []string) {
	return gateSecretsFor(events, false)
}

var (
	gateAlnum       = regexp.MustCompile(`[0-9A-Za-z]+`)
	gateFingerprint = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)
	gateAnyDigit    = regexp.MustCompile(`\p{Nd}`)
	gateSHA256Name  = regexp.MustCompile(`(?i)sha256`)
)

// withoutFingerprints is a condition's value with its file fingerprints (64
// hex digits, a letter among them) left out: their runs of digits are no
// number of anybody's (actionstate#4317). Only where the value holds no digit
// besides them; with any other digit the whole value is read as before, so
// nothing written beside or joined to a fingerprint, however the page reads
// it, can go unread.
func withoutFingerprints(v string) string {
	rest := gateAlnum.ReplaceAllStringFunc(v, func(token string) string {
		if gateFingerprint.MatchString(token) && strings.ContainsAny(token, "abcdefABCDEF") {
			return ";"
		}
		return token
	})
	// "sha256" names the fingerprint's kind, and an "@" may make an address
	// of what stands before it.
	read := gateSHA256Name.ReplaceAllString(foldText(foldText(rest)), "")
	if gateAnyDigit.MatchString(read) || strings.Contains(read, "@") {
		return v
	}
	return rest
}

// gateSecretsFor is gateSecrets; forRef leaves out what a checkout order
// number legitimately repeats (evidencebook#1123): the payment references
// themselves, and the merchant email's order id and tracking number wherever
// the deal's texts repeat them (its subject, its body). Every other value the
// texts hold, a phone or a code in the email's body included, still counts,
// so what is left is what a payment reference must never equal or contain.
func gateSecretsFor(events []sealedEvent, forRef bool) (secrets, words, placeWords []string) {
	var places, ids, texts, names []string
	// Each merchant email's own texts, with the order id and tracking number
	// it repeats (read only when forRef).
	type emailSource struct{ texts, orderIDs []string }
	var emails []*emailSource
	shown := wrappedShownAmounts(events)
	// A payment reference that repeats the shop's article number is judged as
	// any other, so forRef knows none.
	var known shopNumbers
	if !forRef {
		known = knownShopNumbers(events)
	}
	whoValues := func(w *dealWho) {
		if w != nil {
			ids = append(ids, w.Name, w.Domain, w.Phone, w.Email, w.Payee, w.RelayAddress, w.ProfileID)
		}
	}
	termValues := func(t *dealTerms) {
		if t != nil {
			places = append(places, t.Place)
			texts = append(texts, t.Item)
			for name, v := range t.Conditions {
				if !ordinaryTerm(name, v) && !known.term(t.Item, name, v) {
					texts = append(texts, withoutFingerprints(v))
				}
			}
		}
	}
	for _, se := range events {
		e := se.Event
		if e.Open != nil {
			whoValues(&e.Open.Who)
			termValues(&e.Open.Terms)
			termValues(&e.Open.Intent.Asked)
			texts = append(texts, e.Open.Intent.Verbatim, e.Open.Intent.DelegatedSaid)
			for _, c := range e.Open.Claims {
				texts = append(texts, c.Text)
			}
		}
		if e.Intent != nil {
			termValues(&e.Intent.Asked)
			texts = append(texts, e.Intent.Verbatim, e.Intent.DelegatedSaid, e.Intent.Why)
			whoValues(e.Intent.Who)
		}
		if m := e.AgentMove; m != nil {
			whoValues(m.Who)
			texts = append(texts, m.Where, m.Detail, m.Item)
			if m.Move == moveRecommended { // a couldnt reason is a closed token, sealed in the clear
				texts = append(texts, m.Reason)
			}
			for _, o := range m.Options {
				whoValues(o.Who)
				texts = append(texts, o.Item)
			}
		}
		if e.Message != nil {
			whoValues(e.Message.Who)
			texts = append(texts, e.Message.Text)
		}
		if e.Claim != nil {
			texts = append(texts, e.Claim.Text)
		}
		if e.Evidence != nil {
			whoValues(e.Evidence.Who)
			ids = append(ids, e.Evidence.SettlementAccounts...)
			// A shop's own answer to an order request repeats its order's
			// number, as a merchant's email does: for a payment reference
			// alone, that number is left out of that step's text.
			var order *emailSource
			if w := e.Evidence.Wrapped; forRef && w != nil && slices.Contains(shopOrderTypes, w.Type) {
				order = &emailSource{texts: []string{e.Evidence.About}, orderIDs: wooOrderIDs(e.Evidence)}
				emails = append(emails, order)
			} else if forRef && w != nil && w.Type == shopTypePage && strings.HasPrefix(e.Evidence.Detail, shopReadHow+shopFoundStatus+", ") {
				// So does the order's own page, which this tool does not read:
				// the numbers are those of the deal's order answers.
				order = &emailSource{texts: []string{e.Evidence.About}}
				for _, se := range events {
					if o := se.Event.Evidence; o != nil && o.Wrapped != nil {
						order.orderIDs = append(order.orderIDs, wooOrderIDs(o)...)
					}
				}
				emails = append(emails, order)
			} else {
				texts = append(texts, e.Evidence.About)
			}
			texts = append(texts, gateEvidenceDetail(e.Evidence))
			if m := e.Evidence.Email; m != nil {
				// The merchant's email: its order id, the addresses in its
				// headers, its subject, its text and its items.
				msg, _ := emailText(m.Raw)
				all, forwarded := emailShareTexts(m.Raw)
				src := &emailSource{texts: append(all, m.Parsed.Subject)}
				emails = append(emails, src)
				if forRef {
					// Left out of this email's text only: the numbers every part
					// names, never more for what the body alone says.
					src.orderIDs = append(numbersNamedOnlyBeyond(all), everyPartNumbers(m.Raw)...)
				} else {
					ids = append(ids, m.Parsed.OrderID, m.Parsed.Tracking)
					ids = append(ids, everyPartNumbers(m.Raw)...)
				}
				if msg != nil {
					for _, h := range []string{"From", "To", "Cc", "Reply-To", "Sender", "Subject", "Delivered-To", "Return-Path"} {
						if h == "Subject" {
							src.texts = append(src.texts, msg.Header.Get(h))
							continue
						}
						texts = append(texts, msg.Header.Get(h))
					}
					// The customer's own name is a needle on its own.
					names = append(names, customerNames(msg.Header, forwarded)...)
				}
				for _, it := range m.Parsed.Items {
					src.texts = append(src.texts, it.Text)
				}
			}
			if w := e.Evidence.Wrapped; w != nil {
				// A held object: its text and its carrier headers' values.
				if order != nil {
					order.texts = append(order.texts, wrappedTexts(w, shown)...)
				} else {
					texts = append(texts, wrappedTexts(w, shown, known.in(e.Evidence)...)...)
				}
				ids = append(ids, wrappedHeaderValues(w)...)
			}
		}
		if e.Change != nil {
			whoValues(e.Change.Who)
			termValues(e.Change.Terms)
		}
		if e.Snapshot != nil {
			whoValues(e.Snapshot.Who)
			termValues(e.Snapshot.Terms)
			texts = append(texts, e.Snapshot.Description)
		}
		if e.Approval != nil {
			texts = append(texts, e.Approval.Said)
		}
		if e.Act != nil {
			ids = append(ids, e.Act.Payee)
			if !forRef {
				ids = append(ids, e.Act.Reference)
			}
			texts = append(texts, e.Act.Description)
		}
		if e.Outcome != nil {
			termValues(e.Outcome.Delivered)
			texts = append(texts, e.Outcome.Note)
		}
		if e.Close != nil {
			termValues(e.Close.Delivered)
		}
		if d := e.Disclosure; d != nil {
			whoValues(d.Who)
			for _, f := range d.Fields {
				ids = append(ids, f.Value)
				texts = append(texts, f.Value)
				if f.Class == "home_address" || f.Class == "address" || f.Class == "pickup_location" {
					places = append(places, f.Value)
				}
			}
		}
	}
	var out []string
	added := map[string]bool{}
	add := func(v string) {
		if v = strings.TrimSpace(v); len(v) >= 4 && !added[v] {
			added[v] = true
			out = append(out, v)
		}
	}
	for _, v := range ids {
		add(foldText(v))
	}
	for _, v := range places {
		v = foldText(v)
		add(v)
		// Each name in a place (four letters or more, not a street word) is
		// a needle on its own, read as a whole word in field values only:
		// "Larkspur", "Springfield".
		for _, w := range gateWord.FindAllString(v, -1) {
			if !isDigits(w) && len(w) >= 4 && !gateStreetWords[strings.ToLower(w)] {
				placeWords = append(placeWords, w)
			}
		}
	}
	// Where the user sells only: a buyer's deal is gated as it always was.
	public := map[string]bool{}
	if dealRole(events) == dealRoleSeller {
		public = dealPublicAmounts(events)
	}
	// A year the deal's own record dates show is no secret where it stands
	// alone: a copy shows those dates, and every footer and sale names a year.
	years := map[string]bool{}
	for _, se := range events {
		dates := []string{se.Event.At}
		if o := se.Event.Open; o != nil {
			dates = append(dates, o.ExpectCloseBy)
		}
		if e := se.Event.Evidence; e != nil {
			if e.Email != nil {
				dates = append(dates, e.Email.Parsed.SentAt)
			}
			if o := e.Obligation; o != nil {
				dates = append(dates, o.CancelBy, o.DueBy)
			}
		}
		for _, d := range dates {
			if len(d) >= 4 {
				years[d[:4]] = true
			}
		}
	}
	// A merchant email's own text repeats its order id and tracking number, and
	// a shop's order answer its order's number;
	// for a payment reference only those needles are left out of that email's
	// text, so an independent value that happens to equal one is still found
	// in any other source, another email included.
	type textSource struct {
		list     []string
		orderIDs []string
	}
	sources := []textSource{{list: texts}}
	for _, e := range emails {
		sources = append(sources, textSource{e.texts, e.orderIDs})
	}
	for _, src := range sources {
		list := src.list
		addText := func(v string) {
			v = strings.TrimSpace(v)
			for _, id := range src.orderIDs {
				if id = strings.TrimSpace(foldText(id)); id != "" && (v == id || v == nonDigit.ReplaceAllString(id, "")) {
					return
				}
			}
			add(v)
		}
		for _, t := range list {
			t = gateWithoutTimestamps(foldText(t))
			// Every number of four digits or more, as written and digits only,
			// and every letter-and-digit run holding four digits.
			numbers := func(t string) {
				kept := gateKept.FindAllStringIndex(t, -1)
				whole := wholeIDSpans(t, src.orderIDs)
				for _, loc := range gateNumber.FindAllStringIndex(t, -1) {
					m, at := t[loc[0]:loc[1]], loc
					// A date, a time or a money amount is not a secret; a shared
					// copy shows them. Nor is a number that is an amount the deal
					// states in the clear ("ask 1900" for a 1900.00 offer).
					// A number run crosses spaces and lines, so a shown year
					// beside another number ("2026" then "12 High Street")
					// is left out and the rest read on its own.
					if f := strings.Fields(m); len(f) > 1 && (years[f[0]] || years[f[len(f)-1]]) {
						for len(f) > 0 && years[f[0]] {
							f = f[1:]
						}
						for len(f) > 0 && years[f[len(f)-1]] {
							f = f[:len(f)-1]
						}
						if m = strings.Join(f, " "); len(nonDigit.ReplaceAllString(m, "")) < 4 {
							continue
						}
						// Where what is left stands, without the years.
						first := loc[0] + strings.Index(t[loc[0]:loc[1]], f[0])
						end := loc[0] + strings.LastIndex(t[loc[0]:loc[1]], f[len(f)-1]) + len(f[len(f)-1])
						at = []int{first, end}
					}
					if !years[m] && !withinAny(at, whole) && !withinAny(loc, kept) && !gateDate.MatchString(m) && !gateAmount.MatchString(m) && !public[m] {
						addText(m)
						addText(nonDigit.ReplaceAllString(m, ""))
					}
				}
			}
			numbers(t)
			// Once more without the dates, times and amounts: "481516
			// 2026-12-23" reads as one number, and the code beside the date
			// is a secret of its own. A timestamp goes here
			// also when it is joined to something: this reading only adds. Two
			// amounts side by side share the space between them, so they go
			// in turn.
			without := gateKept.ReplaceAllString(gateTimestamp.ReplaceAllString(t, " ; "), " ; ")
			for range 2 {
				without = gateBareAmount.ReplaceAllString(without, " ; ")
			}
			without = gateMonthDate.ReplaceAllString(without, " ; ")
			if without != t {
				numbers(without)
			}
			whole := wholeIDSpans(t, src.orderIDs)
			for _, loc := range gateRun.FindAllStringIndex(t, -1) {
				m := t[loc[0]:loc[1]]
				if withinAny(loc, whole) {
					continue
				}
				if len(nonDigit.ReplaceAllString(m, "")) >= 4 && !isDigits(m) {
					addText(m)
				}
			}
			for _, m := range gateEmail.FindAllString(t, -1) {
				addText(m)
			}
		}
	}
	// The customer's display names: a role ("Customer", "Sales Team") is not
	// a name; a name of several words is a needle like any other; a one-word
	// name of three letters or more is read only as a whole word, and a
	// shorter one never.
	for _, name := range names {
		name = strings.TrimSpace(foldText(name))
		parts := nameWord.FindAllString(strings.ToLower(name), -1)
		switch {
		case len(parts) == 0 || roleName(parts):
		case len(parts) > 1:
			add(name)
		case utf8.RuneCountInString(parts[0]) >= 3:
			// A one-word name of three letters or more; a shorter one ("Al")
			// is never a needle.
			words = append(words, name)
		}
	}
	return out, words, placeWords
}

func wholeIDSpans(t string, ids []string) (out [][]int) {
	for _, id := range ids {
		if id = strings.TrimSpace(foldText(id)); id == "" {
			continue
		}
		re := regexp.MustCompile(`(?i)(?:^|[^\pL\pN_-])(` + regexp.QuoteMeta(id) + `)(?:$|[^\pL\pN_-])`)
		for at := 0; at < len(t); {
			m := re.FindStringSubmatchIndex(t[at:])
			if m == nil {
				break
			}
			out = append(out, []int{at + m[2], at + m[3]})
			at += m[3]
		}
	}
	return out
}

// gateWordDigits are the number words the gate reads as digits.
var gateWordDigits = regexp.MustCompile(`\b(?:zero|oh|one|two|three|four|five|six|seven|eight|nine)\b`)

var gateDigitOf = map[string]string{"zero": "0", "oh": "0", "one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9"}

// gateLetters is the lower-cased page as letters and digits alone, number
// words read as digits, and digests and signatures cut out as a break.
func gateLetters(text []byte, skeleton bool) string {
	s := gateWordDigits.ReplaceAllStringFunc(string(text), func(w string) string { return gateDigitOf[w] })
	var b strings.Builder
	for _, run := range gateTokens.FindAllStringIndex(s, -1) {
		if gateDigest.MatchString(s[run[0]:run[1]]) {
			s = s[:run[0]] + strings.Repeat("\x00", run[1]-run[0]) + s[run[1]:]
		}
	}
	for _, r := range s {
		switch {
		case r == 0:
			b.WriteByte(0) // a digest or signature: a break
		case unicode.IsLetter(r) || unicode.IsDigit(r) || skeleton:
			// In the skeleton every character counts: a symbol drawn like
			// a letter (| for l, ⋃ for U) spells that letter.
			gateWriteLetter(&b, r, skeleton)
		}
	}
	return b.String()
}

// gateUnits splits a page into the texts read on their own: every key and
// every string or number in the embedded bundle (window.__BUNDLE__, parsed as
// JSON), and the page around it. A page whose bundle does not parse is one
// text, read whole.
//
// value marks a field value. Keys and the page around the bundle (its fixed
// labels) are not values; a page or a decoded text with no bundle in it is
// one text, read whole as a value.
type gateUnit struct {
	text  string
	value bool
}

func gateUnits(data []byte) []gateUnit {
	const start = "window.__BUNDLE__ = "
	whole := []gateUnit{{string(data), true}}
	i := bytes.Index(data, []byte(start))
	if i < 0 {
		return whole
	}
	j := bytes.Index(data[i:], []byte(";</script>"))
	if j < 0 {
		return whole
	}
	decoder := json.NewDecoder(bytes.NewReader(data[i+len(start) : i+j]))
	decoder.UseNumber()
	var value interface{}
	if decoder.Decode(&value) != nil {
		return whole
	}
	units := []gateUnit{{string(data[:i]) + " " + string(data[i+j:]), false}}
	var walk func(interface{})
	walk = func(v interface{}) {
		switch x := v.(type) {
		case map[string]interface{}:
			for k, child := range x {
				units = append(units, gateUnit{k, false})
				walk(child)
			}
		case []interface{}:
			for _, child := range x {
				walk(child)
			}
		case string:
			units = append(units, gateUnit{x, true})
		case json.Number:
			units = append(units, gateUnit{x.String(), true})
		}
	}
	walk(value)
	return units
}

// gateChar is one character of the page as the gate reads it: each of its
// readings, "" when it spells nothing, and none at all for a break (a
// digest or a signature) that no spelling runs across.
type gateChar []string

func gateChars(s string) ([]gateChar, []bool) {
	for _, run := range gateTokens.FindAllStringIndex(s, -1) {
		if gateDigest.MatchString(s[run[0]:run[1]]) {
			s = s[:run[0]] + strings.Repeat("\x00", run[1]-run[0]) + s[run[1]:]
		}
	}
	var out []gateChar
	var isWord []bool // the character is a letter or a digit, as written
	for _, r := range s {
		isWord = append(isWord, unicode.IsLetter(r) || unicode.IsDigit(r))
		if r == 0 {
			out = append(out, nil) // a digest or signature: a break
			continue
		}
		var c gateChar
		for _, v := range []rune{r, unicode.ToLower(r), unicode.ToUpper(r)} {
			var b strings.Builder
			gateWriteLetter(&b, v, true)
			if a := b.String(); !slices.Contains(c, a) {
				c = append(c, a)
			}
		}
		out = append(out, c)
	}
	return out, isWord
}

// gateSpellsFrom returns the index just past a spelling of form that starts
// at chars[j], taking any reading of each character, or -1; a character
// that spells nothing may stand inside the spelling, not at its start.
func gateSpellsFrom(chars []gateChar, j int, form string, backwards bool) int {
	seen := map[[2]int]bool{}
	var walk func(j, k int) int
	walk = func(j, k int) int {
		if k == len(form) {
			return j
		}
		if j == len(chars) || seen[[2]int{j, k}] {
			return -1
		}
		seen[[2]int{j, k}] = true
		for _, a := range chars[j] {
			if backwards {
				a = reverseString(a)
			}
			if a == "" && k > 0 {
				if end := walk(j+1, k); end >= 0 {
					return end
				}
			} else if a != "" && strings.HasPrefix(form[k:], a) {
				if end := walk(j+1, k+len(a)); end >= 0 {
					return end
				}
			}
		}
		return -1
	}
	return walk(j, 0)
}

// gateWriteLetter writes r, or its confusable skeleton's letters and digits.
func gateWriteLetter(b *strings.Builder, r rune, skeleton bool) {
	if !skeleton {
		b.WriteRune(r)
		return
	}
	for _, c := range confusableSkeleton(r) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
}

// gateTokens are the whole runs long enough to be one of gateDigest's (a log
// id is 37 characters); gateDigest reads each run whole, as gateInDigest
// does, so the front of a longer run is never taken for a log id.
var gateTokens = regexp.MustCompile(`[0-9A-Za-z+/=_-]{37,}`)

// gateLettersOf is a value as its lower-cased letters and digits alone, or
// as their confusable skeleton.
func gateLettersOf(v string, skeleton bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(foldText(v)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || skeleton {
			gateWriteLetter(&b, r, skeleton)
		}
	}
	return b.String()
}

// gateSpells reports whether letters holds form; a number only where no
// digit adjoins it.
func gateSpells(letters, form string) bool {
	digit := func(i int) bool { return i >= 0 && i < len(letters) && letters[i] >= '0' && letters[i] <= '9' }
	for from := 0; ; {
		i := strings.Index(letters[from:], form)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(form)
		// A short number (under six digits) counts only where no digit
		// adjoins it (1200 is not read in the amount 120000); a longer one,
		// a code or a card number, counts anywhere.
		if !isDigits(form) || len(form) >= 6 || !digit(start-1) && !digit(end) {
			return true
		}
		from = start + 1
	}
}

// gateForms is a value in every form a page could carry it.
func gateForms(v string) []string {
	b := []byte(v)
	out := []string{v, url.QueryEscape(v), url.PathEscape(v), hex.EncodeToString(b),
		base64.StdEncoding.EncodeToString(b), base64.RawStdEncoding.EncodeToString(b),
		base64.URLEncoding.EncodeToString(b), base64.RawURLEncoding.EncodeToString(b)}
	if quoted, err := json.Marshal(v); err == nil { // escapes <, > and & as the emitter does
		out = append(out, string(quoted[1:len(quoted)-1]))
	}
	var plain bytes.Buffer
	enc := json.NewEncoder(&plain)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) == nil {
		out = append(out, strings.TrimSuffix(strings.TrimSpace(plain.String()), `"`)[1:])
	}
	if digits := nonDigit.ReplaceAllString(v, ""); len(digits) >= 4 && digits != v {
		out = append(out, digits)
	}
	return out
}

// gateContains finds needle in page. A needle shorter than eight characters
// is not counted inside a digest or signature (gateInDigest), and a number
// under six digits is not counted where a digit adjoins it (739142 is found
// in G739142 and in 7391420, but 1200 is not found in the amount 120000).
func gateContains(page, needle []byte) bool {
	return gateIndex(page, needle) >= 0
}

// gateIndex is where gateContains finds needle in page, else -1.
func gateIndex(page, needle []byte) int {
	if len(needle) == 0 {
		return -1
	}
	number := isDigits(string(needle))
	digitAt := func(i int) bool { return i >= 0 && i < len(page) && page[i] >= '0' && page[i] <= '9' }
	for from := 0; ; {
		i := bytes.Index(page[from:], needle)
		if i < 0 {
			return -1
		}
		start := from + i
		end := start + len(needle)
		if (len(needle) >= 8 || !gateInDigest(page, start, end)) && !(number && len(needle) < 6 && (digitAt(start-1) || digitAt(end))) {
			return start
		}
		from = start + 1
	}
}

// gateWithoutEncodedFields is data with two fields of an evidence bundle emptied, each only when it is what
// the field says: checkpoint.cose, a COSE_Sign1 signature, and extensions["evidencebook/payloads"], the encodings
// of the payloads (their decoded text is read on its own). Both are random-looking base64, where "+", "/", "-"
// and "_" bound a short word often enough to refuse an honest copy (actionstate#2856, #2958). The fields are
// chosen by name, never by how a value looks: every other field is read whole. data is a bundle, or a page's
// text that holds one (dealGateText).
func gateWithoutEncodedFields(data []byte) []byte {
	at, raw := 0, data
	const start = "window.__BUNDLE__ = "
	if i := bytes.Index(data, []byte(start)); i >= 0 {
		if j := bytes.Index(data[i:], []byte(";</script>")); j >= 0 {
			at, raw = i+len(start), data[i+len(start):i+j]
		}
	}
	if !json.Valid(raw) {
		return data
	}
	// Each field is emptied where it stands, and nowhere else: the same string under another name is read.
	var spans [][2]int
	dec := json.NewDecoder(bytes.NewReader(raw))
	var walk func(path []string)
	walk = func(path []string) {
		t, err := dec.Token()
		if err != nil {
			return
		}
		switch t {
		case json.Delim('{'):
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return
				}
				key, _ := k.(string)
				walk(append(slices.Clip(path), key))
			}
			_, _ = dec.Token()
		case json.Delim('['):
			for dec.More() {
				walk(append(slices.Clip(path), "[]"))
			}
			_, _ = dec.Token()
		default:
			v, ok := t.(string)
			if !ok || !gateEncodedField(path, v) {
				return
			}
			// A base64 value holds nothing JSON escapes, so it stands in the text as it reads.
			end := at + int(dec.InputOffset()) - 1
			if begin := end - len(v); begin >= 0 && string(data[begin:end]) == v {
				spans = append(spans, [2]int{begin, end})
			}
		}
	}
	walk(nil)
	var out []byte
	last := 0
	for _, s := range spans {
		out = append(out, data[last:s[0]]...)
		last = s[1]
	}
	return append(out, data[last:]...)
}

// gateEncodedField reports whether v, at path in a bundle, is one of the two encoded fields and is what it says.
func gateEncodedField(path []string, v string) bool {
	cose := slices.Equal(path, []string{"checkpoint", "cose"})
	payload := len(path) == 3 && path[0] == "extensions" && path[1] == "evidencebook/payloads"
	if !cose && !payload {
		return false
	}
	b, err := gateBase64(v)
	if err != nil {
		return false
	}
	if cose {
		return len(b) > 2 && b[0] == 0xd2 && b[1] == 0x84
	}
	return json.Valid(b)
}

// gateBase64 reads v as base64 of either alphabet, padded or not.
func gateBase64(v string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.NewReplacer("+", "-", "/", "_", "=", "").Replace(v))
}

// gateInDigest reports whether page[start:end] lies inside a digest or a
// signature: a run of 64 or more characters, all hex or all base64, or a deal
// book's log id (deal/ and 32 hex characters), which is random too: a short
// private number turned up inside one by chance and refused an honest copy
// (evidencebook#1342). Any other shorter run (an order reference, a URL path)
// is text, and a needle in it counts.
func gateInDigest(page []byte, start, end int) bool {
	token := func(c byte) bool {
		return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '+' || c == '/' || c == '_' || c == '-' || c == '='
	}
	for i := start; i < end; i++ {
		if !token(page[i]) {
			return false
		}
	}
	s, e := start, end
	for s > 0 && token(page[s-1]) {
		s--
	}
	for e < len(page) && token(page[e]) {
		e++
	}
	return gateDigest.Match(page[s:e])
}

// gateCardNumber is whether text, lowercased and folded, holds what reads as a
// card number.
func gateCardNumber(text []byte) bool {
	for done, locs := 0, gatePAN.FindAllIndex(text, -1); len(locs) > 0; locs = locs[1:] {
		loc := locs[0]
		if loc[0] < done || gateInDigest(text, loc[0], loc[1]) {
			continue
		}
		start, end, alone := gateCardRun(text, loc[0], loc[1])
		done = end
		if alone && gateCardWindows(nonDigit.ReplaceAllString(string(text[start:end]), "")) {
			return true
		}
	}
	return false
}

// gateCardRun widens the digit match at page[start:end] (lowercased, folded
// text) to its whole run, digits each after at most one space or dash, and
// reports whether that run stands alone the way a written card number does.
// Random identifiers hold a Luhn-valid run one time in ten, so a run inside
// one is not a card number:
//   - inside one [0-9a-z+/] span with letters on BOTH sides of it (a hex or
//     base64 value: "c0f8…1766058009643e074");
//   - inside a hex id of 32 or more characters, alone or as the last
//     segment of a path-like id ("deal/<32 hex>", "case/<32 hex>");
//   - inside a UUID (8-4-4-4-12 hex).
//
// '=', '_', ':' and a '-' after a word end a span, so a card number joined
// to a label ("pan=…", "card_number=…", "visa-4111-…", "ref-…") or glued to a
// word on one side ("pan4111…", "4111…x") is still a card number. The deal's
// own card number is found anywhere, by the spelled-secret check.
func gateCardRun(page []byte, start, end int) (int, int, bool) {
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	letter := func(c byte) bool { return c >= 'a' && c <= 'z' }
	span := func(c byte) bool { return digit(c) || letter(c) || c == '+' || c == '/' }
	hex := func(c byte) bool { return digit(c) || c >= 'a' && c <= 'f' }
	for e := end; ; {
		if e < len(page) && digit(page[e]) {
			e++
		} else if e+1 < len(page) && (page[e] == ' ' || page[e] == '-') && digit(page[e+1]) {
			e += 2
		} else {
			end = e
			break
		}
	}
	for s := start; ; {
		if s > 0 && digit(page[s-1]) {
			s--
		} else if s > 1 && (page[s-1] == ' ' || page[s-1] == '-') && digit(page[s-2]) {
			s -= 2
		} else {
			start = s
			break
		}
	}
	// A run with a separator in it is written out, not part of one span.
	if !bytes.ContainsAny(page[start:end], " -") {
		s, e := start, end
		for s > 0 && span(page[s-1]) {
			s--
		}
		for e < len(page) && span(page[e]) {
			e++
		}
		before, after := false, false
		for i := s; i < start; i++ {
			before = before || letter(page[i])
		}
		for i := end; i < e; i++ {
			after = after || letter(page[i])
		}
		if before && after {
			return start, end, false
		}
		// A hex id of 32 or more characters, on its own or as the last
		// segment of a path-like id ("deal/3aab…0918", "case/…").
		hs := s
		for i := s; i < start; i++ {
			if page[i] == '/' {
				hs = i + 1
			}
		}
		allHex := e-hs >= 32
		for i := hs; i < e && allHex; i++ {
			allHex = hex(page[i])
		}
		if allHex {
			return start, end, false
		}
	}
	// A UUID: the 36 bytes around the run, in the 8-4-4-4-12 shape.
	for s := max(start-35, 0); s <= start && s+36 <= len(page); s++ {
		if s+36 >= end && gateUUID.Match(page[s:s+36]) &&
			(s == 0 || !hex(page[s-1]) && page[s-1] != '-') && (s+36 == len(page) || !hex(page[s+36]) && page[s+36] != '-') {
			return start, end, false
		}
	}
	return start, end, true
}

// gateCardWindows reports whether the digits of a run hold a card number: the
// whole run, or a 13-19 digit window anchored at its start or its end (a card
// number followed or preceded by a code or a date). Only the two ends are
// tried, not every window, so a long run is not read as a card number by
// chance from its middle. A window is a card number when it starts with a
// card network's prefix and passes the checksum, as cardLike reads a payment
// reference: the checksum alone passes one digit string in ten, so an honest
// long order number would too often be refused (evidencebook#787, #772).
// A card with digits glued to both of its ends in one run ("12 4111-1111-
// 1111-1111 34") has no anchored window that is the card alone, so it is
// caught only when an end window happens to read as one: reading the middle
// windows too would bring back the false positives on long numbers.
func gateCardWindows(digits string) bool {
	card := func(w string) bool { return xdealv1.CardPrefix(w) && luhn(w) }
	for n := 13; n <= 19 && n <= len(digits); n++ {
		if card(digits[:n]) || card(digits[len(digits)-n:]) {
			return true
		}
	}
	return false
}

var gateUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// luhn reports a Luhn-valid number, the checksum every card number carries.
func luhn(digits string) bool {
	sum := 0
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if (len(digits)-1-i)%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return len(digits) >= 13 && sum%10 == 0
}
