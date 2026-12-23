package sqlbuilder

import (
	"errors"
	"fmt"
	"strings"
)

// ErrNoWritableFields 表示没有允许写入的字段，未生成 SQL。
var ErrNoWritableFields = errors.New("sqlbuilder: 没有可写字段")

// BuildUpdate 按白名单更新，所有显式传入的条件都必须有效。
func BuildUpdate(tableName string, id int64, limitFields map[string]bool, fields []*Field, conditions []*Condition) (*SqlContext, error) {
	return buildUpdate(tableName, id, limitFields, fields, conditions, false)
}

// BuildUpdateStrict 拒绝整次包含非白名单字段的请求，避免只更新部分字段。
func BuildUpdateStrict(tableName string, id int64, limitFields map[string]bool, fields []*Field, conditions []*Condition) (*SqlContext, error) {
	return buildUpdate(tableName, id, limitFields, fields, conditions, true)
}

func buildUpdate(tableName string, id int64, limitFields map[string]bool, fields []*Field, conditions []*Condition, strict bool) (*SqlContext, error) {
	if !validColumn(tableName) {
		return nil, fmt.Errorf("sqlbuilder: 无效表名")
	}
	if id == 0 {
		return nil, errors.New("没有指定Id")
	}
	sqlBuilder := new(strings.Builder)
	sqlBuilder.WriteString("update ")
	sqlBuilder.WriteString(quoteIdentifier(tableName))
	sqlBuilder.WriteString(" set ")
	params := make([]interface{}, 0)
	seen := map[string]bool{}
	for _, field := range fields {
		colName := field.GetColName()
		limitField, ok := limitFields[colName]
		if !ok || !limitField {
			if strict {
				return nil, fmt.Errorf("sqlbuilder: 字段 %q 不允许更新", colName)
			}
			continue
		}
		if !isIdentifierPart(colName) || seen[colName] {
			return nil, fmt.Errorf("sqlbuilder: 更新列无效或重复 %q", colName)
		}
		seen[colName] = true
		value, err := updateValue(field.GetFieldValue())
		if err != nil {
			return nil, fmt.Errorf("sqlbuilder: %s: %w", colName, err)
		}
		if len(params) > 0 {
			sqlBuilder.WriteString(",")
		}
		sqlBuilder.WriteString(quoteIdentifier(colName))
		sqlBuilder.WriteString("=?")
		params = append(params, value)
	}
	if len(params) == 0 {
		return nil, ErrNoWritableFields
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

func updateValue(v *Value) (any, error) {
	switch v.GetValueType() {
	case ValueType_Null:
		return nil, nil
	case ValueType_Int, ValueType_Doubel, ValueType_String, ValueType_Bool, ValueType_Time, ValueType_Status:
		if value := getConditionFieldValue(&Condition{Value: v}); value != nil {
			return value, nil
		}
	}
	return nil, errors.New("缺少值或值类型无效")
}
