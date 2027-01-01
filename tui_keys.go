package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *consoleUI) inputMode() bool {
	switch m.mode {
	case "", "busy", "override", "quit", "discard":
		return false
	}
	return true
}
func (m *consoleUI) dirty() bool { return m.pad != nil && m.pad.text != m.pad.original }

type terminalAction struct{ key, label string }

func (m *consoleUI) actions() []terminalAction {
	if m.p.Final {
		return []terminalAction{{"f1", "도움말"}, {"f2", "전체 저장"}, {"f3", "다시 검토"}, {"f4", "이전 파일"}, {"f5", "다음 파일"}, {"f7", "AI 검사"}, {"f9", "폐기"}, {"f10", "종료"}, {"esc", "뒤로"}, {"v", "격리 검사"}, {"ctrl+e", "검토 근거"}, {"ctrl+j", "AI 이력"}}
	}
	if len(m.p.Review) > 0 {
		rewrite := "재작성"
		if m.direct {
			rewrite = "직접수정"
		}
		return []terminalAction{
			{"f1", "도움말"}, {"f2", "포함"}, {"f3", "제외"}, {"f4", "이전"}, {"f5", "다음"}, {"f6", rewrite},
			{"f7", "AI검사"}, {"f8", "비교"}, {"f9", "폐기"}, {"f10", "종료"}, {"f11", "설정"}, {"f12", "최종확인"},
			{"v", "격리 검사"}, {"esc", "뒤로"}, {"ctrl+e", "검토 근거"}, {"ctrl+j", "AI 이력"},
		}
	}
	label := "AI이력"
	if m.dirty() {
		label = "검토"
	}
	return []terminalAction{
		{"f1", "도움말"}, {"f2", "저장검토"}, {"f3", "열기"}, {"f4", "검색"}, {"f5", "실행"}, {"f6", "빌드"},
		{"f7", "AI요청"}, {"f8", label}, {"f9", "셸"}, {"f10", "종료"}, {"f11", "설정"}, {"f12", "메뉴"},
		{"ctrl+z", "실행 취소"}, {"ctrl+y", "다시 실행"}, {"ctrl+r", "바꾸기"}, {"ctrl+l", "다음 열린 파일"}, {"test", "테스트"}, {"ctrl+b", "Git 관리"}, {"ctrl+e", "실행 로그"},
	}
}

func (m *consoleUI) openPanel(name string) {
	m.panel = name
	m.suiteLog = false
	m.pick = 0
	m.note = ""
	if name == "files" {
		m.fileFilter = ""
		m.pick = m.index
	}
	if name == "find" {
		m.query = ""
	}
}

func (m *consoleUI) panelKey(key tea.KeyMsg) string {
	k := key.String()
	if m.panel == "model-key" {
		switch key.Type {
		case tea.KeyEsc:
			m.secretInput = ""
			m.panel = "settings"
		case tea.KeyF2:
			os.Setenv("KIKI_KEY", m.secretInput)
			m.secretInput = ""
			m.panel = "settings"
			m.note = "현재 세션 키 적용 완료"
		case tea.KeyBackspace, tea.KeyCtrlH:
			_, n := utf8.DecodeLastRuneInString(m.secretInput)
			m.secretInput = m.secretInput[:len(m.secretInput)-n]
		default:
			s := typed(key)
			if len(m.secretInput)+len(s) <= 2048 && !strings.ContainsAny(s, "\r\n\x00") {
				m.secretInput += s
			}
		}
		return ""
	}
	if key.Type == tea.KeyEsc {
		if len(m.p.Files) == 0 {
			m.panel = "files"
			return ""
		}
		m.panel = ""
		m.note = ""
		return ""
	}
	if m.panel == "git" && k == "f6" {
		m.gitShowDiff(true)
		return ""
	}
	if m.panel == "files" {
		switch k {
		case "ctrl+n", "ctrl+d", "ctrl+r":
			if m.p.ReadOnly || m.p.Remote != "" || m.p.single != "" || m.anyDirty() {
				m.note = "로컬 프로젝트에서 초안을 먼저 저장하세요"
				return ""
			}
			mode := map[string]string{"ctrl+n": "new-file", "ctrl+d": "new-folder", "ctrl+r": "rename-file"}[k]
			value := ""
			if mode == "rename-file" {
				if len(m.filteredFiles()) == 0 {
					return ""
				}
				m.renameFrom = m.filteredFiles()[m.pick]
				value = m.renameFrom
			}
			m.panel = ""
			m.edit(mode, value)
			return ""
		case "ctrl+f":
			m.panel = "file-filter"
			m.fileFilter = ""
			m.pick = 0
			return ""
		}
	}
	if m.panel == "file-filter" {
		switch key.Type {
		case tea.KeyEnter:
			m.panel = "files"
			m.pick = 0
		case tea.KeyBackspace, tea.KeyCtrlH:
			_, n := utf8.DecodeLastRuneInString(m.fileFilter)
			m.fileFilter = m.fileFilter[:len(m.fileFilter)-n]
		default:
			m.fileFilter += strings.ReplaceAll(typed(key), "\n", "")
		}
		return ""
	}
	if m.panel == "find" || m.panel == "replace" {
		target := &m.query
		if m.panel == "replace" {
			target = &m.replacement
		}
		switch key.Type {
		case tea.KeyBackspace, tea.KeyCtrlH:
			_, n := utf8.DecodeLastRuneInString(*target)
			*target = (*target)[:len(*target)-n]
		case tea.KeyEnter, tea.KeyF4:
			if m.panel == "replace" {
				if m.query != "" && strings.HasPrefix(m.pad.text[m.pad.pos:], m.query) {
					m.note = m.pad.change(m.pad.pos, m.pad.pos+len(m.query), m.replacement)
				}
				m.panel = ""
			} else if m.pad.find(m.query, false) {
				m.panel = ""
				m.note = "F4 다음 일치 · Ctrl+R 바꾸기"
			} else {
				m.note = "일치하는 문자열이 없습니다"
			}
		default:
			s := strings.ReplaceAll(typed(key), "\n", "")
			if len(*target)+len(s) <= 1024 {
				*target += s
			}
		}
		return ""
	}
	if m.panel == "help" && key.Type == tea.KeyF5 && !key.Paste {
		m.openLocker(m.p.savedSlot, false)
		return ""
	}
	if m.panel == "help" && key.Type == tea.KeyF8 {
		m.showHistory("")
		return ""
	}
	if m.panel == "help" {
		if k == "enter" || k == "f1" {
			m.panel = ""
		}
		return ""
	}
	count := len(m.panelRows())
	if count == 0 {
		return ""
	}
	switch k {
	case "up":
		m.pick = (m.pick + count - 1) % count
	case "down":
		m.pick = (m.pick + 1) % count
	case "home":
		m.pick = 0
	case "end":
		m.pick = count - 1
	case "pgup":
		m.pick = max(0, m.pick-max(1, m.height-4))
	case "pgdown":
		m.pick = min(count-1, m.pick+max(1, m.height-4))
	case "enter":
		switch m.panel {
		case "settings":
			if m.pick == 0 {
				m.hideNumbers = !m.hideNumbers
			} else if m.pick == 1 {
				m.mono = !m.mono
			} else if m.pick == 2 {
				m.autoReview = !m.autoReview
			} else if m.pick == 3 {
				if !m.modelEditable() {
					return ""
				}
				m.panel = ""
				m.edit("model-name", m.p.Model)
			} else if m.pick == 4 {
				m.panel = ""
				m.edit("model-check", "")
			} else if m.pick == 5 {
				if !m.modelEditable() {
					return ""
				}
				m.panel = ""
				m.edit("reviewer-name", m.p.Reviewer)
			} else if m.pick == 6 {
				if !m.modelEditable() {
					return ""
				}
				m.panel = ""
				m.edit("model-endpoint", "")
			} else if m.pick == 7 {
				if !m.modelEditable() {
					return ""
				}
				m.secretInput = ""
				m.panel = "model-key"
			}
		case "files":
			m.switchFile(m.filteredFiles()[m.pick])
		case "menu":
			m.panel = ""
			return m.actions()[m.pick].key
		case "git":
			m.gitShowDiff(false)
		case "git-diff":
			m.panel = ""
			if m.gitCommand == "commit" {
				m.edit("git-commit", "")
			} else {
				m.edit("git-confirm", "")
			}
		case "tool-log":
			rows := m.panelRows()
			if !m.jumpSuiteFailure(rows[m.pick]) && !m.jumpDiagnostic(rows[m.pick]) {
				m.note = "이 줄에는 이동 가능한 원본 위치가 없습니다"
			}
		}
	}
	return ""
}

// Return only commands understood by the shared review and tools dispatcher.
// Printable input in the editor is always data, even when pasted as "f10".
func (m *consoleUI) route(key tea.KeyMsg) string {
	k := key.String()
	pending := len(m.p.Review) > 0
	if m.panel != "" {
		if k == "f10" && m.panel != "model-key" {
			m.panel = ""
			return "q"
		}
		k = m.panelKey(key)
		if k == "" {
			return ""
		}
	} else if key.Type == tea.KeyRunes {
		if !pending {
			m.note = m.pad.key(key, m.height-4, m.p.ReadOnly)
			return ""
		}
		if key.Paste || len(key.Runes) != 1 {
			return ""
		}
	}
	switch k {
	case "ctrl+j":
		m.showHistory("")
		return ""
	case "ctrl+g", "f1":
		m.openPanel("help")
		return ""
	case "f11":
		m.openPanel("settings")
		return ""
	case "ctrl+p":
		m.openPanel("menu")
		return ""
	case "ctrl+c", "ctrl+q", "f10":
		return "q"
	}
	if pending {
		switch k {
		case "ctrl+e":
			m.openPanel("evidence")
			return ""
		case "f9", "x":
			m.mode = "discard"
			m.note = "변경 폐기 Y / 취소 Esc"
			return ""
		case "f7":
			return "a"
		case "f6", "w":
			if m.direct {
				if m.p.Final {
					return "esc"
				}
				return "resume"
			}
			return "w"
		}
		if m.p.Final {
			switch k {
			case "f4":
				m.moveReview(-1)
				m.offset = 0
				return ""
			case "f5":
				m.moveReview(1)
				m.offset = 0
				return ""
			case "f2", "ctrl+s":
				return "s"
			case "f3":
				return "esc"
			case "up":
				return "pgup"
			case "down":
				return "pgdown"
			}
		} else {
			switch k {
			case "f2":
				return "y"
			case "f3":
				return "n"
			case "f4":
				return "["
			case "f5":
				return "]"
			case "f8":
				m.compare = !m.compare
				m.offset = 0
				return ""
			case "f12":
				return "enter"
			case "esc":
				if m.direct {
					return "resume"
				}
				m.note = "F9 폐기 · 검토 중에는 원본이 유지됩니다"
				return ""
			}
		}
		return k
	}
	switch k {
	case "ctrl+b":
		m.gitRefresh()
	case "ctrl+e":
		m.openPanel("tool-log")
	case "ctrl+l":
		for i := 1; i < len(m.p.Files); i++ {
			name := m.p.Files[(m.index+i)%len(m.p.Files)]
			if _, ok := m.tabs[name]; ok {
				m.switchFile(name)
				break
			}
		}
	case "f3", "ctrl+o":
		m.openPanel("files")
	case "f4", "ctrl+f":
		if k == "f4" && m.query != "" && strings.HasPrefix(m.pad.text[m.pad.pos:], m.query) {
			m.pad.find(m.query, true)
			m.note = "F4 다음 · Ctrl+F 새 검색 · Ctrl+R 바꾸기"
		} else {
			m.openPanel("find")
		}
	case "f12", "esc":
		m.openPanel("menu")
	case "ctrl+r":
		if m.p.ReadOnly {
			m.note = "읽기 전용"
			break
		}
		if m.query == "" || !strings.HasPrefix(m.pad.text[m.pad.pos:], m.query) {
			m.openPanel("find")
			break
		}
		m.replacement = ""
		m.openPanel("replace")
	case "f2", "ctrl+s", "f8":
		if k == "f8" && !m.dirty() {
			m.showHistory("")
			return ""
		}
		if m.p.ReadOnly {
			m.note = "읽기 전용"
			break
		}
		if !m.dirty() {
			m.note = "검토할 변경이 없습니다"
			break
		}
		c := command{Action: "edit", Version: m.p.Version, Changes: []change{{m.p.Files[m.index], m.base, m.pad.text}}}
		if e := m.p.act(c); e != nil {
			m.note = e.Error()
			break
		}
		m.block = 0
		m.offset = 0
		m.direct = true
		m.note = ""
	case "f5", "f6", "f7", "ctrl+t", "f9", "test":
		if m.p.ReadOnly {
			m.note = "읽기 전용"
			break
		}
		if m.anyDirty() {
			m.note = "F2로 초안을 먼저 검토하세요"
			break
		}
		return map[string]string{"f5": "r", "f6": "b", "f7": "i", "ctrl+t": "i", "f9": "!", "test": "t"}[k]
	case "ctrl+z", "ctrl+y":
		if !m.p.ReadOnly {
			m.pad.history(k == "ctrl+z")
			m.note = ""
		}
	default:
		m.note = m.pad.key(key, max(1, m.height-4), m.p.ReadOnly)
	}
	return ""
}

func (m *consoleUI) decisions(d proposal) string {
	kept, excluded := 0, 0
	for _, h := range d.Blocks {
		switch h.Decision {
		case "keep":
			kept++
		case "exclude":
			excluded++
		}
	}
	return fmt.Sprintf("포함 %d · 제외 %d · 미결정 %d", kept, excluded, len(d.Blocks)-kept-excluded)
}
