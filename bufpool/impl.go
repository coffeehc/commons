// Package bufpool 按长度复用字节切片。零值可用，首次使用后不得复制。
package bufpool

import "sync"

// Pool 隔离不同使用方的缓存。归还后调用方不能继续访问原切片。
type Pool struct{ sizes sync.Map }

func (p *Pool) bucket(n int) *sync.Pool {
	if v, ok := p.sizes.Load(n); ok {
		return v.(*sync.Pool)
	}
	v, _ := p.sizes.LoadOrStore(n, &sync.Pool{New: func() any { return make([]byte, n) }})
	return v.(*sync.Pool)
}

// GetByte 取得指定长度的缓冲区，内容可能来自上次使用。
func (p *Pool) GetByte(n int) []byte {
	if n <= 0 {
		return make([]byte, n)
	}
	return p.bucket(n).Get().([]byte)
}

// Put 归还完整切片，避免短切片长期占用大块内存。
func (p *Pool) Put(b []byte) {
	if len(b) > 0 && len(b) == cap(b) {
		p.bucket(len(b)).Put(b)
	}
}
