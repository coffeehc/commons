package bufpool

import (
	"sync"
	"testing"
)

func TestPool(t *testing.T) {
	var p Pool
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for i := range 20 {
				b := p.GetByte(i)
				if len(b) != i {
					t.Error(i)
				}
				p.Put(b)
			}
		})
	}
	wg.Wait()
}
