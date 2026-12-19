package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func TestVaccinesAndOutbreakWatch(t *testing.T) {
	// A stand-in agent that reports one outbreak and records what it was sent.
	var mu sync.Mutex
	var got map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/benefits" {
			json.NewEncoder(w).Encode(map[string]any{"summary": "TEST: one camp",
				"items": []map[string]any{{"title": "Free LSD vaccination camp", "kind": "vaccination_camp", "species": []string{"cow"},
					"place": "Coimbatore", "scope": "district", "ends_on": time.Now().AddDate(0, 0, 10).Format("2006-01-02"),
					"summary": "TEST camp", "how_to": "Bring the cattle to the dispensary", "sources": []map[string]any{{"title": "Dept", "url": "https://example.gov/camp"}}}}})
			return
		}
		if r.URL.Path != "/v1/disease-watch" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		json.NewDecoder(r.Body).Decode(&got)
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"summary": "TEST: checked the state department",
			"alerts": []map[string]any{{"disease": "Lumpy skin disease", "species": []string{"cow"}, "level": "alert", "place": "Coimbatore district",
				"scope": "district", "reported_on": time.Now().Format("2006-01-02"), "summary": "TEST outbreak", "advice": "Vaccinate cattle",
				"vaccine_ids": []string{"lsd"}, "sources": []map[string]any{{"title": "Dept", "url": "https://example.gov/lsd"}}}},
			"checked": []map[string]any{{"title": "Dept", "url": "https://example.gov"}}})
	}))
	defer fake.Close()

	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ag, _ := agent.New(fake.URL, "")
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn), Agent: ag}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "vet@x.com", "name": "Vet Test", "password": "longpassword"}, true)
	code, f := c.do("POST", "/api/farms", map[string]any{"name": "Herd", "country": "IN", "region": "Tamil Nadu", "species": []string{"cow", "chicken"}}, true)
	if code != 201 {
		t.Fatalf("farm: %d %v", code, f)
	}
	base := "/api/farms/" + f["id"].(string)
	c.do("PUT", base+"/land", map[string]any{"total_area_m2": 4047, "area_unit": "acre", "district": "Coimbatore"}, true)
	dob := time.Now().AddDate(0, -5, 0).Format("2006-01-02")
	code, cow := c.do("POST", base+"/animals", map[string]any{"species_id": "cow", "sex": "female", "dob": dob, "nickname": "Lakshmi"}, true)
	if code != 201 {
		t.Fatalf("cow: %d %v", code, cow)
	}
	hatched := time.Now().AddDate(0, 0, -2).Format("2006-01-02")
	if code, b := c.do("POST", base+"/batches", map[string]any{"species_id": "chicken", "live_count": 100, "born_on": hatched}, true); code != 201 || b["born_on"] != hatched {
		t.Fatalf("batch with hatch date: %d %v", code, b)
	}

	// The plan follows the Tamil Nadu timing and lists due doses with the disease they prevent.
	code, plan := c.do("GET", base+"/health/plan", nil, false)
	if code != 200 {
		t.Fatalf("plan: %d", code)
	}
	sched := plan["plan"].(map[string]any)["schedule"].(map[string]any)
	if sched["state"] != "Tamil Nadu" {
		t.Errorf("state timing: %v", sched["state"])
	}
	due := plan["due"].([]any)
	if len(due) == 0 {
		t.Fatal("no doses due for a 5-month-old calf")
	}
	var fmd map[string]any
	for _, g := range due {
		if g.(map[string]any)["vaccine_id"] == "fmd" {
			fmd = g.(map[string]any)
		}
	}
	if fmd == nil || !strings.Contains(fmd["disease"].(string), "Foot-and-mouth") {
		t.Fatalf("FMD due: %v", due)
	}
	if code, r := c.do("POST", base+"/health/vaccinate", map[string]any{"vaccine_id": "fmd", "subjects": fmd["subjects"]}, true); code != 200 || r["recorded"].(float64) != 1 {
		t.Fatalf("record dose: %d %v", code, r)
	}
	if code, _ := c.do("PUT", base+"/health/vaccines/anthrax", map[string]any{"enabled": true}, true); code != 200 {
		t.Errorf("turn on anthrax: %d", code)
	}

	// Check for outbreaks: the agent gets the place and animals, never names or emails.
	code, run := c.do("POST", base+"/health/watch", map[string]any{}, true)
	if code != 202 {
		t.Fatalf("watch: %d %v", code, run)
	}
	var alerts map[string]any
	for i := 0; i < 60; i++ {
		_, alerts = c.do("GET", base+"/health/alerts", nil, false)
		if lc, ok := alerts["last_check"].(map[string]any); ok && lc["status"] != "pending" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	raw, _ := json.Marshal(got)
	mu.Unlock()
	body := string(raw)
	for _, bad := range []string{"vet@x.com", "Vet Test", "Lakshmi", "Herd"} {
		if strings.Contains(body, bad) {
			t.Errorf("request to the agent contains %q: %s", bad, body)
		}
	}
	if got["district"] != "Coimbatore" || got["state"] != "Tamil Nadu" || !strings.Contains(body, `"lsd"`) {
		t.Errorf("request: %s", body)
	}
	// The same run looked for free camps and schemes.
	_, help := c.do("GET", base+"/health/benefits", nil, false)
	hl := help["benefits"].([]any)
	if len(hl) != 1 || hl[0].(map[string]any)["title"] != "Free LSD vaccination camp" || help["last_check"].(map[string]any)["benefits_summary"] != "TEST: one camp" {
		t.Errorf("benefits: %v", help)
	}
	list := alerts["alerts"].([]any)
	if len(list) != 1 {
		t.Fatalf("alerts: %v", alerts)
	}
	a := list[0].(map[string]any)
	if a["disease"] != "Lumpy skin disease" || len(a["unprotected"].([]any)) != 1 {
		t.Errorf("outbreak alert with the unvaccinated cow: %v", a)
	}
	// It shows on the dashboard reminders too.
	_, rem := c.do("GET", base+"/reminders", nil, false)
	raw, _ = json.Marshal(rem)
	if !strings.Contains(string(raw), "Lumpy skin disease reported in Coimbatore district") {
		t.Errorf("reminders: %s", raw)
	}
	if code, _ := c.do("POST", base+"/health/alerts/dismiss", map[string]any{"key": a["key"]}, true); code != 200 {
		t.Errorf("dismiss: %d", code)
	}
	if _, after := c.do("GET", base+"/health/alerts", nil, false); len(after["alerts"].([]any)) != 0 {
		t.Errorf("dismissed: %v", after)
	}
}
