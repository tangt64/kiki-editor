package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviseSelectedProjection(t *testing.T) {
	p := fixture(t)
	if err := p.act(command{Action: "edit", Changes: batch()}); err != nil {
		t.Fatal(err)
	}
	p.Plan = []string{"change", "next"}
	p.Prompt = "change"
	decide(t, p, 0, "keep")
	decide(t, p, 1, "exclude")
	decide(t, p, 2, "keep")
	do(t, p, "final")
	old := p.Candidate
	p.Audit = &assessment{Blocked: true}
	p.Execution = &executionProof{Candidate: old, Status: "검증 실패"}
	p.FailedReview = true
	p.failed = p.candidates()
	p.repairs = 2
	cmd := command{Action: "revise", Version: p.Version, Choice: old, Path: "sub/b.txt", Text: "better\n"}
	if err := p.act(cmd); err != nil {
		t.Fatal(err)
	}
	if p.Candidate == old || p.Final || p.FailedReview || p.Audit != nil || p.Execution != nil || p.LastExecution == nil || p.LastExecution.Candidate != old || p.Previous == nil || !p.Previous.Audit.Blocked {
		t.Fatal("stale evidence")
	}
	if p.Prompt != "change" || len(p.Plan) != 2 || p.Step != 0 || p.repairs != 2 {
		t.Fatal("lost plan")
	}
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	if p.candidates()["a.go"] != "A\nb\nc\n" || p.candidates()["sub/b.txt"] != "better\r\n" {
		t.Fatal(p.candidates())
	}
	for _, action := range []string{"approve", "final", "ask", "next"} {
		if p.act(command{Action: action, Version: p.Version}) == nil {
			t.Fatal(action)
		}
	}
	if p.act(cmd) == nil {
		t.Fatal("stale revision")
	}
	for _, d := range p.Review {
		for _, b := range d.Blocks {
			if b.Decision != "" {
				t.Fatal("old decision")
			}
			decide(t, p, b.ID, "keep")
		}
	}
	do(t, p, "final")
	checkDisk(t, p, "a\nb\nc\n", "other\r\n")
	do(t, p, "approve")
	checkDisk(t, p, "A\nb\nc\n", "better\r\n")
	if p.Step != 1 || p.LastExecution != nil {
		t.Fatal("step or proof")
	}
}

func TestReviseConflictsAndDiscard(t *testing.T) {
	p := fixture(t)
	if err := p.act(command{Action: "edit", Changes: batch()}); err != nil {
		t.Fatal(err)
	}
	cmd := command{Action: "revise", Version: p.Version, Choice: p.Candidate, Path: "a.go", Text: "edited\n"}
	for _, mutate := range []func(*command){
		func(c *command) { c.Version-- }, func(c *command) { c.Choice = "other" }, func(c *command) { c.Path = "../other" }, func(c *command) { c.Text = "A\nb\nC\n" }, func(c *command) { c.Text = strings.Repeat("x", 131073) },
	} {
		c := cmd
		mutate(&c)
		if p.act(c) == nil || p.Version != cmd.Version || p.Candidate != cmd.Choice {
			t.Fatal("accepted invalid revision")
		}
	}
	if err := p.act(cmd); err != nil {
		t.Fatal(err)
	}
	cmd.Version = p.Version
	cmd.Choice = p.Candidate
	cmd.Text = "other\n"
	if err := os.WriteFile(filepath.Join(p.root.Name(), "sub/b.txt"), []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if p.act(cmd) == nil {
		t.Fatal("missed external change")
	}
	do(t, p, "reject")
	checkDisk(t, p, "a\nb\nc\n", "external")
}
