// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The tools a shop's page offers an agent in the buyer's browser (WebMCP,
// actionstate#4376), as the browser's debugging interface reports them: which
// tool is the checkout's, whose call an answer belongs to, and the sealing of
// an answer. deal_shop_browser.go speaks to the browser. What is sealed is what the
// page's tool returned, as this browser gave it, never the server's own bytes.

// shopTypePageTool is the type an answer of a page's tool is sealed under.
const shopTypePageTool = "shop.page-tool"

// pageSubmitTool is the tool that places the order, or opens its review step.
const pageSubmitTool = "complete_checkout"

// pageReadTool is the tool that reads the checkout.
const pageReadTool = "get_checkout"

// pageTool is one tool as the browser lists it. ID is one registration's; a
// browser before Chrome 160 may give none.
type pageTool struct {
	ID    string `json:"toolId"`
	Name  string `json:"name"`
	Frame string `json:"frameId"`
}

// pageFrame is a frame of the tab. The top one has no parent.
type pageFrame struct {
	ID     string `json:"id"`
	Parent string `json:"parentId"`
	URL    string `json:"url"`
	// Fragment is the address from its # on, which URL leaves out.
	Fragment string `json:"urlFragment"`
	Origin   string `json:"securityOrigin"`
}

// pageTab is one named tab. Its list of tools is taken whole and never patched:
// a browser does not report the tools of the page before as removed, so any
// change makes the list stale, and a stale list matches nothing.
type pageTab struct {
	top   pageFrame
	tools []pageTool
	fresh bool
	// calls are our own calls that wait for an answer, by the browser's id,
	// each with its tool's name and the page it was made on.
	calls map[string]pageCall
	// readOnly is why nothing may be submitted on this tab any more, "" when
	// it may. It never goes back to "".
	readOnly string
	// moves counts the pages the tab went on to.
	moves int
}

// pageCall is one call of ours.
type pageCall struct {
	Tool, Origin, URL string
}

// pageAnswer is what a call of ours came to. Object is the answer when it is a
// JSON object, and nil when the page gave none.
type pageAnswer struct {
	pageCall
	Object     []byte
	ReceivedAt time.Time
}

// listed takes a new whole list, read on a debugging session of its own while
// the one that feeds event goes on listening. The browser puts the top frame's
// tools in it; one of another frame is never matched. top is the tab's top frame
// at the time of the list.
func (p *pageTab) listed(top pageFrame, tools []pageTool) {
	p.top, p.tools, p.fresh = top, slices.Clone(tools), true
}

// match is the one tool of that name in the top frame, when that frame is the
// shop's own page.
func (p *pageTab) match(name, origin string) (pageTool, error) {
	if !p.fresh {
		return pageTool{}, shopFailed("the page or its tools changed: read the list again")
	}
	if name == pageSubmitTool && p.readOnly != "" {
		return pageTool{}, shopFailed("nothing is submitted here any more, only read: %s", p.readOnly)
	}
	if at, err := shopOrigin(p.top.Origin); err != nil || at != origin {
		return pageTool{}, shopFailed("the tab does not show %s now", origin)
	}
	var found []pageTool
	for _, t := range p.tools {
		if t.Name == name && t.Frame == p.top.ID {
			found = append(found, t)
		}
	}
	if len(found) != 1 {
		return pageTool{}, shopFailed("the page offers %d tools named %s, and one is needed", len(found), name)
	}
	return found[0], nil
}

// called notes a call of ours by the id the browser gave it. The browser sends
// that id before any event of the call.
func (p *pageTab) called(id string, t pageTool) {
	if p.calls == nil {
		p.calls = map[string]pageCall{}
	}
	p.calls[id] = pageCall{Tool: t.Name, Origin: p.top.Origin, URL: p.top.URL + p.top.Fragment}
}

// lost notes that the listening stopped: another program may have submitted
// meanwhile.
func (p *pageTab) lost() {
	p.fresh = false
	p.onlyRead("the connection to the browser broke, so a submit by another program could have been missed")
}

func (p *pageTab) onlyRead(why string) {
	if p.readOnly == "" {
		p.readOnly = why
	}
}

// event takes one event of the listening session. It returns the answer to a
// call of ours, and nil for every other event.
func (p *pageTab) event(method string, params []byte, at time.Time) (*pageAnswer, error) {
	var e struct {
		Frame        pageFrame       `json:"frame"`
		InvocationID string          `json:"invocationId"`
		ToolName     string          `json:"toolName"`
		Status       string          `json:"status"`
		Output       json.RawMessage `json:"output"`
	}
	switch method {
	case "WebMCP.toolsAdded", "WebMCP.toolsRemoved", "Page.navigatedWithinDocument":
		p.fresh = false
		return nil, nil
	case "Page.frameNavigated", "WebMCP.toolInvoked", "WebMCP.toolResponded":
	default:
		return nil, nil
	}
	if err := json.Unmarshal(params, &e); err != nil {
		p.lost()
		return nil, shopFailed("the browser's event %s does not read", method)
	}
	switch method {
	case "Page.frameNavigated":
		p.fresh = false
		if e.Frame.Parent == "" {
			p.top = e.Frame
			p.moves++
		}
	case "WebMCP.toolInvoked":
		// A call without a name is of a tool that was gone already.
		if _, ours := p.calls[e.InvocationID]; !ours && (e.ToolName == pageSubmitTool || e.ToolName == "") {
			p.onlyRead("another program called " + pageSubmitTool + " on this page")
		}
	case "WebMCP.toolResponded":
		call, ours := p.calls[e.InvocationID]
		if !ours {
			return nil, nil
		}
		delete(p.calls, e.InvocationID)
		a := &pageAnswer{pageCall: call, ReceivedAt: at.UTC()}
		// A page that moves on during a call leaves "Completed" with [], and a
		// tool that returns nothing "Completed" with the text "undefined".
		if e.Status == "Completed" && bytes.HasPrefix(e.Output, []byte("{")) {
			a.Object = e.Output
		}
		return a, nil
	}
	return nil, nil
}

// pageKeyName is a parameter's name that says its value is a key.
var pageKeyName = regexp.MustCompile(`(?i)(key|token|secret|session|sig|signature|auth|code|id)$`)

// pageKeyLike is a value with a digit, or with capitals inside small letters.
var pageKeyLike = regexp.MustCompile(`[0-9]|[a-z].*[A-Z]|[A-Z]{2}.*[a-z]`)

// pageHeaders is a page's address as the held headers of its answer. A part of
// it that reads like a key has a line of its own, since the share gate looks for
// whole values and a key is enough to build the address again. A part in
// small letters alone reads like a word, so only its name can make it a key.
func pageHeaders(address string) []byte {
	var out strings.Builder
	out.WriteString("Content-Location: " + address + "\r\n")
	_, path, _ := strings.Cut(address, "://")
	_, path, _ = strings.Cut(path, "/")
	for part := range strings.FieldsFuncSeq(path, func(r rune) bool { return strings.ContainsRune("/?&#;", r) }) {
		// Without its padding: a gate that finds a value finds it padded too.
		part = strings.TrimRight(part, "=")
		name, value, named := strings.Cut(part, "=")
		if !named {
			name, value = "", part
		}
		if len(value) >= 8 && (pageKeyLike.MatchString(value) || pageKeyName.MatchString(name)) {
			out.WriteString("Page-Key: " + value + "\r\n")
		}
	}
	return []byte(out.String())
}

// pageAbout names a page tool's answer in the deal, by its number in the folder.
func pageAbout(n int, tool, origin string, at time.Time) string {
	return fmt.Sprintf("answer %d: page tool %s at %s, received %s", n, tool, origin, at.Format(time.RFC3339))
}

// held is the answer as the object to seal, over its RFC 8785 form. The page's
// address may open the checkout for whoever has it, so it goes into the held
// headers, which stay on this device: the shared record commits to them.
func (a *pageAnswer) held() (*dealWrapped, error) {
	var headers []byte
	if len(a.URL) <= maxCarrierHeaders { // before it is copied and read
		headers = pageHeaders(a.URL)
	}
	switch {
	case a.Object == nil:
		return nil, cli.InputError("the page gave no answer to " + a.Tool + ", so there is none to seal")
	case len(a.Object) > maxWrappedObject:
		return nil, cli.InputError(fmt.Sprintf("the answer to %s is over %d bytes", a.Tool, maxWrappedObject))
	case headers == nil || len(headers) > maxCarrierHeaders || bytes.IndexByte(headers, 0) >= 0:
		return nil, cli.InputError(fmt.Sprintf("the page's address is over %d bytes or holds a NUL", maxCarrierHeaders))
	}
	if _, err := shopOrigin(a.Origin); err != nil {
		return nil, err
	}
	w := &dealWrapped{Type: shopTypePageTool, Octets: wrappedJCS, Object: a.Object, Headers: headers}
	return w, w.fix()
}
