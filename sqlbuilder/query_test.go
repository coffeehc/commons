package sqlbuilder

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestQueryContract(t *testing.T) {
	desc := (&Query{}).ProtoReflect().Descriptor()
	if desc.FullName() != "commons.sqlbuilder.Query" || desc.Fields().Len() != 4 {
		t.Fatalf("查询契约发生变化 %s", desc)
	}
	for i, name := range []protoreflect.Name{"conditions", "order_conditions", "page", "return_total"} {
		field := desc.Fields().ByNumber(protoreflect.FieldNumber(i + 1))
		if field == nil || field.Name() != name {
			t.Fatalf("字段 %d 应为 %s", i+1, name)
		}
	}
	for i, name := range []protoreflect.Name{"force_page", "join", "pk"} {
		if !desc.ReservedNames().Has(name) || !desc.ReservedRanges().Has(protoreflect.FieldNumber(5+i)) {
			t.Fatalf("未保留已删除字段 %s 的名称或编号", name)
		}
	}
}

// 旧字段被 Protobuf 保存在未知字段区，绝不能影响存储层的执行选择。
func TestQueryLegacyWireFieldsCannotSetStorageOptions(t *testing.T) {
	query := &Query{
		Conditions:      []*Condition{{ColName: "tenant_id", Operator: "=", Value: NewValueWithInt(42, false)}},
		OrderConditions: []*OrderCondition{{Name: "id", Order: "asc"}},
		Page:            &PageQuery{PageSize: 5},
		ReturnTotal:     true,
	}
	wire, err := proto.Marshal(query)
	if err != nil {
		t.Fatal(err)
	}
	join, err := proto.Marshal(&JoinCondition{TableName: "foreign_table"})
	if err != nil {
		t.Fatal(err)
	}
	wire = protowire.AppendVarint(protowire.AppendTag(wire, 5, protowire.VarintType), 1)
	wire = protowire.AppendBytes(protowire.AppendTag(wire, 6, protowire.BytesType), join)
	wire = protowire.AppendString(protowire.AppendTag(wire, 7, protowire.BytesType), "foreign_pk")
	received := &Query{}
	if err := proto.Unmarshal(wire, received); err != nil {
		t.Fatal(err)
	}
	page, total, err := BuildQuery("id", "users", 100, received, nil)
	if err != nil {
		t.Fatal(err)
	}
	if page.Sql != "select `id` from `users` where `tenant_id` = ? order by `id` asc limit ? OFFSET ?" ||
		total.Sql != "select count(`id`) as `count` from `users` where `tenant_id` = ?" {
		t.Fatalf("旧消息改变了查询语义 %q %q", page.Sql, total.Sql)
	}
}

func TestQueryOptionsAndBoundParameters(t *testing.T) {
	query := &Query{
		Conditions: []*Condition{
			{ColName: "tenant_id", Operator: "in", Value: NewValueWithIntArray([]int64{7, 9})},
			{ColName: "group.name", Operator: "like", Value: NewValueWithString("a'b", false)},
		},
		OrderConditions: []*OrderCondition{{Name: "group.name", Order: "desc"}, {Name: "uid", Order: "asc"}},
		Page:            &PageQuery{PageIndex: 2, PageSize: 500},
		ReturnTotal:     true,
	}
	options := &QueryOptions{
		PrimaryKey: "uid",
		Join:       &JoinCondition{TableName: "group", TableAlisa: "group", TableColName: "group_id", JoinTableColName: "group.id"},
	}
	before := proto.Clone(query)
	page, total, err := BuildQuery("uid,group.name", "user", 50, query, options)
	if err != nil {
		t.Fatal(err)
	}
	const from = " from `user` as t left join `group` as t1 on `t`.`group_id`=`t1`.`id` where `t`.`tenant_id` in (?, ?) and `t1`.`name` like ?"
	if page.Sql != "select `t`.`uid`,`t1`.`name`"+from+" order by `t1`.`name` desc,`t`.`uid` asc limit ? OFFSET ?" ||
		total.Sql != "select count(`t`.`uid`) as `count`"+from {
		t.Fatalf("明细与计数构建错误 %q %q", page.Sql, total.Sql)
	}
	if !reflect.DeepEqual(page.Params, []any{int64(7), int64(9), "%a'b%", int64(50), int64(100)}) ||
		!reflect.DeepEqual(total.Params, []any{int64(7), int64(9), "%a'b%"}) {
		t.Fatalf("参数顺序不正确 %v %v", page.Params, total.Params)
	}
	if !proto.Equal(query, before) {
		t.Fatal("构建查询修改了请求")
	}
}

func TestQueryPagingAndValidation(t *testing.T) {
	page, _, err := BuildQuery("id", "users", 100, &Query{Page: &PageQuery{PageIndex: -1}}, nil)
	if err != nil || !reflect.DeepEqual(page.Params, []any{int64(30), int64(0)}) {
		t.Fatalf("分页默认值错误 %v %v", page, err)
	}
	for _, query := range []*Query{
		nil,
		{Page: &PageQuery{PageIndex: math.MaxInt64, PageSize: 2}},
		{OrderConditions: []*OrderCondition{nil}},
		{OrderConditions: []*OrderCondition{{Name: "id", Order: "asc, name"}}},
		{OrderConditions: []*OrderCondition{{Name: "id + 1", Order: "asc"}}},
		{Conditions: []*Condition{nil}},
		{Conditions: []*Condition{{ColName: "id", Operator: "= ? or id =", Value: NewValueWithInt(1, false)}}},
		{Conditions: []*Condition{{ColName: "owner", Operator: "in", Value: NewValueWithIntArray(nil)}}},
		{Conditions: []*Condition{{ColName: "owner", Operator: "in", Value: NewValueWithInt(1, false)}}},
	} {
		if _, _, err := BuildQuery("id", "users", 100, query, nil); err == nil {
			t.Fatalf("未拒绝无效查询 %v", query)
		}
	}
}

func TestUpdateUsesBoundConditionsAndRequiresWritableFields(t *testing.T) {
	fields := []*Field{{ColName: "name", FieldValue: NewValueWithString("abc", false)}}
	conditions := []*Condition{{ColName: "tenant_id", Operator: "=", Value: NewValueWithInt(9, false)}}
	update, err := BuildUpdate("user", 3, nil, fields, conditions)
	if err != ErrNoWritableFields || update != nil {
		t.Fatalf("无允许更新字段时不应执行 %v %v", update, err)
	}
	update, err = BuildUpdate("user", 3, map[string]bool{"name": true}, fields, conditions)
	if err != nil || !strings.HasSuffix(update.Sql, "where `id`=? and `tenant_id` = ?") || !reflect.DeepEqual(update.Params, []any{"abc", int64(3), int64(9)}) {
		t.Fatalf("更新条件或参数错误 %v %v", update, err)
	}
}
