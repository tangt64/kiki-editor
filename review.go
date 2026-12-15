package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type change struct{ Path, Base, Text string }
type block struct {
	ID, At   int
	Old, New []string
	Decision string
}
type proposal struct {
	Path, Base string
	Blocks     []block
}

func normalize(base, candidate string) string {
	candidate = strings.ReplaceAll(candidate, "\r\n", "\n")
	if strings.Contains(base, "\r\n") {
		return strings.ReplaceAll(candidate, "\n", "\r\n")
	}
	return candidate
}

func lines(s string) []string { return slices.Collect(strings.SplitAfterSeq(s, "\n"))[:lineCount(s)] }

func lineCount(s string) int {
	n := strings.Count(s, "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

// Keep exact line endings. Bound LCS memory for large, unrelated files.
func diff(base, text string) []block {
	return diffRange(lines(base), lines(text), 0)
}

func diffRange(a, b []string, depth int) []block {
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	n, m := len(a), len(b)
	for n > start && m > start && a[n-1] == b[m-1] {
		n--
		m--
	}
	if n == start && m == start {
		return nil
	}
	if n == start || m == start {
		return []block{{At: start, Old: a[start:n], New: b[start:m]}}
	}
	if int64(n-start)*int64(m-start) > 4000000 {
		// Split at matching lines near the middle, avoiding an unbounded LCS table.
		if depth < 12 {
			positions := map[string]int{}
			for j := start; j < m; j++ {
				if _, seen := positions[b[j]]; seen {
					positions[b[j]] = -1
				} else {
					positions[b[j]] = j
				}
			}
			mid := (n + start) / 2
			for d := 0; d <= (n-start)/3; d++ {
				for _, i := range []int{mid - d, mid + d} {
					j, ok := positions[a[i]]
					if !ok || j < 0 {
						if i-start >= m-start || a[i] != b[i] {
							continue
						}
						j = i
					}
					left := diffRange(a[start:i], b[start:j], depth+1)
					right := diffRange(a[i+1:n], b[j+1:m], depth+1)
					for k := range left {
						left[k].At += start
					}
					for k := range right {
						right[k].At += i + 1
					}
					return append(left, right...)
				}
			}
		}
		return []block{{At: start, Old: a[start:n], New: b[start:m]}}
	}
	width := m - start + 1
	table := make([]int32, (n-start+1)*width)
	at := func(i, j int) int { return (i-start)*width + j - start }
	for i := n - 1; i >= start; i-- {
		for j := m - 1; j >= start; j-- {
			if a[i] == b[j] {
				table[at(i, j)] = 1 + table[at(i+1, j+1)]
			} else {
				table[at(i, j)] = max(table[at(i+1, j)], table[at(i, j+1)])
			}
		}
	}
	var result []block
	for i, j := start, start; i < n || j < m; {
		if i < n && j < m && a[i] == b[j] {
			i++
			j++
			continue
		}
		x, y := i, j
		for (i < n || j < m) && (i >= n || j >= m || a[i] != b[j]) {
			if j >= m || i < n && table[at(i+1, j)] >= table[at(i, j+1)] {
				i++
			} else {
				j++
			}
		}
		result = append(result, block{At: x, Old: a[x:i], New: b[y:j]})
	}
	return result
}

func propose(changes []change) ([]proposal, error) {
	for i, c := range changes {
		if !valid(c.Text) {
			return nil, fmt.Errorf("%s 파일 크기 또는 형식을 확인하세요", c.Path)
		}
		changes[i].Text = normalize(c.Base, c.Text)
		if !valid(changes[i].Text) {
			return nil, errors.New("줄바꿈 변환 후 파일 크기 초과")
		}
	}
	out := exactProposals(changes)
	if len(out) == 0 {
		return nil, errors.New("변경 내용이 없습니다")
	}
	return out, nil
}

func exactProposals(changes []change) []proposal {
	var out []proposal
	id := 0
	for _, c := range changes {
		blocks := diff(c.Base, c.Text)
		if len(blocks) == 0 {
			continue
		}
		for i := range blocks {
			blocks[i].ID = id
			id++
		}
		out = append(out, proposal{c.Path, c.Base, blocks})
	}
	return out
}

func (p proposal) compose(partial bool) (string, error) {
	a := lines(p.Base)
	var b strings.Builder
	pos := 0
	for _, h := range p.Blocks {
		if partial && h.Decision == "" {
			return "", errors.New("모든 블록을 검토하세요")
		}
		if partial && h.Decision == "exclude" {
			continue
		}
		b.WriteString(strings.Join(a[pos:h.At], ""))
		b.WriteString(strings.Join(h.New, ""))
		pos = h.At + len(h.Old)
	}
	b.WriteString(strings.Join(a[pos:], ""))
	if !valid(b.String()) {
		return "", errors.New("파일 크기 초과")
	}
	return b.String(), nil
}

func result(review []proposal) ([]change, error) {
	var changes []change
	for _, p := range review {
		text, err := p.compose(true)
		if err != nil {
			return nil, err
		}
		if text != p.Base {
			changes = append(changes, change{p.Path, p.Base, text})
		}
	}
	if len(changes) == 0 {
		return nil, errors.New("저장할 변경이 없습니다")
	}
	return changes, nil
}
