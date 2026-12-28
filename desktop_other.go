//go:build !windows && !linux

package main

import (
	"errors"
	"fmt"
)

var desktopErr = errors.New("Windows와 Linux에서 데스크톱을 지원합니다")

func desktopKey(bool) error         { return desktopErr }
func desktopWindow(string) error    { return desktopErr }
func runDesktop(string, bool) error { return desktopErr }

func desktopStartupError(err error) { fmt.Println(err) }
