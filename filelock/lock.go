// Package filelock 协调进程内注册和跨进程文件锁。
package filelock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// ErrInUse 表示锁文件已由其他持有者占用。
var ErrInUse = errors.New("锁文件已被占用")

// Lock 保存一个活跃实例的进程内注册和操作系统文件锁。
type Lock struct {
	once sync.Once
	err  error
	// key 是规范化后的锁文件绝对路径，也是进程内 owner 唯一键。
	key string
	// file 持有跨进程独占锁；锁文件本身会保留以避免删除与重建之间的竞争。
	file *os.File
}

// lockRegistry 保存当前进程已经打开的锁文件。
type lockRegistry struct {
	// mutex 串行化 owner 的注册和释放。
	mutex sync.Mutex
	// owners 以规范化锁路径记录活跃 owner。
	owners map[string]struct{}
}

var activeLocks = &lockRegistry{owners: make(map[string]struct{})}

// Acquire 以非阻塞方式取得指定锁文件的独占使用权。
func Acquire(path string) (*Lock, error) {
	lockPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(lockPath))
	if err != nil {
		return nil, err
	}
	lockPath = filepath.Join(dir, filepath.Base(lockPath))
	activeLocks.mutex.Lock()
	if _, exists := activeLocks.owners[lockPath]; exists {
		activeLocks.mutex.Unlock()
		return nil, fmt.Errorf("%w: %s", ErrInUse, lockPath)
	}
	activeLocks.owners[lockPath] = struct{}{}
	activeLocks.mutex.Unlock()

	releaseRegistry := true
	defer func() {
		if releaseRegistry {
			activeLocks.release(lockPath)
		}
	}()
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开文件锁失败: %w", err)
	}
	locked, err := tryLockFile(file)
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("获取文件锁失败: %w", err)
	}
	if !locked {
		_ = file.Close()
		return nil, fmt.Errorf("%w: %s", ErrInUse, lockPath)
	}
	releaseRegistry = false
	return &Lock{key: lockPath, file: file}, nil
}

// Close 释放跨进程文件锁，并在文件关闭后释放进程内 owner 注册。
func (ownership *Lock) Close() error {
	if ownership == nil {
		return nil
	}
	ownership.once.Do(func() {
		unlockErr := unlockFile(ownership.file)
		closeErr := ownership.file.Close()
		activeLocks.release(ownership.key)
		ownership.err = errors.Join(unlockErr, closeErr)
	})
	return ownership.err
}

// release 删除一个进程内 owner 注册。
func (registry *lockRegistry) release(key string) {
	registry.mutex.Lock()
	delete(registry.owners, key)
	registry.mutex.Unlock()
}
