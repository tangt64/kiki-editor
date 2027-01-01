package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const terminalGold = "#FFD34E"

func (m *consoleUI) highlight(line string) string {
	return syntaxWord.ReplaceAllStringFunc(line, func(word string) string {
		switch {
		case word[0] == '"':
			return m.tint(word, "#98D6A4")
		case word[0] == '/':
			return m.tint(word, "#858D9B")
		case word[0] >= '0' && word[0] <= '9':
			return m.tint(word, "#F2AC78")
		default:
			return m.tint(word, "#C6A6FD")
		}
	})
}

func (m *consoleUI) fit(s string) string {
	return ansi.Truncate(s, max(1, m.width-1), "…")
}
func (m *consoleUI) keyRow(actions []terminalAction) string {
	var row strings.Builder
	width := (m.width - 1) / max(1, len(actions))
	for _, a := range actions {
		name := strings.ToUpper(a.key)
		label := a.label
		gap := " "
		if width < 10 {
			gap = ""
			if short := map[string]string{"저장검토": "저장", "도움말": "도움", "최종확인": "최종", "AI요청": "AI", "AI검사": "검사", "재작성": "수정"}[label]; short != "" {
				label = short
			}
		}
		entry := m.tint(name, terminalGold) + gap + label
		row.WriteString(entry)
		row.WriteString(strings.Repeat(" ", max(1, width-ansi.StringWidth(entry))))
	}
	return m.fit(strings.TrimRight(row.String(), " "))
}
func (m *consoleUI) frame(body []string, status string) string {
	a := m.actions()
	split := min(6, len(a))
	if m.p.Final {
		split = 4
	}
	first, second := m.keyRow(a[:split]), m.keyRow(a[split:min(len(a), split+6)])
	if m.width < 55 && !m.p.Final {
		if len(m.p.Review) > 0 {
			first = m.keyRow(a[1:5])
			second = m.keyRow([]terminalAction{a[6], a[8], a[11], {"ctrl+p", "메뉴"}})
		} else {
			first = m.keyRow(a[:4])
			second = m.keyRow([]terminalAction{a[6], a[7], a[9], a[11]})
		}
	}
	if m.mode == "quit" || m.mode == "override" || m.mode == "discard" {
		first = m.tint("Y 확인    Esc 취소", terminalGold)
		second = "다른 키를 누르면 취소합니다"
	}
	return strings.Join(append(body, m.fit(strings.ReplaceAll(safeText(status), "\n", " ")), m.fit(first), m.fit(second)), "\n")
}
func (m *consoleUI) editorView() string {
	b := m.pad
	path := m.p.Files[m.index]
	state := "편집"
	if m.p.ReadOnly {
		state = "읽기 전용"
	} else if m.dirty() {
		state = "● 변경"
	}
	lang := detect(path, b.text)
	title := m.tint("KIKI", terminalGold) + "  " + state + "  " + safeText(path) + " · " + lang
	if len(m.tabs) > 0 {
		title += fmt.Sprintf(" · 열린 파일 %d", len(m.tabs)+1)
	}
	paint := func(line string) string {
		if lang == "text" {
			return line
		}
		return m.highlight(line)
	}
	rows := strings.Split(b.text, "\n")
	line := strings.Count(b.text[:b.pos], "\n")
	start, _ := b.bounds()
	prefix := expandLine(b.text[start:b.pos])
	col := ansi.StringWidth(prefix)
	height := max(1, m.height-4)
	b.top = max(0, min(line, max(b.top, line-height+1)))
	gutter := len(fmt.Sprint(len(rows))) + 2
	if m.hideNumbers || m.width < 24 {
		gutter = 0
	}
	available := max(3, m.width-gutter-1)
	b.left = max(0, min(col, max(b.left, col-available+3)))
	out := []string{m.fit(title)}
	for i := b.top; i < b.top+height; i++ {
		if i >= len(rows) {
			out = append(out, "")
			continue
		}
		number := ""
		if gutter > 0 {
			number = fmt.Sprintf("%*d  ", gutter-2, i+1)
			if i == line {
				number = m.tint(number, terminalGold)
			}
		}
		s := expandLine(rows[i])
		if i == line {
			// The cell cursor stays visible on monochrome terminals as well.
			tail := s[len(prefix):]
			left := ansi.TruncateLeft(prefix, b.left, "")
			s = paint(left) + m.tint("▏", terminalGold) + paint(ansi.Truncate(tail, available, "…"))
		} else {
			s = paint(ansi.Truncate(ansi.TruncateLeft(s, b.left, ""), available, "…"))
		}
		out = append(out, m.fit(number+s))
	}
	note := fmt.Sprintf("%d행 %d열", line+1, col+1)
	if m.note != "" {
		note += " · " + m.note
	} else if m.dirty() {
		note += " · F2 저장 검토"
	} else {
		note += " · " + m.p.Project
	}
	if m.mode == "quit" {
		note = m.note
	}
	return m.frame(out, note)
}
func (m *consoleUI) panelRows() []string {
	switch m.panel {
	case "hints":
		return m.hintRows()
	case "locker":
		return m.locker.rows
	case "recovery":
		return m.recoveryRows()
	case "git":
		return m.gitRows()
	case "git-diff":
		return strings.Split(m.gitDiff, "\n")
	case "tool-log":
		return strings.Split(m.toolLog, "\n")
	case "suite-catalog":
		rows := []string{}
		for _, test := range m.p.SuiteCatalog.Tests {
			mark := " "
			if m.suiteSelection[test.ID] {
				mark = "x"
			}
			rows = append(rows, fmt.Sprintf("[%s] %s · %s:%d", mark, test.Name, test.Path, test.Line))
		}
		return rows
	case "suite-runs":
		rows := []string{}
		for i, run := range m.p.SuiteRuns {
			mark := " "
			if m.suiteBefore == i {
				mark = "기준"
			}
			rows = append(rows, fmt.Sprintf("%s #%d · %s · %s", mark, i+1, run.CheckedAt.Local().Format("15:04:05"), run.Status))
		}
		if len(rows) == 0 {
			rows = append(rows, "저장된 검사 결과가 없습니다")
		}
		return rows
	case "suite-compare":
		return m.suiteComparison
	case "files":
		rows := []string{}
		for _, name := range m.filteredFiles() {
			mark := "  "
			if tab, ok := m.tabs[name]; ok {
				mark = "  열린 탭 "
				if tab.pad.text != tab.pad.original {
					mark = "● 초안 "
				}
			}
			if name == m.p.Files[m.index] {
				mark = "▶ 현재 "
				if m.dirty() {
					mark = "● 현재 "
				}
			}
			rows = append(rows, mark+name)
		}
		return rows
	case "scope":
		rows := []string{}
		for _, name := range m.p.Files {
			mark := "[ ] "
			if m.scope[name] {
				mark = "[x] "
			}
			rows = append(rows, mark+name)
		}
		return rows
	case "settings":
		on := func(ok bool) string {
			if ok {
				return "켜짐"
			}
			return "꺼짐"
		}
		return []string{"줄 번호 · " + on(!m.hideNumbers), "단색 · " + on(m.mono), "후보 변경마다 AI 검토 (모델 전송) · " + on(m.autoReview), "생성 모델 · " + m.p.Model, "모델 연결 검사 (코드 미전송)", "검토 모델 · " + m.p.Reviewer, "모델 주소 · " + hostSetting("KIKI_URL"), "API 키 · 숨김 입력 (세션)"}
	case "evidence":
		rows := []string{"AI 의견 · 미검사", "실행 근거 · 미검사"}
		if m.p.Audit != nil {
			rows[0] = "AI 의견 · 요구사항별 판정"
			for i, f := range m.p.Audit.Checks {
				rows = append(rows, fmt.Sprintf("%d. %s · %s", i+1, f.Status, f.Evidence))
				if run := m.p.Execution; run != nil && run.Suite != nil && run.Candidate == m.p.Candidate && i < len(m.p.Audit.Requirements) {
					rule := strings.TrimSpace(m.p.Audit.Requirements[i])
					start := strings.LastIndexByte(rule, '[')
					if start >= 0 && strings.HasSuffix(rule, "]") {
						name := rule[start+1 : len(rule)-1]
						if got := run.Tests[name]; got != "" {
							rows = append(rows, "   실행 · "+got+" · "+name)
							if (f.Status == "pass" && got == "fail") || (f.Status == "fail" && got == "pass") {
								rows = append(rows, "   AI 판단과 실행 결과 불일치")
							}
						}
					}
				}
			}
		}
		if m.p.Execution != nil && m.p.Execution.Candidate == m.p.Candidate {
			rows[1] = "실행 근거 · " + m.p.Execution.Status + " · " + m.p.Execution.Environment
		}
		if proof := m.p.RestoredSuite; proof != nil {
			rows = append(rows, "복구한 이전 실행 · "+proof.Status+" · 재실행 필요", strings.Join(proof.Suite.Files, ", "))
		}

		return rows
	case "help":
		return []string{"F4 직접 풀어보기 · 검토 중 힌트 / 직접 수정 / 재검사", "F5 검토 보관함 · 문답과 함께 보관 / 복구", "F6 Python 검사 및 이력 · 검토 중 -tools와 격리 작업자 필요", "F8 AI 이력 · 검토 중 F1 → F8 또는 Ctrl+J", "파일을 열면 바로 입력합니다.", "F2 검토 → 포함/제외 → F12 최종 확인", "최종 화면에서 F2로 승인 저장", "Ctrl+Z 실행 취소 · Ctrl+Y 다시 실행", "Ctrl+O 열기 · Ctrl+F 검색 · Ctrl+R 바꾸기", "Ctrl+S 검토 · Ctrl+T AI · Ctrl+Q 종료", "Ctrl+P 메뉴 · Esc 뒤로", "빌드·실행·셸은 -tools가 필요합니다."}
	case "menu":
		var rows []string
		for _, a := range m.actions() {
			rows = append(rows, fmt.Sprintf("%-8s %s", strings.ToUpper(a.key), a.label))
		}
		return rows
	}
	return nil
}
func (m *consoleUI) panelView() string {
	heading := map[string]string{"hints": "직접 풀어보기", "locker": "검토 보관함", "files": "파일 열기", "find": "검색", "replace": "한 곳 바꾸기", "help": "도움말", "settings": "설정 · 이번 세션", "menu": "작업 메뉴", "evidence": "검토 근거"}[m.panel]
	if label := map[string]string{"recovery": "세션 복구", "git": "Git 상태", "git-diff": "Git 변경 비교 · " + m.gitCommand, "tool-log": "빌드 · 실행 로그"}[m.panel]; label != "" {
		heading = label
	}
	if m.panel == "scope" {
		heading = "AI 전송 파일 선택"
	}
	if m.panel == "file-filter" {
		heading = "파일 검색"
	}
	if m.panel == "model-key" {
		heading = "API 키 · 세션 입력"
	}
	switch m.panel {
	case "suite-catalog":
		heading = "pytest 테스트 목록"
	case "suite-runs":
		heading = "Python 검사 이력"
	case "suite-compare":
		heading = "Python 검사 결과 비교"
	case "tool-log":
		if m.suiteLog {
			heading = "Python 검사 결과"
		}
	}
	title := m.tint("KIKI  "+heading, terminalGold)
	h := max(1, m.height-3)
	rows := m.panelRows()
	hint := "↑↓ 이동   Enter 선택   Esc 뒤로"
	switch m.panel {
	case "hints":
		hint = "F2 힌트   F3 직접 수정   F6 격리 검사   ↑↓ 이동   Esc 닫기"
	case "locker":
		hint = "Enter 검토 복구   F5 새로고침·비교   ← → 보관함   Esc 닫기"
		if len(m.p.Review) > 0 && !m.locker.pending {
			hint = "F2 문답과 함께 보관   ← → 보관함   Esc 닫기"
		}
	case "recovery":
		hint = "Enter 복구 · D 폐기 · F10 종료"
	case "git":
		hint = "Enter 변경 비교 · F6 스테이징 비교·커밋 · Esc 닫기"
	case "git-diff":
		hint = "↑↓ 검토 · Enter 작업 확인 · Esc 닫기"
	case "tool-log":
		hint = "↑↓ 로그 · Enter 오류 위치 · Esc 닫기"
		if m.suiteLog {
			hint = "↑↓ 이동 · Enter 실패 위치 · F4 검사 범위 · F5 검사 이력 · Esc 닫기"
		}
	case "suite-catalog":
		hint = "Space 선택 · F2 선택 실행 · F6 전체 실행 · F4 범위 · F5 이력 · Esc 닫기"
	case "suite-runs":
		hint = "↑↓ 이동 · F3 기준 지정 · F2 비교 · Esc 닫기"
	case "suite-compare":
		hint = "↑↓ 결과 이동 · Esc 검사 이력"
	}
	if m.panel == "model-key" {
		rows = []string{strings.Repeat("*", min(len(m.secretInput), max(1, m.width-8))) + "▏"}
		hint = "F2 적용 · Esc 취소"
	}
	if m.panel == "files" {
		hint = "Enter 열기  Ctrl+N 파일  Ctrl+D 폴더  Ctrl+R 이름  Ctrl+F 검색"
	}
	if m.panel == "scope" {
		hint = "Space 선택 · Enter 적용 · F3 뒤로"
	}
	if m.panel == "file-filter" {
		rows = []string{m.fileFilter + "▏"}
		hint = "Enter 검색 · Esc 취소"
	}
	if m.panel == "help" {
		hint = "Esc 뒤로"
	}
	if m.panel == "find" || m.panel == "replace" {
		value := m.query
		hint = "Enter 검색   Esc 취소"
		if m.panel == "replace" {
			value = m.replacement
			hint = "Enter 바꾸기   Esc 취소"
		}
		s := safeText(value)
		rows = []string{ansi.TruncateLeft(s, max(0, ansi.StringWidth(s)-max(1, m.width-6)), "") + "▏"}
	}
	top := max(0, min(m.pick-h/2, len(rows)-h))
	out := []string{m.fit(title)}
	for i := top; i < top+h; i++ {
		s := ""
		if i < len(rows) {
			s = "  " + strings.ReplaceAll(safeText(rows[i]), "\n", " ")
			if i == m.pick && m.panel != "help" {
				s = m.tint("> "+s[2:], terminalGold)
			}
			if m.panel == "git-diff" {
				if strings.HasPrefix(rows[i], "+") {
					s = m.tint(s, "#86DBB3")
				}
				if strings.HasPrefix(rows[i], "-") {
					s = m.tint(s, "#FF999B")
				}
			}
		}
		out = append(out, m.fit(s))
	}
	return strings.Join(append(out, m.fit(safeText(m.note)), m.fit(hint)), "\n")
}

func (m *consoleUI) diffView(d proposal, h block) string {
	if m.compare {
		s, _ := d.selected()
		return "변경 후보 · F8 블록 비교\n" + s
	}
	state := map[string]string{"keep": "포함", "exclude": "제외", "": "미결정"}[h.Decision]
	var out strings.Builder
	fmt.Fprintf(&out, "@@ %d행 · %s @@\n", h.At+1, state)
	base := lines(d.Base)
	write := func(mark string, v []string) {
		for _, s := range v {
			s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
			fmt.Fprintf(&out, "%s %s\n", mark, s)
		}
	}
	write(" ", base[max(0, h.At-1):h.At])
	write("-", h.Old)
	write("+", h.New)
	end := h.At + len(h.Old)
	write(" ", base[end:min(end+1, len(base))])
	return out.String()
}
