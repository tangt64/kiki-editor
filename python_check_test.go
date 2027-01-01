package main

import (
	"encoding/json"
	"kiki-editor/internal/lab"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReviewFormatRetry(t *testing.T) {
	for _, limit := range []string{"1", "2"} {
		t.Run(limit, func(t *testing.T) {
			t.Setenv("KIKI_REVIEW_LIMIT", limit)
			p := devProject(t)
			p.Reviewer = "mock"
			if err := p.act(command{Action: "edit", Changes: []change{{"main.go", code, "// hello\n" + code}}}); err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			mockStream(t, func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					mockAnswer(w, "[]")
					return
				}
				mockAnswer(w, "[{\"Status\":\"pass\",\"Evidence\":\"hello\"}]")
			})
			c := command{Action: "audit", Choice: p.Candidate, Version: p.Version, Text: "greeting", Confirmed: true, RetryFormat: true}
			state, err := p.audit(t.Context(), c)
			if limit == "1" {
				if err == nil || p.Audit != nil || calls.Load() != 1 {
					t.Fatal(err)
				}
				return
			}
			if err != nil || state.Audit == nil || !state.Audit.Retried || p.Tokens != 24 || calls.Load() != 2 {
				t.Fatal(err, state)
			}
			if _, err = p.audit(t.Context(), c); err != nil || calls.Load() != 2 {
				t.Fatal("cached audit", err)
			}
		})
	}
}
func TestPythonCases(t *testing.T) {
	for _, bad := range []string{"", "1 eval(x) => false", "2 f(9) => 1", "1 _f() => 4", "1 f() => True", "1 f().bad() => 1", strings.Repeat("1 f() => 1\n", 33)} {
		if _, _, err := parsePythonCases("def f(): pass", "only", bad); err == nil {
			t.Fatal(bad)
		}
	}
	job, _, err := parsePythonCases("def f(): return 1", "only", "1 f() => 1")
	if err != nil || len(job.Calls) != 1 || job.Calls[0].Args == nil {
		t.Fatal(err, job)
	}
	if jsonValue([]byte("9007199254740992")) == jsonValue([]byte("9007199254740993")) {
		t.Fatal("integer precision")
	}
}
func TestPythonCheckGuard(t *testing.T) {
	p := devProject(t)
	base, e := p.read("test.py")
	if e != nil {
		t.Fatal(e)
	}
	if e = p.act(command{Action: "edit", Changes: []change{{"test.py", base, "def f(x): return x+1"}}}); e != nil {
		t.Fatal(e)
	}
	for _, b := range p.Review[0].Blocks {
		if err := p.act(command{Action: "decide", Choice: "keep", ID: b.ID, Version: p.Version}); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	t.Setenv("KIKI_PYTHON_QUEUE", dir)
	p.PythonCheck = true
	p.access = &accessSession{project: p, ctx: t.Context(), grant: lab.Grant{Scope: lab.Scope{Provider: "shared", User: "demo", Project: "demo", Resource: "demo", Workspace: "demo"}, ExpiresAt: time.Now().Add(time.Minute), Permissions: map[lab.Action]bool{lab.Read: true, lab.Propose: true}}}
	c := command{Action: "pythonCheck", Path: "test.py", Choice: p.Candidate, Version: p.Version, Text: "returns two", PythonCases: "1 f(1) => 2", Confirmed: true}
	if _, e = p.checkPython(t.Context(), c); e == nil {
		t.Fatal("no verify grant")
	}
	p.access.grant.Permissions[lab.Verify] = true
	for i := 0; i < 3; i++ {
		bad := c
		switch i {
		case 0:
			bad.Choice = "old"
		case 1:
			bad.Version++
		case 2:
			bad.Confirmed = false
		}
		if _, e = p.checkPython(t.Context(), bad); e == nil {
			t.Fatal("guard", i)
		}
	}
	for _, v := range []string{"3", "2"} {
		go func() {
			for range 250 {
				files, _ := filepath.Glob(filepath.Join(dir, "*.in"))
				if len(files) == 1 {
					b, _ := os.ReadFile(files[0])
					var job pythonJob
					if json.Unmarshal(b, &job) != nil || strings.Contains(string(b), "Expected") || len(job.Calls) != 1 {
						t.Error("unexpected payload")
					}
					out := strings.TrimSuffix(files[0], ".in") + ".out"
					os.WriteFile(out+".tmp", []byte("{\"Values\":["+v+"]}"), 0600)
					os.Rename(out+".tmp", out)
					return
				}
				time.Sleep(time.Millisecond * 10)
			}
		}()
		state, err := p.checkPython(t.Context(), c)
		if err != nil || state.Execution == nil || state.FailedReview != (v == "3") || state.Execution.Python.Cases[0].Pass != (v == "2") {
			t.Fatal(err, state.Execution)
		}
		if (p.syntaxGuard(command{}) != nil) != (v == "3") {
			t.Fatal("incorrect approval guard")
		}
		if raw, _ := p.read(c.Path); raw != base {
			t.Fatal("saved before approval")
		}
	}
}
