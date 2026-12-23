package dbsource

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/coffeehc/commons/dbsource/dialect"
	"github.com/coffeehc/commons/sqlbuilder"
)

type listDialect struct {
	dialect.Dialect
	sql []string
}

func (*listDialect) Rewrite(query string) string { return query }

func (d *listDialect) Select(_ context.Context, dest any, query string, args ...any) error {
	d.sql = append(d.sql, query)
	*dest.(*[]int64) = []int64{1}
	return nil
}

func (d *listDialect) Get(_ context.Context, dest any, query string, args ...any) (bool, error) {
	d.sql = append(d.sql, query)
	*dest.(*int64) = 28
	return true, nil
}

func TestSharedSQLBuilder(t *testing.T) {
	driver := &listDialect{}
	var service Service = &serviceImpl{dialect: driver}
	query := &sqlbuilder.Query{Page: &sqlbuilder.PageQuery{PageSize: 5}, ReturnTotal: true}
	options := &sqlbuilder.QueryOptions{PrimaryKey: "uid"}
	var ids []int64
	total, err := service.Query(t.Context(), &ids, "uid", "users", 100, query, options)
	if err != nil || total != 28 || !reflect.DeepEqual(ids, []int64{1}) ||
		len(driver.sql) != 2 || !strings.Contains(driver.sql[1], "count(`uid`)") {
		t.Fatalf("明细或计数不符 %v %d %v %v", ids, total, driver.sql, err)
	}
	query.ReturnTotal = false
	total, err = service.Query(t.Context(), &ids, "uid", "users", 100, query, nil)
	if err != nil || total != 0 || len(driver.sql) != 3 {
		t.Fatalf("未跳过计数 %v %v", driver.sql, err)
	}
}
