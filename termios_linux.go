//go:build linux
// +build linux

package main

import "golang.org/x/sys/unix"

func getTermiosGetReq() uint {
	return unix.TCGETS
}

func getTermiosSetReq() uint {
	return unix.TCSETS
}

