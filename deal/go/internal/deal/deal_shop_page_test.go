// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pageRecordings are what two versions of Chrome sent for each case, one line
// an event, a whole list, or the id of a call of ours, in the order they came.
// Only the ids are shortened, and stack traces, schemas and descriptions left
// out.
var pageRecordings = map[string]string{
	"Chrome 155.0.8059.39": `
{"event":"WebMCP.toolsAdded","params":{"tools":[{"name":"complete_checkout","frameId":"id-1"},{"name":"get_checkout","frameId":"id-1"},{"name":"moves_on","frameId":"id-1"},{"name":"nothing","frameId":"id-1"},{"name":"text","frameId":"id-1"},{"name":"throws","frameId":"id-1"}]}}
{"row":"start"}
{"listed":[{"name":"complete_checkout","frameId":"id-1"},{"name":"get_checkout","frameId":"id-1"},{"name":"moves_on","frameId":"id-1"},{"name":"nothing","frameId":"id-1"},{"name":"text","frameId":"id-1"},{"name":"throws","frameId":"id-1"}],"frame":{"id":"id-1","url":"http://shop-a.localhost/checkout/k","securityOrigin":"http://shop-a.localhost"}}
{"row":"our call"}
{"called":"id-2","tool":"get_checkout"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"get_checkout","frameId":"id-1","invocationId":"id-2","input":"{}"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-2","status":"Completed","output":{"b":1,"a":"x","n":1.1}}}
{"row":"the page calls"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"get_checkout","frameId":"id-1","invocationId":"id-3","input":"{}"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-3","status":"Completed","output":{"b":1,"a":"x","n":1.1}}}
{"row":"another client calls"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"get_checkout","frameId":"id-1","invocationId":"id-4","input":"{}"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-4","status":"Completed","output":{"b":1,"a":"x","n":1.1}}}
{"row":"nothing"}
{"called":"id-5","tool":"nothing"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"nothing","frameId":"id-1","invocationId":"id-5","input":"{}"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-5","status":"Completed","output":"undefined"}}
{"row":"text"}
{"called":"id-6","tool":"text"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"text","frameId":"id-1","invocationId":"id-6","input":"{}"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-6","status":"Completed","output":{"a":1}}}
{"row":"throws"}
{"called":"id-7","tool":"throws"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"throws","frameId":"id-1","invocationId":"id-7","input":"{}"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-7","status":"Error","errorText":""}}
{"row":"replaced"}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"name":"swap","frameId":"id-1"}]}}
{"event":"WebMCP.toolsRemoved","params":{"tools":[{"name":"swap","frameId":"id-1"}]}}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"name":"swap","frameId":"id-1"}]}}
{"listed":[{"name":"complete_checkout","frameId":"id-1"},{"name":"get_checkout","frameId":"id-1"},{"name":"moves_on","frameId":"id-1"},{"name":"nothing","frameId":"id-1"},{"name":"swap","frameId":"id-1"},{"name":"text","frameId":"id-1"},{"name":"throws","frameId":"id-1"}],"frame":{"id":"id-1","url":"http://shop-a.localhost/checkout/k","securityOrigin":"http://shop-a.localhost"}}
{"row":"moves on"}
{"called":"id-8","tool":"moves_on"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"moves_on","frameId":"id-1","invocationId":"id-8","input":"{}"}}
{"event":"Page.frameNavigated","params":{"frame":{"id":"id-1","url":"http://shop-a.localhost/receipt/k","securityOrigin":"http://shop-a.localhost"}}}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"name":"get_checkout","frameId":"id-1"}]}}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"name":"complete_checkout","frameId":"id-1"}]}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-8","status":"Completed","output":[]}}
{"row":"listed again"}
{"listed":[{"name":"complete_checkout","frameId":"id-1"},{"name":"get_checkout","frameId":"id-1"}],"frame":{"id":"id-1","url":"http://shop-a.localhost/receipt/k","securityOrigin":"http://shop-a.localhost"}}
{"row":"another client submits"}
{"event":"WebMCP.toolInvoked","params":{"toolName":"complete_checkout","frameId":"id-1","invocationId":"id-9","input":"{}"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-9","status":"Completed","output":{"status":"completed"}}}
{"row":"end"}
`,
	"Chrome 161.0.8219.4": `
{"event":"WebMCP.toolsAdded","params":{"tools":[{"toolId":"id-1","name":"complete_checkout","frameId":"id-2"},{"toolId":"id-3","name":"get_checkout","frameId":"id-2"},{"toolId":"id-4","name":"moves_on","frameId":"id-2"},{"toolId":"id-5","name":"nothing","frameId":"id-2"},{"toolId":"id-6","name":"text","frameId":"id-2"},{"toolId":"id-7","name":"throws","frameId":"id-2"}]}}
{"row":"start"}
{"listed":[{"toolId":"id-1","name":"complete_checkout","frameId":"id-2"},{"toolId":"id-3","name":"get_checkout","frameId":"id-2"},{"toolId":"id-4","name":"moves_on","frameId":"id-2"},{"toolId":"id-5","name":"nothing","frameId":"id-2"},{"toolId":"id-6","name":"text","frameId":"id-2"},{"toolId":"id-7","name":"throws","frameId":"id-2"}],"frame":{"id":"id-2","url":"http://shop-a.localhost/checkout/k","securityOrigin":"http://shop-a.localhost"}}
{"row":"our call"}
{"called":"id-8","tool":"get_checkout"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-8","input":"{}","toolName":"get_checkout","toolId":"id-3"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-8","status":"Completed","output":{"b":1,"a":"x","n":1.1}}}
{"row":"the page calls"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-9","input":"{}","toolName":"get_checkout","toolId":"id-3"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-9","status":"Completed","output":{"b":1,"a":"x","n":1.1}}}
{"row":"another client calls"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-10","input":"{}","toolName":"get_checkout","toolId":"id-3"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-10","status":"Completed","output":{"b":1,"a":"x","n":1.1}}}
{"row":"nothing"}
{"called":"id-11","tool":"nothing"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-11","input":"{}","toolName":"nothing","toolId":"id-5"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-11","status":"Completed","output":"undefined"}}
{"row":"text"}
{"called":"id-12","tool":"text"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-12","input":"{}","toolName":"text","toolId":"id-6"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-12","status":"Completed","output":{"a":1}}}
{"row":"throws"}
{"called":"id-13","tool":"throws"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-13","input":"{}","toolName":"throws","toolId":"id-7"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-13","status":"Error","errorText":""}}
{"row":"replaced"}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"toolId":"id-14","name":"swap","frameId":"id-2"}]}}
{"event":"WebMCP.toolsRemoved","params":{"tools":[{"toolId":"id-14","name":"swap","frameId":"id-2"}]}}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"toolId":"id-15","name":"swap","frameId":"id-2"}]}}
{"listed":[{"toolId":"id-1","name":"complete_checkout","frameId":"id-2"},{"toolId":"id-3","name":"get_checkout","frameId":"id-2"},{"toolId":"id-4","name":"moves_on","frameId":"id-2"},{"toolId":"id-5","name":"nothing","frameId":"id-2"},{"toolId":"id-15","name":"swap","frameId":"id-2"},{"toolId":"id-6","name":"text","frameId":"id-2"},{"toolId":"id-7","name":"throws","frameId":"id-2"}],"frame":{"id":"id-2","url":"http://shop-a.localhost/checkout/k","securityOrigin":"http://shop-a.localhost"}}
{"row":"moves on"}
{"called":"id-16","tool":"moves_on"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-16","input":"{}","toolName":"moves_on","toolId":"id-4"}}
{"event":"Page.frameNavigated","params":{"frame":{"id":"id-2","url":"http://shop-a.localhost/receipt/k","securityOrigin":"http://shop-a.localhost"}}}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"toolId":"id-17","name":"get_checkout","frameId":"id-2"}]}}
{"event":"WebMCP.toolsAdded","params":{"tools":[{"toolId":"id-18","name":"complete_checkout","frameId":"id-2"}]}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-16","status":"Completed","output":[]}}
{"row":"listed again"}
{"listed":[{"toolId":"id-18","name":"complete_checkout","frameId":"id-2"},{"toolId":"id-17","name":"get_checkout","frameId":"id-2"}],"frame":{"id":"id-2","url":"http://shop-a.localhost/receipt/k","securityOrigin":"http://shop-a.localhost"}}
{"row":"another client submits"}
{"event":"WebMCP.toolInvoked","params":{"frameId":"id-2","invocationId":"id-19","input":"{}","toolName":"complete_checkout","toolId":"id-18"}}
{"event":"WebMCP.toolResponded","params":{"invocationId":"id-19","status":"Completed","output":{"status":"completed"}}}
{"row":"end"}
`,
}

// pageLine is one line of a recording.
type pageLine struct {
	Row    string          `json:"row"`
	Event  string          `json:"event"`
	Params json.RawMessage `json:"params"`
	Listed []pageTool      `json:"listed"`
	Frame  pageFrame       `json:"frame"`
	Called string          `json:"called"`
	Tool   string          `json:"tool"`
}

var pageReceived = time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)

func fed(t *testing.T, p *pageTab, method, params string) *pageAnswer {
	t.Helper()
	a, err := p.event(method, []byte(params), pageReceived)
	require.NoError(t, err)
	return a
}

// Every case measured, as both versions reported it. The origin is the one the
// browser gave for the test shop (test/webmcpshop).
func TestPageRecordings(t *testing.T) {
	for version, recording := range pageRecordings {
		t.Run(version, func(t *testing.T) {
			p, row := &pageTab{}, ""
			answers, ids := map[string][]*pageAnswer{}, map[string]string{}
			for text := range strings.Lines(strings.TrimSpace(recording)) {
				var line pageLine
				require.NoError(t, json.Unmarshal([]byte(text), &line), text)
				switch {
				case line.Row != "":
					switch line.Row { // the state the row before left
					case "start":
						_, err := p.match("get_checkout", storeA)
						assert.ErrorContains(t, err, "read the list again", "tools were reported, and no list was read")
					case "listed again":
						_, err := p.match("get_checkout", shopA)
						assert.ErrorContains(t, err, "read the list again", "the page moved on")
					case "another client submits":
						_, err := p.match(pageSubmitTool, shopA)
						assert.NoError(t, err, "reads by other programs do not stop a submit")
					case "end":
						_, err := p.match(pageSubmitTool, shopA)
						assert.ErrorContains(t, err, "another program called")
						_, err = p.match("get_checkout", shopA)
						assert.NoError(t, err, "a read is allowed")
					}
					row = line.Row
				case line.Event != "":
					if a := fed(t, p, line.Event, string(line.Params)); a != nil {
						answers[row] = append(answers[row], a)
					}
				case line.Called != "":
					tool, err := p.match(line.Tool, shopA)
					require.NoError(t, err, row)
					p.called(line.Called, tool)
				default:
					p.listed(line.Frame, line.Listed)
					for _, name := range []string{"get_checkout", pageSubmitTool} {
						tool, err := p.match(name, shopA)
						require.NoError(t, err)
						if tool.ID != "" && row == "listed again" {
							assert.NotContains(t, ids, name+tool.ID, "the new page's tool, not the old one's")
						}
						ids[name+tool.ID] = name
					}
					if row == "replaced" {
						added := regexp.MustCompile(`toolsAdded","params":\{"tools":\[\{(?:"toolId":"([^"]+)",)?"name":"swap"`).FindAllStringSubmatch(recording, -1)
						require.Len(t, added, 2)
						tool, err := p.match("swap", shopA)
						require.NoError(t, err)
						assert.Equal(t, added[1][1], tool.ID, "the second registration's; Chrome 155 names none")
						if tool.ID != "" {
							assert.NotEqual(t, added[0][1], tool.ID)
						}
					}
					if row == "listed again" {
						_, err := p.match("moves_on", shopA)
						assert.ErrorContains(t, err, "offers 0 tools", "a tool of the page before")
					}
				}
			}
			got := map[string]string{}
			for row, list := range answers {
				require.Len(t, list, 1, row)
				got[row] = string(list[0].Object)
				assert.Equal(t, "http://shop-a.localhost/checkout/k", list[0].URL, "the page the call was made on")
			}
			assert.Equal(t, map[string]string{"our call": `{"b":1,"a":"x","n":1.1}`, "nothing": "", "text": `{"a":1}`, "throws": "", "moves on": ""}, got,
				"an answer for each call of ours, and none for the page's or another client's")
			assert.Empty(t, p.calls)
		})
	}
}

// shopA is the test shop's origin as deal shop writes one.
const shopA = "http://shop-a.localhost"

func pageAt(tools ...pageTool) *pageTab {
	p := &pageTab{}
	p.listed(pageFrame{ID: "top", URL: shopA + "/checkout/k3y-0f-th1s-ch3ck0ut", Origin: shopA}, tools)
	return p
}

var (
	pageRead   = pageTool{ID: "1", Name: "get_checkout", Frame: "top"}
	pageSubmit = pageTool{ID: "2", Name: pageSubmitTool, Frame: "top"}
)

func TestPageMatch(t *testing.T) {
	inner := pageTool{ID: "3", Name: "get_checkout", Frame: "inner"}
	got, err := pageAt(pageSubmit, inner, pageRead).match("get_checkout", shopA)
	require.NoError(t, err)
	assert.Equal(t, pageRead, got, "the top frame's, not the inner frame's")

	twice := pageRead
	twice.ID = "4"
	for name, tc := range map[string]struct {
		p    *pageTab
		want string
	}{
		"only an inner frame's": {pageAt(inner), "offers 0 tools"},
		"two of one name":       {pageAt(pageRead, twice), "offers 2 tools"},
		"none":                  {pageAt(), "offers 0 tools"},
		"never listed":          {&pageTab{}, "read the list again"},
	} {
		_, err := tc.p.match("get_checkout", shopA)
		require.ErrorIs(t, err, errShop, name)
		assert.ErrorContains(t, err, tc.want, name)
	}
	for _, origin := range []string{"http://shop-b.localhost", "https://shop-a.localhost", "http://shop-a.localhost:8080", "://", "null", ""} {
		p := pageAt(pageRead)
		p.top.Origin = origin
		_, err := p.match("get_checkout", shopA)
		require.ErrorIs(t, err, errShop, origin)
		assert.ErrorContains(t, err, "does not show "+shopA)
	}
}

// Any change makes the list stale, also one of a tool that has nothing to do
// with the checkout.
func TestPageStaleList(t *testing.T) {
	for name, event := range map[string][2]string{
		"another tool removed":      {"WebMCP.toolsRemoved", `{"tools":[{"name":"get_help","frameId":"top"}]}`},
		"another tool added":        {"WebMCP.toolsAdded", `{"tools":[{"name":"get_help","frameId":"top"}]}`},
		"the page moves on":         {"Page.frameNavigated", `{"frame":{"id":"top","url":"` + shopA + `/receipt/k","securityOrigin":"` + shopA + `"}}`},
		"an inner frame moves on":   {"Page.frameNavigated", `{"frame":{"id":"inner","parentId":"top","url":"https://pay.example/","securityOrigin":"https://pay.example"}}`},
		"the address alone changes": {"Page.navigatedWithinDocument", `{"frameId":"top","url":"` + shopA + `/checkout/2"}`},
	} {
		t.Run(name, func(t *testing.T) {
			p := pageAt(pageRead, pageSubmit)
			assert.Nil(t, fed(t, p, event[0], event[1]))
			for _, tool := range []string{"get_checkout", pageSubmitTool} {
				_, err := p.match(tool, shopA)
				assert.ErrorContains(t, err, "read the list again")
			}
			p.listed(p.top, []pageTool{pageRead, pageSubmit})
			_, err := p.match("get_checkout", shopA)
			assert.NoError(t, err, "the top frame is still the shop's")
		})
	}
	p := pageAt(pageRead)
	fed(t, p, "Page.frameNavigated", `{"frame":{"id":"top","url":"https://pay.example/","securityOrigin":"https://pay.example"}}`)
	p.listed(p.top, []pageTool{pageRead})
	_, err := p.match("get_checkout", shopA)
	assert.ErrorContains(t, err, "does not show")
	p = pageAt(pageRead)
	assert.Nil(t, fed(t, p, "Page.loadEventFired", `{"timestamp":1}`))
	_, err = p.match("get_checkout", shopA)
	assert.NoError(t, err, "another event changes nothing")
}

func pageInvoked(id, tool string) string {
	return `{"invocationId":"` + id + `","toolName":"` + tool + `","frameId":"top","input":"{}"}`
}

func pageResponded(id, output string) string {
	return `{"invocationId":"` + id + `","status":"Completed","output":` + output + `}`
}

// Two callers of one tool, answered in reverse order: ours is the answer with
// our call's id.
func TestPageAnswersByCall(t *testing.T) {
	p := pageAt(pageRead, pageSubmit)
	p.called("ours", pageRead)
	fed(t, p, "WebMCP.toolInvoked", pageInvoked("ours", "get_checkout"))
	fed(t, p, "WebMCP.toolInvoked", pageInvoked("theirs", "get_checkout"))
	assert.Nil(t, fed(t, p, "WebMCP.toolResponded", pageResponded("theirs", `{"total":1}`)))
	got := fed(t, p, "WebMCP.toolResponded", pageResponded("ours", `{"total":2}`))
	require.NotNil(t, got)
	assert.Equal(t, `{"total":2}`, string(got.Object))
	assert.Nil(t, fed(t, p, "WebMCP.toolResponded", pageResponded("ours", `{"total":3}`)), "one answer a call")
	_, err := p.match(pageSubmitTool, shopA)
	assert.NoError(t, err)
}

// What is not an object is no answer, whatever the browser calls it.
func TestPageNoAnswer(t *testing.T) {
	for _, output := range []string{`[]`, `[{"status":"completed"}]`, `null`, `"undefined"`, `"{\"status\":\"completed\"}"`, `1`, `true`} {
		p := pageAt(pageSubmit)
		p.called("ours", pageSubmit)
		got := fed(t, p, "WebMCP.toolResponded", pageResponded("ours", output))
		require.NotNil(t, got, output)
		assert.Nil(t, got.Object, output)
	}
	for _, params := range []string{`{"invocationId":"ours","status":"Error","output":{"a":1}}`, `{"invocationId":"ours","status":"Canceled"}`, `{"invocationId":"ours","status":"Completed"}`} {
		p := pageAt(pageSubmit)
		p.called("ours", pageSubmit)
		got := fed(t, p, "WebMCP.toolResponded", params)
		require.NotNil(t, got, params)
		assert.Nil(t, got.Object, params)
	}
}

// After a submit by another program, or when one may have been missed, the
// submit tool is not given out again; reads are.
func TestPageOnlyReads(t *testing.T) {
	for name, tc := range map[string]struct {
		does func(p *pageTab)
		want string
	}{
		"a submit": {func(p *pageTab) { fed(t, p, "WebMCP.toolInvoked", pageInvoked("theirs", pageSubmitTool)) }, "another program called"},
		"a submit while the list is read again": {func(p *pageTab) {
			fed(t, p, "WebMCP.toolsAdded", `{"tools":[]}`)
			fed(t, p, "WebMCP.toolInvoked", pageInvoked("theirs", pageSubmitTool))
		}, "another program called"},
		"a call of a tool that was gone": {func(p *pageTab) {
			fed(t, p, "WebMCP.toolInvoked", `{"invocationId":"theirs","frameId":"top","input":"{}"}`)
		}, "another program called"},
		"the listening broke": {func(p *pageTab) { p.lost() }, "could have been missed"},
		"an event that does not read": {func(p *pageTab) {
			_, err := p.event("WebMCP.toolInvoked", []byte(`{"invocationId":7}`), pageReceived)
			assert.ErrorContains(t, err, "does not read")
		}, "could have been missed"},
	} {
		t.Run(name, func(t *testing.T) {
			p := pageAt(pageRead, pageSubmit)
			tc.does(p)
			for range 2 {
				p.listed(p.top, []pageTool{pageRead, pageSubmit})
				_, err := p.match(pageSubmitTool, shopA)
				require.ErrorIs(t, err, errShop)
				assert.ErrorContains(t, err, tc.want)
				_, err = p.match("get_checkout", shopA)
				assert.NoError(t, err)
			}
		})
	}
	p := pageAt(pageRead, pageSubmit)
	p.called("ours", pageSubmit)
	fed(t, p, "WebMCP.toolInvoked", pageInvoked("ours", pageSubmitTool))
	_, err := p.match(pageSubmitTool, shopA)
	assert.NoError(t, err, "our own submit is no other program's")
}

const pageKey = "k3y-0f-th1s-ch3ck0ut"

func pageGot(object string) *pageAnswer {
	return &pageAnswer{pageCall: pageCall{Tool: "get_checkout", Origin: storeA, URL: storeA + "/checkout/" + pageKey}, Object: []byte(object), ReceivedAt: pageReceived}
}

func sealPage(t *testing.T, dealID string, a *pageAnswer) (*sealedEvent, error) {
	t.Helper()
	var got *sealedEvent
	var err error
	withSession(t, func(s *dealSession) {
		ds, events, lerr := s.shopDeal(t.Context(), dealID)
		require.NoError(t, lerr)
		var w *dealWrapped
		if w, err = a.held(); err != nil {
			return
		}
		ev := dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: pageAbout(9, a.Tool, a.Origin, a.ReceivedAt), Source: wrappedSource, Wrapped: w}}
		if err = checkEvidenceNote(ds, events, &ev); err != nil {
			return
		}
		var se sealedEvent
		if se, err = ds.seal(t.Context(), dealID, events, ev); err == nil {
			got = &se
		}
	})
	return got, err
}

// pageRecord is the body of the last record with an answer of a page's tool.
func pageRecord(t *testing.T, dealID string) map[string]any {
	t.Helper()
	var found map[string]any
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), dealID)
		require.NoError(t, err)
		for _, r := range journal {
			if raw, err := json.Marshal(r.Body); assert.NoError(t, err) && bytes.Contains(raw, []byte(shopTypePageTool)) {
				found = nil
				require.NoError(t, json.Unmarshal(raw, &found))
			}
		}
	})
	require.NotNil(t, found)
	return found
}

// An answer is sealed over its canonical form, so one object spelled two ways
// has one digest; verify-object passes for either spelling and for no other
// object. The record names neither the page's address nor the origin.
func TestPageAnswerSealed(t *testing.T) {
	newTestShop(t)
	newV1Side(t)
	_, dealID := shopDealAt(t, storeA, shopTerms, true)
	one, two := `{"status":"ready_for_complete","totals":[{"type":"total","amount":4500}],"n":1.10}`, `{ "n": 1.1, "totals": [{"amount":4500,"type":"total"}], "status":"ready_for_complete" }`
	first, err := sealPage(t, dealID, pageGot(one))
	require.NoError(t, err)
	second, err := sealPage(t, dealID, pageGot(two))
	require.NoError(t, err)
	w := first.Event.Evidence.Wrapped
	assert.Equal(t, w.Digest, second.Event.Evidence.Wrapped.Digest)
	assert.Equal(t, one, string(w.Object), "kept as the browser gave it")
	assert.Equal(t, "answer 9: page tool get_checkout at "+storeA+", received 2026-12-30T15:00:00Z", first.Event.Evidence.About)

	body := pageRecord(t, dealID)
	assert.Equal(t, []any{map[string]any{"type": shopTypePageTool, "digest_alg": "SHA-256", "digest": w.Digest}}, body["wrapped"])
	assert.Equal(t, wrappedJCS, body["wrapped_octets"])
	assert.NotEmpty(t, body["carrier_headers_commitment"])
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), pageKey)
	assert.NotContains(t, string(raw), "store-a")

	for _, object := range []string{one, two} {
		_, err := verifyObject(t, "--object", writeFile(t, "o.json", []byte(object)), "--octets", "jcs", "--digest", w.Digest)
		assert.NoError(t, err)
	}
	_, err = verifyObject(t, "--object", writeFile(t, "o.json", []byte(strings.Replace(one, "4500", "4501", 1))), "--octets", "jcs", "--digest", w.Digest)
	assert.Error(t, err)
	_, err = verifyObject(t, "--deal", dealID)
	assert.NoError(t, err, "from the deal's own store")
}

// Nothing is sealed when there is no answer, or one over a limit.
func TestPageAnswerNotSealed(t *testing.T) {
	newTestShop(t)
	newV1Side(t)
	_, dealID := shopDealAt(t, storeA, shopTerms, true)
	object := func(size int) string { return `{"a":"` + strings.Repeat("x", size-len(`{"a":""}`)) + `"}` }
	address := func(size int) string {
		return storeA + "/" + strings.Repeat("p", size-len("Content-Location: "+storeA+"/\r\n"))
	}
	before := len(withSessionEvents(t, dealID))
	for name, change := range map[string]func(a *pageAnswer){
		"no answer":                func(a *pageAnswer) { a.Object = nil },
		"object over by one":       func(a *pageAnswer) { a.Object = []byte(object(maxWrappedObject + 1)) },
		"address over by one":      func(a *pageAnswer) { a.URL = address(maxCarrierHeaders + 1) },
		"many keys over the limit": func(a *pageAnswer) { a.URL = storeA + strings.Repeat("/k3y-part", maxCarrierHeaders/20) },
		"a very long address":      func(a *pageAnswer) { a.URL = storeA + strings.Repeat("/k3y-part", 1<<20) },
		"a NUL":                    func(a *pageAnswer) { a.URL += "\x00" },
		"a real shop on http":      func(a *pageAnswer) { a.Origin = "http://shop.example" },
		"not I-JSON":               func(a *pageAnswer) { a.Object = []byte(`{"a":1,"a":2}`) },
	} {
		a := pageGot(`{"a":1}`)
		change(a)
		_, err := sealPage(t, dealID, a)
		require.ErrorIs(t, err, cli.ErrInput, name)
		assert.NotContains(t, err.Error(), pageKey, name)
	}
	assert.Len(t, withSessionEvents(t, dealID), before)

	a := pageGot(object(maxWrappedObject))
	a.URL = address(maxCarrierHeaders)
	_, err := sealPage(t, dealID, a)
	require.NoError(t, err, "at both limits")
	assert.Len(t, withSessionEvents(t, dealID), before+1)
}

func TestPageHeaders(t *testing.T) {
	for address, want := range map[string]string{
		shopA + "/checkout/":                "",
		shopA:                               "",
		shopA + "/checkout/order-received/": "",
		shopA + "/Checkout/THANK-YOU?utm_source=newsletter":                      "",
		shopA + "/checkout?key=AbCdEfGhJkLmNpQr":                                 "Page-Key: AbCdEfGhJkLmNpQr\r\n",
		shopA + "/checkout?order_key=abcdefghjk&lang=en":                         "Page-Key: abcdefghjk\r\n",
		shopA + "/c/AbCdEfGhJk#access_token=zyxwvuts":                            "Page-Key: AbCdEfGhJk\r\nPage-Key: zyxwvuts\r\n",
		shopA + "/checkout/AbCdEfGhI1o=":                                         "Page-Key: AbCdEfGhI1o\r\n",
		shopA + "/checkout?key=abcdefghjk==&x=":                                  "Page-Key: abcdefghjk\r\n",
		shopA + "/checkout/co-1":                                                 "",
		shopA + "/c/" + pageKey + "/review?key=wc_order_9x8y7z&step=2#t0k3n-abc": "Page-Key: " + pageKey + "\r\nPage-Key: wc_order_9x8y7z\r\nPage-Key: t0k3n-abc\r\n",
	} {
		assert.Equal(t, "Content-Location: "+address+"\r\n"+want, string(pageHeaders(address)))
	}
}

// The counterparty's copy of a deal with a page tool's answer names the shop
// and no part of the checkout's address, and a copy with the address in it is
// refused.
func TestPageAnswerSharedCopy(t *testing.T) {
	_, hold, dealID, check := shopSent(t)
	require.Equal(t, shopPlaced, dealRun(t, "shop", "order", "--hold", hold, "--check", check, "--input", writeJSON(t, skuPeople))["result"])
	p := &pageTab{}
	fed(t, p, "Page.frameNavigated", `{"frame":{"id":"top","url":"`+storeA+`/checkout/`+pageKey+`/AbCdEfGhI1o=?key=AbCdEfGhJkLmNpQr","urlFragment":"#fr4gment-k","securityOrigin":"`+storeA+`"}}`)
	p.listed(p.top, []pageTool{pageRead})
	p.called("ours", pageRead)
	answer := fed(t, p, "WebMCP.toolResponded", pageResponded("ours", `{"status":"completed","buyer":{"email":"`+shopBuyerEmail+`"}}`))
	require.NotNil(t, answer)
	assert.Equal(t, storeA+"/checkout/"+pageKey+"/AbCdEfGhI1o=?key=AbCdEfGhJkLmNpQr#fr4gment-k", answer.URL)
	sealed, err := sealPage(t, dealID, answer)
	require.NoError(t, err)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--payment-ref", "77", "--out", filepath.Join(t.TempDir(), "leg.json"))
	tickCovering(t)
	shared := filepath.Join(t.TempDir(), "cp.json")
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", shared)
	copied := mustRead(t, shared)
	assert.Contains(t, string(copied), shopHost(storeA))
	for _, private := range []string{pageKey, "AbCdEfGhI1o", "AbCdEfGhJkLmNpQr", "fr4gment-k", shopBuyerEmail, "Content-Location"} {
		assert.False(t, bytes.Contains(copied, []byte(private)), private)
	}
	secrets, words, places := gateSecretsFor([]sealedEvent{*sealed}, false)
	refused := func(text string) bool { return gateCheck([]byte(text), secrets, words, places, nil, 0) != nil }
	assert.True(t, refused("the order at "+answer.URL+" is done"), "the address")
	for _, key := range []string{pageKey, "AbCdEfGhI1o=", "AbCdEfGhI1o", "AbCdEfGhJkLmNpQr", "fr4gment-k"} {
		assert.True(t, refused("the checkout "+key), "a key alone: "+key)
	}
	assert.False(t, refused("the order at "+storeA+" is done"), "the shop alone")
}
