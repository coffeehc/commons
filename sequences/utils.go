package sequences

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/coffeehc/commons/timeutil"
)

// ErrInvalidNumber 表示编号的时间、尾码或范围无效。
var ErrInvalidNumber = errors.New("sequences: 编号无效")

const numberLayout = "20060102150405.000"

// MaxID 返回指定 Unix 毫秒的最大 ID。
func MaxID(ms int64) int64 { return MinID(ms) | nonceMask }

// ParseSequenceToTime 从 ID 提取创建时间，不经纳秒转换，避免溢出。
func ParseSequenceToTime(id int64) time.Time { return time.UnixMilli(TimestampMillis(id)) }

// FormatNumber 保留历史 UTC+8 毫秒日期和大写 36 进制尾码。
func FormatNumber(id int64) string {
	stamp := ParseSequenceToTime(id).In(timeutil.Location()).Format(numberLayout)
	return stamp[:14] + stamp[15:] + strings.ToUpper(strconv.FormatInt(^id&nonceMask, 36))
}

// ParseNumber 校验时间和尾码。有效的零值与解析失败由错误区分。
func ParseNumber(number string) (int64, error) {
	if len(number) < 18 || len(number) > 21 {
		return 0, ErrInvalidNumber
	}
	t, err := time.ParseInLocation(numberLayout, number[:14]+"."+number[14:17], timeutil.Location())
	if err != nil {
		return 0, ErrInvalidNumber
	}
	ms := t.UnixMilli()
	nonce, err := strconv.ParseUint(number[17:], 36, TimestampLeftShift)
	if err != nil || TimestampMillis(MinID(ms)) != ms {
		return 0, ErrInvalidNumber
	}
	return MinID(ms) | (^int64(nonce) & nonceMask), nil
}
