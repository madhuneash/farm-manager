package assistant

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/farm"
)

func TestShedsAndPlanTools(t *testing.T) {
	s, _ := setup(t)
	if _, err := s.Farms.AddPlace(context.Background(), "f1", "u1", "INR", farm.NewPlace{Location: farm.Location{Kind: "shed", Name: "Goat shed", SpeciesID: "goat", LengthM: 10, WidthM: 5}, CostMinor: 7500000}); err != nil {
		t.Fatal(err)
	}
	ans, errText := call(t, s, "sheds", nil)
	if shed := ans["sheds"].([]any)[0].(map[string]any); errText != "" || shed["invested"].(float64) != 75000 || shed["room_for"].(float64) < 10 {
		t.Fatalf("sheds: %v %s", ans, errText)
	}
	ans, errText = call(t, s, "plan_farm", map[string]any{"area": 50, "unit": "cent", "animals": "5 cows, goat 20, chicken broiler"})
	if errText != "" || !strings.Contains(fmt.Sprint(ans), "cow") {
		t.Fatalf("plan: %v %s", ans, errText)
	}
	ans, errText = call(t, s, "plan_farm", map[string]any{"land": "L 200x160 cut 80x60 ne; triangle 90,100,110", "animals": "5 cows, goat"})
	if plan, _ := ans["plan"].(map[string]any); errText != "" || len(plan["pieces"].([]any)) != 2 || plan["all_asked_for_fits"] != true {
		t.Fatalf("shaped land: %v %s", ans, errText)
	}
	for _, bad := range []map[string]any{{"animals": "cow"}, {"land": "round 40", "animals": "cow"}, {"land": "L 40x30", "animals": "cow"}, {"area": 5, "animals": "cow"}} {
		if _, e := call(t, s, "plan_farm", bad); e == "" {
			t.Fatalf("accepted %v", bad)
		}
	}
	if _, errText = call(t, s, "plan_farm", map[string]any{"area": 50, "unit": "cent", "animals": "dragon 3"}); errText == "" {
		t.Fatal("planned for an animal it doesn't know")
	}
	ans, errText = call(t, s, "plan_breeding", map[string]any{"animal": "chicken", "sell_a_month": 20})
	if plan, _ := ans["plan"].(map[string]any); errText != "" || plan["parents"].(map[string]any)["females"] != 10.0 || len(plan["vaccines_before_sale"].([]any)) == 0 {
		t.Fatalf("breeding: %v %s", ans, errText)
	}
	if _, errText = call(t, s, "plan_breeding", map[string]any{"animal": "chicken", "sell_a_month": 20, "sale_weeks": 2}); errText == "" {
		t.Fatal("sells chicks of two weeks as grown birds")
	}
	if _, err := s.Farms.DB.Exec(`UPDATE farm_members SET role='worker'`); err != nil {
		t.Fatal(err)
	}
	ans, _ = call(t, s, "sheds", nil)
	if _, ok := ans["sheds"].([]any)[0].(map[string]any)["invested"]; ok {
		t.Fatal("a worker sees what the shed cost")
	}
}
