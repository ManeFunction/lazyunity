//go:build !windows

package main

import (
	"os"
	"syscall"
)

// relaunch replaces this process with the lazyunity at exe, just updated.
func relaunch(exe string) error {
	return syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), os.Environ())
}
