package httpc

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestCacheIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewResolver(time.Minute, 0)
		var hits atomic.Int32
		r.resolve = func(ctx context.Context, s string) ([]string, error) { hits.Add(1); return []string{s}, nil }
		a, _ := r.Get(t.Context(), "a")
		a[0] = "changed"
		b, _ := r.Get(t.Context(), "a")
		if b[0] != "a" || hits.Load() != 1 {
			t.Fatal(b)
		}
		time.Sleep(time.Minute)
		_, _ = r.Get(t.Context(), "a")
		if hits.Load() != 2 {
			t.Fatal("过期后没有查询")
		}
		for i := range maxHosts {
			_, _ = r.Get(t.Context(), fmt.Sprint(i))
		}
		if len(r.cache) != maxHosts {
			t.Fatal(len(r.cache))
		}
		r.Close()
	})
}
func TestLookupCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewResolver(time.Minute, 0)
		var count atomic.Int32
		r.resolve = func(ctx context.Context, s string) ([]string, error) {
			count.Add(1)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		for _, host := range []string{"a", "a", "b"} {
			go func() {
				if _, e := r.Get(t.Context(), host); !errors.Is(e, context.Canceled) {
					t.Error(e)
				}
			}()
		}
		synctest.Wait()
		if count.Load() != 2 {
			t.Fatal(count.Load())
		}
		r.Close()
		r.Close()
	})
}

func TestWaiterCancellationDoesNotCancelSharedLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := NewResolver(time.Minute, 0)
		defer r.Close()
		ready := make(chan struct{})
		var count atomic.Int32
		r.resolve = func(ctx context.Context, host string) ([]string, error) {
			count.Add(1)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-ready:
				return []string{"::1"}, nil
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		stopped := make(chan error, 1)
		go func() { _, err := r.Get(ctx, "local"); stopped <- err }()
		synctest.Wait()
		go func() {
			ips, err := r.Get(t.Context(), "local")
			if err != nil || len(ips) != 1 || ips[0] != "::1" {
				t.Error(ips, err)
			}
		}()
		synctest.Wait()
		cancel()
		if err := <-stopped; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		close(ready)
		synctest.Wait()
		if count.Load() != 1 {
			t.Fatal(count.Load())
		}
	})
}
