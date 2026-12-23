package sqlbuilder

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coffeehc/commons/timeutil"
)

func TestWriteContracts(t *testing.T) {
	cols := map[string]bool{"n": true, "s": true, "b": true, "x": true}
	fields := []*Field{{ColName: "s", FieldValue: NewValueWithString("", false)}, {ColName: "n", FieldValue: NewValueWithStatus(0, false)}, {ColName: "b", FieldValue: NewValueWithBool(false)}, {ColName: "x", FieldValue: NewValueWithNull()}}
	x, e := BuildUpdate("users", 3, cols, fields, []*Condition{NewCondtion("status", "=", NewValueWithStatus(0, false))})
	if e != nil || !reflect.DeepEqual(x.Params, []any{"", int64(0), false, nil, int64(3), int64(0)}) {
		t.Fatal(x, e)
	}
	for _, v := range []*Value{nil, NewValueWithNull(), NewValueWithStatus(-1, false)} {
		if _, e := BuildUpdate("users", 3, cols, fields, []*Condition{NewCondtion("status", "=", v)}); e == nil {
			t.Fatal("非法条件被忽略")
		}
	}
	for _, k := range []SegmentType{SegmentInsert, SegmentUpdate, SegmentMySQLUpsert} {
		sql, args, e := BuildSQLSegment(map[string]any{"z": 1, "a": 2}, "demo.users", k)
		if e != nil || args[0] != 2 || args[1] != 1 || !strings.Contains(sql, "`demo`.`users`") || strings.Count(sql, "?") != len(args) {
			t.Fatal(sql, args, e)
		}
	}
	if _, e := AppendLimit("select 1", nil, 30, &PageQuery{PageIndex: math.MaxInt64}); e == nil {
		t.Fatal("偏移溢出")
	}
	detail, _, e := BuildQuery("id,g.name AS label", "items", 10, &Query{}, &QueryOptions{Join: &JoinCondition{TableName: "groups", TableAlisa: "g", TableColName: "group_id", JoinTableColName: "id"}})
	if e != nil || !strings.Contains(detail.Sql, "`t1`.`name` AS `label`") {
		t.Fatal(detail, e)
	}
}
func TestProjectionAndValues(t *testing.T) {
	const projection = "COALESCE(a, b, 'a,b,c') AS val"
	detail, _, err := BuildQuery(projection+",id", "items", 10, &Query{}, nil)
	if err != nil || !strings.Contains(detail.Sql, projection+",`id`") {
		t.Fatal(detail, err)
	}
	if NewValueWithTime(time.Unix(0, 0), true) == nil || NewValueWithTime(time.Time{}, false) != nil || NewValueWithTimeArray([]time.Time{{}}) != nil {
		t.Fatal("时间值超出纳秒范围或误丢弃时间戳零值")
	}
	for _, v := range []*Value{NewValueWithDouble(math.NaN(), false), NewValueWithDoubleArray([]float64{math.Inf(1)}), NewValueWithStatuses([]int64{-1})} {
		if getConditionFieldValue(NewCondtion("value", "=", v)) != nil {
			t.Fatalf("不应接受 %v", v)
		}
	}
}

func TestMinuteAlignment(t *testing.T) {
	at := func(m int) int64 { return time.Date(2026, 1, 1, 10, m, 0, 0, timeutil.Location()).UnixNano() }
	r := &StatisticsTimeRange{Type: RangeType_MinuteN, Start: at(7), End: at(61), Interval: 25}
	if got := r.GetTimestamps(); !reflect.DeepEqual(got, []int64{at(0), at(25), at(50), at(60), at(85)}) {
		t.Fatal(got)
	}
	if sql, e := r.BuildPostgresTimeStamp("t.at"); e != nil || !strings.Contains(sql, `"t"."at"`) {
		t.Fatal(sql, e)
	}
	if sql, e := r.BuildTimeStamp("t.at"); e != nil || !strings.Contains(sql, "MINUTE(`t`.`at`)/25") {
		t.Fatal(sql, e)
	}
}
