// Package timeutil 定义无时区业务日期的默认解释和日历边界。
package timeutil

import "time"

var businessZone = time.FixedZone("UTC+8", 8*3600)

// Location 返回固定 UTC+8。显式指定的其他时区由调用方传递。
func Location() *time.Location { return businessZone }

// WeekStart 返回 t 所在时区的周一起点。
func WeekStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d-(int(t.Weekday())+6)%7, 0, 0, 0, 0, t.Location())
}
