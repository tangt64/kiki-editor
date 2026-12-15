// Package lab defines the editor side of a future Terminal Lab integration.
// Only a trusted server-side adapter may issue a Grant.
package lab

import (
	"context"
	"errors"
	"time"
)

type Scope struct {
	Provider, User, Project, Resource, Workspace string
}

type Action string

const (
	Read        Action = "read"
	Propose     Action = "propose"
	SendToModel Action = "send_to_model"
	Verify      Action = "verify"
	Approve     Action = "approve"
	Execute     Action = "execute"
	Terminal    Action = "terminal"
	Preview     Action = "preview"
)

// Grant is a short-lived authorization decision, never a saved project setting.
type Grant struct {
	Scope       Scope
	ExpiresAt   time.Time
	Permissions map[Action]bool
}

// Provider implementations must resolve the authenticated identity and check
// current resource ownership and revocation on the server, never in the UI.
type Provider interface {
	Exchange(ctx context.Context, oneTimeCode string) (Grant, error)
	Refresh(ctx context.Context, scope Scope) (Grant, error)
	Disconnect(ctx context.Context, scope Scope) error
}

// Check is an additional restriction on the editor's existing review rules.
// A successful check never constitutes user approval or starts a process.
func (g Grant) Check(scope Scope, action Action, now time.Time) error {
	denied := errors.New("terminal lab access denied")
	if scope.Provider == "" || scope.User == "" || scope.Project == "" || scope.Resource == "" || scope.Workspace == "" || scope != g.Scope || !now.Before(g.ExpiresAt) || !g.Permissions[Read] || !g.Permissions[action] {
		return denied
	}
	switch action {
	case Read, Propose, SendToModel, Verify, Approve, Execute, Preview:
		return nil
	case Terminal:
		if g.Permissions[Execute] {
			return nil
		}
	}
	return denied
}
