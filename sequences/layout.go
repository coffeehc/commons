// Package sequences 定义固定的 ID 位布局和无状态转换。发号状态由 BaseService 管理。
package sequences

import "time"

const (
	Epoch              = int64(1444281954363)
	MaxDCID            = 7
	MaxNodeID          = 31
	NodeShift          = 3
	IndexShift         = 8
	IndexMask          = 1023
	TimestampLeftShift = 18
	nonceMask          = 1<<TimestampLeftShift - 1
	millisecond        = int64(time.Millisecond)
)
