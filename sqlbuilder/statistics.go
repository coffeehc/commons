package sqlbuilder

import (
	"fmt"
	"time"

	"github.com/coffeehc/base/errors"
	"github.com/coffeehc/commons/utils"
)

func (impl *StatisticsTimeRange) BuildTimeStamp(timestampColName string) (string, error) {
	switch impl.Type {
	case RangeType_Minute:
		return fmt.Sprintf("STR_TO_DATE(DATE_FORMAT(%s,'%%Y-%%m-%%d %%H:%%i:00'),'%%Y-%%m-%%d %%H:%%i:%%s')", timestampColName), nil
	case RangeType_MinuteN:
		if impl.Interval <= 0 {
			return "", errors.MessageError("时间间隔必须大于零")
		}
		return fmt.Sprintf("STR_TO_DATE(DATE_FORMAT(concat(date(%s), ' ', HOUR (%s), ':', floor(MINUTE(%s)/%d)*%d), '%%Y-%%m-%%d %%H:%%i:00'),'%%Y-%%m-%%d %%H:%%i:%%s')", timestampColName, timestampColName, timestampColName, impl.Interval, impl.Interval), nil
	case RangeType_Hour:
		return fmt.Sprintf("STR_TO_DATE(DATE_FORMAT(%s,'%%Y-%%m-%%d %%H:00:00'),'%%Y-%%m-%%d %%H:%%i:%%s')", timestampColName), nil
	case RangeType_Day:
		return fmt.Sprintf("STR_TO_DATE(DATE_FORMAT(%s,'%%Y-%%m-%%d 00:00:00'),'%%Y-%%m-%%d %%H:%%i:%%s')", timestampColName), nil
	case RangeType_Week:
		return fmt.Sprintf("DATE_SUB(DATE(%s), INTERVAL WEEKDAY(%s) DAY)", timestampColName, timestampColName), nil
	case RangeType_Month:
		return fmt.Sprintf("STR_TO_DATE(DATE_FORMAT(%s,'%%Y-%%m-01 00:00:00'),'%%Y-%%m-%%d %%H:%%i:%%s')", timestampColName), nil
	case RangeType_Year:
		return fmt.Sprintf("STR_TO_DATE(DATE_FORMAT(%s,'%%Y-01-01 00:00:00'),'%%Y-%%m-%%d %%H:%%i:%%s')", timestampColName), nil
	default:
		return "", errors.MessageError("没有指定时间区间类型")
	}
}

func (impl *StatisticsTimeRange) GetTimestamps() []int64 {
	if impl == nil {
		return nil
	}
	times := []int64{
		impl.Start,
	}
	if impl.Type == RangeType_MinuteN && impl.Interval <= 0 {
		return times
	}
	for i := impl.Start; i < impl.End; {
		t := time.Unix(0, i).In(utils.TimeLocatioin)
		switch impl.Type {
		case RangeType_ALL:
			return times
		case RangeType_Minute:
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()+1, 0, 0, utils.TimeLocatioin)
		case RangeType_MinuteN:
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()+int(impl.Interval), 0, 0, utils.TimeLocatioin)
		case RangeType_Hour:
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, utils.TimeLocatioin)
		case RangeType_Day:
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, utils.TimeLocatioin)
		case RangeType_Week:
			t = t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
			t = time.Date(t.Year(), t.Month(), t.Day()+7, 0, 0, 0, 0, utils.TimeLocatioin)
		case RangeType_Month:
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, utils.TimeLocatioin)
		case RangeType_Year:
			t = time.Date(t.Year()+1, time.January, 1, 0, 0, 0, 0, utils.TimeLocatioin)
		default:
			return times
		}
		next := t.UnixNano()
		if next <= i {
			return times
		}
		i = next
		times = append(times, i)
	}
	return times
}
