package main

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func renameNewFile(root *os.Root, from, to string) error {
	if !filepath.IsLocal(from) || !filepath.IsLocal(to) || filepath.Dir(from) != filepath.Dir(to) {
		return os.ErrInvalid
	}
	dir := filepath.Dir(from)
	inside, err := root.Stat(dir)
	if err != nil {
		return err
	}
	parent := filepath.Join(root.Name(), dir)
	outside, err := os.Stat(parent)
	if err != nil || !os.SameFile(inside, outside) {
		return os.ErrInvalid
	}
	a, err := windows.UTF16PtrFromString(filepath.Join(parent, filepath.Base(from)))
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(filepath.Join(parent, filepath.Base(to)))
	if err != nil {
		return err
	}
	return windows.MoveFile(a, b)
}
