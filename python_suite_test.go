package main

import (
	"context"
	"encoding/json"
	"kiki-editor/internal/lab"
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
	tests := []pythonSuiteTest{{"test_calc.Cases.test_bar", "fail", "test_calc.py", 2, ""}, {"test_calc.Cases.test_foo", "pass", "../outside.py", 20, ""}}
	if !proof.recordPythonTests(map[string]string{"test_calc.py": "# first\n# second\n"}, tests) || proof.Kind != "test" || proof.Suite.Tests[0].Line != 2 || proof.Suite.Tests[1].Path != "" {
		t.Fatal(proof)
	}
}

func TestSharedPythonSuitePermission(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := &accessSession{ctx: ctx, pythonSuite: true, grant: lab.Grant{
		Scope:       lab.Scope{Provider: "shared", User: "tester", Project: "demo", Resource: "r", Workspace: "w"},
		ExpiresAt:   time.Now().Add(time.Minute),
		Permissions: map[lab.Action]bool{lab.Read: true, lab.Propose: true, lab.Verify: true},
	}}
	c := command{Action: "pythonSuite"}
	if !s.permit(c) || !s.permit(command{Action: "pythonScope"}) {
		t.Fatal("granted shared project was denied")
	}
	s.pythonSuite = false
	if s.permit(c) {
		t.Fatal("executed without project consent")
	}
	s.pythonSuite = true
	delete(s.grant.Permissions, lab.Verify)
	if s.permit(c) {
		t.Fatal("executed without verify permission")
	}
	s.grant.Permissions[lab.Verify] = true
	s.trial = &trialAccount{}
	if s.permit(c) {
		t.Fatal("executed for a trial account")
	}
	s.trial = nil
	s.portal = &portalSession{}
	if s.permit(c) {
		t.Fatal("executed for a portal session")
	}
	s.portal = nil
	cancel()
	if s.permit(c) {
		t.Fatal("executed after session cancellation")
	}
}

func TestPythonSuiteRecoveryKeepsProofHistorical(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_PYTHON_QUEUE", t.TempDir())
	const source = "def value():\n    return 1\n"
	const candidate = "def value():\n    return 2\n"
	for name, text := range map[string]string{"value.py": source, "test_value.py": "# test\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	open := func() *project {
		p, err := newProject(dir, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.root.Close() })
		p.Tools.Enabled = true
		return p
	}
	p := open()
	if err := p.act(command{Action: "edit", Changes: []change{{"value.py", source, candidate}}}); err != nil {
		t.Fatal(err)
	}
	paths := []string{"value.py", "test_value.py"}
	if _, err := p.savePythonScope(command{Confirmed: true, Choice: p.Candidate, Version: p.Version, Paths: paths, Mode: "pytest"}); err != nil {
		t.Fatal(err)
	}
	job, _, err := p.planPythonSuite(paths)
	if err != nil {
		t.Fatal(err)
	}
	job.Runner = "pytest"
	p.Execution = &executionProof{Candidate: p.Candidate, Status: "previous pass",
		Suite: &pythonSuiteResult{Files: paths, Runner: job.Runner, InputDigest: pythonInputDigest(job)}}
	if _, err := p.journalAction(command{Choice: "save", Version: p.Version, ID: 7, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	for _, changed := range []bool{false, true} {
		if changed {
			if err := os.WriteFile(filepath.Join(dir, "test_value.py"), []byte("# changed\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		next := open()
		j, err := next.readJournal()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = next.journalAction(command{Choice: "resume", Text: j.Digest, Confirmed: true}); err != nil {
			t.Fatal(err)
		}
		if next.Execution != nil || next.Audit != nil || next.SuiteScope == nil || next.SuiteScope.Runner != "pytest" ||
			next.RestoredSuite == nil || next.RestoredSuite.Suite.InputsChanged != changed {
			t.Fatalf("restored active=%v scope=%v historical=%v", next.Execution, next.SuiteScope, next.RestoredSuite)
		}
	}
}

func TestPythonPinnedProfileAndCaseSelection(t *testing.T) {
	b := filepath.Join(t.TempDir(), "pytest-profiles.json")
	image := strings.Repeat("a", 64)
	data := map[string]pythonProfile{
		"project-a": {Image: image, Packages: map[string]string{"pytest": "8.4.2", "pluggy": "1.7.0"}},
		"project-b": {Image: strings.Repeat("b", 64), Packages: map[string]string{"pytest": "8.4.2"}},
	}
	save := func() {
		buf, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(b, buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	t.Setenv("KIKI_PYTEST_PROFILES", b)
	t.Setenv("KIKI_PYTEST_PROFILE", "project-b")
	p := &project{access: &accessSession{pytestProfile: "project-a"}}
	p.Candidate = "candidate-a"
	job := pythonJob{Runner: "pytest", Files: map[string]string{"test_demo.py": "def test_value():\n    pass\n"}}
	profile, err := p.configurePythonJob(&job)
	if err != nil || profile.Image != image || job.Profile != "project-a" || !matchesPythonImage(profile, image) || matchesPythonImage(profile, data["project-b"].Image) {
		t.Fatal(profile, job.Profile, err)
	}
	id := strings.Repeat("1", 32)
	two := strings.Repeat("2", 32)
	tests := []pythonSuiteTest{{Name: "test_demo.test_value", ID: id, Path: "test_demo.py", Line: 1}, {Name: "test_demo.test_second", ID: two, Path: "test_demo.py", Line: 2}}
	if !validPythonCatalog(tests, job.Files) {
		t.Fatal("valid catalog rejected")
	}
	bad := append([]pythonSuiteTest(nil), tests...)
	bad[1].Path = "../outside.py"
	if validPythonCatalog(bad, job.Files) {
		t.Fatal("out-of-scope test location accepted")
	}
	p.SuiteCatalog = &pythonSuiteCatalog{Candidate: p.Candidate, Digest: pythonInputDigest(job), Tests: tests}
	if err = p.selectPythonTests(&job, []string{id}); err != nil || !matchesPythonSelection(job.Selected, tests[:1]) || matchesPythonSelection(job.Selected, tests) {
		t.Fatal(job.Selected, err)
	}
	if err = p.selectPythonTests(&job, []string{id, id}); err == nil {
		t.Fatal("duplicate IDs accepted")
	}
	job.Files["test_demo.py"] += "\n# changed"
	if err = p.selectPythonTests(&job, []string{id}); err == nil {
		t.Fatal("stale collection accepted")
	}
	job.Files["test_demo.py"] = "def test_value():\n    pass\n"
	data["project-a"].Packages["pluggy"] = "1.8.0"
	save()
	_, err = p.configurePythonJob(&job)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.selectPythonTests(&job, []string{id}); err == nil {
		t.Fatal("changed profile accepted an old collection")
	}
}

func TestPythonSuiteRunHistory(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_PYTHON_QUEUE", t.TempDir())
	t.Setenv("KIKI_PYTEST_PROFILE", "")
	dir := t.TempDir()
	const original = "def value():\n    return 0\n"
	for name, source := range map[string]string{"value.py": original, "test_value.py": "# test\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	open := func() *project {
		p, err := newProject(dir, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.root.Close() })
		p.Tools.Enabled = true
		return p
	}
	p := open()
	if err := p.act(command{Action: "edit", Changes: []change{{"value.py", original, strings.Replace(original, "0", "1", 1)}}}); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	epoch := time.Now().UTC()
	for i := range maxSuiteRuns + 2 {
		proof := &executionProof{Candidate: p.Candidate, CheckedAt: epoch.Add(time.Duration(i) * time.Second),
			Suite: &pythonSuiteResult{Runner: "pytest", Files: []string{"value.py", "test_value.py"},
				Selected: []string{id}, bases: []change{{Path: "value.py", Base: original}},
				Tests: []pythonSuiteTest{{ID: id, Name: "test_value.test_first", Status: "pass"}}}}
		p.rememberSuiteRun(proof)
		p.Execution = proof
	}
	p.rememberSuiteRun(&executionProof{Suite: &pythonSuiteResult{Runner: "pytest"}})
	if len(p.SuiteRuns) != maxSuiteRuns || !p.SuiteRuns[0].CheckedAt.Equal(epoch.Add(2*time.Second)) ||
		p.SuiteRuns[0].Suite.bases != nil || len(p.Execution.Suite.bases) != 1 {
		t.Fatal("history must retain only bounded result data")
	}
	if _, err := p.journalAction(command{Choice: "save", Version: p.Version, ID: 7, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	next := open()
	j, err := next.readJournal()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := next.journalAction(command{Choice: "resume", Text: j.Digest, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if len(next.SuiteRuns) != maxSuiteRuns || next.Execution != nil || next.SuiteCatalog != nil ||
		next.SuiteScope == nil || len(next.SuiteScope.Selected) != 1 || next.SuiteScope.Selected[0] != id {
		t.Fatal("restored history must preserve selection without creating active proof")
	}
}

func TestTUISuiteComparisonUsesCaseID(t *testing.T) {
	first := pythonSuiteTest{ID: "one", Name: "test_value.test_value__case_1", Status: "fail"}
	second := pythonSuiteTest{ID: "two", Name: first.Name, Status: "pass"}
	fixed := first
	fixed.Name, fixed.Status = "test_value.test_value__case_2", "pass"
	before := &executionProof{Suite: &pythonSuiteResult{Runner: "pytest", Tests: []pythonSuiteTest{first}}}
	after := &executionProof{Suite: &pythonSuiteResult{Runner: "pytest", Tests: []pythonSuiteTest{second, fixed}}}
	rows := strings.Join(suiteComparisonRows(before, after, 1, 3), "\n")
	if !strings.Contains(rows, first.Name+" · 실패 → 통과") || !strings.Contains(rows, second.Name+" · 미실행 → 통과") {
		t.Fatal(rows)
	}
}
