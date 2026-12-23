//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || windows

package filelock

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProcessLock(t *testing.T) {
	if path := os.Getenv("COMMONS_LOCK_TEST_PATH"); path != "" {
		if _, err := Acquire(path); !errors.Is(err, ErrInUse) {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "owner.lock")
	lock, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	alias := filepath.Join(dir, "link")
	if err = os.Symlink(dir, alias); err == nil {
		if _, err = Acquire(filepath.Join(alias, "owner.lock")); !errors.Is(err, ErrInUse) {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestProcessLock$")
	cmd.Env = append(os.Environ(), "COMMONS_LOCK_TEST_PATH="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
}
