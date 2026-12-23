// Package bufpool 按容量分级复用字节切片，零值可用，首次使用后不得复制。
package bufpool

import (
	"math/bits"
	"sync"
)

const (
	minShift = 8
	maxShift = 20
)

// Pool 复用 256 字节至 1 MiB 的二次幂容量。归还后禁止继续访问。
type Pool struct {
	buckets [maxShift - minShift + 1]sync.Pool
}

// GetByte 返回指定长度，内容可能来自上次使用。非正长度返回空切片。
func (p *Pool) GetByte(n int) []byte {
	if n <= 0 {
		return []byte{}
	}
	if n > 1<<maxShift {
		return make([]byte, n)
	}
	shift := max(minShift, bits.Len(uint(n-1)))
	if v := p.buckets[shift-minShift].Get(); v != nil {
		return v.([]byte)[:n]
	}
	return make([]byte, n, 1<<shift)
}

// Put 只接受同一池借出的原切片，禁止用外部数组或重新限制容量的子切片归还。
// 仅凭切片无法辨别底层分配大小。处理敏感数据时，先清零整个容量。
func (p *Pool) Put(b []byte) {
	n := cap(b)
	if n < 1<<minShift || n > 1<<maxShift || n&(n-1) != 0 {
		return
	}
	p.buckets[bits.TrailingZeros(uint(n))-minShift].Put(b[:n])
}
