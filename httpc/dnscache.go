package httpc

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"time"
)

// DefaultResolver 是 DNS 查询使用的 Go 解析器。
var DefaultResolver = &net.Resolver{PreferGo: true}

const maxHosts = 1024

type answer struct {
	ips     []string
	expires time.Time
}
type lookup struct {
	done chan struct{}
	ips  []string
	err  error
}

// Resolver 按主机合并查询。缓存有容量上限，返回的地址由调用方持有。
type Resolver struct {
	ResolverTimeout time.Duration
	mu              sync.Mutex
	ttl             time.Duration
	cache           map[string]answer
	pending         map[string]*lookup
	ctx             context.Context
	cancel          context.CancelFunc
	workers         sync.WaitGroup
	resolve         func(context.Context, string) ([]string, error)
}

// NewResolver 创建按需缓存。只有显式配置正刷新间隔才启动后台任务，使用后调用 Close。
func NewResolver(ttl, refreshRate time.Duration) *Resolver {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Resolver{ResolverTimeout: 5 * time.Second, ttl: ttl, cache: make(map[string]answer), pending: make(map[string]*lookup), ctx: ctx, cancel: cancel, resolve: DefaultResolver.LookupHost}
	if refreshRate > 0 && ttl > 0 {
		r.workers.Go(func() {
			timer := time.NewTicker(refreshRate)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
					r.Refresh()
				}
			}
		})
	}
	return r
}

// Close 取消查询与定时刷新，等待工作者退出，可重复调用。
func (r *Resolver) Close() {
	r.mu.Lock()
	r.cancel()
	clear(r.cache)
	r.mu.Unlock()
	r.workers.Wait()
}

// Get 命中未过期记录时直接返回。
func (r *Resolver) Get(ctx context.Context, host string) ([]string, error) {
	return r.get(ctx, host, false)
}

// Lookup 跳过缓存读取，保留裸 IPv6 地址。
func (r *Resolver) Lookup(ctx context.Context, host string) ([]string, error) {
	return r.get(ctx, host, true)
}

func (r *Resolver) get(ctx context.Context, host string, force bool) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if err := r.ctx.Err(); err != nil {
		r.mu.Unlock()
		return nil, err
	}
	if a, ok := r.cache[host]; ok && !force && time.Now().Before(a.expires) {
		r.mu.Unlock()
		return slices.Clone(a.ips), nil
	}
	call := r.pending[host]
	if call == nil {
		if len(r.pending) >= maxHosts {
			r.mu.Unlock()
			return nil, errors.New("DNS 未完成查询数已达上限")
		}
		call = &lookup{done: make(chan struct{})}
		r.pending[host] = call
		// 等待方单独取消，不能中断同一主机的其他等待方。
		r.workers.Go(func() { r.run(host, call) })
	}
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-call.done:
		return slices.Clone(call.ips), call.err
	}
}
func (r *Resolver) run(host string, call *lookup) {
	ctx, cancel := context.WithTimeout(r.ctx, r.ResolverTimeout)
	defer cancel()
	call.ips, call.err = r.resolve(ctx, host)
	if call.err == nil && len(call.ips) == 0 {
		call.err = errors.New("DNS 未返回地址")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.pending, host)
	if r.ctx.Err() != nil {
		call.err = r.ctx.Err()
		call.ips = nil
	}
	if call.err == nil && r.ttl > 0 {
		if _, ok := r.cache[host]; !ok && len(r.cache) >= maxHosts {
			var oldest string
			var expires time.Time
			for k, v := range r.cache {
				if expires.IsZero() || v.expires.Before(expires) {
					oldest, expires = k, v.expires
				}
			}
			delete(r.cache, oldest)
		}
		r.cache[host] = answer{call.ips, time.Now().Add(r.ttl)}
	}
	close(call.done)
}

// Refresh 淘汰过期记录并刷新其余主机。
func (r *Resolver) Refresh() {
	r.mu.Lock()
	hosts := make([]string, 0, len(r.cache))
	for host, a := range r.cache {
		if time.Now().Before(a.expires) {
			hosts = append(hosts, host)
		} else {
			delete(r.cache, host)
		}
	}
	r.mu.Unlock()
	for _, host := range hosts {
		if r.ctx.Err() != nil {
			return
		}
		_, _ = r.Lookup(r.ctx, host)
	}
}
