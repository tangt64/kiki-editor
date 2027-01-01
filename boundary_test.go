package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRequirementOracles(t *testing.T) {
	for _, tc := range []struct{ rule, bad, good, probe string }{
		{"음수는 0, 나머지는 입력 그대로 반환한다.", "min(0, x)", "max(x, 0)", "check(-1) => 0"},
		{"정수 x가 18 이상이면 True, 아니면 False이다.", "x > 18", "x >= 18", "check(18) => true"},
		{"짝수에만 True를 반환한다.", "x % 2 == 1", "x % 2 == 0", "check(-1) => false"},
		{"홀수에만 true를 반환한다.", "x % 2 != 1", "x % 2 == 1", "check(-1) => true"},
		{"x가 -2 미만이면 true, 아니면 false", "x <= -2", "x < -2", "check(-2) => false"},
		{"x를 27 이하로 제한한다.", "max(x,27)", "min(27,x)", "check(28) => 27"},
	} {
		plan := func(expr string) boundaryPlan {
			return planBoundaries("def check(x):\n    return "+expr+"\n", []string{"모호함", tc.rule})
		}
		a, b := plan(tc.bad), plan(tc.good)
		if a.Inputs != b.Inputs || !strings.Contains(a.Inputs, "2 "+tc.probe) || len(a.Conflicts) != 1 || a.Conflicts[2] == "" || len(b.Conflicts) != 0 || len(a.Skipped) != 1 {
			t.Fatalf("%s %+v %+v", tc.rule, a, b)
		}
		if _, _, e := parsePythonCases("", "other\n"+tc.rule, a.Inputs); e != nil {
			t.Fatal(e)
		}
		if len(plan(tc.bad+" if x else 0").Conflicts) != 0 {
			t.Fatal("partial expression")
		}
	}
	for _, code := range []string{"def check(x, y):\n return x", "def a(x):\n pass\ndef b(x):\n pass"} {
		if planBoundaries(code, []string{"짝수에만 True를 반환한다."}).Inputs != "" {
			t.Fatal(code)
		}
	}
}
func TestCounterexampleGateAndExplicitRefresh(t *testing.T) {
	dir := t.TempDir()
	const file = "age.py"
	const base = "def age(x):\n    pass\n"
	const rule = "정수 x가 18 이상이면 True, 아니면 False이다."
	if e := os.WriteFile(filepath.Join(dir, file), []byte(base), 0600); e != nil {
		t.Fatal(e)
	}
	p, err := newProject(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.root.Close()
	p.PythonCheck = true
	p.Reviewer = "mock"
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		mockAnswer(w, "[{\"Status\":\"pass\",\"Evidence\":\"ok\"}]")
	})
	if err = p.act(command{Action: "edit", Changes: []change{{file, base, "def age(x):\n    return x > 18\n"}}}); err != nil {
		t.Fatal(err)
	}
	c := command{Action: "audit", Choice: p.Candidate, Version: p.Version, Text: rule, Confirmed: true, Path: file}
	if _, err = p.suggestPython(c); err != nil || p.Execution != nil || p.Calls != 0 {
		t.Fatal("draft side effect", err)
	}
	run := func() ReviewState {
		s, e := p.audit(t.Context(), c)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	if a := run().Audit; !a.Blocked || a.Checks[0].Status != "pass" || a.Boundary[1] == "" {
		t.Fatal(a)
	}
	if s := run(); !s.Cached || s.Calls != 1 {
		t.Fatal("cache miss")
	}
	c.FreshReview = true
	if s := run(); s.Cached || s.Calls != 2 {
		t.Fatal("fresh request")
	}
	c.FreshReview = false
	p.Reviewer = "other"
	if s := run(); s.Cached || s.Calls != 3 {
		t.Fatal("model changed")
	}
	c.Text = "unclear rule"
	if s := run(); s.Cached || s.Calls != 4 || s.Audit.Blocked {
		t.Fatal("rule changed")
	}
	if err = p.act(command{Action: "revise", Choice: p.Candidate, Version: p.Version, Path: file, Text: "def age(x):\n    return x >= 18\n"}); err != nil {
		t.Fatal(err)
	}
	if _, e := p.suggestPython(c); e == nil || p.Audit != nil {
		t.Fatal("stale")
	}
	c.Choice, c.Version, c.Text = p.Candidate, p.Version, rule
	if s := run(); s.Audit.Blocked || s.Cached || s.Audit.Focus == "" || s.Calls != 5 {
		t.Fatal(s)
	}
}
