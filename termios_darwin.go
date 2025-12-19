//go:build darwin
// +build darwin

package main

import "golang.org/x/sys/unix"

func getTermiosGetReq() uint {
	return unix.TIOCGETA
}

func getTermiosSetReq() uint {
	return unix.TIOCSETA
}

