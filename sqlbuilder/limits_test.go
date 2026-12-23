package sqlbuilder

import (
	"math"
	"testing"
	"time"
)

func TestBoundariesLimit(t *testing.T) {
	r := &StatisticsTimeRange{Start: 0, End: int64(2 * time.Minute), Type: RangeType_Minute}
	if v, err := r.Boundaries(time.UTC, 2); err != nil || len(v) != 3 {
		t.Fatal(v, err)
	}
	if v, err := r.Boundaries(time.UTC, 1); err == nil || v != nil {
		t.Fatal("不能返回部分结果")
	}
	r.Start = math.MaxInt64 - 1
	r.End = math.MaxInt64
	if v, err := r.Boundaries(time.UTC, 1); err == nil || v != nil {
		t.Fatal("终点溢出")
	}
	r.Start = 0
	if v := r.GetTimestamps(); v != nil {
		t.Fatal("未限制默认展开数量")
	}
}

func TestStrictUpdateRejectsMixedRequest(t *testing.T) {
	fields := []*Field{{ColName: "name", FieldValue: NewValueWithString("A", false)}, {ColName: "role", FieldValue: NewValueWithInt(1, false)}}
	allowed := map[string]bool{"name": true}
	if _, err := BuildUpdate("users", 1, allowed, fields, nil); err != nil {
		t.Fatal(err)
	}
	if out, err := BuildUpdateStrict("users", 1, allowed, fields, nil); err == nil || out != nil {
		t.Fatal("部分写入")
	}
	if out, err := BuildUpdateStrict("users", 1, allowed, fields[:1], nil); err != nil || out == nil {
		t.Fatal(err)
	}
}
