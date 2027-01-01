package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type pythonProfile struct {
	Image    string
	Packages map[string]string
}

type pythonSuiteCatalog struct {
	Candidate, Digest string
	Files             []string
	Tests             []pythonSuiteTest
}

var profileName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
var packageName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var packageVersion = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.+!_-]{0,79}$`)
var imageID = regexp.MustCompile(`^[a-f0-9]{64}$`)
var pythonTestID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (p *project) configurePythonJob(job *pythonJob) (*pythonProfile, error) {
	if job.Runner != "pytest" {
		return nil, nil
	}
	name := os.Getenv("KIKI_PYTEST_PROFILE")
	if p.access != nil {
		name = p.access.pytestProfile
	}
	if name == "" {
		return nil, nil
	}
	profile, err := loadPythonProfile(os.Getenv("KIKI_PYTEST_PROFILES"), name)
	if err != nil {
		return nil, err
	}
	job.Profile = name
	var lock strings.Builder
	lock.WriteString(profile.Image + "\n")
	for _, key := range slices.Sorted(maps.Keys(profile.Packages)) {
		lock.WriteString(key + "==" + profile.Packages[key] + "\n")
	}
	job.ProfileDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(lock.String())))
	return profile, nil
}

func loadPythonProfile(path, name string) (*pythonProfile, error) {
	bad := errors.New("관리자가 설정한 pytest 프로필과 의존성 잠금을 확인하세요")
	if !filepath.IsAbs(path) || !profileName.MatchString(name) {
		return nil, bad
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, bad
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	var profiles map[string]pythonProfile
	if err != nil || len(buf) > 64<<10 || json.Unmarshal(buf, &profiles) != nil {
		return nil, bad
	}
	profile, ok := profiles[name]
	if !ok || !imageID.MatchString(profile.Image) || len(profile.Packages) > 128 || profile.Packages["pytest"] == "" {
		return nil, bad
	}
	for k, v := range profile.Packages {
		if len(k) > 100 || !packageName.MatchString(k) || !packageVersion.MatchString(v) {
			return nil, bad
		}
	}
	return &profile, nil
}

func matchesPythonImage(profile *pythonProfile, image string) bool {
	return profile == nil || profile.Image == image
}

func validPythonCatalog(tests []pythonSuiteTest, files map[string]string) bool {
	if len(tests) == 0 || len(tests) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, t := range tests {
		source, ok := files[t.Path]
		if !pythonTestID.MatchString(t.ID) || seen[t.ID] || len(t.Name) > 256 || !suiteName.MatchString(t.Name) || !ok || t.Line < 1 || t.Line > strings.Count(source, "\n")+1 || t.Status != "" {
			return false
		}
		seen[t.ID] = true
	}
	return true
}

func (p *project) selectPythonTests(job *pythonJob, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	catalog := p.SuiteCatalog
	if job.Collect || job.Runner != "pytest" || len(ids) > 64 || catalog == nil || catalog.Candidate != p.Candidate || catalog.Digest != pythonInputDigest(*job) {
		return errors.New("현재 후보의 pytest 목록을 다시 수집하세요")
	}
	available := map[string]bool{}
	for _, item := range catalog.Tests {
		available[item.ID] = true
	}
	for _, id := range ids {
		if !available[id] {
			return errors.New("목록에 포함된 테스트를 중복 없이 선택하세요")
		}
		delete(available, id)
	}
	job.Selected = slices.Clone(ids)
	slices.Sort(job.Selected)
	return nil
}

func matchesPythonSelection(ids []string, tests []pythonSuiteTest) bool {
	if len(ids) == 0 {
		return true
	}
	seen := map[string]bool{}
	for _, t := range tests {
		seen[t.ID] = true
	}
	return len(ids) == len(tests) && len(seen) == len(tests) && !slices.ContainsFunc(ids, func(id string) bool { return !seen[id] })
}
