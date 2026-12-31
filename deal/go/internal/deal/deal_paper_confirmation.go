package deal

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"golang.org/x/net/publicsuffix"
)

// A noted confirmation that passes without a question (actionstate#4515): the
// program finds the sender check passed for the seller's own domain, the agreed
// total in the agreed currency, no account and no address to pay to, no link
// off the seller's domain and no part unread. Whether the text speaks of a
// change to the terms is the assistant's reading: the program shows it the
// text, and the record says the program did not check that.
const (
	paperConfirmed    = "passed_program_checks"
	paperByAssistant  = "read by the assistant, not checked by the program"
	maxConfirmedShown = 16 << 10
	// A mail with pictures and fewer words than this beside them is mostly
	// picture: the message may be in it.
	minWordsBesidePictures = 20
	maxPictureText         = 200
	paperPicturesUnread    = "pictures_not_described"
)

var confirmedNext = []string{
	"read this text: if it changes any term of the order (what is sent, when, the price, returns, how to pay), ask the person before you pay or send",
	"otherwise run the check before the step, as always",
}

var (
	// payWords ask for money to be sent somewhere.
	payWords = regexp.MustCompile(`(?i)\b(?:pay\s+to|send\s+(?:the\s+)?(?:payment|money|funds)|remit|wire|transfer|iban|account\s+(?:number|no\b)|bank|routing|sort[\s-]*code|wallet|bitcoin|paypal|venmo|zelle)\b`)
	// longToken is a run as a wallet address or a payment request is written.
	longToken = regexp.MustCompile(`[0-9A-Za-z]{25,}`)
	// written is every address a mail program would link: a scheme, or a name
	// with a domain ending, with what follows it.
	written = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|mailto:|www\.)[^\s"'<>]+|[\p{L}\p{N}._+-]*@?(?:[\p{L}\p{N}-]+\.)+\p{L}{2,}(?:[/?#][^\s"'<>]*)?`)
)

func picturesNext(n int) []string {
	return []string{
		fmt.Sprintf("this mail has %d picture(s): look at each, then note the same mail again with one --picture \"what it shows, every word and number in it\" per picture", n),
		"if you cannot see a picture, do not describe it: the next payment asks the person",
	}
}

// pictureWords are a number, a sum or a word about money or accounts.
var pictureWords = regexp.MustCompile(`(?i)\p{N}|\p{Sc}|%|\b(?:one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety|hundred|thousand|percent|price[sd]?|total|cost|fees?|charges?d?|pay|pays|paid|payable|payments?|money|cash|refunds?|deposit|balance|due|owed?|amount|accounts?|invoice|bank|cards?|credit|debit|discount|dollars?|euros?|pounds?|usd|eur|gbp|crypto|qr|code|scan)\b`)

// quietPicture is the quiet rule over what the assistant says a picture shows.
func quietPicture(said, domain string) bool {
	if said = plainForm(strings.TrimSpace(said)); said == "" || len(said) > maxPictureText ||
		pictureWords.MatchString(said) || payWords.MatchString(said) || longToken.MatchString(said) {
		return false
	}
	accounts, others := paperAccounts(said)
	return len(accounts) == 0 && !others && !slices.ContainsFunc(slices.DeleteFunc(written.FindAllString(said, -1), namesNoHost),
		func(link string) bool { return !onDomain(link, domain) })
}

// namesNoHost reports a bare word such as invoice.pdf: no scheme, path or
// name before an at, and an ending no domain has.
func namesNoHost(word string) bool {
	word = strings.ToLower(strings.TrimRight(word, ".,;:!?)]"))
	if strings.ContainsAny(word, "/?#@:") || strings.HasPrefix(word, "www.") {
		return false
	}
	_, real := publicsuffix.PublicSuffix("a." + word[strings.LastIndex(word, ".")+1:])
	return !real
}

// onDomain reports that link leads to domain or a name under it. A link that
// cannot be read leads elsewhere.
func onDomain(link, domain string) bool {
	link = strings.TrimRight(strings.TrimSpace(link), ".,;:!?)]")
	if strings.HasPrefix(link, "#") {
		return true
	}
	if strings.ContainsAny(link, "\\ \t\r\n") {
		return false
	}
	switch lower := strings.ToLower(link); {
	case strings.HasPrefix(lower, "mailto:"):
		link = link[len("mailto:"):]
		fallthrough
	case !strings.Contains(link, "://"):
		if at := strings.LastIndex(link, "@"); at >= 0 && !strings.ContainsAny(link[:at], "/?#") {
			link = link[at+1:]
		}
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return false
	}
	host, err := dealprofile.Normalize("domain", u.Hostname())
	return err == nil && orgDomain(host) == orgDomain(domain)
}

// confirmationPasses reports that a noted mail meets every condition the
// program can check. unseen is the number of its pictures, when only their
// description is missing.
func confirmationPasses(events []sealedEvent, e dealEvidence, text paperText, a paperAnswer, pictures []string) (passes bool, unseen int) {
	if !confirmationHolds(events, e, text, a) {
		return false, 0
	}
	if len(pictures) != text.pictures {
		return false, text.pictures
	}
	domain := shopNamedDomain(dealShop(events))
	return !slices.ContainsFunc(pictures, func(said string) bool { return !quietPicture(said, domain) }), 0
}

// confirmationHolds reports the conditions on the mail itself.
func confirmationHolds(events []sealedEvent, e dealEvidence, text paperText, a paperAnswer) bool {
	m := e.Email
	if m == nil || m.KeySource != "dns" || a.Answer == paperDiffers || a.FollowsDiffers {
		return false
	}
	state, err := foldDeal(events)
	if err != nil {
		return false
	}
	shop := dealShop(events)
	domain := shopNamedDomain(shop)
	if !signedByShop(m.DKIM, shop) || !text.readable || text.layer || text.attached > text.pictures || text.shownMore || text.files > 0 ||
		text.pictures > 0 && text.words < minWordsBesidePictures ||
		text.senderUnread || len(text.text) > maxConfirmedShown {
		return false
	}
	// The agreed total in the agreed currency, and nothing in the mail's own
	// comparisons differing.
	compared := confirmationCompared(events, e)
	total, currency := m.total(state.terms.Currency)
	if total == nil || !strings.EqualFold(currency, state.terms.Currency) ||
		!slices.ContainsFunc(compared, func(v comparedValue) bool {
			return (v.What == "total" || v.What == comparedCheckedTotal) && v.Result == "match"
		}) || slices.ContainsFunc(compared, func(v comparedValue) bool { return v.Result == "differs" }) {
		return false
	}
	// No account and no address to pay to. The order's own numbers are not one.
	plain := text.text
	for _, known := range []string{m.Parsed.OrderID, m.Parsed.Tracking, state.agreed.Conditions["order_number"]} {
		if known != "" {
			plain = strings.ReplaceAll(plain, known, " ")
		}
	}
	links := append(slices.DeleteFunc(written.FindAllString(plain, -1), namesNoHost), text.links...)
	for _, link := range links {
		if !onDomain(link, domain) {
			return false
		}
	}
	rest := written.ReplaceAllString(plain, " ")
	accounts, others := paperAccounts(rest)
	return len(accounts) == 0 && !others && !payWords.MatchString(rest) && !longToken.MatchString(rest)
}
