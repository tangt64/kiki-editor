package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Only structured results from an explicitly requested isolated run
// can supply named test evidence. Model responses cannot populate this field.
type executionProof struct {
	Suite                                *pythonSuiteResult `json:",omitempty"`
	Python                               *pythonResults     `json:",omitempty"`
	Kind                                 string             `json:",omitempty"`
	Candidate, Path, Environment, Status string
	CheckedAt                            time.Time
	Tests                                map[string]string
	Packages                             map[string]string `json:"Packages,omitempty"`
}
type priorEvidence struct {
	Candidate, Verification string
	Audit                   *assessment
	Execution               *executionProof
}

func (p *project) resetEvidence(compare bool) {
	if compare {
		if p.Execution != nil {
			p.LastExecution = p.Execution
		}
		if p.Audit != nil || p.Execution != nil {
			p.Previous = &priorEvidence{p.Candidate, p.Verification, p.Audit, p.Execution}
		}
	} else {
		p.Previous = nil
		p.LastExecution = nil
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
		owners := map[string]string{}
		proof.Packages = map[string]string{}
		complete := false
		for line := range strings.SplitSeq(log, "\n") {
			var ev struct{ Action, Test, Package string }
			if !strings.HasPrefix(line, "{") || json.Unmarshal([]byte(line), &ev) != nil || ev.Package == "" {
				continue
			}
			if ev.Test == "" {
				if ev.Action == "pass" || ev.Action == "skip" || ev.Action == "fail" {
					proof.Packages[ev.Package] = ev.Action
				}
				if ev.Action == "pass" || ev.Action == "skip" {
					complete = true
				}
				continue
			}
			if len(ev.Test) > 256 || !strings.HasPrefix(ev.Test, "Test") {
				continue
			}
			key := ev.Package + "::" + ev.Test
			switch ev.Action {
			case "run":
				started[key] = true
			case "pass", "fail", "skip":
				if started[key] {
					if owner := owners[ev.Test]; owner != "" && owner != ev.Package {
						if owner != "*" {
							proof.Tests[owner+"::"+ev.Test] = proof.Tests[ev.Test]
							delete(proof.Tests, ev.Test)
						}
						owners[ev.Test] = "*"
						proof.Tests[key] = ev.Action
					} else {
						owners[ev.Test] = ev.Package
						proof.Tests[ev.Test] = ev.Action
					}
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
		proof.Kind, proof.Status = "build", "검증 실패"
		for _, status := range proof.Tests {
			if status == "fail" {
				proof.Kind, proof.Status = "test", "테스트 실패"
				break
			}
		}
	} else {
		proof.Kind = "completed"
	}
	return proof
}
