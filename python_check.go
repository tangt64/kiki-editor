package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type pythonCall struct {
	Function string
	Args     []json.RawMessage
}
type pythonJob struct {
	Files         map[string]string `json:",omitempty"`
	Runner        string            `json:",omitempty"`
	Profile       string            `json:",omitempty"`
	ProfileDigest string            `json:",omitempty"`
	Collect       bool              `json:",omitempty"`
	Selected      []string          `json:",omitempty"`
	Code          string
	Calls         []pythonCall
}
type pythonReply struct {
	Tests  []pythonSuiteTest
	Image  string
	Error  string
	Values []json.RawMessage
}
type pythonCase struct {
	Rule             int
	Expected, Actual string
	Pass             bool
}
type pythonResults struct {
	ElapsedMS int64
	Inputs    string
	Rules     []string
	Cases     []pythonCase
}

var pythonLine = regexp.MustCompile("^([1-9][0-9]?) +([A-Za-z][A-Za-z0-9_]{0,63})\\((.*)\\) *=> *(.+)$")

// The expected output never enters the sandbox. Only the editor compares results.
func parsePythonCases(code, rules, inputs string) (pythonJob, *pythonResults, error) {
	job := pythonJob{Code: code}
	proof := &pythonResults{Rules: strings.Split(rules, "\n"), Inputs: inputs}
	if len(code) > 65536 || len(inputs) > 8192 || len(rules) > 12000 || strings.TrimSpace(rules) == "" || len(proof.Rules) > 32 {
		return job, nil, errors.New("후보 64 KiB · 테스트 8 KiB · 요구사항 1~32개를 확인하세요")
	}
	for i, line := range strings.Split(strings.TrimSpace(inputs), "\n") {
		m := pythonLine.FindStringSubmatch(strings.TrimSpace(line))
		var args []json.RawMessage
		if len(m) != 5 || i >= 32 || json.Unmarshal([]byte("["+m[3]+"]"), &args) != nil || len(args) > 16 || !json.Valid([]byte(m[4])) {
			return job, nil, fmt.Errorf("테스트 %d행 · 번호 함수(JSON 인자) => JSON 기댓값 형식, 최대 32행", i+1)
		}
		n, _ := strconv.Atoi(m[1])
		if n > len(proof.Rules) {
			return job, nil, fmt.Errorf("테스트 %d행의 요구사항 번호가 없습니다", i+1)
		}
		job.Calls = append(job.Calls, pythonCall{m[2], args})
		proof.Cases = append(proof.Cases, pythonCase{Rule: n, Expected: m[4]})
	}
	return job, proof, nil
}
func jsonValue(b []byte) string {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return ""
	}
	encoded, _ := json.Marshal(v)
	return string(encoded)
}

func pythonDispatch(ctx context.Context, dir string, job pythonJob) (pythonReply, error) {
	var res pythonReply
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return res, err
	}
	name := filepath.Join(dir, hex.EncodeToString(id[:]))
	tmp, in, out := name+".new", name+".in", name+".out"
	defer os.Remove(tmp)
	defer os.Remove(in)
	defer os.Remove(out)
	data, err := json.Marshal(job)
	if err != nil {
		return res, err
	}
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return res, err
	}
	if err = os.Chmod(tmp, 0660); err != nil {
		return res, err
	}
	if err = os.Rename(tmp, in); err != nil {
		return res, err
	}
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return res, ctx.Err()
		case <-ticker.C:
			info, err := os.Lstat(out)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || !info.Mode().IsRegular() || info.Size() > 262144 {
				return res, errors.New("격리 결과 파일 오류")
			}
			raw, err := os.ReadFile(out)
			if err != nil {
				return res, err
			}
			err = json.Unmarshal(raw, &res)
			return res, err
		}
	}
}

func (p *project) checkPython(ctx context.Context, c command) (snapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	dir := os.Getenv("KIKI_PYTHON_QUEUE")
	if c.Action != "pythonCheck" || !c.Confirmed || !p.PythonCheck || !filepath.IsAbs(dir) || p.access == nil || !p.access.permit(c) ||
		p.Busy || p.ReadOnly || p.Remote != "" || p.terminals > 0 || c.Version != p.Version || p.Candidate == "" || c.Choice != p.Candidate ||
		len(p.Review) != 1 || p.Review[0].Path != c.Path || !strings.HasSuffix(strings.ToLower(c.Path), ".py") {
		return snapshot{}, errors.New("Python 검증 권한, 실행 동의와 현재 후보를 확인하세요")
	}
	d := p.Review[0]
	code, e := d.selected()
	if e != nil || code == d.Base || p.validate(p.inputs) != nil {
		return snapshot{}, errors.New("변경된 Python 후보와 원본을 확인하세요")
	}
	job, result, e := parsePythonCases(code, c.Text, c.PythonCases)
	if e != nil {
		return snapshot{}, e
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	p.Busy = true
	p.cancel = cancel
	p.mu.Unlock()
	started := time.Now()
	reply, err := pythonDispatch(ctx, dir, job)
	p.mu.Lock()
	p.Busy = false
	p.cancel = nil
	if c.Version != p.Version || c.Choice != p.Candidate || !p.access.permit(c) || p.validate(p.inputs) != nil {
		return snapshot{}, errors.New("만료된 검증 결과")
	}
	proof := &executionProof{Candidate: c.Choice, Path: c.Path, Environment: "Python · Podman", CheckedAt: time.Now().UTC(), Tests: map[string]string{}}
	failed := true
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		proof.Kind, proof.Status = "cancelled", "검사 중지 · 결과 미확인"
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || reply.Error == "timeout":
		proof.Kind, proof.Status = "timeout", "Python 검사 시간 초과"
	case err != nil || reply.Error == "environment":
		proof.Kind, proof.Status = "environment", "Python 격리 환경 오류 · 결과 미확인"
	case reply.Error != "" || len(reply.Values) != len(result.Cases):
		proof.Kind, proof.Status = "build", "Python 실행 실패 · 문법, 함수명, 인자와 실행 한도를 확인하세요"
	default:
		result.ElapsedMS = time.Since(started).Milliseconds()
		proof.Python = result
		passed := 0
		for i, raw := range reply.Values {
			test := &result.Cases[i]
			test.Actual = string(raw)
			test.Pass = jsonValue(raw) == jsonValue([]byte(test.Expected))
			if test.Pass {
				passed++
			}
		}
		failed = passed != len(result.Cases)
		proof.Status = fmt.Sprintf("Python 테스트 %d/%d 통과", passed, len(result.Cases))
		if failed {
			proof.Kind = "test"
		}
	}
	if err := p.applyVerification(proof, failed); err != nil {
		return snapshot{}, err
	}
	return p.snapshot, nil
}
