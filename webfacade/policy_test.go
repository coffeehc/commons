package webfacade

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coffeehc/commons/sqlbuilder"
	"github.com/gofiber/fiber/v3"
)

func TestQueryPolicy(t *testing.T) {
	fields := map[string]FieldDefined{
		"ids":   {RealFieldName: "id", Operator: "in", VType: sqlbuilder.ValueType_IntArray, FilterOnly: true, AllowRepeated: true},
		"when":  {RealFieldName: "at", Operator: "=", VType: sqlbuilder.ValueType_Time},
		"name":  {RealFieldName: "name", SortOnly: true},
		"alias": {RealFieldName: "name", SortOnly: true},
	}
	app := fiber.New()
	app.Get("/", func(c fiber.Ctx) error {
		q, err := ParseQueryWithPolicy(c, 0, fields, nil, QueryPolicy{MaxPageSize: 20, RequirePage: true, RejectUnknown: true})
		if err != nil {
			return c.SendStatus(400)
		}
		if len(q.Conditions) != 2 || len(q.Conditions[0].Value.IntValues) != 2 || q.Conditions[1].Value.IntValue != 0 || len(q.OrderConditions) != 1 || q.OrderConditions[0].Name != "name" {
			return c.SendStatus(500)
		}
		return c.SendStatus(204)
	})
	valid := "page_index=0&page_size=20&ids=1&ids=2&when=1970-01-01+08:00:00&sort=name&sort_name=asc"
	for params, want := range map[string]int{
		valid:                   204,
		valid + "&sort_ids=asc": 400,
		valid + "&name=x":       400,
		valid + "&unknown=1":    400,
		"page_index=0&page_size=20&sort=ids&sort_ids=asc":                        400,
		"page_index=0&page_size=20&sort=name,alias&sort_name=asc&sort_alias=asc": 400,
		"page_index=0&page_size=20&sort=name,name&sort_name=asc":                 400,
		"page_index=0&page_size=0":                                               400,
		"page_size=20":                                                           400,
		"page_index=0&page_size=21":                                              400,
	} {
		resp, err := app.Test(httptest.NewRequest("GET", "/?"+params, nil))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Error(params, resp.StatusCode)
		}
	}
	v, err := parseValue("1970-01-01 00:00:00", sqlbuilder.ValueType_Time, time.UTC)
	if err != nil || v.IntValue != 0 {
		t.Fatal(v, err)
	}
}

func TestPolicyTimeArrayAndCursor(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c fiber.Ctx) error {
		fields := map[string]FieldDefined{
			"start_id": {RealFieldName: "id", Operator: "<", FilterOnly: true, VType: sqlbuilder.ValueType_Int},
			"id":       {RealFieldName: "id", SortOnly: true},
			"dates":    {RealFieldName: "created", Operator: "in", VType: sqlbuilder.ValueType_TimeArray, AllowRepeated: true},
		}
		q, err := ParseQueryWithPolicy(c, 0, fields, nil, QueryPolicy{Location: time.UTC, MaxPageSize: 10})
		if err != nil {
			return c.SendStatus(400)
		}
		if q.Page.PageSize != 10 || len(q.Conditions) != 1 || len(q.Conditions[0].Value.IntValues) != 2 || q.Conditions[0].Value.IntValues[0] != 0 || len(q.OrderConditions) != 1 {
			return c.SendStatus(500)
		}
		return c.SendStatus(204)
	})
	for dir, status := range map[string]int{"asc": 400, "desc": 204} {
		r, e := app.Test(httptest.NewRequest("GET", "/?dates=1970-01-01+00:00:00&dates=1970-01-02+00:00:00&sort=id&sort_id="+dir, nil))
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != status {
			t.Fatal(dir, r.StatusCode)
		}
	}
}
