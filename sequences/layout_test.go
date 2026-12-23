package sequences

import "testing"

func TestComposeSplit(t *testing.T) {
	for _, ms := range []int64{Epoch - 1, Epoch, Epoch + 12345678} {
		if id := Compose(ms, 0, 0, 0); id != MinID(ms) || TimestampMillis(id) != ms {
			t.Fatalf("毫秒下界 %d: %d", ms, id)
		}
		id := Compose(ms, IndexMask, MaxNodeID, MaxDCID)
		at, i, n, dc := Split(id)
		if id != MinID(ms+1)-1 || at != ms || i != IndexMask || n != MaxNodeID || dc != MaxDCID {
			t.Fatalf("毫秒上界 %d: %d %d %d %d", ms, at, i, n, dc)
		}
	}
}
