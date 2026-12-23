package webfacade

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coffeehc/commons/sqlbuilder"
	"github.com/gofiber/fiber/v3"
)

func TestQueryToSQL(t *testing.T) {
	for _, op := range []string{"<", ">"} {
		app := fiber.New()
		fields := map[string]FieldDefined{
			"start_id": {VType: sqlbuilder.ValueType_Int, RealFieldName: "id", Operator: op},
			"ids":      {VType: sqlbuilder.ValueType_IntArray, RealFieldName: "id", Operator: "in"},
			"times":    {VType: sqlbuilder.ValueType_TimeArray, RealFieldName: "at", Operator: "in"},
			"prices":   {VType: sqlbuilder.ValueType_DoubleArray, RealFieldName: "price", Operator: "in"},
			"flag":     {VType: sqlbuilder.ValueType_Bool, RealFieldName: "active", Operator: "="},
		}
		app.Get("/", func(c fiber.Ctx) error {
			q, e := ParseQuery(c, 0, fields, nil)
			if e != nil {
				return c.SendStatus(400)
			}
			detail, _, e := sqlbuilder.BuildQuery("id", "users", 100, q, nil)
			if e != nil {
				return e
			}
			order := "asc"
			if op == "<" {
				order = "desc"
			}
			if !strings.Contains(detail.Sql, "order by `id` "+order) {
				return c.SendStatus(500)
			}
			return c.SendStatus(204)
		})
		for params, status := range map[string]int{"": 204, "start_id=5": 204, "ids=1,2&flag=0": 204, "ids=,,": 400, "ids=": 400, "ids=1,b": 400, "ids=1&ids=2": 400, "flag=no": 400, "ids=9223372036854775808": 400, "sort=id": 400, "page_index=-1": 400, "page_size=1.1": 400, "return_total=maybe": 400,
			"prices=1.1,2.2": 204, "prices=1,NaN": 400, "times=2026-01-01+00:00:00": 204, "times=2026-01-01+00:00:00,invalid": 400, "page_index=9007199254740991": 400} {
			resp, err := app.Test(httptest.NewRequest("GET", "/?"+params, nil))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != status {
				t.Errorf("%s %s 得到 %d", op, params, resp.StatusCode)
			}
		}
	}
}
