package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectPreferences(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_MODEL", "default")
	t.Setenv("KIKI_REVIEW_MODEL", "")
	p := devProject(t)
	save := func(scope string, data options) error {
		return p.saveSettings(command{Choice: scope, Confirmed: true, Version: p.Version, Settings: data})
	}
	if err := save("user", options{"size": float64(19), "writer": "model1"}); err != nil {
		t.Fatal(err)
	}
	if err := save("project", options{"writer": "model2", "wrap": true}); err != nil {
		t.Fatal(err)
	}
	q, err := newProject(p.root.Name(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer q.root.Close()
	if q.Model != "model2" || q.Reviewer != "model2" || q.Preferences.User["size"] != float64(19) {
		t.Fatal(q.Preferences)
	}
	other := devProject(t)
	if other.Model != "model1" || len(other.Preferences.Project) != 0 {
		t.Fatal("project leaked")
	}
	for _, data := range []options{{"key": "secret"}, {"endpoint": "http://local"}, {"autoApprove": true}, {"size": float64(123)}, {"shell": "bash cmd"}, {"tools": true}, {"writer": "https://invalid"}} {
		if save("project", data) == nil {
			t.Fatal("unsafe setting", data)
		}
	}
	if err := save("project", options{}); err != nil || p.Model != "model1" {
		t.Fatal(err, p.Model)
	}
	path, _ := p.settingsPath("project")
	if strings.HasPrefix(path, p.root.Name()+string(filepath.Separator)) {
		t.Fatal("in repository")
	}
	if _, e := os.Stat(filepath.Join(p.root.Name(), "preferences")); !os.IsNotExist(e) {
		t.Fatal("in workspace")
	}
	p.ReadOnly = true
	if save("user", options{}) == nil {
		t.Fatal("read only")
	}
}

func TestReviewBudgetSettings(t *testing.T) {
	t.Setenv("KIKI_CONFIG_HOME", t.TempDir())
	t.Setenv("KIKI_REVIEW_USD_PER_MILLION", "1000")
	p := devProject(t)
	mockStream(t, func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Model != "newreview" {
			t.Errorf("unexpected review model %q", q.Model)
		}
		mockAnswer(w, `["test"]`)
	})
	if err := p.saveSettings(command{Choice: "user", Confirmed: true, Version: p.Version, Settings: options{"reviewer": "newreview", "budget": 0.01}}); err != nil {
		t.Fatal(err)
	}
	c := command{Action: "criteria", Confirmed: true, Text: "test", Version: p.Version}
	if _, err := p.audit(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	c.Text = "other"
	c.Version = p.Version
	if _, err := p.audit(t.Context(), c); err == nil || !strings.Contains(err.Error(), "비용 한도 도달") {
		t.Fatalf("budget guard: %v", err)
	}
}
