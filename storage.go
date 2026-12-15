package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

func source(root *os.Root, p string) (string, error) {
	info, err := root.Lstat(p)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("일반 파일만 열 수 있습니다")
	}
	f, err := root.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return readText(f)
}

func verify(root *os.Root, c change) error {
	text, e := source(root, c.Path)
	if e != nil {
		return e
	}
	if text != c.Base {
		return fmt.Errorf("%s 외부 변경 감지. 원본을 다시 열어 주세요", c.Path)
	}
	return nil
}

func stage(root *os.Root, p, text string, mode os.FileMode) (string, error) {
	tmp := filepath.Join(filepath.Dir(p), ".kiki-"+rand.Text())
	f, e := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	_, e = f.WriteString(text)
	if e == nil {
		e = f.Chmod(mode.Perm())
	}
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		root.Remove(tmp)
		return "", e
	}
	return tmp, nil
}

func renameFile(root *os.Root, from, to string) error {
	if runtime.GOOS != "windows" {
		return root.Rename(from, to)
	}
	// Windows renameat can return ERROR_INVALID_HANDLE. Validate the common directory before MoveFileEx.
	if !filepath.IsLocal(from) || !filepath.IsLocal(to) || filepath.Dir(from) != filepath.Dir(to) {
		return os.ErrInvalid
	}
	dir := filepath.Dir(to)
	anchored, err := root.Stat(dir)
	if err != nil {
		return err
	}
	path := filepath.Join(root.Name(), dir)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(anchored, info) {
		return os.ErrInvalid
	}
	return os.Rename(filepath.Join(path, filepath.Base(from)), filepath.Join(path, filepath.Base(to)))
}

func commit(root *os.Root, changes []change) error {
	return replaceBatch(root, changes, func(a, b string) error { return renameFile(root, a, b) })
}

// Stage the forward and reverse write before replacing any originals.
func replaceBatch(root *os.Root, changes []change, rename func(string, string) error) error {
	type pair struct{ next, backup string }
	files := make([]pair, len(changes))
	defer func() {
		for _, f := range files {
			if f.next != "" {
				root.Remove(f.next)
			}
			if f.backup != "" {
				root.Remove(f.backup)
			}
		}
	}()
	for i, c := range changes {
		if err := verify(root, c); err != nil {
			return err
		}
		info, e := root.Stat(c.Path)
		if e != nil {
			return e
		}
		if info.Mode().Perm()&0200 == 0 {
			return fmt.Errorf("%s 읽기 전용 파일입니다", c.Path)
		}
		files[i].next, e = stage(root, c.Path, c.Text, info.Mode())
		if e != nil {
			return e
		}
		files[i].backup, e = stage(root, c.Path, c.Base, info.Mode())
		if e != nil {
			return e
		}
	}
	for i, c := range changes {
		err := verify(root, c)
		if err == nil {
			err = rename(files[i].next, c.Path)
		}
		if err == nil {
			files[i].next = ""
			continue
		}
		for j := i - 1; j >= 0; j-- {
			prev := changes[j]
			undoErr := verify(root, change{prev.Path, prev.Text, prev.Base})
			if undoErr == nil {
				undoErr = renameFile(root, files[j].backup, prev.Path)
			}
			if undoErr != nil {
				err = errors.Join(err, fmt.Errorf("복구 실패. 백업 %s 보존: %w", files[j].backup, undoErr))
			}
			files[j].backup = ""
		}
		return err
	}
	return nil
}

func inverse(changes []change) []change {
	out := slices.Clone(changes)
	for i, c := range out {
		out[i] = change{c.Path, c.Text, c.Base}
	}
	return out
}
