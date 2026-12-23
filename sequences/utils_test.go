package sequences

import "testing"

func TestLayout(t *testing.T) {
	for _, id := range []int64{1, 1<<18 - 1, 123456789012345678} {
		n := ParseSequenceToTime(id).UnixNano()
		if BuildMinSequence(n) > id || BuildMixSequence(n) < id || SequenceNoToId(SequenceIdToNo(id)) != id {
			t.Fatal(id)
		}
	}
	for _, s := range []string{"", "1", "20251201000000000zzzzzz"} {
		if SequenceNoToId(s) != 0 {
			t.Fatal(s)
		}
	}
}
