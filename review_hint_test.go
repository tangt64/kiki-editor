package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestCheckFailureKinds(t *testing.T) {
	c := command{Action: "verify", Path: "a.go", buildOptions: buildOptions{Environment: "wsl"}}
	proof := executionResult(c, "x", `{"Action":"run","Test":"TestX","Package":"p"}
{"Action":"fail","Test":"TestX","Package":"p"}`, true)
	if proof.Kind != "test" || proof.Status != "테스트 실패" {
		t.Fatal(proof)
	}
	log := strings.Join(strings.Split("Wsl/Service/0x8007274c", ""), "\x00")
	x := executionResult(c, "x", log, true)
	classifyRun(x, log, context.DeadlineExceeded, nil)
	if x.Kind != "timeout" || x.Tests != nil || !strings.Contains(x.Status, "WSL") {
		t.Fatal(x)
	}
	p, _ := pendingFixture(t)
	p.applyVerification(&executionProof{Candidate: p.Candidate, Status: "통과"}, false)
	p.applyVerification(x, true)
	if !p.FailedReview || p.syntaxGuard(command{}) == nil || p.LastExecution.Status != "통과" {
		t.Fatal("old pass applied")
	}
}
func TestReviewHintResume(t *testing.T) {
	p, fresh := pendingFixture(t)
	t.Setenv("KIKI_STREAM", "0")
	mockStream(t, func(w http.ResponseWriter, r *http.Request) { mockAnswer(w, "value") })
	p.Execution = &executionProof{Candidate: p.Candidate, Tests: map[string]string{"TestX": "fail"}}
	d := p.Review[0]
	c := command{Mode: "reviewHint", ID: d.Blocks[0].ID, Path: d.Path, Choice: p.Candidate, Version: p.Version, Text: "TestX"}
	if _, err := p.coach(t.Context(), c); err == nil {
		t.Fatal("implicit send")
	}
	c.Confirmed = true
	storeDraft(t, p)
	if _, err := p.coach(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if _, err := p.coach(t.Context(), c); err == nil {
		t.Fatal("replayed step")
	}
	j, err := p.readJournal()
	if err != nil {
		t.Fatal(err)
	}
	q := fresh()
	if err = restoreDraft(q, j); err != nil {
		t.Fatal(err)
	}
	if q.Execution != nil || q.ReviewHints[c.ID].Test != "TestX" {
		t.Fatal("unexpected evidence")
	}
	c.Slot = 1
	c.Version = q.Version
	if _, err = q.coach(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	c.Version = p.Version
	if _, err = p.coach(t.Context(), c); err == nil || p.ReviewHints[c.ID].Level != 1 {
		t.Fatal("stale hints")
	}
	text, err := d.selected()
	if err != nil {
		t.Fatal(err)
	}
	if err = q.act(command{Action: "revise", Choice: q.Candidate, Version: q.Version, Path: d.Path, Text: "changed\n" + text}); err != nil {
		t.Fatal(err)
	}
	if q.Final || q.Audit != nil || q.Execution != nil {
		t.Fatal("stale review")
	}
	checkDisk(t, q, "a\nb\nc\n", "other\r\n")
}

func TestHintsRemainAfterRestoringTrailingNewline(t *testing.T) {
	p, _ := pendingFixture(t)
	before := "func v() int{return 0}\nfunc main(){}\n"
	p.Review = exactProposals([]change{{"a.go", before, "func v() int{return 1}\nfunc main(){}"}})
	p.ReviewHints = map[int]reviewHint{0: {Path: "a.go", Line: 1, Test: "TestValue", Level: 2, Topic: "value"}}
	next := exactProposals([]change{{"a.go", before, "func v() int{return 2}\nfunc main(){}\n"}})
	p.remapHints(next)
	if !p.ReviewHints[0].Earlier || p.ReviewHints[0].Level != 2 {
		t.Fatal(p.ReviewHints)
	}
	p.remapHints(exactProposals([]change{{"a.go", before, "func v() int{return 0}\nfunc other(){}\n"}}))
	if len(p.ReviewHints) > 0 {
		t.Fatal("moved to another block")
	}
}
