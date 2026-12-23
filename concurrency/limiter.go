// Package concurrency 提供由调用方持有的并发额度控制。
package concurrency

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrInvalidLimit      = errors.New("并发上限必须为正")
	ErrUnbalancedRelease = errors.New("没有可释放的并发额度")
)

// Limiter 限制正在执行的任务数。通过 NewLimiter 构造，不可复制。
type Limiter struct {
	mu          sync.Mutex
	cond        *sync.Cond
	limit, used int
}

// NewLimiter 创建可动态调整上限的限制器。
func NewLimiter(limit int) (*Limiter, error) {
	if limit <= 0 {
		return nil, ErrInvalidLimit
	}
	l := &Limiter{limit: limit}
	l.cond = sync.NewCond(&l.mu)
	return l, nil
}

// Acquire 等待一个额度。成功后调用方须释放一次。
func (l *Limiter) Acquire(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used >= l.limit && ctx.Done() != nil {
		// 在同一把锁下唤醒，避免取消发生在条件检查与 Wait 之间。
		stop := context.AfterFunc(ctx, func() {
			l.mu.Lock()
			l.cond.Broadcast()
			l.mu.Unlock()
		})
		defer stop()
	}
	for l.used >= l.limit && ctx.Err() == nil {
		l.cond.Wait()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	l.used++
	return nil
}

// Release 释放一个额度，无额度时立即报错。
func (l *Limiter) Release() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.used == 0 {
		return ErrUnbalancedRelease
	}
	l.used--
	if l.used < l.limit {
		l.cond.Signal()
	}
	return nil
}

// Resize 扩容唤醒等待者，缩容允许已有任务自然退出。
func (l *Limiter) Resize(limit int) error {
	if limit <= 0 {
		return ErrInvalidLimit
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if limit > l.limit {
		l.cond.Broadcast()
	}
	l.limit = limit
	return nil
}

// Stats 在同一时刻读取占用数和上限。
func (l *Limiter) Stats() (used, limit int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.used, l.limit
}
