package sqlbuilder

import (
	"fmt"
	"math"
	"strings"
)

// DefaultPageSize 是传入分页对象但未指定有效页大小时的默认行数。
const DefaultPageSize = 30

// BuildQuery 使用存储层提供的表、投影和选项，构造明细及可选的计数语句。
// 调用方负责字段授权和强制条件，构建时不改写请求及其分页对象。
func BuildQuery(colNames, tableName string, maxPageSize int64, query *Query, options *QueryOptions) (*SqlContext, *SqlContext, error) {
	if query == nil {
		return nil, nil, fmt.Errorf("sqlbuilder: 缺少查询参数")
	}
	if strings.TrimSpace(colNames) == "" || strings.TrimSpace(tableName) == "" {
		return nil, nil, fmt.Errorf("sqlbuilder: 查询列和表名不能为空")
	}
	if options == nil {
		options = &QueryOptions{}
	}
	alias := aliasDefinition{}
	from := " from " + quoteIdentifier(tableName)
	if join := options.Join; join != nil {
		if join.TableName == "" || join.TableColName == "" || join.JoinTableColName == "" {
			return nil, nil, fmt.Errorf("sqlbuilder: 缺少关联表或关联列")
		}
		alias.openJoin = true
		if join.TableAlisa != "" {
			alias.joinPrefix = strings.TrimSuffix(join.TableAlisa, ".") + "."
		}
		from += fmt.Sprintf(" as t left join %s as t1 on %s=%s", quoteIdentifier(join.TableName),
			alias.handle(join.TableColName), alias.joinColumn(join.JoinTableColName))
	}

	// 两条语句共用相同的关联、筛选和参数。排序与分页仅用于明细。
	var where strings.Builder
	params, err := buildCondition(&where, alias, query.Conditions)
	if err != nil {
		return nil, nil, err
	}
	if where.Len() > 0 {
		from += " where " + where.String()
	}
	columns := splitProjections(colNames)
	for i, column := range columns {
		columns[i] = alias.handleProjection(column)
	}
	var detail strings.Builder
	detail.WriteString("select ")
	detail.WriteString(strings.Join(columns, ","))
	detail.WriteString(from)
	for i, order := range query.OrderConditions {
		direction := strings.ToLower(order.GetOrder())
		if !validColumn(order.GetName()) || (direction != "asc" && direction != "desc") {
			return nil, nil, fmt.Errorf("sqlbuilder: 第 %d 个排序字段或方向无效", i+1)
		}
		if i == 0 {
			detail.WriteString(" order by ")
		} else {
			detail.WriteByte(',')
		}
		detail.WriteString(alias.handle(order.Name))
		detail.WriteByte(' ')
		detail.WriteString(direction)
	}

	pageSQL, err := AppendLimit(detail.String(), params, maxPageSize, query.Page)
	if err != nil {
		return nil, nil, err
	}
	if !query.ReturnTotal {
		return pageSQL, nil, nil
	}
	pk := options.PrimaryKey
	if pk == "" {
		pk = "id"
	}
	totalSQL := &SqlContext{
		Sql:    "select count(" + alias.handle(pk) + ") as `count`" + from,
		Params: params,
	}
	return pageSQL, totalSQL, nil
}

// PageOffset 校验非负页码、正页大小及调用方允许的最大偏移。
func PageOffset(index, size, maximum int64) (int64, error) {
	if index < 0 || size <= 0 || maximum < 0 || index > maximum/size {
		return 0, fmt.Errorf("sqlbuilder: 分页偏移量超出范围")
	}
	return index * size, nil
}

// AppendLimit 以零为起始页。只有未传 Page 时不分页。
func AppendLimit(sql string, param []any, maxPageSize int64, page *PageQuery) (*SqlContext, error) {
	args := append([]any(nil), param...)
	if page != nil {
		if maxPageSize <= 0 {
			return nil, fmt.Errorf("sqlbuilder: 分页上限必须为正数")
		}
		size := page.PageSize
		if size <= 0 {
			size = DefaultPageSize
		}
		size = min(size, maxPageSize)
		offset, err := PageOffset(max(page.PageIndex, 0), size, math.MaxInt64)
		if err != nil {
			return nil, err
		}
		sql += " limit ? OFFSET ?"
		args = append(args, size, offset)
	}
	return &SqlContext{Sql: sql, Params: args}, nil
}
