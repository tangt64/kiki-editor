package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *consoleUI) submitSuite(collect, all bool) tea.Cmd {
	p := m.p
	c := command{Action: "pythonSuite", Version: p.Version, Choice: p.Candidate, Confirmed: true}
	for i, line := range strings.Split(m.input.Value(), "\n") {
		line = strings.TrimSpace(line)
		if i == 0 && (line == "pytest" || line == "unittest") {
			c.Mode = line
		} else if line != "" {
			c.Paths = append(c.Paths, line)
		}
	}
	if collect {
		c.Action, c.Mode = "pythonCollect", "pytest"
	} else if scope := p.SuiteScope; !all && c.Mode == "pytest" && scope != nil && len(scope.Selected) > 0 {
		m.note = "F4로 선택 목록 다시 수집 · F6 전체 실행"
		return nil
	}
	return m.runCommand(c)
}

func (m *consoleUI) openSuiteCatalog() {
	c := m.p.SuiteCatalog
	m.suiteSelection = make(map[string]bool, len(c.Tests))
	scope := m.p.SuiteScope
	restore := scope != nil && len(scope.Selected) > 0 &&
		slices.Equal(sortedSuiteFiles(scope.Files), sortedSuiteFiles(c.Files))
	for _, test := range c.Tests {
		m.suiteSelection[test.ID] = !restore || slices.Contains(scope.Selected, test.ID)
	}
	m.openPanel("suite-catalog")
	m.suiteSelectionNote()
}

func sortedSuiteFiles(files []string) []string {
	sorted := slices.Clone(files)
	slices.Sort(sorted)
	return sorted
}

func (m *consoleUI) selectedSuiteIDs() []string {
	var selected []string
	for _, test := range m.p.SuiteCatalog.Tests {
		if m.suiteSelection[test.ID] {
			selected = append(selected, test.ID)
		}
	}
	return selected
}

func (m *consoleUI) suiteSelectionNote() {
	m.note = fmt.Sprintf("pytest 사례 %d개 · %d개 선택", len(m.p.SuiteCatalog.Tests), len(m.selectedSuiteIDs()))
}

func (m *consoleUI) openSuiteRuns() {
	m.openPanel("suite-runs")
	count := len(m.p.SuiteRuns)
	m.pick = max(0, count-1)
	m.suiteBefore = max(0, count-2)
	m.note = "이전 실행 기록 · 현재 후보는 다시 검사하세요"
}

func (m *consoleUI) suitePanelKey(key tea.KeyMsg) (tea.Cmd, bool) {
	p := m.p
	switch m.panel {
	case "suite-catalog":
		c := p.SuiteCatalog
		switch key.String() {
		case " ", "enter":
			id := c.Tests[m.pick].ID
			m.suiteSelection[id] = !m.suiteSelection[id]
			m.suiteSelectionNote()
			return nil, true
		case "f2", "f6":
			selected := m.selectedSuiteIDs()
			if key.Type == tea.KeyF6 {
				selected = nil
			} else if len(selected) == 0 {
				m.note = "실행할 사례를 하나 이상 선택하세요"
				return nil, true
			}
			m.panel = ""
			return m.runCommand(command{Action: "pythonSuite", Mode: "pytest", Version: p.Version,
				Choice: p.Candidate, Confirmed: true, Paths: c.Files, PythonTests: selected}), true
		case "f4":
			m.panel = ""
			return m.edit("pythonSuite", "pytest\n"+strings.Join(c.Files, "\n")+"\n"), true
		}
	case "suite-runs":
		switch key.Type {
		case tea.KeyF3:
			if len(p.SuiteRuns) > 0 {
				m.suiteBefore = m.pick
				m.note = fmt.Sprintf("기준 실행 #%d 선택", m.pick+1)
			}
			return nil, true
		case tea.KeyF2, tea.KeyEnter:
			if len(p.SuiteRuns) < 2 || m.pick == m.suiteBefore {
				m.note = "비교할 두 실행을 고르세요"
				return nil, true
			}
			before, after := m.suiteBefore, m.pick
			m.suiteComparison = suiteComparisonRows(p.SuiteRuns[before], p.SuiteRuns[after], before+1, after+1)
			m.openPanel("suite-compare")
			return nil, true
		}
	case "suite-compare":
		if key.Type == tea.KeyEsc {
			m.openSuiteRuns()
			return nil, true
		}
	case "tool-log":
		if key.Type == tea.KeyF4 {
			m.panel = ""
			return m.edit("pythonSuite", m.suitePaths()), true
		}
	}
	if key.Type == tea.KeyF5 {
		m.openSuiteRuns()
		return nil, true
	}
	return nil, false
}

var suiteStatus = map[string]string{"pass": "통과", "fail": "실패", "skip": "건너뜀", "": "미실행"}

func suiteComparisonRows(before, after *executionProof, left, right int) []string {
	a, b := before.Suite, after.Suite
	rows := []string{fmt.Sprintf("기준 #%d → 비교 #%d", left, right), "보관한 실행 결과 · 현재 승인 근거와 별도"}
	if before.Candidate != after.Candidate || a.InputDigest != b.InputDigest {
		rows = append(rows, "후보 또는 검사 입력 변경")
	}
	if !slices.Equal(sortedSuiteFiles(a.Files), sortedSuiteFiles(b.Files)) {
		rows = append(rows, "검사 파일 · "+strings.Join(a.Files, ", ")+" → "+strings.Join(b.Files, ", "))
	}
	if a.Image != b.Image || a.Profile != b.Profile {
		rows = append(rows, fmt.Sprintf("실행 환경 · %s %.12s → %s %.12s", a.Profile, a.Image, b.Profile, b.Image))
	}
	packages := maps.Clone(a.Packages)
	if packages == nil {
		packages = map[string]string{}
	}
	maps.Copy(packages, b.Packages)
	for _, name := range slices.Sorted(maps.Keys(packages)) {
		if a.Packages[name] != b.Packages[name] {
			rows = append(rows, fmt.Sprintf("의존성 %s · %s → %s", name, suiteVersion(a.Packages[name]), suiteVersion(b.Packages[name])))
		}
	}
	rows = append(rows, "")
	key := func(run *pythonSuiteResult, t pythonSuiteTest) string {
		runner, _ := pythonRunner(run.Runner)
		if runner == "unittest" {
			return runner + ":" + t.Name
		}
		if t.ID != "" {
			return runner + ":" + t.ID
		}
		return ""
	}
	next := map[string]pythonSuiteTest{}
	for _, t := range b.Tests {
		if id := key(b, t); id != "" {
			next[id] = t
		}
	}
	matched := map[string]bool{}
	for _, t := range a.Tests {
		id := key(a, t)
		other := next[id]
		matched[id] = other.Status != ""
		rows = append(rows, fmt.Sprintf("%s · %s → %s", t.Name, suiteStatus[t.Status], suiteStatus[other.Status]))
	}
	for _, t := range b.Tests {
		if !matched[key(b, t)] {
			rows = append(rows, fmt.Sprintf("%s · 미실행 → %s", t.Name, suiteStatus[t.Status]))
		}
	}
	return rows
}

func suiteVersion(version string) string {
	if version == "" {
		return "없음"
	}
	return version
}
