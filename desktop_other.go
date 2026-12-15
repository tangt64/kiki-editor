//go:build !windows

package main

import "errors"

var desktopErr = errors.New("Windows용 데스크톱에서 지원합니다")

func desktopKey(bool) error         { return desktopErr }
func desktopWindow(string) error    { return desktopErr }
func runDesktop(string, bool) error { return desktopErr }
