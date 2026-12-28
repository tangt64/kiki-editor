//go:build !windows

package main

import "os"

func renameNewFile(root *os.Root, from, to string) error {
	if err := root.Link(from, to); err != nil {
		return err
	}
	if err := root.Remove(from); err != nil {
		_ = root.Remove(to)
		return err
	}
	return nil
}
