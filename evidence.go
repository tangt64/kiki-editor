package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Only structured events from an explicitly requested isolated Go test run
// can supply named test evidence. Model responses cannot populate this field.
type executionProof struct {
	Candidate, Path, Environment, Status string
	CheckedAt                            time.Time
	Tests                                map[string]string
}
type priorEvidence struct {
	Candidate, Verification string
	Audit                   *assessment
	Execution               *executionProof
}

func (p *project) resetEvidence(compare bool) {
	if compare {
		if p.Audit != nil || p.Execution != nil {
			p.Previous = &priorEvidence{p.Candidate, p.Verification, p.Audit, p.Execution}
		}
	} else {
		p.Previous = nil
	}
	p.auditSequence++
	p.Audit = nil
	p.Verification = ""
	p.Execution = nil
}
func executionResult(c command, candidate, log string, failed bool) *executionProof {
	proof := &executionProof{Candidate: candidate, Path: c.Path, Environment: c.Environment, Status: "빌드 완료 · 테스트 미확인", CheckedAt: time.Now().UTC(), Tests: map[string]string{}}
	lang := c.Lang
	if lang == "" {
		lang = detect(c.Path, "")
	}
	if c.Action == "verify" && lang == "go" {
		started := map[string]bool{}
		complete := false
		for line := range strings.SplitSeq(log, "\n") {
			var ev struct{ Action, Test, Package string }
			if !strings.HasPrefix(line, "{") || json.Unmarshal([]byte(line), &ev) != nil || ev.Package == "" {
				continue
			}
			if ev.Test == "" {
				if ev.Action == "pass" || ev.Action == "skip" {
					complete = true
				}
				continue
			}
			if len(ev.Test) > 256 || !strings.HasPrefix(ev.Test, "Test") {
				continue
			}
			switch ev.Action {
			case "run":
				started[ev.Test] = true
			case "pass", "fail", "skip":
				if started[ev.Test] {
					proof.Tests[ev.Test] = ev.Action
				}
			}
		}
		count := 0
		for _, v := range proof.Tests {
			if v == "pass" {
				count++
			}
		}
		if complete && count > 0 {
			proof.Status = fmt.Sprintf("Go 테스트 통과 · %d건", count)
		} else if complete {
			proof.Status = "빌드 완료 · 통과한 테스트 없음"
		}
	}
	if failed {
		proof.Status = "검증 실패"
	}
	return proof
}
