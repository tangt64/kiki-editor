package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Rule-derived oracles are independent of the candidate body. No Python or
// model-generated expression is evaluated on the host.
type boundaryExample struct {
	input    int
	expected string
}
type boundaryPlan struct {
	Inputs    string
	Skipped   []int
	Conflicts map[int]string
}

var (
	signature     = regexp.MustCompile(`^def +([A-Za-z]\w{0,63})\( *([A-Za-z]\w{0,63}) *(?:: *int *)?\) *(?:-> *(?:int|bool) *)?:$`)
	thresholdRule = regexp.MustCompile(`^(?:정수 *)?([a-zA-Z]\w*)[이가]? *(-?[0-9]{1,9}) *(이상|이하|초과|미만)(?:이면|일 때|인 경우) *(?i:true),? *(?:아니면|그 외에는|그렇지 않으면) *(?i:false)(?:이다|를 반환한다)?[.]?$`)
	parityRule    = regexp.MustCompile(`^(?:정수 *)?(짝수|홀수)(?:에만|일 때만|인 경우에만) *(?i:true)(?:를)? *반환(?:한다)?[.]?$`)
	floorRule     = regexp.MustCompile(`^음수(?:는|이면) *0, *나머지는 *(?:입력 *)?그대로 *반환(?:한다)?[.]?$`)
	clampRule     = regexp.MustCompile(`^([a-zA-Z]\w*)[을를] *(-?[0-9]{1,9}) *(이상|이하)로 제한한다[.]?$`)
	compareReturn = regexp.MustCompile(`^([a-zA-Z]\w*) *(>=|<=|>|<) *(-?(?:0|[1-9]\d{0,8}))$`)
	parityReturn  = regexp.MustCompile(`^([a-zA-Z]\w*) *% *2 *(==|!=) *([01])$`)
	clampReturn   = regexp.MustCompile(`^(min|max)\( *([a-zA-Z]\w*|-?(?:0|[1-9]\d{0,8})) *, *([a-zA-Z]\w*|-?(?:0|[1-9]\d{0,8})) *\)$`)
)

func ruleExamples(rule, arg string) []boundaryExample {
	var samples []boundaryExample
	around := func(n int, result func(int) string) {
		for _, x := range []int{n - 1, n, n + 1} {
			samples = append(samples, boundaryExample{x, result(x)})
		}
	}
	switch {
	case floorRule.MatchString(rule):
		around(0, func(x int) string { return strconv.Itoa(max(0, x)) })
	case parityRule.MatchString(rule):
		even := parityRule.FindStringSubmatch(rule)[1] == "짝수"
		around(0, func(x int) string { return strconv.FormatBool((x%2 == 0) == even) })
		samples = append(samples, boundaryExample{2, strconv.FormatBool(even)})
	case thresholdRule.MatchString(rule):
		m := thresholdRule.FindStringSubmatch(rule)
		if strings.TrimSuffix(strings.TrimSuffix(m[1], "이"), "가") != arg {
			return nil
		}
		n, _ := strconv.Atoi(m[2])
		around(n, func(x int) string {
			return strconv.FormatBool(m[3] == "이상" && x >= n || m[3] == "이하" && x <= n || m[3] == "초과" && x > n || m[3] == "미만" && x < n)
		})
	case clampRule.MatchString(rule):
		m := clampRule.FindStringSubmatch(rule)
		if m[1] != arg {
			return nil
		}
		n, _ := strconv.Atoi(m[2])
		around(n, func(x int) string {
			if m[3] == "이상" {
				return strconv.Itoa(max(x, n))
			}
			return strconv.Itoa(min(x, n))
		})
	}
	return samples
}

// Only match a complete, pure, single-return function. Never infer a pass.
func predictInteger(expr, arg string, x int) string {
	if m := compareReturn.FindStringSubmatch(expr); m != nil && m[1] == arg {
		n, _ := strconv.Atoi(m[3])
		return strconv.FormatBool(m[2] == ">=" && x >= n || m[2] == "<=" && x <= n || m[2] == ">" && x > n || m[2] == "<" && x < n)
	}
	if m := parityReturn.FindStringSubmatch(expr); m != nil && m[1] == arg {
		return strconv.FormatBool(((x%2 == 0) == (m[3] == "0")) == (m[2] == "=="))
	}
	if m := clampReturn.FindStringSubmatch(expr); m != nil && m[1] != arg {
		if m[3] == arg {
			m[2], m[3] = m[3], m[2]
		}
		if n, err := strconv.Atoi(m[3]); err == nil && m[2] == arg {
			if m[1] == "min" {
				return strconv.Itoa(min(n, x))
			}
			return strconv.Itoa(max(n, x))
		}
	}
	return ""
}

func planBoundaries(code string, rules []string) boundaryPlan {
	plan := boundaryPlan{Conflicts: map[int]string{}}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(code, "\r\n", "\n"), "\n"), "\n")
	var sig []string
	for _, line := range lines {
		if strings.HasPrefix(line, "def ") {
			if sig != nil {
				return boundaryPlan{}
			}
			sig = signature.FindStringSubmatch(line)
			if sig == nil {
				return boundaryPlan{}
			}
		}
	}
	if sig == nil {
		return boundaryPlan{}
	}
	expr := ""
	if len(lines) == 2 && lines[0] == sig[0] && strings.HasPrefix(lines[1], " ") && strings.HasPrefix(strings.TrimSpace(lines[1]), "return ") {
		expr = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[1]), "return "))
	}
	var inputs []string
	for i, rule := range rules {
		samples := ruleExamples(strings.TrimSpace(rule), sig[2])
		if len(samples) == 0 || len(inputs)+len(samples) > 32 {
			plan.Skipped = append(plan.Skipped, i+1)
			continue
		}
		for _, s := range samples {
			call := fmt.Sprintf("%s(%d)", sig[1], s.input)
			inputs = append(inputs, fmt.Sprintf("%d %s => %s", i+1, call, s.expected))
			if actual := predictInteger(expr, sig[2], s.input); actual != "" && actual != s.expected && plan.Conflicts[i+1] == "" {
				plan.Conflicts[i+1] = fmt.Sprintf("%s · 예상 %s · 식의 계산값 %s", call, s.expected, actual)
			}
		}
	}
	plan.Inputs = strings.Join(inputs, "\n")
	return plan
}

func (p *project) suggestPython(c command) (boundaryPlan, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.PythonCheck || p.Busy || c.Version != p.Version || p.Candidate == "" || c.Choice != p.Candidate || len(p.Review) != 1 || p.Review[0].Path != c.Path || !strings.HasSuffix(strings.ToLower(c.Path), ".py") || p.validate(p.inputs) != nil || len(c.Text) > 12000 || strings.Count(c.Text, "\n") >= 32 {
		return boundaryPlan{}, errors.New("현재 Python 후보와 요구사항을 확인하세요")
	}
	code, e := p.Review[0].selected()
	if e != nil || len(code) > 65536 {
		return boundaryPlan{}, errors.New("64 KiB 이내의 후보를 확인하세요")
	}
	plan := planBoundaries(code, strings.Split(c.Text, "\n"))
	if plan.Inputs == "" {
		return boundaryPlan{}, errors.New("단일 인자 함수의 정수 비교·상하한·홀짝 규칙을 찾지 못했습니다. 직접 입력하세요")
	}
	_, _, e = parsePythonCases(code, c.Text, plan.Inputs)
	return plan, e
}

// Separate a pure return-value requirement from caller compatibility only
// when both revisions contain exactly one isolated function. Mixed rules,
// decorators, helpers, imports and explicit naming contracts keep full context.
func behaviorRename(c change, plan boundaryPlan) string {
	if plan.Inputs == "" || len(plan.Skipped) != 0 || len(c.Base) > 65536 {
		return ""
	}
	name := func(code string) string {
		lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(code, "\r\n", "\n")), "\n")
		if len(lines) != 2 || !strings.HasPrefix(lines[1], " ") || !strings.HasPrefix(strings.TrimSpace(lines[1]), "return ") {
			return ""
		}
		sig := signature.FindStringSubmatch(lines[0])
		if sig == nil {
			return ""
		}
		return sig[1]
	}
	before, after := name(c.Base), name(c.Text)
	if before == "" || after == "" || before == after {
		return ""
	}
	return before + " → " + after
}

// Review the full source, highlighting only the span that changed against Base.
// Keep deleted or previously excluded lines out of the hint.
func reviewFocus(c change) string {
	if len(c.Text)+len(c.Base) > 262144 || c.Base == c.Text {
		return ""
	}
	a, b := strings.Split(c.Base, "\n"), strings.Split(c.Text, "\n")
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end, old := len(b), len(a)
	for start < end && start < old && a[old-1] == b[end-1] {
		end--
		old--
	}
	if end == start {
		return ""
	}
	return fmt.Sprintf("%d–%d", start+1, end)
}
