package sqlbuilder

import (
	"testing"
	"time"

	"github.com/coffeehc/commons/timeutil"
)

func TestInvalidMinuteIntervalTerminates(t *testing.T) {
	for _, interval := range []int64{0, -1} {
		rangeValue := &StatisticsTimeRange{Type: RangeType_MinuteN, Start: time.Date(2026, 10, 1, 0, 0, 0, 0, timeutil.Location()).UnixNano(), End: time.Date(2026, 10, 1, 1, 0, 0, 0, timeutil.Location()).UnixNano(), Interval: interval}
		if _, err := rangeValue.BuildTimeStamp("created_at"); err == nil {
			t.Fatal("nonpositive SQL time interval accepted")
		}
		if got := rangeValue.GetTimestamps(); len(got) != 1 || got[0] != rangeValue.Start {
			t.Fatalf("invalid interval expanded: %v", got)
		}
	}
}

func TestCalendarBucketsMatchMondayAndJanuaryBoundaries(t *testing.T) {
	for _, scenario := range []struct {
		name             string
		kind             RangeType
		start, end, next time.Time
	}{
		{"week", RangeType_Week, time.Date(2026, 10, 11, 13, 30, 0, 0, timeutil.Location()), time.Date(2026, 10, 12, 0, 0, 0, 0, timeutil.Location()), time.Date(2026, 10, 12, 0, 0, 0, 0, timeutil.Location())},
		{"year", RangeType_Year, time.Date(2026, 10, 11, 13, 30, 0, 0, timeutil.Location()), time.Date(2027, 1, 1, 0, 0, 0, 0, timeutil.Location()), time.Date(2027, 1, 1, 0, 0, 0, 0, timeutil.Location())},
		{"hour", RangeType_Hour, time.Date(2026, 10, 11, 13, 30, 0, 0, timeutil.Location()), time.Date(2026, 10, 11, 14, 0, 0, 0, timeutil.Location()), time.Date(2026, 10, 11, 14, 0, 0, 0, timeutil.Location())},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			rangeValue := &StatisticsTimeRange{Type: scenario.kind, Start: scenario.start.UnixNano(), End: scenario.end.UnixNano()}
			got := rangeValue.GetTimestamps()
			if len(got) != 2 || got[1] != scenario.next.UnixNano() {
				t.Fatalf("next bucket %v want %v", got, scenario.next)
			}
		})
	}
}
