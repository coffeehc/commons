package sequences

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/coffeehc/commons/utils"
)

// ParseSequenceToTime 解析 ID 的创建时间。
func ParseSequenceToTime(sequenceID int64) time.Time {
	unixTime := TimestampMillis(sequenceID)
	return time.Unix(0, unixTime*millisecond)
}

func BuildMinSequence(unixNano int64) int64 {
	t1 := unixNano / millisecond
	return MinID(t1)
}

func BuildMixSequence(unixNano int64) int64 {
	t1 := unixNano / millisecond
	return MinID(t1) | nonceMask
}

func SequenceIdToNo(sequence int64) string {
	t := ParseSequenceToTime(sequence)
	nonce := ^sequence & nonceMask
	tStr := []byte(t.In(utils.TimeLocatioin).Format(utils.Format_TIME_YYYYMMDDhhmmssSSS))
	for i := 15; i < 18; i++ {
		tStr[i-1] = tStr[i]
	}
	return strings.ToUpper(fmt.Sprintf("%s%s", tStr[:17], strconv.FormatInt(nonce, 36)))
}

func SequenceNoToId(sequence string) int64 {
	if len(sequence) < 18 {
		return 0
	}
	tStr := make([]byte, 0, 18)
	tStr = append([]byte(sequence[:14]), '.')
	tStr = append(tStr, sequence[14:17]...)
	t, err := time.ParseInLocation(utils.Format_TIME_YYYYMMDDhhmmssSSS, string(tStr), utils.TimeLocatioin)
	if err != nil {
		return 0
	}
	t1 := t.UnixMilli()
	nonce, err := strconv.ParseUint(strings.ToLower(sequence[17:]), 36, TimestampLeftShift)
	if err != nil {
		return 0
	}
	nonce = ^nonce & nonceMask
	return MinID(t1) | int64(nonce)
}
