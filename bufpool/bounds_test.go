package bufpool

import "testing"

func TestSizeClasses(t *testing.T) {
	var p Pool
	for n, want := range map[int]int{-1: 0, 0: 0, 1: 256, 255: 256, 256: 256, 257: 512, 1 << 20: 1 << 20, 1<<20 + 1: 1<<20 + 1} {
		b := p.GetByte(n)
		if len(b) != max(0, n) || cap(b) != want {
			t.Fatal(n, len(b), cap(b))
		}
		p.Put(b)
	}
}
