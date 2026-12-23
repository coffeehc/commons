package sqlbuilder

import (
	"fmt"
	"sort"
	"strings"
)

// SegmentType 选择写入片段。更新只生成 SET，调用方必须补齐 WHERE。
type SegmentType string

const (
	SegmentInsert      SegmentType = "insert"
	SegmentUpdate      SegmentType = "update"
	SegmentMySQLUpsert SegmentType = "mysql_upsert"
)

// BuildSQLSegment 确定列与参数的稳定顺序，MySQL 更新插入只用于对应方言。
func BuildSQLSegment(values map[string]any, table string, kind SegmentType) (string, []any, error) {
	if !validColumn(table) {
		return "", nil, fmt.Errorf("sqlbuilder: 无效表名")
	}
	if len(values) == 0 {
		return "", nil, ErrNoWritableFields
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		if !isIdentifierPart(k) {
			return "", nil, fmt.Errorf("sqlbuilder: 无效列名 %q", k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fields, sets, args := make([]string, len(keys)), make([]string, len(keys)), make([]any, len(keys))
	for i, k := range keys {
		fields[i] = quoteIdentifier(k)
		sets[i] = fields[i] + "=?"
		args[i] = values[k]
	}
	table = quoteIdentifier(table)
	switch kind {
	case SegmentUpdate:
		return "update " + table + " set " + strings.Join(sets, ","), args, nil
	case SegmentInsert, SegmentMySQLUpsert:
		stmt := "insert into " + table + " (" + strings.Join(fields, ",") + ") values (" + strings.Repeat("?,", len(keys)-1) + "?)"
		if kind == SegmentMySQLUpsert {
			stmt += " ON DUPLICATE KEY UPDATE " + strings.Join(sets, ",")
			args = append(args, args...)
		}
		return stmt, args, nil
	default:
		return "", nil, fmt.Errorf("sqlbuilder: 未知片段类型 %q", kind)
	}
}

// BuildDeleteByID 构造按整数主键删除的语句。
func BuildDeleteByID(table string, id int64) (*SqlContext, error) {
	if !validColumn(table) {
		return nil, fmt.Errorf("sqlbuilder: 无效表名")
	}
	return &SqlContext{Sql: "delete from " + quoteIdentifier(table) + " where `id`=?", Params: []any{id}}, nil
}
