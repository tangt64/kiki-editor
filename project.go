package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type command struct {
	RetryFormat, ReviewProgress, FreshReview bool
	PythonCases                              string
	PythonTests                              []string
	IncludeQA                                bool
	Days                                     int
	Backup                                   *codeBackup
	Thread, ThreadRevision                   string
	Slot                                     int
	Settings                                 options
	buildOptions
	Lang                       string
	Modes                      map[string]string
	Override, Confirmed        bool
	Line, Column               int
	Action, Path, Text, Choice string
	ID, Version                int
	Changes                    []change

	Paths, Plan []string
	Bases       map[string]string
}
type snapshot struct {
	PythonCheck               bool
	PythonSuite               bool
	SharedPythonSuite         bool
	SuiteScope                *pythonSuiteScope
	RestoredSuite             *executionProof
	SuitePrevious             *executionProof
	SuiteCatalog              *pythonSuiteCatalog
	SuiteRuns                 []*executionProof
	NativeDesktop             bool
	DesktopRecovery           bool
	DesktopRecoveryConflict   bool
	ReviewHints               map[int]reviewHint
	PendingQA, Resumed        bool
	StorageLimit, StorageUsed int64
	Beta, PreviewRun          bool
	Generation                int
	Preferences               preferences
	ReadOnly                  bool
	Remote                    string
	ReviewState
	FailedReview                                           bool
	Tools                                                  toolsInfo
	Project, Branch, Model, Test, Prompt, Feedback, Result string
	Version                                                int
	Plan                                                   []string
	Step                                                   int
	Files, Paths                                           []string
	Git, Saved                                             map[string]string
	Review                                                 []proposal
	Final, Checkpoint, Busy                                bool
}
type project struct {
	client                  string
	codeThreads             map[int]*codeThread
	intake                  *fileIntake
	playOnly                bool
	savedSlot               int
	private                 string
	access                  *accessSession
	savedDigest, savedRules string
	savedUntil              time.Time
	links                   map[string]*sshLink
	auditSequence           int
	terminals               int
	suggestion              *shellSuggestion
	mu                      sync.Mutex
	cancel                  context.CancelFunc
	repairs                 int
	failed                  map[string]string
	snapshot
	root               *os.Root
	single             string
	allowed            map[string]bool
	checkpoint, inputs []change
}

func newProject(path string, tests bool) (*project, error) {
	return openProject(path, tests, &project{})
}
func openProject(path string, tests bool, p *project) (*project, error) {
	path, e := filepath.Abs(path)
	if e != nil {
		return nil, e
	}
	info, e := os.Stat(path)
	if e != nil {
		return nil, e
	}
	p.ReadOnly = *readOnly
	p.Remote = *remoteLabel
	if *tunnel && strings.HasPrefix(p.Remote, "lab-") && terminalTarget.MatchString(p.Remote) {
		cfg, err := profilesPath()
		if err != nil {
			return nil, err
		}
		p.private = filepath.Join(filepath.Dir(cfg), "labs", p.Remote)
	}
	if !info.IsDir() {
		p.single = filepath.Base(path)
		path = filepath.Dir(path)
	}
	p.root, e = os.OpenRoot(path)
	if e != nil {
		return nil, e
	}
	p.Project = filepath.Base(path)
	p.loadSettings()
	if tests {
		p.Test = "go test ."
	}
	if e = p.scan(); e != nil {
		p.root.Close()
		return nil, e
	}
	return p, nil
}

func (p *project) scan() error {
	files := []string{}
	if p.single != "" {
		if _, e := source(p.root, p.single); e != nil {
			return e
		}
		files = append(files, p.single)
	} else {
		err := fs.WalkDir(p.root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == "." {
					return err
				}
				return nil
			}
			if path == "." {
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || slices.Contains([]string{"node_modules", "build", "dist", "vendor", "target"}, d.Name()) {
					return fs.SkipDir
				}
				if _, err := p.root.Stat(path + "/bin/go.exe"); err == nil {
					return fs.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") || !d.Type().IsRegular() {
				return nil
			}
			if _, err := source(p.root, path); err == nil {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	p.Files = files
	p.allowed = map[string]bool{}
	for _, f := range files {
		p.allowed[f] = true
	}
	p.git()
	return nil
}

func (p *project) git() {
	if p.access != nil {
		p.Git = map[string]string{}
		return
	}
	run := func(args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)...)
		cmd.Dir = p.root.Name()
		cmd.Env = (toolsInfo{}).environment()
		out, _ := cmd.Output()
		return string(out)
	}
	p.Branch = strings.TrimSpace(run("branch", "--show-current"))
	p.Git = map[string]string{}
	if p.Branch == "" && strings.TrimSpace(run("rev-parse", "--is-inside-work-tree")) != "true" {
		return
	}
	path := "."
	if p.single != "" {
		path = p.single
	}
	prefix := strings.TrimSpace(run("rev-parse", "--show-prefix"))
	for _, line := range strings.Split(run("status", "--porcelain=v1", "-z", "--no-renames", "-uall", "--", path), "\x00") {
		if len(line) < 4 {
			continue
		}
		name := strings.TrimPrefix(line[3:], prefix)
		if p.allowed[name] {
			p.Git[name] = strings.TrimSpace(line[:2])
		}
	}
}

func (p *project) read(path string) (string, error) {
	if !p.allowed[path] {
		return "", errors.New("프로젝트 파일을 선택하세요")
	}
	return source(p.root, path)
}

func (p *project) validate(inputs []change) error {
	seen := map[string]bool{}
	for _, c := range inputs {
		if !p.allowed[c.Path] || seen[c.Path] {
			return errors.New("파일 선택 오류")
		}
		seen[c.Path] = true
		if e := verify(p.root, c); e != nil {
			return e
		}
	}
	return nil
}

func (p *project) start(inputs []change, list []proposal, prompt, feedback string) {
	p.ReviewHints = nil
	p.SuiteScope, p.RestoredSuite, p.SuitePrevious, p.SuiteCatalog = nil, nil, nil, nil
	p.SuiteRuns = nil
	p.Resumed = false
	p.failed = nil
	p.codeThreads = nil
	p.Review = list
	p.inputs = inputs
	p.Prompt = prompt
	p.Feedback = feedback
	p.Result = ""
	p.Paths = nil
	for _, c := range inputs {
		p.Paths = append(p.Paths, c.Path)
	}
	p.Final = false
}

func (p *project) end(msg string) {
	p.Resumed = false
	p.ReviewHints = nil
	p.PendingQA = false
	p.SuiteScope, p.RestoredSuite, p.SuitePrevious, p.SuiteCatalog = nil, nil, nil, nil
	p.SuiteRuns = nil
	p.Final = false
	p.failed = nil
	p.codeThreads = nil
	p.Review = nil
	p.inputs = nil
	p.Paths = nil
	p.Result = msg
}

func (p *project) allowedAction(c command) error {
	if p.ReadOnly {
		return errors.New("읽기 전용 작업공간")
	}
	if p.Busy {
		return errors.New("이미 작업 중입니다")
	}
	if c.Version != p.Version {
		return errors.New("세션이 변경되었습니다. 새로고침하세요")
	}
	if len(p.Review) > 0 {
		if c.Action == "reject" || c.Action == "revise" {
			return nil
		}
		if p.Final && (slices.Contains([]string{"back", "approve"}, c.Action) || c.Action == "rewrite" && c.Choice == "repair") {
			return nil
		}
		if !p.Final && slices.Contains([]string{"decide", "final", "rewrite"}, c.Action) {
			return nil
		}
		return errors.New("현재 변경 검토를 먼저 완료하세요")
	}
	if len(p.Plan) > p.Step {
		if c.Action == "next" || c.Action == "abandon" || c.Action == "test" {
			return nil
		}
		return errors.New("진행 중인 계획을 먼저 완료하거나 종료하세요")
	}
	if slices.Contains([]string{"edit", "ask", "restore", "test"}, c.Action) {
		return nil
	}
	return errors.New("허용되지 않은 단계입니다")
}

// Called under mu. Never accept replacement text as part of an approval.
func (p *project) act(c command) error {
	if e := p.allowedAction(c); e != nil {
		return e
	}
	lock, err := p.activeJournal()
	if err != nil {
		if c.Action != "reject" {
			return err
		}
		// A stale window may close its own copy, never the newer review.
		p.savedDigest = ""
	}
	if lock != nil {
		defer lock.Close()
	}
	p.Saved = nil
	switch c.Action {
	case "abandon":
		p.Plan = nil
		p.Step = 0
		p.end("계획을 종료했습니다.")
	case "edit", "restore":
		inputs := c.Changes
		if c.Action == "restore" {
			inputs = p.checkpoint
		}
		if e := p.validate(inputs); e != nil {
			return e
		}
		var list []proposal
		var e error
		if c.Action == "restore" {
			// Restore exact bytes, including mixed endings.
			list = exactProposals(inputs)
			if len(list) == 0 {
				return errors.New("복원할 체크포인트가 없습니다")
			}
		} else {
			list, e = propose(inputs)
			if e != nil {
				return e
			}
		}
		p.Plan = nil
		p.Step = 0
		p.repairs = 0
		p.start(inputs, list, "", "")
	case "reject":
		p.record("폐기")
		p.Plan = nil
		p.Step = 0
		p.end("변경을 폐기했습니다.")
	case "revise":
		if err := p.revise(c); err != nil {
			return err
		}
	case "decide":
		if c.Choice != "keep" && c.Choice != "exclude" {
			return errors.New("검토 결정 오류")
		}
		found := false
		for _, d := range p.Review {
			for i, h := range d.Blocks {
				if h.ID == c.ID {
					d.Blocks[i].Decision = c.Choice
					found = true
				}
			}
		}
		if !found {
			return errors.New("블록을 찾을 수 없습니다")
		}
		p.refreshReview()
		p.record(fmt.Sprintf("블록 %d · %s", c.ID+1, map[string]string{"keep": "포함", "exclude": "제외"}[c.Choice]))
	case "final":
		if _, e := result(p.Review); e != nil {
			return e
		}
		p.Final = true
	case "back":
		p.Final = false
	case "approve":
		if p.Execution != nil && p.Execution.Candidate == p.Candidate && p.Execution.Suite != nil {
			run := p.Execution.Suite
			job := pythonJob{Runner: run.Runner}
			_, err := p.configurePythonJob(&job)
			if err != nil || job.ProfileDigest != run.ProfileDigest || p.validateSuite(run.bases) != nil {
				return errors.New("Python 검사 파일 또는 프로필 변경 · 다시 검사하세요")
			}
		}
		if p.savedDigest != "" {
			j, e := p.readJournal()
			if e != nil || j.Digest != p.savedDigest {
				return errors.New("보관본 변경 또는 만료 · 현재 후보를 다시 보관하거나 폐기하세요")
			}
		}
		if p.Audit != nil && p.Audit.Blocked && !c.Override {
			return errors.New("리뷰 문제를 확인하고 예외 승인하세요")
		}
		changes, e := result(p.Review)
		if e != nil {
			return e
		}
		if e = p.validate(p.inputs); e != nil {
			return e
		}
		if p.access != nil && !p.access.permit(c) {
			return errors.New("승인 권한 만료")
		}
		outcome := "승인"
		if c.Override {
			outcome = "예외 승인"
		}
		saveErr, auditErr := p.approveFiles(changes, outcome)
		if saveErr != nil {
			return saveErr
		}
		p.checkpoint = inverse(changes)
		if c.Override {
			p.record("예외 승인")
		} else {
			p.record("승인")
		}
		p.Checkpoint = true
		p.Saved = map[string]string{}
		for _, c := range changes {
			p.Saved[c.Path] = c.Text
		}
		if p.Step < len(p.Plan) {
			p.Step++
		}
		paths := p.Paths
		historyErr := p.archiveCodeThreads(changes, outcome)
		p.end(fmt.Sprintf("%d개 파일 저장 완료", len(changes)))
		if historyErr != nil {
			if errors.Is(historyErr, sensitiveHistory) {
				p.Result += " · 민감 정보 감지로 AI 이력 저장 생략"
			} else {
				p.Result += " · AI 코드 이력 저장 실패"
			}
		}
		if p.Step < len(p.Plan) {
			p.Paths = paths
		}
		if auditErr != nil {
			p.Result += " · 승인 결과 기록 실패"
		}
		p.git()
	default:
		return errors.New("장시간 작업은 별도 실행하세요")
	}
	p.FailedReview = p.failed != nil && maps.Equal(p.failed, p.candidates())
	p.refreshReview()
	p.Version++
	p.syncJournalLocked(c.Action)
	return nil
}

func (p *project) prepare(c command) ([]change, string, string, error) {
	if strings.TrimSpace(c.Text) == "" {
		return nil, "", "", errors.New("요청을 입력하세요")
	}
	if c.Action == "rewrite" {
		inputs := slices.Clone(p.inputs)
		if err := p.validate(inputs); err != nil {
			return nil, "", "", err
		}
		for i, in := range inputs {
			inputs[i].Text = in.Base
			for _, d := range p.Review {
				if in.Path == d.Path {
					inputs[i].Text, _ = d.selected()
				}
			}
		}
		return inputs, p.Prompt, c.Text, nil
	}
	if len(c.Paths) < 1 || len(c.Paths) > 16 {
		return nil, "", "", errors.New("1~16개 파일을 선택하세요")
	}
	inputs := []change{}
	for _, path := range c.Paths {
		text, e := p.read(path)
		if e != nil {
			return nil, "", "", e
		}
		if base, ok := c.Bases[path]; ok && base != text {
			return nil, "", "", errors.New("외부 변경 감지")
		}
		inputs = append(inputs, change{path, text, ""})
	}
	return inputs, c.Text, "", p.validate(inputs)
}

func (p *project) generate(ctx context.Context, c command, send func(token) error) error {
	p.mu.Lock()
	if e := p.allowedAction(c); e != nil {
		p.mu.Unlock()
		return e
	}
	if c.Action == "rewrite" && c.Choice == "repair" && p.repairs >= 3 {
		p.mu.Unlock()
		return errors.New("오류 수정은 단계당 3회까지 가능합니다")
	}
	if c.Action == "next" {
		c.Paths = p.Paths
		c.Text = p.Plan[p.Step]
	}
	if c.Action == "ask" {
		for _, v := range c.Plan {
			if strings.TrimSpace(v) == "" {
				p.mu.Unlock()
				return errors.New("빈 계획 단계")
			}
		}
	}
	inputs, prompt, feedback, e := p.prepare(c)
	if e != nil {
		p.mu.Unlock()
		return e
	}
	modelPrompt := prompt
	modelPrompt, e = p.conversationPrompt(c, inputs, modelPrompt)
	if e != nil {
		p.mu.Unlock()
		return e
	}
	events := p.historyEvents(c)
	p.Busy = true
	p.mu.Unlock()
	list, e := generate(p.modelContext(ctx), inputs, modelPrompt, feedback, send)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Busy = false
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = p.validate(inputs); e != nil {
		return e
	}
	lock, err := p.activeJournal()
	if err != nil {
		return err
	}
	if lock != nil {
		defer lock.Close()
	}
	if c.Action == "ask" {
		p.Plan = append([]string{prompt}, c.Plan...)
		p.Step = 0
	}
	if c.Action != "rewrite" {
		p.repairs = 0
	} else if c.Choice == "repair" {
		p.repairs++
	}
	if c.Action == "rewrite" {
		p.resetEvidence(true)
	}
	p.Generation++
	p.start(inputs, list, prompt, feedback)
	p.beginCodeThreads()
	for _, t := range p.codeThreads {
		t.Events = slices.Clone(events)
	}
	p.refreshReview()
	if c.Action == "rewrite" {
		p.record("재작성")
	} else {
		p.record("생성")
	}
	p.Saved = nil
	p.FailedReview = p.failed != nil && maps.Equal(p.failed, p.candidates())
	p.Version++
	p.syncJournalLocked(c.Action)
	return nil
}

type cappedLog struct{ bytes.Buffer }

func (l *cappedLog) Write(b []byte) (int, error) {
	n := len(b)
	if l.Len() < 65536 {
		l.Buffer.Write(b[:min(n, 65536-l.Len())])
	}
	return n, nil
}

func (p *project) test(ctx context.Context, c command) (string, error) {
	p.mu.Lock()
	if e := p.allowedAction(c); e != nil {
		p.mu.Unlock()
		return "", e
	}
	if p.Test == "" {
		p.mu.Unlock()
		return "", errors.New("실행 옵션 -test-go가 필요합니다")
	}
	p.Busy = true
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.Busy = false; p.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", ".")
	cmd.Dir = p.root.Name()
	cmd.WaitDelay = 2 * time.Second
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "KIKI_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	var log cappedLog
	cmd.Stdout = &log
	cmd.Stderr = &log
	err := cmd.Run()
	msg := "PASS"
	if err != nil {
		msg = "FAIL · " + err.Error()
	}
	if log.Len() >= 65536 {
		msg += " (로그 생략)"
	}
	return "$ go test .\n" + log.String() + "\n" + msg, nil
}
