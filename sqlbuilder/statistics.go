package sqlbuilder

import (
	"fmt"
	"time"

	"github.com/coffeehc/commons/timeutil"
)

func (r *StatisticsTimeRange) valid() bool {
	return r != nil && r.Type >= RangeType_Minute && r.Type <= RangeType_Year && (r.Type != RangeType_MinuteN || r.Interval > 0 && r.Interval <= 60)
}

// BuildTimeStamp 生成 MySQL 时间分桶表达式。列名由存储层指定。
func (r *StatisticsTimeRange) BuildTimeStamp(col string) (string, error) {
	if !r.valid() || !validColumn(col) {
		return "", fmt.Errorf("sqlbuilder: 无效的统计字段或时间区间")
	}
	col = quoteIdentifier(col)
	if r.Type == RangeType_Week {
		return fmt.Sprintf("DATE_SUB(DATE(%s), INTERVAL WEEKDAY(%s) DAY)", col, col), nil
	}
	if r.Type == RangeType_MinuteN {
		return fmt.Sprintf("TIMESTAMP(DATE(%s), MAKETIME(HOUR(%s), FLOOR(MINUTE(%s)/%d)*%d, 0))", col, col, col, r.Interval, r.Interval), nil
	}
	format := map[RangeType]string{RangeType_Minute: "%Y-%m-%d %H:%i:00", RangeType_Hour: "%Y-%m-%d %H:00:00", RangeType_Day: "%Y-%m-%d 00:00:00", RangeType_Month: "%Y-%m-01 00:00:00", RangeType_Year: "%Y-01-01 00:00:00"}[r.Type]
	return fmt.Sprintf("STR_TO_DATE(DATE_FORMAT(%s,'%s'),'%%Y-%%m-%%d %%H:%%i:%%s')", col, format), nil
}

// BuildPostgresTimeStamp 生成 PostgreSQL 时间分桶表达式。连接时区须与本地统计时区一致。
func (r *StatisticsTimeRange) BuildPostgresTimeStamp(col string) (string, error) {
	if !r.valid() || !validColumn(col) {
		return "", fmt.Errorf("sqlbuilder: 无效的统计字段或时间区间")
	}
	col = QuotePostgresIdentifier(col)
	if r.Type == RangeType_MinuteN {
		return fmt.Sprintf("date_trunc('hour', %s) + floor(extract(minute from %s)/%d)*%d*interval '1 minute'", col, col, r.Interval, r.Interval), nil
	}
	unit := map[RangeType]string{RangeType_Minute: "minute", RangeType_Hour: "hour", RangeType_Day: "day", RangeType_Week: "week", RangeType_Month: "month", RangeType_Year: "year"}[r.Type]
	return fmt.Sprintf("date_trunc('%s', %s)", unit, col), nil
}

// MaxBuckets 限制单次展开的桶数，返回的时间边界最多多一个。
const MaxBuckets = 100000

// GetTimestamps 按默认业务时区生成边界。超出资源或时间范围时返回 nil。
func (r *StatisticsTimeRange) GetTimestamps() []int64 {
	if r == nil {
		return nil
	}
	if !r.valid() || r.Start >= r.End {
		return []int64{r.Start}
	}
	times, _ := r.Boundaries(timeutil.Location(), MaxBuckets)
	return times
}

// Boundaries 返回覆盖起止时间的完整边界，单位为 Unix 纳秒。禁止静默返回部分结果。
func (r *StatisticsTimeRange) Boundaries(loc *time.Location, limit int) ([]int64, error) {
	if !r.valid() || r.Start >= r.End || loc == nil || limit < 1 || limit > MaxBuckets {
		return nil, fmt.Errorf("sqlbuilder: 无效统计范围、时区或桶数上限")
	}
	t := time.Unix(0, r.Start).In(loc)
	y, m, d := t.Date()
	h, minute := t.Hour(), t.Minute()
	step := 1
	switch r.Type {
	case RangeType_Year:
		m = 1
		fallthrough
	case RangeType_Month:
		d = 1
		fallthrough
	case RangeType_Week:
		if r.Type == RangeType_Week {
			y, m, d = timeutil.WeekStart(t).Date()
		}
		fallthrough
	case RangeType_Day:
		h = 0
		fallthrough
	case RangeType_Hour:
		minute = 0
	case RangeType_MinuteN:
		step = int(r.Interval)
		minute = minute / step * step
	}
	t = time.Date(y, m, d, h, minute, 0, 0, loc)
	if t.UnixNano() > r.Start {
		return nil, fmt.Errorf("sqlbuilder: 统计起点溢出")
	}
	times := []int64{t.UnixNano()}
	for t.UnixNano() < r.End {
		if len(times) > limit {
			return nil, fmt.Errorf("sqlbuilder: 统计超过 %d 个桶", limit)
		}
		prev := t.UnixNano()
		switch r.Type {
		case RangeType_Year:
			t = t.AddDate(1, 0, 0)
		case RangeType_Month:
			t = t.AddDate(0, 1, 0)
		case RangeType_Week:
			t = t.AddDate(0, 0, 7)
		case RangeType_Day:
			t = t.AddDate(0, 0, 1)
		case RangeType_Hour:
			t = t.Add(time.Hour)
		default:
			t = t.Add(time.Duration(min(step, 60-t.Minute())) * time.Minute)
		}
		if t.UnixNano() <= prev {
			return nil, fmt.Errorf("sqlbuilder: 统计终点溢出")
		}
		times = append(times, t.UnixNano())
	}
	return times, nil
}
