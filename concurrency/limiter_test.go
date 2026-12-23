package concurrency

import (
	"context"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"
)

func TestResizeAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if _, err := NewLimiter(0); err != ErrInvalidLimit {
			t.Fatal(err)
		}
		l, _ := NewLimiter(1)
		if l.Resize(-1) != ErrInvalidLimit || l.Release() != ErrUnbalancedRelease {
			t.Fatal("无效操作")
		}
		if err := l.Acquire(t.Context()); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		ctx, cancel := context.WithCancel(t.Context())
		go func() { done <- l.Acquire(ctx) }()
		synctest.Wait()
		cancel()
		if err := <-done; err != context.Canceled {
			t.Fatal(err)
		}
		go func() { done <- l.Acquire(t.Context()) }()
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("超出额度")
		}
		if err := l.Resize(2); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if err := l.Resize(1); err != nil {
			t.Fatal(err)
		}
		go func() { done <- l.Acquire(t.Context()) }()
		l.Release()
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("缩容未生效")
		}
		l.Release()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		l.Release()
	})
}
func TestConcurrentLimit(t *testing.T) {
	l, _ := NewLimiter(3)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if err := l.Acquire(t.Context()); err != nil {
				t.Error(err)
				return
			}
			runtime.Gosched()
			if n, limit := l.Stats(); n > limit {
				t.Error(n)
			}
			if err := l.Release(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n, _ := l.Stats(); n != 0 {
		t.Fatal(n)
	}
}
