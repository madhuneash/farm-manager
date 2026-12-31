package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

const testToken = "0123456789abcdef0123456789abcdef-test"

func setup(t *testing.T) (*Server, *bytes.Buffer) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	fs := farm.New(conn)
	ctx := context.Background()
	exec := func(q string) {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,email,name,password_hash,created_at) VALUES ('u1','owner@example.test','Ann','x','now')`)
	exec(`INSERT INTO farms(id,name,country,currency,created_at) VALUES ('f1','Hill farm','IN','INR','now')`)
	exec(`INSERT INTO farm_members(farm_id,user_id,role) VALUES ('f1','u1','owner')`)
	for _, sp := range []string{"cow", "goat"} {
		if err := fs.SetSpecies(ctx, "f1", "u1", sp, true, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	dob := "2023-03-01"
	cow, err := fs.CreateAnimal(ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female", Nickname: "Lakshmi", DOB: &dob},
		PurchasePriceMinor: 4500000, PurchaseKind: "setup", Date: "2026-01-10"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.CreateAnimal(ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "goat", Sex: "male", Nickname: "Raja"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.AddMoney(ctx, "f1", "u1", "INR", farm.MoneyEntry{Kind: "income", Category: "milk", AmountMinor: 1234550, Date: time.Now().Format("2006-01-02"),
		LinkType: "animal", LinkID: cow.ID, Description: "milk"}); err != nil {
		t.Fatal(err)
	}
	audit := &bytes.Buffer{}
	return &Server{Accounts: account.New(conn), Farms: fs, Token: testToken, Audit: audit}, audit
}

func post(t *testing.T, s *Server, token string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/mcp", bytes.NewReader(b))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("X-Agent-Session", "test-1")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// call runs a tool and returns its decoded answer, or the error text.
func call(t *testing.T, s *Server, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	code, out := post(t, s, testToken, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args}})
	if code != 200 {
		t.Fatalf("%s: status %d", name, code)
	}
	res := out["result"].(map[string]any)
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	if res["isError"] == true {
		return nil, text
	}
	ans := map[string]any{}
	if err := json.Unmarshal([]byte(text), &ans); err != nil {
		t.Fatalf("%s: %v in %s", name, err, text)
	}
	return ans, ""
}

func TestTokenRequired(t *testing.T) {
	s, audit := setup(t)
	for _, tok := range []string{"", "wrong-token-wrong-token-wrong-token"} {
		code, _ := post(t, s, tok, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
		if code != http.StatusUnauthorized {
			t.Fatalf("token %q: status %d", tok, code)
		}
	}
	if !strings.Contains(audit.String(), `"bad_token"`) {
		t.Fatal("refusal not audited")
	}
	req := httptest.NewRequest("GET", "/mcp", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", w.Code)
	}
}

func TestInitializeAndList(t *testing.T) {
	s, _ := setup(t)
	_, out := post(t, s, testToken, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}})
	res := out["result"].(map[string]any)
	if res["protocolVersion"] != "2025-06-18" || !strings.Contains(res["instructions"].(string), "add_reminder") {
		t.Fatalf("initialize: %v", res)
	}
	_, out = post(t, s, testToken, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	list := out["result"].(map[string]any)["tools"].([]any)
	if len(list) != len(tools)-2 {
		t.Fatalf("%d tools listed, want %d (the shop's two need the shop)", len(list), len(tools)-2)
	}
	// Notifications get no answer.
	code, _ := post(t, s, testToken, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	if code != http.StatusAccepted {
		t.Fatalf("notification: %d", code)
	}
}

func TestOverviewAndFind(t *testing.T) {
	s, audit := setup(t)
	ans, errText := call(t, s, "farm_overview", nil)
	if errText != "" {
		t.Fatal(errText)
	}
	f := ans["farms"].([]any)[0].(map[string]any)
	if len(f["animals"].([]any)) != 2 {
		t.Fatalf("animals: %v", f["animals"])
	}
	m := f["money_last_12_months"].(map[string]any)
	if m["income"].(float64) != 12345.5 || m["currency"] != "INR" {
		t.Fatalf("money in rupees, not paise: %v", m)
	}

	ans, errText = call(t, s, "find", map[string]any{"query": "Lakshmi"})
	if errText != "" {
		t.Fatal(errText)
	}
	rec := ans["record"].(map[string]any)
	if rec["type"] != "animal" || !strings.Contains(rec["age"].(string), "years") {
		t.Fatalf("record: %v", rec)
	}
	if rec["money"].(map[string]any)["earned_directly"].(float64) != 12345.5 {
		t.Fatalf("animal money: %v", rec["money"])
	}
	// The audit log names the tool but never the words asked about.
	if !strings.Contains(audit.String(), `"tool":"find"`) || strings.Contains(audit.String(), "Lakshmi") {
		t.Fatalf("audit: %s", audit.String())
	}
}

func TestArgumentChecks(t *testing.T) {
	s, _ := setup(t)
	cases := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"find", map[string]any{}, "query is required"},
		{"find", map[string]any{"query": "x", "sql": "DROP"}, "unknown argument"},
		{"list_animals", map[string]any{"limit": 5000.0}, "whole number"},
		{"list_animals", map[string]any{"sex": "other"}, "one of"},
		{"money", map[string]any{"from": "2026-02-30"}, "not a real date"},
		{"money", map[string]any{"from": "2026-05-01", "to": "2026-01-01"}, "on or before"},
		{"find", map[string]any{"query": "x", "farm": "Nowhere"}, "no farm called"},
		{"nope", map[string]any{}, "unknown tool"},
	}
	for _, c := range cases {
		_, errText := call(t, s, c.tool, c.args)
		if !strings.Contains(errText, c.want) {
			t.Errorf("%s %v: got %q, want %q", c.tool, c.args, errText, c.want)
		}
	}
}

func TestWorkerSeesNoMoney(t *testing.T) {
	s, _ := setup(t)
	if _, err := s.Farms.DB.Exec(`UPDATE farm_members SET role='worker'`); err != nil {
		t.Fatal(err)
	}
	if _, errText := call(t, s, "money", nil); !strings.Contains(errText, "owner and managers") {
		t.Fatalf("money for a worker: %q", errText)
	}
	ans, _ := call(t, s, "farm_overview", nil)
	if _, ok := ans["farms"].([]any)[0].(map[string]any)["money_last_12_months"]; ok {
		t.Fatal("worker overview shows money")
	}
	ans, _ = call(t, s, "find", map[string]any{"query": "Lakshmi"})
	if _, ok := ans["record"].(map[string]any)["money"]; ok {
		t.Fatal("worker animal record shows money")
	}
}

func TestSeveralAccountsNeedOneNamed(t *testing.T) {
	s, _ := setup(t)
	if _, err := s.Farms.DB.Exec(`INSERT INTO users(id,email,name,password_hash,created_at) VALUES ('u2','other@example.test','Bo','x','now')`); err != nil {
		t.Fatal(err)
	}
	if _, errText := call(t, s, "farm_overview", nil); !strings.Contains(errText, "FARM_ASSISTANT_USER") {
		t.Fatalf("got %q", errText)
	}
	s.User = "OWNER@example.test"
	if _, errText := call(t, s, "farm_overview", nil); errText != "" {
		t.Fatal(errText)
	}
	s.User = "other@example.test" // has no farm
	if _, errText := call(t, s, "tasks", nil); !strings.Contains(errText, "no farm yet") {
		t.Fatalf("got %q", errText)
	}
}

func TestOtherTools(t *testing.T) {
	s, _ := setup(t)
	for _, name := range []string{"list_animals", "breeding", "tasks", "money", "money_entries", "events", "feed_stock", "crops", "house_plants", "apiary", "compost_fodder", "vaccines", "disease_alerts", "farm_benefits"} {
		if _, errText := call(t, s, name, nil); errText != "" {
			t.Errorf("%s: %s", name, errText)
		}
	}
	ans, errText := call(t, s, "vaccines", map[string]any{"tag": "Lakshmi"})
	if errText != "" || ans["subject"] == nil || !strings.Contains(fmt.Sprint(ans["subject"]), "Foot-and-mouth") {
		t.Fatalf("vaccine plan for Lakshmi: %v %s", ans, errText)
	}
	if ans, _ := call(t, s, "vaccines", map[string]any{"tag": "Raja"}); !strings.Contains(fmt.Sprint(ans["subject"]), "no date of birth") {
		t.Errorf("no birth date: %v", ans)
	}
	ans, _ = call(t, s, "list_animals", map[string]any{"species": "Goat"})
	if ans["total_matching"].(float64) != 1 {
		t.Fatalf("goats: %v", ans)
	}
	ans, _ = call(t, s, "money_entries", map[string]any{"category": "milk"})
	if ans["total_of_all_matching"].(float64) != 12345.5 {
		t.Fatalf("entries: %v", ans)
	}
	ans, errText = call(t, s, "species_info", map[string]any{"species": "goat"})
	if errText != "" || ans["species"].(map[string]any)["gestation_days"].(float64) < 140 {
		t.Fatalf("species_info: %v %s", ans, errText)
	}
}

func TestRateLimit(t *testing.T) {
	s, _ := setup(t)
	now := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	var code int
	for i := 0; i <= maxPerMinute; i++ {
		code, _ = post(t, s, testToken, map[string]any{"jsonrpc": "2.0", "id": i, "method": "ping"})
	}
	if code != http.StatusTooManyRequests {
		t.Fatalf("status %d after %d requests", code, maxPerMinute+1)
	}
	now = now.Add(61 * time.Second)
	if code, _ = post(t, s, testToken, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); code != 200 {
		t.Fatalf("after a minute: %d", code)
	}
}

func TestListenSetting(t *testing.T) {
	if a, err := ListenAddress("local"); err != nil || a != "127.0.0.1" {
		t.Fatalf("local: %q %v", a, err)
	}
	if _, err := ListenAddress("0.0.0.0"); err == nil {
		t.Fatal("a wide address was accepted")
	}
}

func TestRemindersTool(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	cows, err := s.Farms.ListAnimals(ctx, "f1", farm.AnimalFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var lakshmi string
	for _, a := range cows {
		if a.Nickname == "Lakshmi" {
			lakshmi = a.ID
		}
	}
	today := s.now().Format("2006-01-02")
	if _, err := s.Farms.CreateNote(ctx, "f1", "u1", farm.Note{SubjectType: "animal", SubjectID: lakshmi, Title: "Hoof trim", DueOn: today, DueTime: "08:00"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Farms.CreateNote(ctx, "f1", "u1", farm.Note{Title: "Renew the pond licence", DueOn: s.now().AddDate(0, 2, 0).Format("2006-01-02")}); err != nil {
		t.Fatal(err)
	}
	ans, errText := call(t, s, "reminders", nil)
	if errText != "" || len(ans["reminders"].([]any)) != 2 {
		t.Fatalf("all reminders: %v %s", ans, errText)
	}
	ans, _ = call(t, s, "reminders", map[string]any{"about": "lakshmi"})
	if r := ans["reminders"].([]any); len(r) != 1 || r[0].(map[string]any)["title"] != "Hoof trim" {
		t.Fatalf("about Lakshmi: %v", ans)
	}
	ans, _ = call(t, s, "reminders", map[string]any{"days": 7})
	if r := ans["reminders"].([]any); len(r) != 1 {
		t.Fatalf("this week: %v", ans)
	}
	ans, _ = call(t, s, "tasks", nil)
	if !strings.Contains(fmt.Sprint(ans["tasks"]), "Hoof trim") {
		t.Fatalf("today's tasks miss the reminder: %v", ans["tasks"])
	}
}

func TestNotesTool(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	cows, err := s.Farms.ListAnimals(ctx, "f1", farm.AnimalFilter{Query: "Lakshmi"})
	if err != nil || len(cows) != 1 {
		t.Fatal(cows, err)
	}
	if _, err := s.Farms.AddWrittenNote(ctx, "f1", "u1", farm.WrittenNote{SubjectType: "animal", SubjectID: cows[0].ID, Text: "Vet said to rest the left hind leg"}); err != nil {
		t.Fatal(err)
	}
	ans, errText := call(t, s, "notes", map[string]any{"about": "lakshmi", "search": "vet leg"})
	if errText != "" || !strings.Contains(fmt.Sprint(ans["notes"]), "left hind leg") || !strings.Contains(fmt.Sprint(ans["notes"]), cows[0].Tag) {
		t.Fatalf("her note: %v %s", ans, errText)
	}
	ans, _ = call(t, s, "notes", map[string]any{"about": "lakshmi", "search": "horns"})
	if len(ans["notes"].([]any)) != 0 || !strings.Contains(fmt.Sprint(ans["note"]), "without search") {
		t.Fatalf("other words: %v", ans)
	}
}
