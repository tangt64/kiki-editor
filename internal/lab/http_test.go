package lab

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPortalLease(t *testing.T) {
	for _, addr := range []string{"http://portal.invalid", "https://user@example.invalid", "https://example.invalid?key=anything"} {
		if _, e := NewHTTPProvider(addr, "fixture"); e == nil {
			t.Fatal("bad endpoint")
		}
	}
	var mode atomic.Int32
	scope := Scope{"test", "lee", "same", "id", "checkout"}
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			http.Error(w, "", 403)
			return
		}
		grant := Grant{scope, time.Now().Add(time.Minute), map[Action]bool{Read: true}}
		res := response{grant, "kiki-editor", "lease", "active"}
		switch mode.Load() {
		case 1:
			res.Scope.User = "other"
		case 2:
			res.Scope.Resource = "new"
		case 3:
			res.Status = "returned"
		case 4:
			res.ExpiresAt = time.Now()
		case 5:
			res.Lease = "next"
		case 6:
			res.Audience = "other"
		case 7:
			res.Permissions[Read] = false
		}
		json.NewEncoder(w).Encode(res)
	}))
	defer h.Close()
	p, e := NewHTTPProvider(h.URL, "fixture")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Exchange(t.Context(), "first"); e != nil {
		t.Fatal(e)
	}
	if _, e = p.Exchange(t.Context(), "again"); e == nil {
		t.Fatal("replay")
	}
	if _, e = p.Refresh(t.Context(), scope); e != nil {
		t.Fatal(e)
	}
	for i := 1; i <= 7; i++ {
		mode.Store(int32(i))
		if _, e = p.Refresh(t.Context(), scope); e == nil {
			t.Fatal("invalid grant", i)
		}
	}
	if e = p.Disconnect(t.Context(), scope); e != nil {
		t.Fatal(e)
	}
}
