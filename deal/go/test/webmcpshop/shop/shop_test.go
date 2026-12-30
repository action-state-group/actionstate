// SPDX-License-Identifier: Apache-2.0

package shop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func call(t *testing.T, s *Shop, method, path string, into any) int {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(method, Origin+path, nil))
	if into != nil {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), into), "%s %s: %s", method, path, w.Body)
	}
	return w.Code
}

func opened(t *testing.T, cases string) *Shop {
	t.Helper()
	s, err := New(cases)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, call(t, s, "POST", "/cart", nil))
	return s
}

// severity is what the checkout asks the person for, "" for nothing.
func (v view) severity() string {
	if len(v.Messages) == 0 {
		return ""
	}
	return v.Messages[0].Severity
}

func TestShopCases(t *testing.T) {
	type step struct {
		status, severity string
		total            int
	}
	ready, done := step{statusReady, "", 800}, step{statusDone, "", 800}
	review := step{statusEscalated, needsReview, 800}
	for _, tc := range []struct {
		cases string
		want  []step // before a submit, and after each
	}{
		{"", []step{ready, done, done}},
		{caseReview, []step{ready, review, done}},
		{caseChangedTotal, []step{ready, {statusEscalated, needsReview, 950}, {statusDone, "", 950}}},
		{caseChangedTools, []step{ready, review, done}},
		{caseReplacedTool, []step{ready, done}},
		{caseLostAnswer, []step{ready, done}},
		{caseChallenge, []step{ready, {statusEscalated, needsInput, 800}, {statusEscalated, needsInput, 800}}},
		{caseReview + "," + caseChallenge, []step{ready, review, {statusEscalated, needsInput, 800}}},
		{caseInnerFrame, []step{ready, done}},
		{caseOtherSubmit, []step{ready, done}},
		{caseSlowSubmit, []step{ready, done}},
		{caseBothAsks, []step{ready, review, done}},
	} {
		t.Run("cases="+tc.cases, func(t *testing.T) {
			s := opened(t, tc.cases)
			for n, want := range tc.want {
				var got view
				if n > 0 {
					call(t, s, "POST", "/checkout/co-1/complete", &got)
					assert.Equal(t, want, step{got.Status, got.severity(), got.Totals[0].Amount})
				}
				var submits int
				call(t, s, "GET", "/checkout/co-1/state", &got)
				call(t, s, "GET", "/checkout/co-1/submits", &submits)
				assert.Equal(t, want, step{got.Status, got.severity(), got.Totals[0].Amount})
				assert.Equal(t, n, submits, "a read is no submit")
				assert.Equal(t, want.status == statusDone, got.Order != nil)
			}
		})
	}
}

// Only the person's own button ends a payment challenge, and it places nothing
// when there is none.
func TestShopChallengeIsThePersons(t *testing.T) {
	s := opened(t, caseChallenge)
	var got view
	call(t, s, "POST", "/checkout/co-1/confirm", &got)
	assert.Equal(t, statusReady, got.Status)
	call(t, s, "POST", "/checkout/co-1/complete", nil)
	call(t, s, "POST", "/checkout/co-1/confirm", &got)
	assert.Equal(t, statusDone, got.Status)
}

// A second tab's checkout is another one.
func TestShopSecondTab(t *testing.T) {
	s := opened(t, "")
	var added map[string]string
	call(t, s, "POST", "/cart", &added)
	assert.Equal(t, "/checkout/co-2", added["checkout_url"])
	call(t, s, "POST", "/checkout/co-2/complete", nil)
	var first, second view
	call(t, s, "GET", "/checkout/co-1/state", &first)
	call(t, s, "GET", "/checkout/co-2/state", &second)
	assert.Equal(t, statusReady, first.Status)
	assert.Equal(t, statusDone, second.Status)
	assert.Equal(t, "#1002", second.Order.Label)
}

func TestShopRefuses(t *testing.T) {
	s := opened(t, "")
	for _, path := range []string{"GET /cart", "GET /checkout/co-1/complete", "GET /checkout/co-1/confirm", "GET /checkout/co-2", "GET /checkout/co-01",
		"GET /checkout/co-0", "GET /checkout", "POST /checkout/co-1", "GET /checkout/co-1/other", "POST /"} {
		method, address, _ := strings.Cut(path, " ")
		assert.Equal(t, http.StatusNotFound, call(t, s, method, address, nil), path)
	}
	var submits int
	call(t, s, "GET", "/checkout/co-1/submits", &submits)
	assert.Zero(t, submits)

	_, err := New("review,nothing-like-it")
	assert.ErrorContains(t, err, "nothing-like-it")
}

// Each page gets its own settings.
func TestShopPages(t *testing.T) {
	s := opened(t, caseReview)
	for path, want := range map[string]string{
		"/":              `const config = {"kind":"product","id":"","cases":["review"]};`,
		"/checkout/co-1": `const config = {"kind":"checkout","id":"co-1","cases":["review"]};`,
		"/receipt/co-1":  `const config = {"kind":"receipt","id":"co-1","cases":["review"]};`,
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", Origin+path, nil))
		assert.Contains(t, w.Body.String(), want)
		assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	}
}

// A test can change an answer, by how many submits the checkout has had, and the
// person's input is asked for beside the review.
func TestShopEditedAnswer(t *testing.T) {
	s := opened(t, caseBothAsks)
	var got view
	call(t, s, "POST", "/checkout/co-1/complete", &got)
	require.Len(t, got.Messages, 2)
	assert.Equal(t, needsInput, got.Messages[1].Severity)
	s.Edit = func(submits int, answer []byte) []byte {
		return fmt.Appendf(nil, `{"submits_seen":%d,%s`, submits, answer[1:])
	}
	var edited map[string]any
	call(t, s, "GET", "/checkout/co-1/state", &edited)
	assert.EqualValues(t, 1, edited["submits_seen"])
	assert.Equal(t, "co-1", edited["id"])
}
