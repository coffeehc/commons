//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !windows

package filelock

import "os"

// tryLockFile 依靠进程内 registry 保护不具备文件锁实现的平台。
func tryLockFile(_ *os.File) (bool, error) {
	return true, nil
}

// unlockFile 在不具备文件锁实现的平台无需额外操作。
func unlockFile(_ *os.File) error {
	return nil
}
