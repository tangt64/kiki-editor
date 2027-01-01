package main

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A pending conversation belongs to an explicit review slot, not the archive
// of approved code. Only the process with the latest digest can update it.
type pendingReview struct {
	Hints    map[int]reviewHint `json:",omitempty"`
	Revision string
	Client   string
	Threads  map[int]*codeThread
}

var pendingConflict = errors.New("다른 창에서 검토를 변경했거나 보관 기간이 끝났습니다. 현재 창을 닫고 다시 복구하세요")

func (p *project) journalLock(slot int) (*os.File, error) {
	path, e := p.journalPath(slot)
	if e != nil {
		return nil, e
	}
	if p.root != nil && p.private == "" {
		if rel, err := filepath.Rel(p.root.Name(), path); err == nil && filepath.IsLocal(rel) {
			return nil, errors.New("프로젝트 외부의 설정 폴더를 사용하세요")
		}
	}
	until := time.Now().Add(3 * time.Second)
	for {
		lock, e := lockTUIRecovery(path + ".review.lock")
		if e == nil {
			return lock, nil
		}
		if time.Now().After(until) || os.IsPermission(e) {
			return nil, errors.New("검토 보관함 잠금 실패")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (p *project) activeJournal() (*os.File, error) {
	if p.savedDigest == "" {
		return nil, nil
	}
	f, e := p.journalLock(p.savedSlot)
	if e != nil {
		return nil, e
	}
	j, e := p.readJournal()
	if e != nil || j.Digest != p.savedDigest {
		f.Close()
		return nil, pendingConflict
	}
	return f, nil
}

func (p *project) attachPending(j *journal) error {
	if !p.PendingQA {
		return nil
	}
	if p.access != nil || !p.supportsCodeHistory() {
		return errors.New("로컬 편집 프로젝트에서만 문답을 보관할 수 있습니다")
	}
	for _, t := range p.codeThreads {
		if t == nil || t.sensitive() {
			return sensitiveHistory
		}
	}
	for _, c := range j.Changes {
		if historySensitive(c.Path, c.Base, c.Text) {
			return sensitiveHistory
		}
	}
	if historySensitive(j.Prompt, j.Feedback, j.Rules) {
		return sensitiveHistory
	}
	j.Draft = &pendingReview{Revision: rand.Text(), Client: p.historyClient(), Threads: p.codeThreads, Hints: p.ReviewHints}
	return nil
}

func (j *journal) pendingThreads(list []proposal) (map[int]*codeThread, error) {
	if j.Draft == nil {
		return nil, nil
	}
	valid := map[int]*codeThread{}
	for _, d := range list {
		for _, b := range d.Blocks {
			t, ok := j.Draft.Threads[b.ID]
			if !ok {
				continue
			}
			if t == nil || !t.validOrigin() || !t.SavedAt.IsZero() || t.ID == "" || t.Revision == "" || t.Block != b.ID || t.Path != d.Path || t.Line != b.At+1 || t.Before != strings.Join(b.Old, "") || t.After != strings.Join(b.New, "") || len(t.Turns) > 24 || t.sensitive() {
				return nil, staleThread
			}
			valid[b.ID] = t
		}
	}
	if len(valid) != len(j.Draft.Threads) {
		return nil, staleThread
	}
	return valid, nil
}

// Called with p.mu held. Never hold the slot lock during model I/O.
func (p *project) savePendingAnswer() error {
	if !p.PendingQA {
		return nil
	}
	f, e := p.activeJournal()
	if e != nil {
		return e
	}
	if f == nil {
		return pendingConflict
	}
	defer f.Close()
	return p.saveJournal(p.savedUntil)
}
