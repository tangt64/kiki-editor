package lab

import (
	"testing"
	"time"
)

func TestScopeAndLifetime(t *testing.T) {
	now := time.Unix(1000, 0)
	s := Scope{"portal", "alice", "project", "vm", "repo"}
	g := Grant{s, now.Add(time.Minute), map[Action]bool{Read: true}}
	if g.Check(s, Read, now) != nil {
		t.Fatal("read denied")
	}
	for _, a := range []Action{Propose, SendToModel, Verify, Approve, Execute, Terminal} {
		if g.Check(s, a, now) == nil {
			t.Fatal("read granted", a)
		}
	}
	for _, field := range []func(*Scope){func(v *Scope) { v.Provider = "other" }, func(v *Scope) { v.User = "bob" }, func(v *Scope) { v.Project = "other" }, func(v *Scope) { v.Resource = "other" }, func(v *Scope) { v.Workspace = "other" }} {
		other := s
		field(&other)
		if g.Check(other, Read, now) == nil {
			t.Fatal("scope mismatch", other)
		}
	}
	if g.Check(s, Read, g.ExpiresAt) == nil {
		t.Fatal("expired")
	}
	g.Permissions[Terminal] = true
	if g.Check(s, Terminal, now) == nil {
		t.Fatal("terminal without execute")
	}
	g.Permissions[Execute] = true
	if g.Check(s, Terminal, now) != nil || g.Check(s, Approve, now) == nil {
		t.Fatal("execution and review must be separate")
	}
	g.Permissions["unknown"] = true
	if g.Check(s, "unknown", now) == nil {
		t.Fatal("unknown action")
	}
}
