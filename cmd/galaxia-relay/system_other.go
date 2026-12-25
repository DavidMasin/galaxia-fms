//go:build !windows

package main

import "syscall"

func stayOnAdapter(int) func(string, string, syscall.RawConn) error { return nil }

func openFirewall() error { return nil }
