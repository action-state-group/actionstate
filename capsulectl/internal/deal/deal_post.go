package deal

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// An x-deal-v0 sale's listing posts (capsule-engine#187, #190), as a sale's
// log holds them. Posting and taking down a listing were retired with
// `deal sale` (evidencebook#1279); what stays reads the posts already sealed:
// each offer and commit check on a sale's thread seals the rule input
// listing_classes, the classes every listing recorded live states, the
// intersection over the latest post act per platform, and the profile
// checker holds a sale's log and its posts to their rules.

// postAction is a sale's listing post: an act sealed on a sale's own log,
// never in intent.allowed.
const postAction = "post"

// rulesNotApplicable is the rules status of a check no rules checker runs
// on (a sale's post), pinned or not: unlike not_configured, which says none
// is pinned.
const rulesNotApplicable = "not_applicable"

// dealPosting is what a post check is about: the listing's exact text, the
// representation classes it states (the agent's label, shown on the card),
// and the platform it goes on, by the site's domain. A later post on the same
// platform replaces the earlier one there.
type dealPosting struct {
	Text     string   `json:"text"`
	Classes  []string `json:"classes"`
	Platform string   `json:"platform"`
}

// pipeLike are the vertical strokes a word could be split or spelled with:
// "|" and every character outside ASCII whose TR39 prototype is l (｜, ǀ, ∣,
// │, ￨, ׀, ١, ו, ⵏ, ꓲ, the danda …). Each reads as the stroke "|", which the
// patterns take as the letter i and as a gap at once (authenticityWords).
// ASCII l, I and 1, and the styled forms that fold to them (fullwidth ｌ,
// math-alphanumeric 𝐥, ℓ, Roman ⅼ, １ …), stay letters only: as gaps they
// would split ordinary words ("il|legitimate", "origina||y").
func pipeLike(r rune) bool {
	if r == '|' {
		return true
	}
	if r <= 0x7f {
		return false
	}
	if f := norm.NFKD.String(string(r)); f == "l" || f == "I" || f == "1" {
		return false
	}
	confusablesOnce.Do(loadConfusables)
	return confusablePrototype[r] == "l"
}

func isASCIIAlnum(s string) bool {
	for _, r := range s {
		if r > 0x7f || !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

// listingClasses is the rule input listing_classes a check on a sale's
// thread seals: the classes every live listing of the sale states, the
// intersection over the latest post act per platform on the sale's log now.
// nil (absent) when the sale has no post act; [] when the listings state no
// class in common. It reads the sale's steps from this device's index while
// the session holds the existing store writer lock (openDealSession's flock), the one lock every post act
// is sealed under, so no post act is sealed between this read and the
// check's own seal.
func (s *dealSession) listingClasses(ctx context.Context, saleID string) (*[]string, error) {
	live, err := s.liveFromIndex(ctx, saleID)
	if err != nil {
		return nil, err
	}
	latest := map[string][]string{}
	for platform, l := range live {
		latest[platform] = l.Classes
	}
	if len(latest) == 0 {
		return nil, nil
	}
	var out []string
	first := true
	for _, classes := range latest {
		if first {
			out, first = slices.Clone(classes), false
			continue
		}
		out = slices.DeleteFunc(out, func(c string) bool { return !slices.Contains(classes, c) })
	}
	if out == nil {
		out = []string{}
	}
	sort.Strings(out)
	return &out, nil
}

// dealSaleUnpost is a listing taken down: the platform of an earlier post and
// that post act's record digest. It carries nothing else (the schema's
// body_sale_unpost), and needs no check or approval: it removes nothing the
// user agreed to say.
type dealSaleUnpost struct {
	Platform string `json:"platform"`
	Post     string `json:"post"`
}

// liveListing is a platform's live listing on a sale's log: the record digest
// of its latest post act and the classes it states.
type liveListing struct {
	Digest  string
	Classes []string
}

// liveStep is one step of a sale's log as the live-listing fold reads it.
type liveStep struct {
	Event  dealEvent
	Digest string
}

// foldLive is the one definition of a live listing: the latest checked post
// act of each platform, unless a takedown followed it. A later post on a
// taken-down platform makes it live again.
func foldLive(steps []liveStep) map[string]liveListing {
	live := map[string]liveListing{}
	for _, st := range steps {
		if a := st.Event.Act; a != nil && a.Action == postAction && !a.Unchecked && a.Posting != nil {
			live[a.Posting.Platform] = liveListing{Digest: st.Digest, Classes: a.Posting.Classes}
		}
		if u := st.Event.SaleUnpost; u != nil {
			delete(live, u.Platform)
		}
	}
	return live
}

// liveFromIndex is foldLive over this device's index of the sale's steps,
// without opening the sale.
func (s *dealSession) liveFromIndex(ctx context.Context, saleID string) (map[string]liveListing, error) {
	steps, err := s.index.steps(ctx, stepFilter{DealID: saleID, Kinds: []string{"act", "sale_unpost"}})
	if err != nil {
		return nil, err
	}
	read := make([]liveStep, len(steps))
	for i, st := range steps {
		if err := json.Unmarshal([]byte(st.Local), &read[i].Event); err != nil {
			return nil, cli.ErrConflict
		}
		read[i].Digest = st.Digest
	}
	return foldLive(read), nil
}
