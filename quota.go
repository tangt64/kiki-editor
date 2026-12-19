package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

var betaDisk sync.Mutex
var quotaFull = errors.New("개인 저장소 한도 초과 · 보관본을 정리하거나 관리자에게 문의하세요")

func quotaBytes() int64 {
	n, err := strconv.Atoi(os.Getenv("KIKI_BETA_STORAGE_MIB"))
	if err != nil || n < 1 || n > 1024 {
		n = 64
	}
	return int64(n) << 20
}
func (p *project) usedBytes() (int64, error) {
	var total int64
	for _, dir := range []string{p.root.Name(), p.private} {
		if dir == "" {
			continue
		}
		e := filepath.WalkDir(dir, func(path string, d fs.DirEntry, e error) error {
			if path == dir && os.IsNotExist(e) {
				return nil
			}
			if e != nil {
				return e
			}
			if d.Type().IsRegular() {
				i, e := d.Info()
				if e != nil {
					return e
				}
				total += i.Size()
			}
			return nil
		})
		if e != nil {
			return 0, e
		}
	}
	return total, nil
}
func (p *project) room(growth int64) error {
	if !p.Beta || growth <= 0 {
		return nil
	}
	total, e := p.usedBytes()
	if e != nil {
		return errors.New("저장소 사용량 확인 실패")
	}
	limit := quotaBytes()
	if p.StorageLimit > 0 {
		limit = min(limit, p.StorageLimit)
	}
	if total+growth > limit {
		return quotaFull
	}
	return nil
}
func (p *project) savePrivate(path string, v any) error {
	if p.Beta {
		betaDisk.Lock()
		defer betaDisk.Unlock()
		raw, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			return e
		}
		growth := int64(len(raw))
		if i, e := os.Stat(path); e == nil {
			growth -= i.Size()
		}
		if e = p.room(growth); e != nil {
			return e
		}
	}
	return writeSettings(path, v)
}
func (p *project) approveFiles(changes []change, outcome string) (error, error) {
	if p.Beta {
		betaDisk.Lock()
		defer betaDisk.Unlock()
		var delta int64
		for _, c := range changes {
			delta += int64(len(c.Text) - len(c.Base))
		}
		if e := p.room(max(delta, 0) + 8192); e != nil {
			return e, nil
		}
	}
	if e := p.approvalLog(outcome + " 요청"); e != nil {
		return errors.New("승인 기록 실패"), nil
	}
	if e := commit(p.root, changes); e != nil {
		_ = p.approvalLog("저장 실패")
		return e, nil
	}
	return nil, p.approvalLog(outcome + " 저장 완료")
}
