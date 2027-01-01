package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPythonSuiteCandidateAndApproval(t *testing.T) {
	dir, queue := t.TempDir(), t.TempDir()
	t.Setenv("KIKI_PYTHON_QUEUE", queue)
	originals := map[string]string{"value.py": "def value():\n    return 0\n",
		"helper.py": "EXPECTED = 2\n", "test_value.py": "import unittest\nfrom value import value\n"}
	for path, source := range originals {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := newProject(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.root.Close()
	p.Tools.Enabled = true
	original := originals["value.py"]
	candidate := strings.Replace(original, "return 0", "return 2", 1)
	if err = p.act(command{Action: "edit", Changes: []change{{"value.py", original, candidate}}}); err != nil {
		t.Fatal(err)
	}
	paths := []string{"value.py", "helper.py", "test_value.py"}
	job, _, err := p.planPythonSuite(paths)
	if err != nil || job.Files["value.py"] != candidate || job.Files["helper.py"] != originals["helper.py"] {
		t.Fatal(job, err)
	}
	for _, invalid := range [][]string{{"helper.py", "test_value.py"}, {"value.py", "value.py", "test_value.py"}, {"../value.py", "test_value.py"}, {"value.py"}} {
		if _, _, err = p.planPythonSuite(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			jobs, _ := filepath.Glob(filepath.Join(queue, "*.in"))
			if len(jobs) > 0 {
				data, e := os.ReadFile(jobs[0])
				var payload pythonJob
				if e != nil || json.Unmarshal(data, &payload) != nil || payload.Files["value.py"] != candidate {
					t.Error("invalid queued candidate", e)
					return
				}
				reply := []byte(`{"Tests":[{"Name":"test_value.Cases.test_value","Status":"pass"}]}`)
				out := strings.TrimSuffix(jobs[0], ".in") + ".out"
				if e := os.WriteFile(out+".tmp", reply, 0600); e != nil {
					t.Error(e)
					return
				}
				if e := os.Rename(out+".tmp", out); e != nil {
					t.Error(e)
				}
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
	}()
	c := command{Action: "pythonSuite", Version: p.Version, Choice: p.Candidate, Confirmed: true, Paths: paths}
	s, err := p.runPythonSuite(ctx, c)
	if err != nil || s.Execution.Tests["test_value.Cases.test_value"] != "pass" {
		t.Fatal(s.Execution, err)
	}
	if got, _ := p.read("value.py"); got != original {
		t.Fatal("wrote before approval")
	}
	if err = p.act(command{Action: "decide", Choice: "keep", ID: p.Review[0].Blocks[0].ID, Version: p.Version}); err != nil {
		t.Fatal(err)
	}
	if err = p.act(command{Action: "final", Version: p.Version}); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "helper.py"), []byte("EXPECTED = 99\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = p.act(command{Action: "approve", Version: p.Version, Confirmed: true}); err == nil || !strings.Contains(err.Error(), "Python") {
		t.Fatal(err)
	}
	if got, _ := p.read("value.py"); got != original {
		t.Fatal("stale proof saved candidate")
	}
}

func TestPythonSuiteFailureLocation(t *testing.T) {
	proof := executionProof{Suite: &pythonSuiteResult{}}
	tests := []pythonSuiteTest{{"test_calc.Cases.test_bar", "fail", "test_calc.py", 2}, {"test_calc.Cases.test_foo", "pass", "../outside.py", 20}}
	if !proof.recordPythonTests(map[string]string{"test_calc.py": "# first\n# second\n"}, tests) || proof.Kind != "test" || proof.Suite.Tests[0].Line != 2 || proof.Suite.Tests[1].Path != "" {
		t.Fatal(proof)
	}
}
