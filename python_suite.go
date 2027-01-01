package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type pythonSuiteTest struct {
	Name, Status, Path string
	Line               int
	ID                 string `json:",omitempty"`
}

type pythonSuiteScope struct {
	Files    []string
	Runner   string
	Selected []string `json:",omitempty"`
}

type pythonSuiteResult struct {
	Files         []string
	Tests         []pythonSuiteTest
	ElapsedMS     int64
	HintTest      string
	Runner        string            `json:",omitempty"`
	InputDigest   string            `json:",omitempty"`
	InputsChanged bool              `json:",omitempty"`
	Selected      []string          `json:",omitempty"`
	Profile       string            `json:",omitempty"`
	Image         string            `json:",omitempty"`
	Packages      map[string]string `json:",omitempty"`
	ProfileDigest string            `json:",omitempty"`
	bases         []change
}

var suitePath = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*/)*[A-Za-z_][A-Za-z0-9_]*\.py$`)
var suiteName = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+){1,15}$`)

func (p *project) suiteEnabled() bool {
	if p.root == nil || p.single != "" || p.Remote != "" || p.ReadOnly || *tunnel || !filepath.IsAbs(os.Getenv("KIKI_PYTHON_QUEUE")) {
		return false
	}
	if p.access != nil {
		return p.access.permit(command{Action: "pythonSuite"}) && (p.access.currentGrant == nil || p.access.currentGrant())
	}
	return p.Tools.Enabled
}

func (p *project) validateSuite(bases []change) error {
	for _, input := range bases {
		current, err := p.read(input.Path)
		if err != nil || current != input.Base {
			return errors.New("Python 검사 범위의 파일이 변경되었습니다")
		}
	}
	return nil
}

func (p *project) planPythonSuite(paths []string) (pythonJob, []change, error) {
	job := pythonJob{Files: make(map[string]string)}
	if len(paths) == 0 || len(paths) > 16 {
		return job, nil, errors.New("Python 파일을 1~16개 선택하세요")
	}
	var bases []change
	size, testFiles := 0, 0
	for _, path := range paths {
		if _, dup := job.Files[path]; dup || len(path) > 200 || !suitePath.MatchString(path) {
			return job, nil, errors.New("중복 없이 Python 모듈 경로를 선택하세요")
		}
		base, err := p.read(path)
		if err != nil {
			return job, nil, err
		}
		bases = append(bases, change{Path: path, Base: base})
		job.Files[path] = base
		if strings.HasPrefix(filepath.Base(path), "test_") || strings.HasSuffix(path, "_test.py") {
			testFiles++
		}
	}
	if testFiles == 0 {
		return job, nil, errors.New("test_*.py 또는 *_test.py 파일을 선택하세요")
	}
	for _, draft := range p.Review {
		if _, included := job.Files[draft.Path]; !included {
			if strings.HasSuffix(strings.ToLower(draft.Path), ".py") {
				return job, nil, errors.New("검토 중인 Python 파일을 모두 선택하세요")
			}
			continue
		}
		candidate, err := draft.selected()
		if err != nil {
			return job, nil, err
		}
		job.Files[draft.Path] = candidate
	}
	for _, content := range job.Files {
		size += len(content)
		if size > 128<<10 {
			return job, nil, errors.New("Python 검사 파일 합계는 128 KiB까지입니다")
		}
	}
	return job, bases, nil
}

func (p *project) runPythonSuite(ctx context.Context, c command) (snapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.suiteEnabled() || !c.Confirmed || p.Busy || p.terminals > 0 || len(p.Review) == 0 ||
		p.Candidate == "" || p.Candidate != c.Choice || p.Version != c.Version {
		return snapshot{}, errors.New("검사 동의, 작업공간 권한과 현재 후보를 확인하세요")
	}
	if err := p.validate(p.inputs); err != nil {
		return snapshot{}, err
	}
	journal, err := p.activeJournal()
	if err != nil {
		return snapshot{}, err
	}
	if journal != nil {
		journal.Close()
	}
	job, bases, err := p.planPythonSuite(c.Paths)
	if err != nil {
		return snapshot{}, err
	}
	job.Runner, err = pythonRunner(c.Mode)
	if err != nil {
		return snapshot{}, err
	}
	profile, err := p.configurePythonJob(&job)
	if err != nil {
		return snapshot{}, err
	}
	job.Collect = c.Action == "pythonCollect"
	if job.Collect && job.Runner != "pytest" {
		return snapshot{}, errors.New("테스트 목록은 pytest에서 수집할 수 있습니다")
	}
	if err := p.selectPythonTests(&job, c.PythonTests); err != nil {
		return snapshot{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	p.Busy, p.cancel = true, cancel
	p.mu.Unlock()
	started := time.Now()
	reply, err := pythonDispatch(ctx, os.Getenv("KIKI_PYTHON_QUEUE"), job)
	p.mu.Lock()
	p.Busy, p.cancel = false, nil
	latest := pythonJob{Runner: job.Runner}
	_, profileErr := p.configurePythonJob(&latest)
	if profileErr != nil || latest.ProfileDigest != job.ProfileDigest || !p.suiteEnabled() || c.Version != p.Version || c.Choice != p.Candidate || p.validate(p.inputs) != nil || p.validateSuite(bases) != nil {
		return snapshot{}, errors.New("검사 중 파일 또는 후보 변경 · 다시 검사하세요")
	}
	if job.Collect {
		if err != nil || reply.Error != "" || !matchesPythonImage(profile, reply.Image) || !validPythonCatalog(reply.Tests, job.Files) {
			return snapshot{}, errors.New("pytest 목록 수집 실패 · 이미지·의존성 잠금, 파일 및 가져오기 구문을 확인하세요")
		}
		p.SuiteCatalog = &pythonSuiteCatalog{Candidate: p.Candidate, Digest: pythonInputDigest(job), Files: c.Paths, Tests: reply.Tests}
		return p.snapshot, nil
	}
	p.SuiteScope = &pythonSuiteScope{Files: c.Paths, Runner: job.Runner, Selected: job.Selected}
	proof := &executionProof{Candidate: c.Choice, Environment: "Python " + job.Runner + " · Podman", CheckedAt: time.Now().UTC(),
		Tests: map[string]string{}, Suite: &pythonSuiteResult{Files: c.Paths, Runner: job.Runner, InputDigest: pythonInputDigest(job), ElapsedMS: time.Since(started).Milliseconds(), bases: bases, Selected: job.Selected, Profile: job.Profile, ProfileDigest: job.ProfileDigest, Image: reply.Image}}
	if profile != nil && matchesPythonImage(profile, reply.Image) {
		proof.Suite.Packages = profile.Packages
	}
	failed := true
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		proof.Kind, proof.Status = "cancelled", "검사 중지 · 결과 미확인"
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || reply.Error == "timeout":
		proof.Kind, proof.Status = "timeout", "Python 테스트 시간 초과"
	case reply.Error == "pytest_unavailable":
		proof.Kind, proof.Status = "environment", "pytest 이미지가 설정되지 않았습니다"
	case err != nil || reply.Error == "environment":
		proof.Kind, proof.Status = "environment", "Python 격리 환경 오류 · 결과 미확인"
	case reply.Error == "profile" || !matchesPythonImage(profile, reply.Image):
		proof.Kind, proof.Status = "environment", "pytest 이미지 또는 의존성 잠금 불일치 · 실행 미확인"
	case reply.Error != "" || !matchesPythonSelection(job.Selected, reply.Tests) || !proof.recordPythonTests(job.Files, reply.Tests):
		proof.Kind, proof.Status = "build", "Python 테스트 결과 없음 · 선택한 파일과 가져오기 구문을 확인하세요"
	default:
		failed = proof.Kind != "completed"
		if len(job.Selected) > 0 {
			proof.Status += " · 선택 실행"
		}
	}
	for _, prior := range []*executionProof{p.Execution, p.LastExecution, p.RestoredSuite} {
		if prior != nil && prior.Suite != nil && len(prior.Suite.Tests) > 0 {
			p.SuitePrevious = prior
			break
		}
	}
	p.rememberSuiteRun(proof)
	if err := p.applyVerification(proof, failed); err != nil {
		return snapshot{}, err
	}
	return p.snapshot, nil
}

const maxSuiteRuns = 10

func (p *project) rememberSuiteRun(proof *executionProof) {
	if proof == nil || proof.Suite == nil || len(proof.Suite.Tests) == 0 {
		return
	}
	// The history stores results only. Live approval checks retain their own source bases.
	run := *proof.Suite
	run.bases = nil
	p.SuiteRuns = append(p.SuiteRuns, &executionProof{Candidate: proof.Candidate, Kind: proof.Kind,
		Status: proof.Status, CheckedAt: proof.CheckedAt, Suite: &run})
	if len(p.SuiteRuns) > maxSuiteRuns {
		p.SuiteRuns = slices.Clone(p.SuiteRuns[len(p.SuiteRuns)-maxSuiteRuns:])
	}
}

func (x *executionProof) recordPythonTests(files map[string]string, tests []pythonSuiteTest) bool {
	if len(tests) == 0 || len(tests) > 64 {
		return false
	}
	seen := make(map[string]string)
	passed, failed, skipped := 0, 0, 0
	for i, test := range tests {
		if len(test.Name) > 256 || !suiteName.MatchString(test.Name) || seen[test.Name] != "" {
			return false
		}
		switch test.Status {
		case "pass":
			passed++
		case "fail":
			failed++
		case "skip":
			skipped++
		default:
			return false
		}
		seen[test.Name] = test.Status
		content, exists := files[test.Path]
		if !exists || test.Line < 1 || test.Line > strings.Count(content, "\n")+1 {
			tests[i].Path, tests[i].Line = "", 0
		}
	}
	x.Tests, x.Suite.Tests = seen, tests
	for _, test := range tests {
		if test.Status == "fail" && !historySensitive(test.Name) && (x.Suite.HintTest == "" || test.Name < x.Suite.HintTest) {
			x.Suite.HintTest = test.Name
		}
	}
	runner, _ := pythonRunner(x.Suite.Runner)
	x.Status = fmt.Sprintf("Python %s · 통과 %d · 실패 %d · 건너뜀 %d", runner, passed, failed, skipped)
	x.Kind = "completed"
	if failed > 0 {
		x.Kind = "test"
	} else if passed == 0 {
		x.Kind = "build"
	}
	return true
}

func pythonRunner(mode string) (string, error) {
	switch mode {
	case "", "unittest":
		return "unittest", nil
	case "pytest":
		return mode, nil
	default:
		return "", errors.New("unittest 또는 pytest를 선택하세요")
	}
}

func pythonInputDigest(job pythonJob) string {
	job.Selected, job.Collect = nil, false
	input, _ := json.Marshal(job)
	return fmt.Sprintf("%x", sha256.Sum256(input))
}

func (p *project) savePythonScope(c command) (snapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.suiteEnabled() || p.Busy || !c.Confirmed || p.Candidate == "" || c.Choice != p.Candidate || p.Version != c.Version {
		return snapshot{}, errors.New("현재 검토와 테스트 권한을 확인하세요")
	}
	runner, err := pythonRunner(c.Mode)
	if err != nil {
		return snapshot{}, err
	}
	job, _, err := p.planPythonSuite(c.Paths)
	if err != nil {
		return snapshot{}, err
	}
	job.Runner = runner
	if _, err := p.configurePythonJob(&job); err != nil {
		return snapshot{}, err
	}
	if err := p.selectPythonTests(&job, c.PythonTests); err != nil {
		return snapshot{}, err
	}
	lock, err := p.activeJournal()
	if err != nil {
		return snapshot{}, err
	}
	if lock != nil {
		defer lock.Close()
	}
	p.SuiteScope = &pythonSuiteScope{Files: c.Paths, Runner: runner, Selected: job.Selected}
	p.syncJournalLocked("pythonScope")
	return p.snapshot, nil
}

func (p *project) restorePythonSuite(j journal) {
	if !p.suiteEnabled() {
		return
	}
	p.SuitePrevious = j.PreviousSuite
	p.SuiteRuns = nil
	if len(j.SuiteRuns) == 0 {
		p.rememberSuiteRun(j.PreviousSuite)
		p.rememberSuiteRun(j.Execution)
	} else {
		for _, run := range j.SuiteRuns {
			p.rememberSuiteRun(run)
		}
	}
	scope := j.SuiteScope
	if scope == nil && j.Execution != nil && j.Execution.Suite != nil {
		scope = &pythonSuiteScope{Files: j.Execution.Suite.Files, Runner: j.Execution.Suite.Runner, Selected: j.Execution.Suite.Selected}
	}
	if scope != nil {
		runner, err := pythonRunner(scope.Runner)
		if err == nil {
			p.SuiteScope = &pythonSuiteScope{Files: scope.Files, Runner: runner, Selected: scope.Selected}
		}
	}
	if j.Execution == nil || j.Execution.Suite == nil {
		return
	}
	proof, run := *j.Execution, *j.Execution.Suite
	proof.Suite = &run
	run.bases = nil
	job, _, err := p.planPythonSuite(run.Files)
	runner, runnerErr := pythonRunner(run.Runner)
	job.Runner = runner
	_, profileErr := p.configurePythonJob(&job)
	run.InputsChanged = err != nil || runnerErr != nil || profileErr != nil || proof.Candidate != p.Candidate || run.InputDigest == "" || run.InputDigest != pythonInputDigest(job)
	p.RestoredSuite = &proof
}
