package sqlbuilder

import (
	"strings"
	"time"

	"github.com/coffeehc/base/errors"
)

// BuildUpdate 使用标识符白名单构造标准更新语句。没有可写字段时返回 nil、nil。
func BuildUpdate(tableName string, id int64, limitFields map[string]bool, fields []*Field, conditions []*Condition) (*SqlContext, error) {
	if id == 0 {
		return nil, errors.MessageError("没有指定Id")
	}
	sqlBuilder := new(strings.Builder)
	sqlBuilder.WriteString("update ")
	sqlBuilder.WriteString(quoteIdentifier(tableName))
	sqlBuilder.WriteString(" set ")
	params := make([]interface{}, 0)
	for _, field := range fields {
		colName := field.GetColName()
		limitField, ok := limitFields[colName]
		if !ok || !limitField {
			continue
		}
		value := getUpdateFieldValue(field.GetFieldValue())
		if value == nil {
			continue
		}
		if len(params) > 0 {
			sqlBuilder.WriteString(",")
		}
		sqlBuilder.WriteString(quoteIdentifier(colName))
		sqlBuilder.WriteString("=?")
		params = append(params, value)
	}
	if len(params) == 0 {
		return nil, nil
	}
	sqlBuilder.WriteString(" where `id`=?")
	params = append(params, id)
	if len(conditions) > 0 {
		conditionBuilder := new(strings.Builder)
		conditionParams, err := buildCondition(conditionBuilder, aliasDefinition{}, conditions)
		if err != nil {
			return nil, err
		}
		if len(conditionParams) > 0 {
			sqlBuilder.WriteString(" and ")
			sqlBuilder.WriteString(conditionBuilder.String())
			params = append(params, conditionParams...)
		}
	}

	return &SqlContext{
		Sql:    sqlBuilder.String(),
		Params: params,
	}, nil
}

func getUpdateFieldValue(value *Value) interface{} {
	if value == nil {
		return nil
	}
	switch value.ValueType {
	case ValueType_Int:
		return value.IntValue
	case ValueType_Doubel:
		return value.DoubleValue
	case ValueType_String:
		if value.StringValue == "" {
			return nil
		}
		return value.StringValue
	case ValueType_Bool:
		return value.BoolValue
	case ValueType_Time:
		if value.IntValue == 0 {
			return nil
		}
		return time.Unix(0, value.IntValue)
	case ValueType_Status:
		if value.IntValue <= 0 {
			return nil
		}
		return value.IntValue
	}
	return nil
}
