package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// A failed launch isn't evidence that a test ran. WSL sometimes writes
// UTF-16 service diagnostics even when the surrounding log is UTF-8.
func classifyRun(proof *executionProof, log string, runErr, ctxErr error) {
	if runErr == nil {
		return
	}
	var exited *exec.ExitError
	diagnostic := strings.ToLower(strings.ReplaceAll(log, "\x00", ""))
	wsl := strings.HasPrefix(proof.Environment, "wsl")
	switch {
	case errors.Is(ctxErr, context.Canceled):
		proof.Kind, proof.Status = "cancelled", "검사 중지 · 결과 미확인"
	case errors.Is(ctxErr, context.DeadlineExceeded):
		proof.Kind, proof.Status = "timeout", "검사 시간 초과 · 결과 미확인"
	case proof.Kind == "test":
		return
	case wsl && (strings.Contains(diagnostic, "wsl/service/0x8007274c") || strings.Contains(diagnostic, "wsl/service/hcs_e_connection_timeout")):
		proof.Kind, proof.Status = "timeout", "WSL 연결 시간 초과 · 미실행"
	case wsl && strings.Contains(diagnostic, "wsl/service/"), !errors.As(runErr, &exited):
		proof.Kind, proof.Status = "environment", "검사 환경 오류 · 미실행"
	default:
		return
	}
	proof.Tests = nil
	proof.Packages = nil
}

func (p *project) applyVerification(proof *executionProof, failed bool) error {
	if p.Execution != nil {
		p.LastExecution = p.Execution
	}
	p.Execution = proof
	p.Verification = proof.Status
	p.record(proof.Status)
	p.FailedReview = failed
	p.failed = nil
	if failed {
		p.failed = p.candidates()
	}
	return p.syncJournal("verification")
}
