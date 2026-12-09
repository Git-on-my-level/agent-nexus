//go:build unix

package storage

import (
	"fmt"
	"os"
	"syscall"
)

func privateAccessBackupScratchName() (string, error) {
	euid := os.Geteuid()
	if euid < 0 {
		return "", errBackupScratchNotPrivate
	}
	return fmt.Sprintf("anx-backup-verification-%d", euid), nil
}

func securePrivateAccessBackupScratch(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errBackupScratchNotPrivate
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	euid := os.Geteuid()
	if !ok || euid < 0 || stat.Uid != uint32(euid) || info.Mode().Perm() != 0700 {
		return errBackupScratchNotPrivate
	}
	return nil
}

func securePrivateAccessBackupPayload(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return errBackupScratchNotPrivate
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	euid := os.Geteuid()
	if !ok || euid < 0 || stat.Uid != uint32(euid) {
		return errBackupScratchNotPrivate
	}
	if info.Mode().Perm() == 0600 {
		return nil
	}
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	info, err = os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return errBackupScratchNotPrivate
	}
	return nil
}
