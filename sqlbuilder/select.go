package sqlbuilder

import (
	"fmt"
	"math"
	"strings"
)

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
	columns := strings.Split(colNames, ",")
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

	pageParams := params
	if page := query.Page; page != nil {
		if maxPageSize <= 0 {
			return nil, nil, fmt.Errorf("sqlbuilder: 分页上限必须为正数")
		}
		size := page.PageSize
		if size <= 0 {
			size = 30
		}
		size = min(size, maxPageSize)
		index := max(page.PageIndex, 0)
		if index > math.MaxInt64/size {
			return nil, nil, fmt.Errorf("sqlbuilder: 分页偏移量超出范围")
		}
		detail.WriteString(" limit ? OFFSET ?")
		pageParams = append(params, size, index*size)
	}
	pageSQL := &SqlContext{Sql: detail.String(), Params: pageParams}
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

// AppendLimit 在已有查询后追加标准 LIMIT/OFFSET 占位符，页大小为零时不分页。
func AppendLimit(sql string, param []interface{}, maxPageSize int64, query *PageQuery) *SqlContext {
	size := query.GetPageSize()
	if size < 0 || size > maxPageSize {
		size = maxPageSize
	}
	if size > 0 {
		param = append(param, size, query.GetPageIndex()*size)
		sql += " limit ? OFFSET ?"
	}
	return &SqlContext{Sql: sql, Params: param}
}
