//go:build !windows

package client

func defaultShell() string { return "/bin/sh" }
