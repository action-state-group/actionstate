package emitter

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// reportViewKeysJSON is the calendar.* keys the report views read, generated
// from the viewer's source by ts/test/report-view-keys.test.ts (UPDATE=1),
// which fails when it disagrees with the views.
//
//go:embed testdata/report-view-keys.json
var reportViewKeysJSON []byte

// reportViewKeys is the file's keys, read once.
var reportViewKeys = func() map[string]bool {
	var file struct {
		Keys []string `json:"keys"`
	}
	if err := json.Unmarshal(reportViewKeysJSON, &file); err != nil || len(file.Keys) == 0 {
		panic("emitter: report-view-keys.json is not a key list")
	}
	keys := make(map[string]bool, len(file.Keys))
	for _, key := range file.Keys {
		keys[key] = true
	}
	return keys
}()

// laneTitleKey is the form of a lane's row label, lane.<id>.title, where the
// id is a chart view's id (go/chartspec viewID). Which ids a page has is the
// chart views' to say, so only the form is checked.
var laneTitleKey = regexp.MustCompile(`\Alane\.` + viewIDForm + `\.title\z`)

// viewIDForm is chartspec's viewID without its anchors.
const viewIDForm = `[a-z][a-z0-9_]{0,31}`

// UnreadReportViewKeys returns, sorted, each key of a wording pack's entries
// in the calendar.* or lane.* namespace that the report views do not read: a
// misspelling such as calendar.activty.other, which the page would answer
// with its default word. A producer that builds report pages calls it after
// CheckWordingPack, which leaves such keys alone; keys in other namespaces
// are not judged. The viewer's source is tied to the list by a test that
// treats a calendar.* literal still in a view file as read, so a key left in
// dead code stays accepted.
func UnreadReportViewKeys(entries map[string]string) []string {
	var unread []string
	for key := range entries {
		switch {
		case strings.HasPrefix(key, "calendar."):
			if !reportViewKeys[key] {
				unread = append(unread, key)
			}
		case strings.HasPrefix(key, "lane."):
			if !laneTitleKey.MatchString(key) {
				unread = append(unread, key)
			}
		}
	}
	sort.Strings(unread)
	return unread
}
