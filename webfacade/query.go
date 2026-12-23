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
	"github.com/coffeehc/commons/sequences"
	"github.com/coffeehc/commons/sqlbuilder"
	"github.com/coffeehc/commons/utils"
	"github.com/gofiber/fiber/v3"
)

func ParseQuery(c fiber.Ctx, pageIndexOffset int64, fieldMap map[string]FieldDefined, initCondition []*sqlbuilder.Condition) (*sqlbuilder.Query, error) {
	params, err := url.ParseQuery(string(c.Request().URI().QueryString()))
	if err != nil {
		return nil, ErrInvalidPagination
	}
	for k, vs := range params {
		_, field := fieldMap[k]
		if (field || k == "page_size" || k == "page_index" || k == "return_total" || k == "sort" || strings.HasPrefix(k, "sort_")) && len(vs) != 1 {
			return nil, fmt.Errorf("参数 %s 重复", k)
		}
	}
	page := &sqlbuilder.PageQuery{}
	if pageIndexOffset < 0 {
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
	if size == 0 {
		size = sqlbuilder.DefaultPageSize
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
	if params.Has("sort") {
		for _, k := range strings.Split(params.Get("sort"), ",") {
			dir := params.Get("sort_" + k)
			if _, ok := fieldMap[k]; !ok || (dir != "asc" && dir != "desc") {
				return nil, errors.MessageError("排序参数错误")
			}
		}
	}
	conditions, err := ParseCondition(c, fieldMap, initCondition)
	if err != nil {
		return nil, err
	}
	return &sqlbuilder.Query{Page: page, ReturnTotal: total, Conditions: conditions, OrderConditions: ParseOrderConditions(c, fieldMap)}, nil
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

type FieldDefined struct {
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

func ParseOrderConditions(c fiber.Ctx, fieldMap map[string]FieldDefined) []*sqlbuilder.OrderCondition {
	keys := strings.Split(c.Query("sort"), ",")
	conditions := make([]*sqlbuilder.OrderCondition, 0, len(keys)+1)
	seen := map[string]bool{}
	if def, ok := fieldMap["start_id"]; ok && (def.Operator == "<" || def.Operator == ">") {
		direction := "asc"
		if def.Operator == "<" {
			direction = "desc"
		}
		conditions = append(conditions, &sqlbuilder.OrderCondition{Name: def.RealFieldName, Order: direction})
		seen[def.RealFieldName] = true
	}
	for _, key := range keys {
		defined, ok := fieldMap[key]
		if !ok {
			continue
		}
		if seen[defined.RealFieldName] {
			continue
		}
		seen[defined.RealFieldName] = true
		v := c.Query("sort_" + key)
		if v != "asc" && v != "desc" {
			continue
		}
		conditions = append(conditions, &sqlbuilder.OrderCondition{
			Name:  defined.RealFieldName,
			Order: strings.Clone(v),
		})
	}
	return conditions
}

func ParseCondition(c fiber.Ctx, fieldMap map[string]FieldDefined, initCondition []*sqlbuilder.Condition) ([]*sqlbuilder.Condition, error) {
	keys := make([]string, 0, len(fieldMap))
	for k := range fieldMap {
		if c.Request().URI().QueryArgs().Has(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	conditions := append(make([]*sqlbuilder.Condition, 0, len(initCondition)+len(keys)), initCondition...)
	for _, k := range keys {
		def := fieldMap[k]
		v := c.Query(k)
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
		value, err := parseValue(v, def.VType)
		if err != nil {
			return nil, errors.MessageError("参数错误: " + k)
		}
		conditions = append(conditions, sqlbuilder.NewCondtion(def.RealFieldName, def.Operator, value))
	}
	return conditions, nil
}

func parseValue(v string, kind sqlbuilder.ValueType) (*sqlbuilder.Value, error) {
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
			item, e := parseValue(s, scalar)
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
		t, e := time.Parse(utils.Format_TIME_YYYY_MM_DD_hh_mm_ss, v)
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

func GetTimeFormQuery(c fiber.Ctx, key, layout string) (bool, time.Time, error) {
	timeStr := c.Query(key)
	if timeStr == "" {
		return false, time.Time{}, nil
	}
	t, err := time.Parse(layout, timeStr)
	if err != nil {
		return false, time.Time{}, errors.MessageError("时间解析失败")
	}
	return true, t, nil
}

// b6211fdd280145
func Int64IdDecodeConvert(value string) (string, error) {
	if len(value) > 15 {
		return value, nil
	}
	id := utils.Int64IdDecode(value)
	t := sequences.ParseSequenceToTime(id)
	if id == 0 || math.Abs(float64(time.Now().Sub(t))) > float64(time.Hour*24*365*3) {
		id, _ = strconv.ParseInt(value, 10, 64)
	}
	return strconv.FormatInt(id, 10), nil
}
