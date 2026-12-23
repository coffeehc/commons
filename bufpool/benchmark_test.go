package bufpool

import (
	"strconv"
	"testing"
)

func BenchmarkPool(b *testing.B) {
	for _, size := range []int{256, 4096, 1 << 20, 1<<20 + 1} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			var p Pool
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					buf := p.GetByte(size)
					buf[0] = 1
					p.Put(buf)
				}
			})
		})
	}
}
