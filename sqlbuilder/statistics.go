package sqlbuilder

import (
	"fmt"
	"time"

	"github.com/coffeehc/commons/utils"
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

// GetTimestamps 从覆盖 Start 的桶起点开始，保留覆盖 End 的右边界。每小时重新对齐分钟桶。
func (r *StatisticsTimeRange) GetTimestamps() []int64 {
	if r == nil {
		return nil
	}
	if !r.valid() || r.Start >= r.End {
		return []int64{r.Start}
	}
	loc := utils.TimeLocatioin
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
			d -= (int(t.Weekday()) + 6) % 7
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
		return nil
	}
	times := []int64{t.UnixNano()}
	for t.UnixNano() < r.End {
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
			break
		}
		times = append(times, t.UnixNano())
	}
	return times
}
