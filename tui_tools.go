package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var tuiLocation = regexp.MustCompile(`^\s*(.+?):([0-9]+)(?::([0-9]+))?(?::|\s|$)`)
var tuiPythonLocation = regexp.MustCompile(`File "([^"]+)", line ([0-9]+)`)

func (m *consoleUI) jumpDiagnostic(line string) bool {
	match := tuiLocation.FindStringSubmatch(line)
	if len(match) == 0 {
		match = tuiPythonLocation.FindStringSubmatch(line)
	}
	if len(match) < 3 {
		return false
	}
	name := filepath.ToSlash(filepath.Clean(match[1]))
	if filepath.IsAbs(name) {
		rel, e := filepath.Rel(m.p.root.Name(), name)
		if e != nil || !filepath.IsLocal(rel) {
			return false
		}
		name = filepath.ToSlash(rel)
	}
	if !m.p.allowed[name] || len(m.p.Review) > 0 {
		return false
	}
	n, e := strconv.Atoi(match[2])
	if e != nil || n < 1 {
		return false
	}
	m.switchFile(name)
	if m.p.Files[m.index] != name {
		return false
	}
	m.pad.pos = 0
	for i := 1; i < n; i++ {
		end := strings.IndexByte(m.pad.text[m.pad.pos:], '\n')
		if end < 0 {
			break
		}
		m.pad.pos += end + 1
	}
	if len(match) > 3 && match[3] != "" {
		col, _ := strconv.Atoi(match[3])
		for i := 1; i < col && m.pad.pos < len(m.pad.text) && m.pad.text[m.pad.pos] != '\n'; i++ {
			_, n := utf8.DecodeRuneInString(m.pad.text[m.pad.pos:])
			m.pad.pos += n
		}
	}
	m.panel = ""
	m.note = fmt.Sprintf("검사 위치 · %d행", n)
	return true
}
func (m *consoleUI) gitAllowed() bool {
	if m.anyDirty() || len(m.p.Review) > 0 || !m.p.Tools.Enabled || m.p.single != "" {
		m.note = "Git은 로컬 폴더의 -tools 세션에서 초안 검토 후 사용할 수 있습니다"
		return false
	}
	return true
}
func (m *consoleUI) gitRefresh() {
	if !m.gitAllowed() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	value, e := m.p.repository(ctx, command{Choice: "info", Version: m.p.Version})
	if e != nil {
		m.note = e.Error()
		return
	}
	m.gitView = value.(repoView)
	m.openPanel("git")
	if !m.gitView.Root {
		m.note = "Git 저장소 없음"
	}
}
func (m *consoleUI) gitRows() []string {
	rows := []string{"브랜치 · " + m.gitView.Branch}
	rows = append(rows, m.gitView.Changes...)
	if len(m.gitView.Changes) == 0 {
		rows = append(rows, "변경 없음")
	}
	return rows
}
func (m *consoleUI) gitShowDiff(staged bool) {
	if !m.gitAllowed() || !m.gitView.Root {
		return
	}
	m.gitPath = ""
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color"}
	if staged {
		if !m.gitView.Staged {
			m.note = "스테이징한 파일이 없습니다"
			return
		}
		args = append(args, "--cached")
		m.gitCommand = "commit"
	} else {
		i := m.pick - 1
		if i < 0 || i >= len(m.gitView.Changes) {
			return
		}
		row := m.gitView.Changes[i]
		m.gitPath = row[3:]
		m.gitCommand = "stage"
		if row[0] != ' ' && row[0] != '?' {
			m.gitCommand = "unstage"
			args = append(args, "--cached")
		}
		if strings.HasPrefix(row, "??") {
			text, e := m.p.read(m.gitPath)
			if e != nil {
				m.note = e.Error()
				return
			}
			m.gitDiff = "새 파일 · " + m.gitPath + "\n" + text
			m.gitBase = text
			m.openPanel("git-diff")
			return
		}
		args = append(args, "--", m.gitPath)
	}
	diff, e := gitRun(ctx, m.gitView.Path, args...)
	if e != nil {
		m.note = e.Error()
		return
	}
	if len(diff) >= 64000 {
		m.note = "변경 비교 크기 한도 초과"
		return
	}
	m.gitDiff = diff
	if !staged {
		m.gitBase, _ = m.p.read(m.gitPath)
	}
	m.openPanel("git-diff")
}
func (m *consoleUI) gitApply() error {
	if !m.gitAllowed() {
		return errors.New(m.note)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if m.gitCommand == "stage" || m.gitCommand == "unstage" {
		current, e := m.p.read(m.gitPath)
		if e != nil || current != m.gitBase {
			return errors.New("파일이 변경되었습니다. 비교를 다시 열어 주세요")
		}
	}
	_, e := m.p.repository(ctx, command{Choice: m.gitCommand, Path: m.gitPath, Text: m.input.Value(), Version: m.p.Version, Lang: m.gitView.Revision, Confirmed: true})
	return e
}

func (m *consoleUI) suitePaths() string {
	if scope := m.p.SuiteScope; scope != nil {
		return scope.Runner + "\n" + strings.Join(scope.Files, "\n") + "\n"
	}
	for _, proof := range []*executionProof{m.p.Execution, m.p.LastExecution} {
		if proof != nil && proof.Suite != nil {
			runner, _ := pythonRunner(proof.Suite.Runner)
			return runner + "\n" + strings.Join(proof.Suite.Files, "\n") + "\n"
		}
	}
	var paths []string
	for _, draft := range m.p.Review {
		if strings.HasSuffix(draft.Path, ".py") {
			paths = append(paths, draft.Path)
		}
	}
	return strings.Join(paths, "\n") + "\n"
}

func pythonSuiteLog(result *executionProof) string {
	rows := []string{result.Status}
	for _, test := range result.Suite.Tests {
		row := test.Status + " · " + test.Name
		if test.Status == "fail" && test.Path != "" {
			row = fmt.Sprintf("%s:%d · %s", test.Path, test.Line, row)
		}
		rows = append(rows, row)
	}
	return strings.Join(rows, "\n")
}

func (m *consoleUI) jumpSuiteFailure(row string) bool {
	p := m.p
	proof := p.Execution
	if proof == nil || proof.Candidate != p.Candidate || proof.Suite == nil || p.validateSuite(proof.Suite.bases) != nil {
		return false
	}
	job := pythonJob{Runner: proof.Suite.Runner}
	if _, err := p.configurePythonJob(&job); err != nil || job.ProfileDigest != proof.Suite.ProfileDigest {
		return false
	}
	for _, test := range proof.Suite.Tests {
		if test.Status != "fail" || test.Path == "" || row != fmt.Sprintf("%s:%d · fail · %s", test.Path, test.Line, test.Name) {
			continue
		}
		source, ok := p.candidates()[test.Path]
		if !ok {
			var err error
			source, err = p.read(test.Path)
			if err != nil {
				return false
			}
		}
		lines := strings.Split(source, "\n")
		rows := []string{fmt.Sprintf("실패 위치 · %s:%d", test.Path, test.Line), test.Name, ""}
		for i := max(1, test.Line-3); i <= min(len(lines), test.Line+3); i++ {
			mark := " "
			if i == test.Line {
				mark = "▶"
			}
			rows = append(rows, fmt.Sprintf("%s %d  %s", mark, i, lines[i-1]))
		}
		m.toolLog = strings.Join(rows, "\n")
		m.pick = 0
		return true
	}
	return false
}
