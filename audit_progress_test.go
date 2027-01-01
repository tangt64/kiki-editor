package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestReviewCitationAndProgress(t *testing.T) {
	p := devProject(t)
	p.Reviewer = "Qwen3-8B"
	if err := p.act(command{Action: "edit", Changes: []change{{"main.go", code, "// new\n" + code}}}); err != nil {
		t.Fatal(err)
	}
	c := command{Action: "audit", Choice: p.Candidate, Text: "add header", Version: p.Version, Confirmed: true, RetryFormat: true}
	i := 0
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "Quote") {
			t.Error("missing quote request")
		}
		if !strings.Contains(string(body), "zero-argument") || strings.Contains(string(body), "opposite inputs") {
			t.Error("Go review must respect the candidate signature")
		}
		i++
		if i == 1 {
			mockAnswer(w, "[]")
			return
		}
		mockAnswer(w, "[{\"Status\":\"pass\",\"Quote\":\"// new\",\"Evidence\":\"present\",\"Line\":55,\"Path\":\"fake.py\"}]")
	})
	p.Audit = &assessment{ReviewFormat: 1, Model: p.Reviewer, Requirements: []string{c.Text}}
	var events []bool
	state, e := p.auditProgress(t.Context(), c, func(retry bool) error { events = append(events, retry); return nil })
	if e != nil || !reflect.DeepEqual(events, []bool{false, true}) {
		t.Fatal(events, e)
	}
	f := state.Audit.Checks[0]
	if f.Status != "pass" || f.Line != 1 || f.Path != "main.go" || f.Quote != "" {
		t.Fatal(f)
	}
	if got, _ := p.read("main.go"); got != code {
		t.Fatal("source changed")
	}
}
func TestReviewCitationAmbiguous(t *testing.T) {
	for _, quote := range []string{"", "from old", "repeat", "line\nrepeat"} {
		for _, status := range []string{"pass", "fail", "unknown"} {
			f := Finding{Status: status, Path: "a", Line: 30, Quote: quote}
			locateReviewQuote(&f, []change{{"a", "from old", "line\nrepeat"}, {"b", "", "repeat"}})
			if f.Line != 0 || f.Path != "" || f.Status == "pass" || (status == "fail" && f.Status != "fail") {
				t.Error(f)
			}
		}
	}
}
func TestAuditDisconnectAndRetry(t *testing.T) {
	p := devProject(t)
	p.Reviewer = "mock"
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, "// plus\n" + code}}}); e != nil {
		t.Fatal(e)
	}
	c := command{Action: "audit", Choice: p.Candidate, Version: p.Version, Text: "comment", Confirmed: true, RetryFormat: true}
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		mockAnswer(w, "[{\"Status\":\"pass\",\"Evidence\":\"ok\"}]")
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if _, e := p.auditProgress(ctx, c, func(bool) error { cancel(); return errors.New("stream closed") }); e == nil || p.Audit != nil {
		t.Fatal("disconnected request used")
	}
	if state, e := p.audit(t.Context(), c); e != nil || state.Audit == nil {
		t.Fatal(e)
	}
}

func TestPythonReviewContext(t *testing.T) {
	if pythonReviewContext("return x + 1") != "" {
		t.Fatal("unrelated reminder")
	}
	prompt := pythonReviewContext("return min(5, n)")
	if !strings.Contains(prompt, "smaller") || strings.Contains(prompt, "larger") {
		t.Fatal(prompt)
	}
}

func TestReviewBoundaryEvidence(t *testing.T) {
	for _, tc := range []struct{ code, proof, want string }{
		{"return count >= 20", "19 false, 21 true", "unknown"},
		{"return count >= 20", "120 true", "unknown"},
		{"return count >= 20", "20.5 true", "unknown"},
		{"return count >= 20", "20 true", "pass"},
		{"if low < -5:", "5 false", "unknown"},
		{"return s == 'ok'", "matches", "pass"},
	} {
		f := Finding{Quote: tc.code, Status: "pass", Evidence: tc.proof}
		locateReviewQuote(&f, []change{{Path: "test.py", Text: tc.code}})
		if f.Status != tc.want || f.Line != 1 {
			t.Errorf("%+v: %+v", tc, f)
		}
	}
}

func TestReviewDelegatedPythonResult(t *testing.T) {
	for _, tc := range []struct{ imp, call, want string }{
		{"from service import box", "return box.lookup(value)", "unknown"},
		{"import helper as h", "return h.parse(value)", "unknown"},
		{"from pkg import func as parse", "return parse(value)", "unknown"},
		{"import helper", "return local(value)", "pass"},
		{"# import helper", "return helper(value)", "pass"},
	} {
		f := Finding{Quote: tc.call, Status: "pass", Evidence: "claimed output"}
		locateReviewQuote(&f, []change{{Path: "check.py", Text: tc.imp + "\ndef check(value):\n    " + tc.call}})
		if f.Status != tc.want || f.Line != 3 {
			t.Errorf("%+v: %+v", tc, f)
		}
	}
}
