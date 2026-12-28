//go:build !linux

package usbnet

import "syscall"

func bindToDevice(string) func(network, address string, c syscall.RawConn) error { return nil }
