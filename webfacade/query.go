package webfacade

import (
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/coffeehc/base/errors"
	"github.com/coffeehc/commons/sqlbuilder"
	"github.com/coffeehc/commons/timeutil"
	"github.com/gofiber/fiber/v3"
)

// QueryPolicy 由端点确定最大页大小、未知参数策略和无时区日期的解释。
type QueryPolicy struct {
	MaxPageSize   int64
	RejectUnknown bool
	RequirePage   bool
	Location      *time.Location
}

// ParseQuery 默认忽略未知筛选字段，保留存储层分页限制。
func ParseQuery(c fiber.Ctx, pageIndexOffset int64, fieldMap map[string]FieldDefined, initCondition []*sqlbuilder.Condition) (*sqlbuilder.Query, error) {
	return ParseQueryWithPolicy(c, pageIndexOffset, fieldMap, initCondition, QueryPolicy{})
}

// ParseQueryWithPolicy 在构造独立查询对象前校验筛选与排序权限。
func ParseQueryWithPolicy(c fiber.Ctx, pageIndexOffset int64, fieldMap map[string]FieldDefined, initCondition []*sqlbuilder.Condition, policy QueryPolicy) (*sqlbuilder.Query, error) {
	if policy.Location == nil {
		policy.Location = timeutil.Location()
	}
	if policy.MaxPageSize < 0 || policy.MaxPageSize > MaxSafeInteger {
		return nil, ErrInvalidPagination
	}
	params, err := url.ParseQuery(string(c.Request().URI().QueryString()))
	if err != nil {
		return nil, ErrInvalidPagination
	}
	for k, values := range params {
		def, field := fieldMap[k]
		control := k == "page_size" || k == "page_index" || k == "return_total" || k == "sort" || strings.HasPrefix(k, "sort_")
		if !control && !field {
			if policy.RejectUnknown {
				return nil, errors.MessageError("未知查询参数")
			}
			continue
		}
		if field && control {
			return nil, errors.MessageError("字段与分页或排序参数冲突")
		}
		if len(values) > 1 && (control || !def.AllowRepeated || !isArray(def.VType) || def.Convert != nil) {
			return nil, fmt.Errorf("参数 %s 重复", k)
		}
		if field && def.SortOnly {
			return nil, errors.MessageError("字段禁止筛选")
		}
	}
	page := &sqlbuilder.PageQuery{}
	if pageIndexOffset < 0 || (policy.RequirePage && (!params.Has("page_index") || !params.Has("page_size"))) {
		return nil, ErrInvalidPagination
	}
	for key, dst := range map[string]*int64{"page_size": &page.PageSize, "page_index": &page.PageIndex} {
		if params.Has(key) {
			*dst, err = canonicalNonnegative(params.Get(key))
			if err != nil {
				return nil, ErrInvalidPagination
			}
		}
	}
	page.PageIndex = max(0, page.PageIndex-pageIndexOffset)
	size := page.PageSize
	if size == 0 && policy.RequirePage {
		return nil, ErrInvalidPagination
	}
	if size == 0 {
		size = sqlbuilder.DefaultPageSize
	}
	if policy.MaxPageSize > 0 {
		if page.PageSize > policy.MaxPageSize {
			return nil, ErrInvalidPagination
		}
		size = min(size, policy.MaxPageSize)
		page.PageSize = size
	}
	if _, err := sqlbuilder.PageOffset(page.PageIndex, size, MaxSafeInteger); err != nil {
		return nil, ErrInvalidPagination
	}
	total := false
	if params.Has("return_total") {
		total, err = queryBool(params.Get("return_total"))
		if err != nil {
			return nil, ErrInvalidPagination
		}
	}
	orders, err := parseOrders(params, fieldMap, true)
	if err != nil {
		return nil, err
	}
	conditions, err := parseConditions(c, fieldMap, initCondition, params, policy.Location)
	if err != nil {
		return nil, err
	}
	return &sqlbuilder.Query{Page: page, ReturnTotal: total, Conditions: conditions, OrderConditions: orders}, nil
}

func queryBool(v string) (bool, error) {
	switch v {
	case "1", "true":
		return true, nil
	case "0", "false":
		return false, nil
	}
	return false, errors.MessageError("布尔参数错误")
}

// FieldDefined 将外部字段映射到受控列，Operator 固定由服务端指定。
type FieldDefined struct {
	FilterOnly bool
	SortOnly   bool
	// AllowRepeated 仅允许内置数组转换器合并多个同名参数。
	AllowRepeated bool
	VType         sqlbuilder.ValueType
	RealFieldName string
	Operator      string
	Convert       func(c fiber.Ctx, key string) (*sqlbuilder.Value, error)
}

func ParsePageQuery(c fiber.Ctx, pageIndexOffset int64) *sqlbuilder.PageQuery {
	pageIndex := GetInt64FromContext(c, "page_index")
	pageIndex -= pageIndexOffset
	if pageIndex < 0 {
		pageIndex = 0
	}
	return &sqlbuilder.PageQuery{
		PageIndex: pageIndex,
		PageSize:  GetInt64FromContext(c, "page_size"),
	}
}

// ParseOrderConditions 单独解析排序，跳过无效项。完整列表入口对无效项返回错误。
func ParseOrderConditions(c fiber.Ctx, fields map[string]FieldDefined) []*sqlbuilder.OrderCondition {
	params, err := url.ParseQuery(string(c.Request().URI().QueryString()))
	if err != nil {
		return nil
	}
	orders, _ := parseOrders(params, fields, false)
	return orders
}

func parseOrders(params url.Values, fields map[string]FieldDefined, strict bool) ([]*sqlbuilder.OrderCondition, error) {
	var orders []*sqlbuilder.OrderCondition
	cursorColumn, cursorOrder := "", ""
	if def, ok := fields["start_id"]; ok && (def.Operator == "<" || def.Operator == ">") {
		cursorColumn, cursorOrder = def.RealFieldName, "asc"
		if def.Operator == "<" {
			cursorOrder = "desc"
		}
		orders = append(orders, &sqlbuilder.OrderCondition{Name: cursorColumn, Order: cursorOrder})
	}
	sorts, columns := map[string]bool{}, map[string]bool{}
	if params.Has("sort") {
		for k := range strings.SplitSeq(params.Get("sort"), ",") {
			dir := params.Get("sort_" + k)
			def, ok := fields[k]
			col := def.RealFieldName
			if !ok || k == "" || col == "" || def.FilterOnly || sorts[k] || columns[col] || (dir != "asc" && dir != "desc") || (col == cursorColumn && dir != cursorOrder) {
				if strict {
					return nil, errors.MessageError("排序参数错误")
				}
				continue
			}
			sorts[k], columns[col] = true, true
			if col != cursorColumn {
				orders = append(orders, &sqlbuilder.OrderCondition{Name: col, Order: dir})
			}
		}
	}
	if strict {
		for key := range params {
			if k, ok := strings.CutPrefix(key, "sort_"); ok && !sorts[k] {
				return nil, errors.MessageError("排序方向缺少对应字段")
			}
		}
	}
	return orders, nil
}

func isArray(kind sqlbuilder.ValueType) bool {
	switch kind {
	case sqlbuilder.ValueType_IntArray, sqlbuilder.ValueType_Statuses, sqlbuilder.ValueType_PgIntArray, sqlbuilder.ValueType_StringArray, sqlbuilder.ValueType_PgStringArray, sqlbuilder.ValueType_DoubleArray, sqlbuilder.ValueType_PgFloatArray, sqlbuilder.ValueType_TimeArray:
		return true
	}
	return false
}

func parseConditions(c fiber.Ctx, fieldMap map[string]FieldDefined, initCondition []*sqlbuilder.Condition, params url.Values, loc *time.Location) ([]*sqlbuilder.Condition, error) {
	keys := make([]string, 0, len(fieldMap))
	for k := range fieldMap {
		if params.Has(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	conditions := append(make([]*sqlbuilder.Condition, 0, len(initCondition)+len(keys)), initCondition...)
	for _, k := range keys {
		def := fieldMap[k]
		v := strings.Join(params[k], ",")
		if def.Convert != nil {
			value, err := def.Convert(c, k)
			if err != nil {
				return nil, errors.MessageError("参数转换失败")
			}
			if value != nil {
				conditions = append(conditions, sqlbuilder.NewCondtion(def.RealFieldName, def.Operator, value))
			}
			continue
		}
		if v == "_all" && def.VType == sqlbuilder.ValueType_Bool {
			continue
		}
		value, err := parseValue(v, def.VType, loc)
		if err != nil {
			return nil, errors.MessageError("参数错误: " + k)
		}
		conditions = append(conditions, sqlbuilder.NewCondtion(def.RealFieldName, def.Operator, value))
	}
	return conditions, nil
}

func parseValue(v string, kind sqlbuilder.ValueType, loc *time.Location) (*sqlbuilder.Value, error) {
	p := &sqlbuilder.Value{ValueType: kind}
	invalid := errors.MessageError("无效筛选值")
	if v == "" || v == "null" || v == "undefined" {
		return nil, invalid
	}
	var err error
	switch kind {
	case sqlbuilder.ValueType_Int, sqlbuilder.ValueType_Status:
		p.IntValue, err = strconv.ParseInt(v, 10, 64)
		if kind == sqlbuilder.ValueType_Status && p.IntValue < 0 {
			return nil, invalid
		}
	case sqlbuilder.ValueType_IntArray, sqlbuilder.ValueType_Statuses, sqlbuilder.ValueType_PgIntArray:
		for s := range strings.SplitSeq(v, ",") {
			i, e := strconv.ParseInt(s, 10, 64)
			if e != nil || kind == sqlbuilder.ValueType_Statuses && i < 0 {
				return nil, invalid
			}
			p.IntValues = append(p.IntValues, i)
		}
	case sqlbuilder.ValueType_StringArray, sqlbuilder.ValueType_PgStringArray:
		for s := range strings.SplitSeq(v, ",") {
			if s == "" {
				return nil, invalid
			}
			p.StringValues = append(p.StringValues, strings.Clone(s))
		}
	case sqlbuilder.ValueType_DoubleArray, sqlbuilder.ValueType_PgFloatArray, sqlbuilder.ValueType_TimeArray:
		scalar := sqlbuilder.ValueType_Doubel
		if kind == sqlbuilder.ValueType_TimeArray {
			scalar = sqlbuilder.ValueType_Time
		}
		for s := range strings.SplitSeq(v, ",") {
			item, e := parseValue(s, scalar, loc)
			if e != nil {
				return nil, invalid
			}
			if scalar == sqlbuilder.ValueType_Time {
				p.IntValues = append(p.IntValues, item.IntValue)
			} else {
				p.DoubleValues = append(p.DoubleValues, item.DoubleValue)
			}
		}
	case sqlbuilder.ValueType_Doubel:
		p.DoubleValue, err = strconv.ParseFloat(v, 64)
		if math.IsNaN(p.DoubleValue) || math.IsInf(p.DoubleValue, 0) {
			return nil, invalid
		}
	case sqlbuilder.ValueType_Bool:
		p.BoolValue, err = queryBool(v)
	case sqlbuilder.ValueType_Time:
		t, e := time.ParseInLocation(time.DateTime, v, loc)
		if e != nil || !time.Unix(0, t.UnixNano()).Equal(t) {
			return nil, invalid
		}
		p.IntValue = t.UnixNano()
	case sqlbuilder.ValueType_String:
		p.StringValue = strings.Clone(v)
	default:
		return nil, invalid
	}
	return p, err
}

func GetInt64FromContext(c fiber.Ctx, key string) int64 {
	i, _ := strconv.ParseInt(c.Query(key), 10, 64)
	return i
}

func GetBoolFromContext(c fiber.Ctx, key string) bool {
	v := c.Query(key)
	return v == "true" || v == "1"
}
