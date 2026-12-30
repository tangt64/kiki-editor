package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type tuiRecovery struct {
	Expires            time.Time
	Active             string
	Drafts, Candidates []change
	Blocked            bool
	Prompt             string
}

func (m *consoleUI) enableRecovery() {
	if m.p.ReadOnly || m.p.Remote != "" || m.p.access != nil {
		return
	}
	path, e := m.p.journalPath(0)
	if e != nil {
		m.note = "복구 경로 확인 실패"
		return
	}
	m.recoveryPath = path + ".tui"
	if rel, e := filepath.Rel(m.p.root.Name(), m.recoveryPath); e == nil && filepath.IsLocal(rel) {
		m.recoveryPath = ""
		m.note = "작업공간 외부의 사용자 복구 경로가 필요합니다"
		return
	}
	m.recoveryLock, e = lockTUIRecovery(m.recoveryPath + ".lock")
	if e != nil {
		m.recoveryPath = ""
		m.note = "다른 세션이 복구 보관본을 사용 중입니다"
		return
	}
	raw, e := os.ReadFile(m.recoveryPath)
	if os.IsNotExist(e) {
		m.openLocker(0, true)
		return
	}
	if e != nil || len(raw) > 8<<20 || json.Unmarshal(raw, &m.recovery) != nil {
		m.recoveryPending = true
		m.panel = "recovery"
		m.note = "복구 보관본을 읽을 수 없습니다"
		return
	}
	if !time.Now().Before(m.recovery.Expires) {
		_ = os.Remove(m.recoveryPath)
		return
	}
	m.recoveryPending = true
	m.panel = "recovery"
	m.note = "Enter 복구 · D 폐기 확인 · F10 종료"
}
func (m *consoleUI) checkpoint() {
	if m.recoveryPath == "" || m.recoveryPending || m.mode == "busy" || m.discardRecovery {
		return
	}
	j := tuiRecovery{}
	if len(m.p.Files) > 0 {
		j.Active = m.p.Files[m.index]
	}
	add := func(path, base string, pad *terminalBuffer) {
		if pad != nil && pad.text != pad.original {
			j.Drafts = append(j.Drafts, change{path, base, pad.text})
		}
	}
	for _, name := range m.p.Files {
		if tab, ok := m.tabs[name]; ok {
			add(name, tab.base, tab.pad)
		}
	}
	if j.Active != "" {
		add(j.Active, m.base, m.pad)
	}
	for _, d := range m.p.Review {
		if m.p.PendingQA {
			break
		}
		text, e := d.compose(false)
		if e != nil {
			return
		}
		j.Candidates = append(j.Candidates, change{d.Path, d.Base, text})
	}
	j.Blocked = m.p.Audit != nil && m.p.Audit.Blocked || m.p.FailedReview
	if !m.p.PendingQA {
		j.Prompt = m.p.Prompt
	}
	if len(j.Drafts)+len(j.Candidates) == 0 {
		_ = os.Remove(m.recoveryPath)
		m.recoveryDigest = [32]byte{}
		return
	}
	raw, e := json.Marshal(j)
	if e != nil || len(raw) > 8<<20 {
		return
	}
	for _, key := range []string{"KIKI_KEY", "KIKI_REVIEW_KEY"} {
		secret := os.Getenv(key)
		if len(secret) <= 4 {
			continue
		}
		contains := strings.Contains(j.Prompt, secret)
		for _, d := range append(slices.Clone(j.Drafts), j.Candidates...) {
			contains = contains || strings.Contains(d.Base, secret) || strings.Contains(d.Text, secret)
		}
		if contains {
			m.note = "API 키 포함 내용의 자동 복구를 생략했습니다"
			return
		}
	}
	digest := sha256.Sum256(raw)
	if digest == m.recoveryDigest {
		return
	}
	j.Expires = time.Now().Add(7 * 24 * time.Hour)
	if e = writeSettings(m.recoveryPath, j); e != nil {
		m.note = "초안 보관 실패"
		return
	}
	m.recoveryDigest = digest
}
func (m *consoleUI) restoreRecovery() error {
	j := m.recovery
	if len(j.Drafts)+len(j.Candidates) == 0 {
		return errors.New("복구할 내용이 없습니다")
	}
	if e := m.p.validate(j.Drafts); e != nil {
		return e
	}
	if e := m.p.validate(j.Candidates); e != nil {
		return e
	}
	for _, d := range j.Drafts {
		if !valid(d.Text) {
			return errors.New("복구 초안 형식 오류")
		}
	}
	if len(j.Candidates) > 0 {
		if e := m.p.act(command{Action: "edit", Version: m.p.Version, Changes: j.Candidates}); e != nil {
			return e
		}
		m.p.Prompt = j.Prompt
		m.p.refreshReview()
		if j.Blocked {
			m.p.failed = m.p.candidates()
			m.p.FailedReview = true
		}
	}
	if i := slices.Index(m.p.Files, j.Active); i >= 0 {
		m.index = i
		m.load()
	}
	for _, d := range j.Drafts {
		pad := newBuffer(d.Base)
		pad.text = d.Text
		pad.pos = len(d.Text)
		if d.Path == m.p.Files[m.index] {
			m.pad = pad
			m.base = d.Base
		} else {
			m.tabs[d.Path] = tuiTab{d.Base, pad}
		}
	}
	m.direct = len(j.Candidates) == 1 && len(j.Drafts) > 0 && j.Candidates[0].Path == m.p.Files[m.index] && m.dirty()
	m.reviewFile = 0
	m.block = 0
	m.recoveryPending = false
	m.panel = ""
	m.note = "복구 완료 · AI 판정과 모든 변경 블록 재검토"
	return nil
}
func (m *consoleUI) recoveryRows() []string {
	rows := []string{fmt.Sprintf("미저장 초안 %d개 · 검토 후보 %d개", len(m.recovery.Drafts), len(m.recovery.Candidates))}
	for _, d := range m.recovery.Drafts {
		rows = append(rows, "초안 · "+d.Path)
	}
	for _, d := range m.recovery.Candidates {
		rows = append(rows, "검토 · "+d.Path)
	}
	return rows
}
func (m *consoleUI) removeRecovery() {
	if m.recoveryPath != "" {
		_ = os.Remove(m.recoveryPath)
	}
	m.recoveryPending = false
	m.discardRecovery = true
}
