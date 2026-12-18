package main

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

type fileIntake struct {
	Ticket, Path, Text, Kind string
	Version                  int
}
type storageRow struct {
	Name   string
	Folder bool
	Size   int64
}
type storageView struct {
	Rows                     []storageRow
	Used, Limit, SourceBytes int64
	Files                    int
	Single                   bool
}

var invalidStoragePath = errors.New("작업공간 안의 일반 폴더와 파일 이름을 확인하세요")

func visibleName(s string) bool {
	return s != "" && !strings.HasPrefix(s, ".") && !strings.HasSuffix(s, ".") && strings.TrimSpace(s) == s &&
		!strings.ContainsAny(s, "/\\:*?\"<>|") && !strings.ContainsFunc(s, unicode.IsControl) && filepath.IsLocal(s) &&
		!slices.Contains([]string{"node_modules", "build", "dist", "vendor", "target"}, strings.ToLower(s))
}
func (p *project) storageDirOK(dir string) bool {
	if dir == "." {
		return true
	}
	if !fs.ValidPath(dir) || len(dir) > 1024 || strings.Count(dir, "/") > 20 {
		return false
	}
	current := "."
	for _, name := range strings.Split(dir, "/") {
		if !visibleName(name) {
			return false
		}
		current = path.Join(current, name)
		info, e := p.root.Lstat(current)
		if e != nil || !info.IsDir() {
			return false
		}
		if _, e = p.root.Stat(current + "/bin/go.exe"); e == nil {
			return false
		}
	}
	return true
}

func (p *project) folderView(dir string) (storageView, error) {
	v := storageView{Rows: []storageRow{}, Single: p.single != "", Limit: p.StorageLimit}
	if !p.storageDirOK(dir) || v.Single && dir != "." {
		return v, invalidStoragePath
	}
	if e := p.scan(); e != nil {
		return v, e
	}
	v.Files = len(p.Files)
	for _, file := range p.Files {
		info, e := p.root.Lstat(file)
		if e != nil || !info.Mode().IsRegular() {
			continue
		}
		v.SourceBytes += info.Size()
		if path.Dir(file) == dir {
			v.Rows = append(v.Rows, storageRow{path.Base(file), false, info.Size()})
		}
	}
	if !v.Single {
		dirs, e := fs.ReadDir(p.root.FS(), dir)
		if e != nil {
			return v, invalidStoragePath
		}
		for _, d := range dirs {
			if d.IsDir() && p.storageDirOK(path.Join(dir, d.Name())) {
				v.Rows = append(v.Rows, storageRow{d.Name(), true, 0})
			}
		}
	}
	slices.SortFunc(v.Rows, func(a, b storageRow) int {
		if a.Folder != b.Folder {
			if a.Folder {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if p.Beta {
		var e error
		v.Used, e = p.usedBytes()
		if e != nil {
			return v, errors.New("저장소 사용량 확인 실패")
		}
	} else {
		v.Used = v.SourceBytes
	}
	return v, nil
}

const startHTML = "<!doctype html>\n<html lang=\"ko\">\n<head><meta charset=\"utf-8\"><title>새 프로젝트</title></head>\n<body><h1>반가워요, KIKI!</h1></body>\n</html>\n"

func (p *project) manageFiles(c command) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.root == nil || p.Remote != "" || p.playOnly || p.ReadOnly || p.access != nil && (!p.Beta || !p.access.permit(c)) {
		return nil, errors.New("저장소 권한이 없습니다")
	}
	if p.Busy || p.Version != c.Version || len(p.Review) > 0 || p.Step < len(p.Plan) || p.terminals > 0 {
		return nil, errors.New("검토, 작업 계획과 터미널을 종료하고 목록을 다시 여세요")
	}
	if c.Choice == "cancel" {
		if p.intake != nil && p.intake.Ticket == c.Lang {
			p.intake = nil
		}
		return true, nil
	}
	if c.Choice == "list" {
		return p.folderView(c.Path)
	}
	if p.single != "" {
		return nil, errors.New("폴더로 프로젝트를 여세요")
	}
	if c.Choice == "create" {
		x := p.intake
		if x == nil || x.Version != p.Version || x.Ticket != c.Lang || !c.Confirmed {
			return nil, errors.New("생성 미리보기를 다시 확인하세요")
		}
		p.intake = nil
		c.Path = x.Path
		c.Text = x.Text
		c.Override = x.Kind == "project"
	}
	if !fs.ValidPath(c.Path) || len(c.Path) > 1024 || !visibleName(path.Base(c.Path)) || !p.storageDirOK(path.Dir(c.Path)) {
		return nil, invalidStoragePath
	}
	switch c.Choice {
	case "upload", "project", "blank":
		if !valid(c.Text) {
			return nil, errors.New("UTF-8 텍스트만 지원합니다 (최대 128 KiB)")
		}
		if _, e := p.root.Lstat(c.Path); !os.IsNotExist(e) {
			return nil, errors.New("같은 이름이 있습니다. 목록을 갱신하세요")
		}
		if c.Choice == "project" {
			c.Text = startHTML
		}
		if c.Choice == "blank" {
			c.Text = ""
		}
		p.intake = &fileIntake{rand.Text(), c.Path, c.Text, c.Choice, p.Version}
		return *p.intake, nil
	case "mkdir", "rmdir", "create":
	default:
		return nil, errors.New("지원하지 않는 저장소 작업")
	}
	if !c.Confirmed {
		return nil, errors.New("사용자 확인이 필요합니다")
	}
	betaDisk.Lock()
	defer betaDisk.Unlock()
	if c.Choice == "rmdir" {
		if !p.storageDirOK(c.Path) {
			return nil, invalidStoragePath
		}
		contents, e := fs.ReadDir(p.root.FS(), c.Path)
		if e != nil || len(contents) != 0 {
			return nil, errors.New("비어 있는 폴더만 삭제할 수 있습니다")
		}
		if e = p.root.Remove(c.Path); e != nil {
			return nil, errors.New("폴더 삭제 실패")
		}
	} else {
		if p.Beta {
			count := 0
			err := fs.WalkDir(p.root.FS(), ".", func(_ string, d fs.DirEntry, e error) error {
				if e != nil {
					return e
				}
				count++
				return nil
			})
			if err != nil || count > 1023 {
				return nil, errors.New("작업공간 파일과 폴더 수를 확인하세요 (최대 1024개)")
			}
			if e := p.room(int64(len(c.Text)) + 8192); e != nil {
				return nil, e
			}
		}
		if c.Choice == "mkdir" || c.Choice == "create" && c.Override {
			if e := p.root.Mkdir(c.Path, 0700); e != nil {
				return nil, errors.New("폴더 이름이 중복되거나 생성할 수 없습니다")
			}
		}
		if c.Choice == "create" {
			file := c.Path
			if c.Override {
				file += "/index.html"
			}
			if e := p.writeNew(file, c.Text); e != nil {
				if c.Override {
					_ = p.root.Remove(c.Path)
				}
				return nil, e
			}
			c.Path = file
		}
	}
	p.Version++
	return map[string]string{"Path": c.Path}, nil
}
func (p *project) writeNew(file, text string) error {
	if e := p.approvalLog("저장소 생성 요청"); e != nil {
		return errors.New("승인 기록 실패")
	}
	f, e := p.root.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("이름이 중복되거나 파일을 생성할 수 없습니다")
	}
	_, e = f.WriteString(text)
	e = errors.Join(e, f.Sync(), f.Close())
	if e != nil {
		_ = p.root.Remove(file)
		return errors.New("파일 저장 실패")
	}
	if e = p.approvalLog("저장소 생성 완료"); e != nil {
		return errors.New("파일이 저장됐지만 승인 기록에 실패했습니다. 목록을 갱신하세요")
	}
	return nil
}
