//go:build !windows

package config

import (
	"os"
	"syscall"
)

func lockHistory(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}
