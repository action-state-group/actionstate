// SPDX-License-Identifier: Apache-2.0

// Package shop is a test shop whose pages offer their checkout as tools to an
// agent in the browser (WebMCP), for actionstate#4376. Its money is simulated.
// Each case makes one thing happen that a recorder of such a purchase has to
// notice.
package shop

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Origin is what the browser is told to reach this program by. An origin with
// a port is not a shop's for deal shop, so the browser maps the name instead.
const Origin = "http://shop-a.localhost"

const (
	caseReview       = "review"        // the first submit opens a review step
	caseChangedTotal = "changed-total" // the review step shows another total
	caseChangedTools = "changed-tools" // the review step has other tools
	caseReplacedTool = "replaced-tool" // the submit tool is registered anew after the first read
	caseLostAnswer   = "lost-answer"   // the page moves on before the submit's answer
	caseChallenge    = "challenge"     // the person confirms the payment on the page
	caseInnerFrame   = "inner-frame"   // a frame in the page has a tool of the same name
	caseOtherSubmit  = "other-submit"  // the page's own script submits after the first read
	caseSlowSubmit   = "slow-submit"   // a submit takes a while before the shop acts on it
	caseBothAsks     = "both-asks"     // the review step asks for the person's input too
)

// Cases are the names New takes.
var Cases = []string{caseReview, caseChangedTotal, caseChangedTools, caseReplacedTool, caseLostAnswer, caseChallenge, caseInnerFrame, caseOtherSubmit, caseSlowSubmit, caseBothAsks}

const slowSubmit = 1500 * time.Millisecond

const (
	statusReady     = "ready_for_complete"
	statusEscalated = "requires_escalation"
	statusDone      = "completed"

	needsReview = "requires_buyer_review"
	needsInput  = "requires_buyer_input"
)

// checkout is one buyer's checkout. needs is the severity of its message.
type checkout struct {
	status, needs, order string
	total, submits       int
}

// Shop is the shop. Its product may be changed before the first request.
type Shop struct {
	SKU, Title string
	Price      int
	// Edit changes the JSON of an answer about a checkout before it goes out,
	// when set. submits is how many the checkout has had.
	Edit func(submits int, answer []byte) []byte

	cases []string

	mu        sync.Mutex
	checkouts []*checkout
}

// New is a shop with these cases, comma separated.
func New(cases string) (*Shop, error) {
	s := &Shop{SKU: "MUG-01", Title: "Ceramic mug", Price: 800, cases: []string{}}
	for c := range strings.SplitSeq(cases, ",") {
		switch {
		case c == "":
		case slices.Contains(Cases, c):
			s.cases = append(s.cases, c)
		default:
			return nil, fmt.Errorf("no case %q: the cases are %s", c, strings.Join(Cases, ", "))
		}
	}
	return s, nil
}

func (s *Shop) is(cases ...string) bool {
	return slices.ContainsFunc(cases, func(c string) bool { return slices.Contains(s.cases, c) })
}

type total struct {
	Type   string `json:"type"`
	Text   string `json:"display_text"`
	Amount int    `json:"amount"`
}

type item struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Price int    `json:"price"`
}

type line struct {
	ID       string `json:"id"`
	Item     item   `json:"item"`
	Quantity int    `json:"quantity"`
}

type message struct {
	Type     string `json:"type"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Content  string `json:"content"`
}

type order struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type protocol struct {
	Version string `json:"version"`
	Status  string `json:"status"`
}

// view is the checkout as the page's tools answer it, the open UCP checkout
// object's fields that a purchase needs.
type view struct {
	UCP      protocol  `json:"ucp"`
	ID       string    `json:"id"`
	Status   string    `json:"status"`
	Currency string    `json:"currency"`
	Lines    []line    `json:"line_items"`
	Totals   []total   `json:"totals"`
	Messages []message `json:"messages,omitempty"`
	Order    *order    `json:"order,omitempty"`
}

func (s *Shop) view(c *checkout, id string) view {
	v := view{UCP: protocol{"2026-08-25", "success"}, ID: id, Status: c.status, Currency: "USD",
		Lines:  []line{{ID: "line-1", Item: item{s.SKU, s.Title, s.Price}, Quantity: 1}},
		Totals: []total{{"total", "Total", c.total}}}
	switch c.needs {
	case needsReview:
		v.Messages = []message{{"error", "test_shop_review", needsReview, "The buyer must review the order on this page."}}
		if s.is(caseBothAsks) {
			v.Messages = append(v.Messages, message{"error", "test_shop_challenge", needsInput, "The buyer must confirm the payment on this page."})
		}
	case needsInput:
		v.Messages = []message{{"error", "test_shop_challenge", needsInput, "The buyer must confirm the payment on this page."}}
	}
	if c.order != "" {
		v.Order = &order{c.order, "#" + c.order}
	}
	return v
}

// submit is one call of complete_checkout. Every one is counted, so that a test
// can say how many a run sent.
func (s *Shop) submit(n int, c *checkout) {
	c.submits++
	switch {
	case c.status == statusDone:
	case c.submits == 1 && s.is(caseReview, caseChangedTotal, caseChangedTools, caseBothAsks):
		c.status, c.needs = statusEscalated, needsReview
		if s.is(caseChangedTotal) {
			c.total += 150
		}
	case s.is(caseChallenge):
		c.status, c.needs = statusEscalated, needsInput
	default:
		c.place(n)
	}
}

func (c *checkout) place(n int) {
	c.status, c.needs, c.order = statusDone, "", strconv.Itoa(1000+n)
}

func (s *Shop) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.is(caseSlowSubmit) && r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/complete") {
		time.Sleep(slowSubmit)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	post := r.Method == http.MethodPost
	if r.URL.Path == "/" && !post {
		s.page(w, "product", "")
		return
	}
	if r.URL.Path == "/cart" && post {
		s.checkouts = append(s.checkouts, &checkout{status: statusReady, total: s.Price})
		reply(w, map[string]string{"checkout_url": fmt.Sprintf("/checkout/co-%d", len(s.checkouts))})
		return
	}
	n, c := 0, (*checkout)(nil)
	if len(parts) > 1 {
		n, _ = strconv.Atoi(strings.TrimPrefix(parts[1], "co-"))
		if n > 0 && n <= len(s.checkouts) && parts[1] == fmt.Sprintf("co-%d", n) {
			c = s.checkouts[n-1]
		}
	}
	if c == nil {
		http.NotFound(w, r)
		return
	}
	id := parts[1]
	parts[1] = "*"
	switch route := r.Method + " " + strings.Join(parts, "/"); route {
	case "GET checkout/*", "GET receipt/*":
		s.page(w, parts[0], id)
	case "GET checkout/*/state":
		s.answer(w, c, id)
	case "GET checkout/*/submits":
		reply(w, c.submits)
	case "POST checkout/*/complete":
		s.submit(n, c)
		s.answer(w, c, id)
	case "POST checkout/*/confirm": // the person's own button
		if c.needs == needsInput {
			c.place(n)
		}
		s.answer(w, c, id)
	default:
		http.NotFound(w, r)
	}
}

// answer is what the page's tools return for a checkout.
func (s *Shop) answer(w http.ResponseWriter, c *checkout, id string) {
	if s.Edit == nil {
		reply(w, s.view(c, id))
		return
	}
	raw, err := json.Marshal(s.view(c, id))
	if err != nil {
		http.Error(w, "the shop's answer", http.StatusInternalServerError)
		return
	}
	reply(w, json.RawMessage(s.Edit(c.submits, raw)))
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print(err)
	}
}

//go:embed page.html
var pageHTML []byte

func (s *Shop) page(w http.ResponseWriter, kind, id string) {
	config, err := json.Marshal(struct {
		Kind  string   `json:"kind"`
		ID    string   `json:"id"`
		Cases []string `json:"cases"`
	}{kind, id, s.cases})
	if err != nil {
		http.Error(w, "the page's settings", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(bytes.Replace(pageHTML, []byte("CONFIG"), config, 1))
}
