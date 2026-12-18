package main

import (
	"strings"
	"testing"
)

func TestImpactChain(t *testing.T) {
	p := devProject(t)
	for _, d := range []string{"a", "b"} {
		if e := p.root.Mkdir(d, 0700); e != nil {
			t.Fatal(e)
		}
	}
	for name, src := range map[string]string{"a/a.go": "package a\nfunc Value()int{return 1}", "b/b.go": "package b\nimport \"example.org/demo/a\"\nfunc F()int{return a.Value()}", "main.go": "package main\nimport \"example.org/demo/b\"\nfunc main(){b.F()}"} {
		if e := p.root.WriteFile(name, []byte(src), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := p.scan(); e != nil {
		t.Fatal(e)
	}
	base, _ := p.read("a/a.go")
	if err := p.act(command{Action: "edit", Changes: []change{{"a/a.go", base, strings.Replace(base, "1", "2", 1)}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.impact(command{}); err == nil {
		t.Fatal("stale")
	}
	r, err := p.impact(command{Version: p.Version, Choice: p.Candidate})
	if err != nil || len(r.Nodes) != 3 || !r.Nodes[0].Changed || !r.Nodes[1].Affected || !r.Nodes[2].Affected || len(r.Nodes[1].Calls) == 0 {
		t.Fatal(r, err)
	}
}
func TestPackageNameCollision(t *testing.T) {
	log := ""
	for _, pkg := range []string{"a", "b"} {
		for _, action := range []string{"run", "pass"} {
			log += "{\"Action\":\"" + action + "\",\"Package\":\"" + pkg + "\",\"Test\":\"TestX\"}\n"
		}
	}
	r := executionResult(command{Action: "verify", Path: "x.go"}, "x", log, false)
	if r.Tests["TestX"] != "" || r.Tests["a::TestX"] != "pass" || r.Tests["b::TestX"] != "pass" {
		t.Fatal(r)
	}
}
func TestJournalSlots(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	p := devProject(t)
	if e := p.act(command{Action: "edit", Changes: []change{{"main.go", code, code + "// new"}}}); e != nil {
		t.Fatal(e)
	}
	for _, slot := range []int{0, 4, 5} {
		_, err := p.journalAction(command{Version: p.Version, Choice: "save", Confirmed: true, ID: 7, Slot: slot})
		if (slot == 5) != (err != nil) {
			t.Fatal(slot, err)
		}
	}
	if err := p.act(command{Version: p.Version, Action: "reject"}); err != nil {
		t.Fatal(err)
	}
	frozen, e := p.readSlot(0)
	active, e2 := p.readSlot(4)
	if e != nil || e2 != nil || len(frozen.Changes) != 1 || len(active.Changes) != 0 || active.Outcome != "reject" {
		t.Fatal(e, e2)
	}
	if _, err := p.journalAction(command{Version: p.Version, Choice: "resume", Confirmed: true, Text: frozen.Digest}); err != nil {
		t.Fatal(err)
	}
	if p.Final || p.Audit != nil || p.Execution != nil || len(p.Review) == 0 {
		t.Fatal("invalid restoration")
	}
}
