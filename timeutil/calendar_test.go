package timeutil

import (
	"testing"
	"time"
)

func TestWeekStart(t *testing.T) {
	a := time.Date(2025, 12, 29, 0, 0, 0, 0, Location())
	for i := range 7 {
		if got := WeekStart(a.AddDate(0, 0, i).Add(time.Hour)); got != a {
			t.Fatal(got)
		}
	}
}
