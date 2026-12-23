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

// MinID 返回指定 Unix 毫秒的最小 ID。
func MinID(ms int64) int64 { return (ms - Epoch) << TimestampLeftShift }

// TimestampMillis 取出 ID 对应的 Unix 毫秒。
func TimestampMillis(id int64) int64 { return Epoch + (id >> TimestampLeftShift) }

// Compose 使用发号器已校验的字段组装 ID。
func Compose(ms, index, node, dc int64) int64 {
	return MinID(ms) | index<<IndexShift | node<<NodeShift | dc
}

// Split 依次返回时间、序号、节点和数据中心。
func Split(id int64) (ms, index, node, dc int64) {
	return TimestampMillis(id), id >> IndexShift & IndexMask, id >> NodeShift & MaxNodeID, id & MaxDCID
}
