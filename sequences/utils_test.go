package sequences

import (
	"math"
	"testing"
)

func TestNumber(t *testing.T) {
	for _, id := range []int64{math.MinInt64, -1, 0, 1, 1<<18 - 1, 123456789012345678, math.MaxInt64} {
		ms := ParseSequenceToTime(id).UnixMilli()
		got, err := ParseNumber(FormatNumber(id))
		if err != nil || got != id || id < MinID(ms) || id > MaxID(ms) {
			t.Fatal(id, got, err)
		}
	}
	if got := FormatNumber(MaxID(1767196800000)); got != "202601010000000000" {
		t.Fatal(got)
	}
	for _, s := range []string{"", "1", "20251201000000000zzzzzz", "999901010000000000", "202602300000000000"} {
		if _, err := ParseNumber(s); err == nil {
			t.Fatal(s)
		}
	}
}
