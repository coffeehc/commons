package sqlbuilder

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"
)

// NewCondtion 使用存储字段名、运算符和值创建查询条件。
func NewCondtion(colName string, operator string, value *Value) *Condition {
	return &Condition{
		ColName:  colName,
		Operator: operator,
		Value:    value,
	}
}

func getConditionFieldValue(condition *Condition) interface{} {
	value := condition.GetValue()
	operator := condition.GetOperator()
	if value == nil {
		return nil
	}
	switch value.ValueType {
	case ValueType_Int:
		return value.IntValue
	case ValueType_Doubel:
		if math.IsNaN(value.DoubleValue) || math.IsInf(value.DoubleValue, 0) {
			return nil
		}
		return value.DoubleValue
	case ValueType_String:
		if strings.EqualFold(operator, "like") {
			return fmt.Sprintf("%%%s%%", value.StringValue)
		}
		return value.StringValue
	case ValueType_Bool:
		return value.BoolValue
	case ValueType_Time:
		return time.Unix(0, value.IntValue)
	case ValueType_Statuses:
		for _, s := range value.IntValues {
			if s < 0 {
				return nil
			}
		}
		return value.IntValues
	case ValueType_IntArray, ValueType_PgIntArray:
		return value.IntValues
	case ValueType_StringArray, ValueType_PgStringArray:
		return value.StringValues
	case ValueType_DoubleArray, ValueType_PgFloatArray:
		for _, n := range value.DoubleValues {
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return nil
			}
		}
		return value.DoubleValues
	case ValueType_TimeArray:
		ts := make([]time.Time, 0, len(value.IntValues))
		for _, v := range value.IntValues {
			ts = append(ts, time.Unix(0, v))
		}
		return ts
	case ValueType_Status:
		if value.IntValue < 0 {
			return nil
		}
		return value.IntValue
	}
	return nil
}

// 条件和排序只能引用列。列是否允许访问仍由调用方按业务权限决定。
func validColumn(name string) bool {
	for _, part := range strings.Split(name, ".") {
		if !isIdentifierPart(part) {
			return false
		}
	}
	return true
}

// 运算符会直接进入 SQL，不能接受任意表达式。
func validOperator(operator string) bool {
	switch operator {
	case "=", "<>", "!=", "<", "<=", ">", ">=", "like", "not like", "ilike", "not ilike", "in", "not in",
		"@>", "<@", "&&", "~", "~*", "!~", "!~*", "??", "?|", "?&", "is distinct from", "is not distinct from":
		return true
	}
	return false
}

func buildCondition(sqlBuilder *strings.Builder, alias aliasDefinition, conditions []*Condition) ([]any, error) {
	var params []any
	for i, condition := range conditions {
		operator := strings.ToLower(condition.GetOperator())
		if !validColumn(condition.GetColName()) || !validOperator(operator) {
			return nil, fmt.Errorf("sqlbuilder: 第 %d 个筛选字段或运算符无效", i+1)
		}
		value := getConditionFieldValue(condition)
		var values reflect.Value
		if operator == "in" || operator == "not in" {
			// 空集合不能被省略，否则使用 IN 限定的可见范围会被扩大。
			values = reflect.ValueOf(value)
			if values.Kind() != reflect.Slice || values.Len() == 0 {
				return nil, fmt.Errorf("sqlbuilder: 第 %d 个集合条件需要非空数组", i+1)
			}
		}
		if value == nil {
			return nil, fmt.Errorf("sqlbuilder: 第 %d 个筛选值缺失或类型无效", i+1)
		}
		if len(params) > 0 {
			sqlBuilder.WriteString(" and ")
		}
		sqlBuilder.WriteString(alias.handle(condition.ColName))
		sqlBuilder.WriteString(" ")
		sqlBuilder.WriteString(operator)
		if values.IsValid() {
			sqlBuilder.WriteString(" (")
			for j := 0; j < values.Len(); j++ {
				if j > 0 {
					sqlBuilder.WriteString(", ")
				}
				sqlBuilder.WriteByte('?')
				params = append(params, values.Index(j).Interface())
			}
			sqlBuilder.WriteByte(')')
		} else {
			sqlBuilder.WriteString(" ?")
			params = append(params, value)
		}
	}
	return params, nil
}
