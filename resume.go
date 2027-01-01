package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"kiki-editor/internal/lab"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The scope comes exclusively from the host. Never accept it from a client.
func (p *project) scope() lab.Scope {
	if p.access != nil {
		return p.access.grant.Scope
	}
	root := p.root.Name()
	if real, e := filepath.EvalSymlinks(root); e == nil {
		root = real
	}
	identity := func(key, fallback string) string {
		if value := os.Getenv(key); value != "" {
			return value
		}
		return fallback
	}
	provider := "local"
	if p.Remote != "" {
		provider = "ssh/" + p.Remote
	}
	return lab.Scope{Provider: identity("KIKI_WORKSPACE_PROVIDER", provider), User: identity("KIKI_WORKSPACE_USER", "local"), Project: identity("KIKI_PROJECT_ID", root), Resource: identity("KIKI_RESOURCE_ID", root), Workspace: identity("KIKI_WORKSPACE_ID", "local") + "/" + filepath.Join(root, p.single)}
}
func storageDir() (string, error) {
	cfg, e := profilesPath()
	if e != nil {
		return "", e
	}
	dir := filepath.Join(filepath.Dir(cfg), "workspaces")
	return dir, os.MkdirAll(dir, 0700)
}
func (p *project) journalPath(slot int) (string, error) {
	var dir string
	var e error
	if p.private != "" {
		dir = filepath.Join(p.private, "workspaces")
		e = os.MkdirAll(dir, 0700)
	} else {
		dir, e = storageDir()
	}
	scope, _ := json.Marshal(p.scope())
	if slot != 0 {
		scope = append(scope, byte(slot))
	}
	return filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256(scope))), e
}

type journal struct {
	Turns                                              int               `json:",omitempty"`
	From                                               string            `json:",omitempty"`
	Draft                                              *pendingReview    `json:",omitempty"`
	SuiteScope                                         *pythonSuiteScope `json:",omitempty"`
	PreviousSuite                                      *executionProof   `json:",omitempty"`
	SuiteRuns                                          []*executionProof `json:",omitempty"`
	Execution                                          *executionProof   `json:"Execution,omitempty"`
	Scope                                              lab.Scope
	Expires                                            time.Time
	Prompt, Feedback, Candidate, Verification, Outcome string
	Plan                                               []string
	Step, Repairs                                      int
	Inputs, Changes                                    []change
	Audit                                              *assessment
	History                                            []reviewEntry
	Blocked                                            bool
	Digest, Rules                                      string
}

func (j journal) digest() string {
	j.Digest = ""
	b, _ := json.Marshal(j)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (p *project) readJournal() (journal, error) {
	return p.readSlot(p.savedSlot)
}
func (p *project) readSlot(slot int) (journal, error) {
	path, e := p.journalPath(slot)
	if e != nil {
		return journal{}, e
	}
	raw, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return journal{}, nil
	}
	if e != nil {
		return journal{}, e
	}
	var j journal
	if json.Unmarshal(raw, &j) != nil || j.Scope != p.scope() || j.Digest != j.digest() {
		return journal{}, errors.New("보관본이 변경되었습니다. 삭제 후 다시 보관하세요")
	}
	if !time.Now().Before(j.Expires) {
		return journal{}, os.Remove(path)
	}
	return j, nil
}
func (p *project) writeJournal(j journal) error {
	path, e := p.journalPath(p.savedSlot)
	if e != nil {
		return e
	}
	j.Digest = j.digest()
	b, _ := json.Marshal(j)
	for _, k := range []string{"KIKI_KEY", "KIKI_REVIEW_KEY"} {
		if secret := os.Getenv(k); len(secret) > 4 && strings.Contains(string(b), secret) {
			return errors.New("API 키가 포함된 내용은 보관할 수 없습니다")
		}
	}
	return p.savePrivate(path, j)
}
func (p *project) saveJournal(expires time.Time) error {
	if len(p.Review) == 0 {
		return errors.New("검토할 후보가 없습니다")
	}
	if e := p.validate(p.inputs); e != nil {
		return e
	}
	j := journal{Execution: p.Execution, Rules: p.savedRules, Scope: p.scope(), Expires: expires, Prompt: p.Prompt, Feedback: p.Feedback, Plan: p.Plan, Step: p.Step, Repairs: p.repairs, Inputs: p.inputs, Audit: p.Audit, History: p.History, Candidate: p.Candidate, Verification: p.Verification, Blocked: p.FailedReview || p.Audit != nil && p.Audit.Blocked}
	if p.suiteEnabled() {
		j.SuiteScope = p.SuiteScope
		j.PreviousSuite = p.SuitePrevious
		j.SuiteRuns = p.SuiteRuns
		if j.Execution == nil && p.RestoredSuite != nil {
			j.Execution = p.RestoredSuite
		}
	}
	for _, d := range p.Review {
		text, e := d.compose(false)
		if e != nil {
			return e
		}
		j.Changes = append(j.Changes, change{d.Path, d.Base, text})
	}
	if err := p.attachPending(&j); err != nil {
		return err
	}
	if e := p.writeJournal(j); e != nil {
		return e
	}
	p.savedUntil = expires
	p.savedDigest = j.digest()
	return nil
}

// Keep the last explicit checkpoint current only while its owner is active.
func (p *project) syncJournal(action string) error {
	lock, err := p.activeJournal()
	if err != nil {
		p.Result = err.Error()
		p.resetEvidence(false)
		return err
	}
	if lock != nil {
		defer lock.Close()
	}
	p.syncJournalLocked(action)
	return nil
}
func (p *project) syncJournalLocked(action string) {
	if p.savedDigest == "" {
		return
	}
	j, e := p.readJournal()
	if e == nil && j.Digest == p.savedDigest {
		if len(p.Review) > 0 {
			e = p.saveJournal(p.savedUntil)
		} else {
			if j.Draft != nil {
				path, err := p.journalPath(p.savedSlot)
				if err == nil {
					err = os.Remove(path)
				}
				if err != nil {
					p.Result += " · 임시 문답 삭제 실패"
				}
				p.savedDigest = ""
				return
			}
			j.Changes = nil
			j.Inputs = nil
			j.History = p.History
			j.Outcome = action
			e = p.writeJournal(j)
			p.savedDigest = ""
		}
	} else {
		e = errors.New("다른 세션의 보관본 변경")
	}
	if e != nil {
		if len(p.Review) == 0 {
			p.savedDigest = ""
		}
		p.Result += " · 보관본 동기화 실패. 프로젝트 메뉴에서 확인하세요."
	}
}

type journalInfo struct {
	journal
	Pending, Conflict bool
}

func (p *project) journalAction(c command) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.Slot < 0 || c.Slot > 4 || p.ReadOnly || p.Busy || c.Version != p.Version {
		return nil, errors.New("현재 작업 상태를 새로고침하세요")
	}
	lock, err := p.journalLock(c.Slot)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if c.Choice == "delete" && c.Confirmed {
		if old, err := p.readSlot(c.Slot); err == nil && old.Draft != nil && old.Digest != c.Text {
			return nil, pendingConflict
		}
		path, e := p.journalPath(c.Slot)
		if e != nil {
			return nil, e
		}
		if c.Slot == p.savedSlot && p.PendingQA && p.savedDigest != "" {
			return nil, errors.New("진행 중인 검토에서 폐기를 선택하세요")
		}
		if c.Slot == p.savedSlot {
			p.savedDigest = ""
		}
		e = os.Remove(path)
		if os.IsNotExist(e) {
			e = nil
		}
		return true, e
	}
	j, e := p.readSlot(c.Slot)
	if e != nil {
		return nil, e
	}
	if c.Choice == "compare" && c.Confirmed && j.Digest != "" && c.Text == j.Digest && len(j.Changes) > 0 {
		for _, d := range j.Changes {
			if !p.allowed[d.Path] {
				return nil, errors.New("대상 파일 접근 불가")
			}
		}
		if p.validate(j.Inputs) != nil {
			for i := range j.Changes {
				base, e := p.read(j.Changes[i].Path)
				if e != nil {
					return nil, e
				}
				j.Changes[i].Base = base
			}
		}
		return exactProposals(j.Changes), nil
	}
	if c.Choice == "info" {
		if !p.suiteEnabled() {
			j.SuiteScope = nil
			j.PreviousSuite = nil
			j.SuiteRuns = nil
			if j.Execution != nil && j.Execution.Suite != nil {
				j.Execution = nil
			}
		}
		pending := len(j.Changes) > 0
		conflict := pending && p.validate(j.Inputs) != nil
		j.Inputs = nil
		j.Changes = nil
		if j.Draft != nil {
			for _, t := range j.Draft.Threads {
				if t != nil {
					j.Turns += len(t.Turns)
				}
			}
			j.From = j.Draft.Client
			j.Draft = nil
		}
		return journalInfo{j, pending, conflict}, nil
	}
	if !c.Confirmed || c.Text != j.Digest {
		return nil, errors.New("보관본을 다시 확인하세요")
	}
	if c.Choice == "save" && (c.ID == 1 || c.ID == 7 || c.ID == 30) {
		if p.PendingQA && (c.Slot != p.savedSlot || !c.IncludeQA || p.savedDigest != j.Digest) {
			return nil, pendingConflict
		}
		oldQA := p.PendingQA
		p.PendingQA = c.IncludeQA
		oldSlot, oldRules := p.savedSlot, p.savedRules
		p.savedSlot = c.Slot
		p.savedRules = ""
		if len(c.Plan) > 0 {
			p.savedRules = c.Plan[0]
		}
		err := p.saveJournal(time.Now().Add(time.Duration(c.ID) * 24 * time.Hour))
		if err != nil {
			p.PendingQA = oldQA
			p.savedSlot, p.savedRules = oldSlot, oldRules
		}
		return true, err
	}
	if c.Choice != "resume" || len(j.Changes) == 0 || len(p.Plan) > p.Step || len(p.Review) > 0 || p.terminals > 0 {
		return nil, errors.New("기존 검토와 터미널을 먼저 종료하세요")
	}
	if e := p.validate(j.Inputs); e != nil {
		return nil, e
	}
	if e := p.validate(j.Changes); e != nil {
		return nil, e
	}
	list := exactProposals(j.Changes)
	if len(list) == 0 || j.Step < 0 || j.Step > len(j.Plan) {
		return nil, errors.New("복원할 수 없는 후보입니다")
	}
	if j.Draft != nil && (p.access != nil || !p.supportsCodeHistory()) {
		return nil, staleThread
	}
	threads, err := j.pendingThreads(list)
	if err != nil {
		return nil, err
	}
	hints, err := j.restoredHints(list)
	if err != nil {
		return nil, err
	}
	p.start(j.Inputs, list, j.Prompt, j.Feedback)
	p.ReviewHints = hints
	p.resetEvidence(false)
	p.Resumed = true
	p.PendingQA = j.Draft != nil
	p.codeThreads = threads
	p.Plan = j.Plan
	p.Step = j.Step
	p.repairs = j.Repairs
	p.History = j.History
	p.Audit = nil
	p.Verification = ""
	p.Saved = nil
	p.refreshReview()
	p.restorePythonSuite(j)
	p.FailedReview = j.Blocked
	if j.Blocked {
		p.failed = p.candidates()
	}
	p.savedSlot = c.Slot
	p.savedDigest = j.Digest
	p.savedUntil = j.Expires
	p.savedRules = j.Rules
	p.Version++
	p.record("복원 · 블록 재검토 필요")
	return true, nil
}
