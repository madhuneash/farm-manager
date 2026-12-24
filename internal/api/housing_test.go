package api

import (
	"net/http/httptest"
	"testing"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func TestShedsAndPlans(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ts := httptest.NewServer((&Server{Accounts: account.New(conn), Farms: farm.New(conn)}).Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "shed@example.test", "name": "Shed Test", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "Hens", "country": "IN", "currency": "INR", "species": []string{"chicken"}}, true)
	base := "/api/farms/" + f["id"].(string)

	code, l := c.do("POST", base+"/locations", map[string]any{"kind": "shed", "name": "Hen house", "species_id": "chicken", "length_m": 10, "width_m": 5, "cost_minor": 5000000}, true)
	if code != 201 || l["limit"].(float64) < 100 {
		t.Fatalf("add: %d %v", code, l)
	}
	id := l["id"].(string)
	code, d := c.do("GET", base+"/locations/"+id, nil, true)
	if place := d["place"].(map[string]any); code != 200 || place["invested_minor"].(float64) != 5000000 {
		t.Fatalf("open: %d %v", code, d)
	}
	l["length_m"] = 20
	if code, r := c.do("PUT", base+"/locations/"+id, l, true); code != 200 || r["limit"].(float64) <= l["limit"].(float64) {
		t.Fatalf("bigger shed: %d %v", code, r)
	}
	if code, _ := c.do("GET", base+"/housing", nil, true); code != 200 {
		t.Fatalf("housing: %d", code)
	}

	in := map[string]any{"area_m2": 2023, "animals": []map[string]any{{"species_id": "chicken", "count": 200}}}
	if code, p := c.do("POST", base+"/farm-plans/preview", in, true); code != 200 || p["fits"] != true || p["id"] != nil && p["id"] != "" {
		t.Fatalf("preview: %d %v", code, p)
	}
	if code, _ := c.do("POST", base+"/farm-plans/preview", map[string]any{"area_m2": 2023}, true); code != 400 {
		t.Fatalf("a plan without animals: %d", code)
	}
	code, p := c.do("POST", base+"/farm-plans", map[string]any{"input": in}, true)
	if code != 200 && code != 201 {
		t.Fatalf("save: %d %v", code, p)
	}
	plan := base + "/farm-plans/" + p["id"].(string)
	if code, r := c.do("POST", plan+"/build", map[string]any{}, true); code != 200 && code != 201 {
		t.Fatalf("build: %d %v", code, r)
	}
	if code, _ := c.do("POST", plan+"/build", map[string]any{}, true); code != 400 && code != 409 {
		t.Fatalf("building twice: %d", code)
	}
	if code, _ := c.do("DELETE", plan, nil, true); code >= 300 {
		t.Fatalf("remove: %d", code)
	}

	// A worker sees the sheds but not their cost, and can't change them.
	if _, err := conn.Exec(`UPDATE farm_members SET role='worker'`); err != nil {
		t.Fatal(err)
	}
	_, d = c.do("GET", base+"/locations/"+id, nil, true)
	if _, ok := d["place"].(map[string]any)["invested_minor"]; ok || d["money"] != nil {
		t.Fatalf("a worker sees money: %v", d)
	}
	if code, _ := c.do("PUT", base+"/locations/"+id, l, true); code != 403 {
		t.Fatalf("a worker changed a shed: %d", code)
	}
}
