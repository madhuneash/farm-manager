package shop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
)

func (r *rig) food(title, category, purpose string, stock int64) *Listing {
	r.Helper()
	price := int64(5000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: title, Category: category, Purpose: purpose, PriceMinor: &price}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, stock)
	r.must(err)
	return l
}

func (r *rig) ask(me *Customer, q string) ChatReply {
	r.Helper()
	v, err := r.s.Ask(r.ctx, r.sh, me, []agent.Turn{{Role: "user", Text: q}})
	r.must(err)
	return v
}

func titles(v ChatReply) string {
	var out []string
	for _, p := range v.Products {
		out = append(out, p.Title)
	}
	return strings.Join(out, ",")
}

func TestKnownFoods(t *testing.T) {
	for _, x := range []struct{ title, kind, want string }{
		{"Drumstick leaves", "plant", "Drumstick leaves, raw"}, {"Fresh drumsticks", "plant", "Drumstick pods, raw"}, {"Tender coconut", "plant", "Nuts, coconut water (liquid from coconuts)"},
		{"Coconuts", "plant", "Nuts, coconut meat, raw"}, {"Brinjal (purple)", "plant", "Eggplant, raw"}, {"Country chicken eggs", "eggs", "Egg, whole, raw, fresh"}, {"Quail eggs", "eggs", "Egg, quail, whole, fresh, raw"},
		{"Coconut oil", "plant", ""}, {"Wild flower honey", "plant", "Honey"}, {"Honey cake", "plant", ""}, {"Tomato seedlings", "plant", ""}, {"Egg", "plant", ""}, {"Chicken drumstick", "meat", "Chicken, broilers or fryers, meat and skin, raw"}, {"Mystery", "plant", ""},
	} {
		f, _ := catalog.KnownFood(x.title, x.kind)
		if f.Name != x.want {
			t.Errorf("%s: got %q, want %q", x.title, f.Name, x.want)
		}
	}
}

// Without a model the usual questions still get an answer, from what can be bought now.
func TestChatByRules(t *testing.T) {
	r := newRig(t)
	r.food("Drumstick leaves", "produce", "", 5)
	r.food("Country eggs", "eggs", "", 5)
	r.food("Hatching eggs", "eggs", "breeding", 5)
	r.food("Tomatoes", "produce", "", 5)
	gone := r.food("Amaranth", "produce", "", 1)
	r.must(r.s.Add(r.ctx, r.sh, r.cart(), gone.ID, 1)) // held by someone else, so it can't be bought now

	v := r.ask(nil, "Which food has iron?")
	if titles(v) != "Drumstick leaves" || !v.Figures || !strings.Contains(v.Has[0], "Iron: 4 mg") {
		t.Errorf("iron: %q %v %q", titles(v), v.Has, v.Text)
	}
	if v = r.ask(nil, "something with protein please"); titles(v) != "Country eggs,Drumstick leaves" {
		t.Errorf("protein, most first and no hatching eggs: %q", titles(v))
	}
	if v = r.ask(nil, "இரும்புச்சத்து உள்ள பொருள்?"); titles(v) != "Drumstick leaves" {
		t.Errorf("Tamil: %q", titles(v))
	}
	if v = r.ask(nil, "low sugar vegetables"); strings.Contains(titles(v), "Drumstick") || !strings.Contains(titles(v), "Tomatoes") {
		t.Errorf("low sugar: %q", titles(v)) // the table has no sugar figure for drumstick leaves, so nothing is said about it
	}
	if v = r.ask(nil, "how much calcium in country eggs"); titles(v) != "Country eggs" || !strings.Contains(v.Text, "calcium 56 mg") {
		t.Errorf("one product: %q %q", titles(v), v.Text)
	}
	if v = r.ask(nil, "உங்களிடம் முட்டை இருக்கிறதா?"); titles(v) != "Country eggs,Hatching eggs" {
		t.Errorf("a product in Tamil: %q", titles(v))
	}
	if v = r.ask(nil, "क्या टमाटर है?"); titles(v) != "Tomatoes" {
		t.Errorf("a product in Hindi: %q", titles(v))
	}
	// A food without figures is said to have none, never to have little.
	r.food("Mystery greens", "produce", "", 5)
	if v = r.ask(nil, "which has sodium"); !strings.Contains(v.Text, "I don't have sodium figures for") || !strings.Contains(v.Text, "Mystery greens") {
		t.Errorf("unknown figures: %q", v.Text)
	}
	if v = r.ask(nil, "do you have tomatoes?"); titles(v) != "Tomatoes" {
		t.Errorf("search: %q", titles(v))
	}
	dear := int64(90000)
	_, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Goat", Category: "livestock", PriceMinor: &dear}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, 1)
	r.must(err)
	if c, d := r.ask(nil, "what is the cheapest thing?"), r.ask(nil, "your most expensive item"); c.Products[0].Title == "Goat" || d.Products[0].Title != "Goat" {
		t.Errorf("prices: %q %q", titles(c), titles(d))
	}
	r.must(r.s.SetNutrition(r.ctx, r.sh, "u1", v.Products[0].ID, true))
	if v = r.ask(nil, "low sugar vegetables"); strings.Contains(titles(v), "Tomatoes") {
		t.Error("the farmer hid these figures")
	}
	r.sh.Settings.ChatOff = true
	if _, err := r.s.Ask(r.ctx, r.sh, nil, []agent.Turn{{Role: "user", Text: "hi"}}); err != ErrChatOff {
		t.Error("switched off:", err)
	}
}

func TestChatOrdersAreTheCustomersOwn(t *testing.T) {
	r := newRig(t)
	l := r.item("Carrots", 5)
	me := r.shopper()
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 2))
	o := r.pay(r.buy(me, cart))
	if v := r.ask(nil, "where is order "+o.Number); !v.SignIn || len(v.Orders) != 0 {
		t.Errorf("a visitor must sign in first: %+v", v)
	}
	other, err := r.s.Register(r.ctx, "f1", "other@example.com", "Other Test", "test-password-2")
	r.must(err)
	if v := r.ask(&other, "where is order "+o.Number); len(v.Orders) != 0 || !strings.Contains(v.Text, "can't find") {
		t.Errorf("another customer's order: %+v", v)
	}
	if v := r.ask(&me, "where is my order?"); len(v.Orders) != 1 || v.Orders[0].Number != o.Number || v.Orders[0].Items != "2 × Carrots" {
		t.Errorf("own order: %+v", v)
	}
}

// model is a made-up model server that sends the given messages one after another and keeps what it was sent.
func model(t *testing.T, say ...string) (*agent.Bare, *string) {
	var mu sync.Mutex
	n, got := 0, ""
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var in json.RawMessage
		_ = json.NewDecoder(q.Body).Decode(&in)
		got += string(in)
		if n >= len(say) {
			http.Error(w, "no", 500)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":` + say[n] + `}]}`))
		n++
	}))
	t.Cleanup(ts.Close)
	b, err := agent.NewBare(ts.URL, "", "test", 40*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return b, &got
}

const callIron = `{"content":"","tool_calls":[{"id":"1","type":"function","function":{"name":"find_by_nutrient","arguments":"{\"nutrient\":\"iron\"}"}}]}`

func TestChatWithAModel(t *testing.T) {
	r := newRig(t)
	r.food("Drumstick leaves", "produce", "", 5)
	r.food("Country eggs", "eggs", "", 5)
	try := func(answer string) ChatReply {
		r.s.Chat, _ = model(t, callIron, `{"content":"`+answer+`"}`)
		return r.ask(nil, "iron?")
	}
	if v := try("Drumstick leaves have 4 mg in 100 g."); v.Text != "Drumstick leaves have 4 mg in 100 g." || titles(v) != "Drumstick leaves" || v.Simple {
		t.Errorf("a good answer is kept: %+v", v)
	}
	for _, bad := range []string{"Drumstick leaves have 28 mg of iron.", "Drumstick leaves cure anaemia."} {
		if v := try(bad); v.Text == bad || !strings.Contains(v.Text, "(4 mg)") {
			t.Errorf("%q should be replaced, got %q", bad, v.Text)
		}
	}
	if v := try("They can't cure anaemia. Please ask a doctor."); !strings.Contains(v.Text, "ask a doctor") {
		t.Errorf("a warning is kept: %q", v.Text)
	}
	r.s.Chat, _ = model(t) // broken
	if v := r.ask(nil, "iron?"); !v.Simple || titles(v) != "Drumstick leaves" {
		t.Errorf("a broken model falls back to the rules: %+v", v)
	}
}

// What the model is told about an order has no name, address, phone or email in it, and other tools don't exist.
func TestChatKeepsPrivateThingsFromTheModel(t *testing.T) {
	r := newRig(t)
	l := r.item("Carrots", 5)
	me := r.shopper()
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.pay(r.buy(me, cart))
	b, got := model(t, `{"content":"","tool_calls":[{"id":"1","type":"function","function":{"name":"my_orders","arguments":"{}"}},{"id":"2","type":"function","function":{"name":"money","arguments":"{}"}}]}`, `{"content":"It is on its way."}`)
	r.s.Chat = b
	if v := r.ask(&me, "my order?"); len(v.Orders) != 1 {
		t.Errorf("%+v", v)
	}
	if !strings.Contains(*got, o.Number) || !strings.Contains(*got, "no such look-up") {
		t.Error("the model should see the order, and no farm tools")
	}
	for _, v := range []string{me.Email, me.Name, o.Name, o.Address.Line1, o.Address.Postcode, o.Phone} {
		if v != "" && strings.Contains(*got, v) {
			t.Errorf("the model was told %q", v)
		}
	}
}

type fakeFoods struct{ n int }

func (f *fakeFoods) Find(_ context.Context, name string) ([]catalog.Food, error) {
	f.n++
	return []catalog.Food{{ID: 1, Name: "Mango nectar, canned", N: map[string]float64{"vitamin_c": 15}}, {ID: 2, Name: "Mangos, raw", N: map[string]float64{"vitamin_c": 36.4}}}, nil
}

func TestFoodsAreLookedUpOnce(t *testing.T) {
	r := newRig(t)
	f := &fakeFoods{}
	r.s.Foods = f
	r.food("Fresh mango 1 kg", "produce", "", 5)
	for range 2 {
		if v := r.ask(nil, "vitamin c"); titles(v) != "Fresh mango 1 kg" || v.Has[0] != "Vitamin C: 36 mg in 100 g" {
			t.Errorf("%q %v", titles(v), v.Has)
		}
	}
	if f.n != 1 {
		t.Errorf("looked up %d times", f.n)
	}
}
