package main

import (
	"os"
	"path/filepath"
	"strings"
)

// A missing filename supplied explicitly to ke is a request to create an
// empty file. O_EXCL ensures concurrent creation cannot overwrite anything.
func openNewTerminalFile(target string) (string, error) {
	if target == "" || strings.HasSuffix(target, "/") || strings.HasSuffix(target, "\\") {
		return "", os.ErrInvalid
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return "", err
	}
	name := filepath.Base(target)
	if !visibleName(name) {
		return "", invalidStoragePath
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return "", err
	}
	defer root.Close()
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	if err = f.Close(); err != nil {
		return "", err
	}
	return filepath.Join(parent, name), nil
}
