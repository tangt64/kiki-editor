package lab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HTTPProvider owns one portal lease. Its lease identifier never crosses the browser boundary.
type HTTPProvider struct {
	endpoint, token, lease string
	client                 *http.Client
}
type response struct {
	Grant
	Audience, Lease, Status string
}

var denied = errors.New("portal grant unavailable")

func NewHTTPProvider(endpoint, token string) (*HTTPProvider, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || token == "" || !(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "127.0.0.1") {
		return nil, denied
	}
	return &HTTPProvider{endpoint: strings.TrimRight(endpoint, "/"), token: token, client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (p *HTTPProvider) call(ctx context.Context, op, code string, scope Scope) (Grant, error) {
	data, _ := json.Marshal(struct {
		Audience, Code, Lease string
		Scope                 Scope
	}{"kiki-editor", code, p.lease, scope})
	r, e := http.NewRequestWithContext(ctx, "POST", p.endpoint+"/api/editor/"+op, bytes.NewReader(data))
	if e != nil {
		return Grant{}, denied
	}
	r.Header.Set("Authorization", "Bearer "+p.token)
	r.Header.Set("Content-Type", "application/json")
	res, e := p.client.Do(r)
	if e != nil {
		return Grant{}, denied
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Grant{}, denied
	}
	if op == "disconnect" {
		return Grant{}, nil
	}
	var out response
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&out) != nil || out.Audience != "kiki-editor" || out.Status != "active" || out.Lease == "" || out.Check(out.Scope, Read, time.Now()) != nil {
		return Grant{}, denied
	}
	if op == "refresh" && (scope != out.Scope || p.lease != out.Lease) {
		return Grant{}, denied
	}
	if op == "exchange" {
		p.lease = out.Lease
	}
	return out.Grant, nil
}
func (p *HTTPProvider) Exchange(ctx context.Context, code string) (Grant, error) {
	if code == "" || p.lease != "" {
		return Grant{}, denied
	}
	return p.call(ctx, "exchange", code, Scope{})
}
func (p *HTTPProvider) Refresh(ctx context.Context, scope Scope) (Grant, error) {
	return p.call(ctx, "refresh", "", scope)
}
func (p *HTTPProvider) Disconnect(ctx context.Context, scope Scope) error {
	_, e := p.call(ctx, "disconnect", "", scope)
	return e
}
