// Package sqlbuilder 定义公共列表查询契约并构建带参数的 SQL，不管理数据库连接。
package sqlbuilder

// QueryOptions 由存储层指定，不随公共 Query 传输。
type QueryOptions struct {
	// Join 为空时仅查询主表。
	Join *JoinCondition
	// PrimaryKey 指定计数列，留空时为主表 id。
	PrimaryKey string
}

// TableCount SQL 数量查询的扫描目标。
type TableCount struct {
	// Count 查询得到的记录数量。
	Count int64 `json:"count,omitempty" db:"count"`
}

// TableId 整数存储 ID 的扫描目标。
type TableId struct {
	// Id 表记录的整数存储 ID。
	Id int64 `json:"id,omitempty" db:"id"`
}

// SqlContext SQL 文本及其参数集合。
type SqlContext struct {
	// Sql 待执行的 SQL 文本。
	Sql string
	// Params 与 SQL 占位符对应的参数值，不能直接写入诊断日志。
	Params []interface{}
}
