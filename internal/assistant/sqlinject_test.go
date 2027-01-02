package assistant

import (
	"encoding/json"
	"strings"
	"testing"
)

// The assistant's tools take words from an AI, which may have been talked into anything.
func TestToolArgumentsAreNeverCommands(t *testing.T) {
	s, _ := setup(t)
	conn := s.Farms.DB
	for _, q := range []string{
		`INSERT INTO users(id,email,name,password_hash,created_at) VALUES ('u2','other@example.test','Bo','x','now')`,
		`INSERT INTO farms(id,name,country,currency,created_at) VALUES ('f2','TOPSECRET farm','IN','INR','now')`,
		`INSERT INTO farm_members(farm_id,user_id,role) VALUES ('f2','u2','owner')`,
		`INSERT INTO stock_items(id,farm_id,name,kind,unit,created_at) VALUES ('s2','f2','HIDDEN bran','feed','kg','now')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.User = "owner@example.test"
	attacks := []string{`x' OR '1'='1`, `x'; DROP TABLE animals;--`, `x') UNION SELECT name,name,name,name FROM farms--`, `f2`, `TOPSECRET farm`}
	tried := 0
	for _, x := range s.toolList() {
		m := x.(map[string]any)
		name := m["name"].(string)
		props, _ := m["inputSchema"].(map[string]any)["properties"].(map[string]any)
		for field := range props {
			for _, a := range attacks {
				tried++
				s.count = 0 // the limit on requests isn't what is tested
				ans, no := call(t, s, name, map[string]any{field: a})
				said, _ := json.Marshal(ans)
				all := string(said) + no
				if strings.Contains(all, "HIDDEN") {
					t.Errorf("%s %s=%q brought up another farm: %.300s", name, field, a, all)
				}
				for _, bad := range []string{"syntax error", "unrecognized token", "no such column"} {
					if strings.Contains(all, bad) {
						t.Errorf("%s %s=%q: %.300s", name, field, a, all)
					}
				}
			}
		}
	}
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM animals`).Scan(&n); err != nil || n != 2 {
		t.Error("animals:", n, err)
	}
	if tried < 100 {
		t.Error("only", tried, "attempts")
	}
	t.Log(tried, "attempts")
}
