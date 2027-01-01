package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type reviewLocker struct {
	slot              int
	digest            string
	rows              []string
	pending, conflict bool
}

func (m *consoleUI) openLocker(slot int, startup bool) {
	p := m.p
	if p.access != nil || p.Remote != "" || p.ReadOnly || p.playOnly || m.recoveryPending {
		return
	}
	v, e := p.journalAction(command{Choice: "info", Slot: slot, Version: p.Version})
	if e != nil {
		m.note = e.Error()
		return
	}
	j := v.(journalInfo)
	if startup && (!j.Pending || j.From == "") {
		return
	}
	h := reviewLocker{slot: slot, digest: j.Digest, pending: j.Pending, conflict: j.Conflict}
	h.rows = []string{fmt.Sprintf("보관함 %d / 5   ·   ← → 보관함 선택", slot+1)}
	if j.Pending {
		h.rows = append(h.rows, fmt.Sprintf("승인 대기   %s   ·   문답 %d개   ·   %s까지", j.From, j.Turns, j.Expires.Local().Format("01/02 15:04")), j.Prompt)
		if j.Conflict {
			h.rows = append(h.rows, "원본 변경 · 복구 중단 · 아래는 현재 파일과 보관 후보의 비교입니다")
		}
		if !startup || j.Conflict {
			diff, err := p.journalAction(command{Choice: "compare", Confirmed: true, Text: j.Digest, Slot: slot, Version: p.Version})
			if err != nil {
				h.rows = append(h.rows, err.Error())
			} else {
				for _, d := range diff.([]proposal) {
					h.rows = append(h.rows, d.Path)
					for _, b := range d.Blocks {
						for _, line := range b.Old {
							h.rows = append(h.rows, "− "+strings.TrimSpace(line))
						}
						for _, line := range b.New {
							h.rows = append(h.rows, "+ "+strings.TrimSpace(line))
						}
					}
				}
			}
		}
		h.rows = append(h.rows, "복구 시 블록 선택 및 검사 판정을 초기화합니다. 자동 저장·전송 없음.")
	} else if len(p.Review) > 0 {
		h.rows = append(h.rows, "검토 후보와 문답·힌트를 개인 설정에 7일간 평문으로 저장합니다.", "승인 또는 폐기할 때 임시 문답을 지웁니다.", strings.Join(p.Paths, ", "))
	} else {
		h.rows = append(h.rows, "보관된 검토가 없습니다.")
	}
	m.locker = h
	m.openPanel("locker")
}

func (m *consoleUI) lockerKey(k tea.KeyMsg) {
	if k.Paste {
		return
	}
	p, h := m.p, &m.locker
	switch k.String() {
	case "esc":
		m.panel = ""
	case "left":
		m.openLocker((h.slot+4)%5, false)
	case "right":
		m.openLocker((h.slot+1)%5, false)
	case "f5":
		m.openLocker(h.slot, false)
	case "up":
		m.pick = max(0, m.pick-1)
	case "down":
		m.pick = min(len(h.rows)-1, m.pick+1)
	case "enter", "f2":
		save := k.Type == tea.KeyF2
		if m.anyDirty() {
			m.note = "편집 초안을 먼저 검토하세요"
			return
		}
		if save && (h.pending || len(p.Review) == 0 || p.PendingQA) {
			m.note = "새 검토를 빈 보관함에 저장하세요"
			return
		}
		if !save && (!h.pending || h.conflict || len(p.Review) > 0) {
			m.note = "다른 검토 또는 원본 변경을 먼저 확인하세요"
			return
		}
		c := command{Choice: "resume", Version: p.Version, Slot: h.slot, Text: h.digest, Confirmed: true}
		if save {
			c.Choice = "save"
			c.IncludeQA = true
			c.ID = 7
			c.Plan = []string{m.requirements}
		}
		if _, err := p.journalAction(c); err != nil {
			m.note = err.Error()
			return
		}
		m.panel = ""
		if save {
			m.note = "문답 보관 중 · F10 이어서 검토할 수 있게 종료"
			return
		}
		m.index, m.block, m.reviewFile, m.offset = 0, 0, 0, 0
		m.direct, m.compare, m.autoReview = false, false, false
		m.tabs = map[string]tuiTab{}
		for i, f := range p.Files {
			if f == p.Review[0].Path {
				m.index = i
				break
			}
		}
		m.load()
		m.requirements = p.savedRules
		m.note = "검토 복구 · F1 → F8 문답 · F7 재검토 · Ctrl+E 근거"
	}
}
