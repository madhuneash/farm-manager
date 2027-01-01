package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/db"
)

// maker builds the made-up farm through the same API the apps use, so every rule applies to it too.
// The first thing that goes wrong stops it.
type maker struct {
	ctx     context.Context
	host    http.Handler
	header  string // X-Requested-With
	cookies map[string]string
	today   time.Time
	err     error
}

// reply is the least an http.ResponseWriter can be.
type reply struct {
	head   http.Header
	status int
	body   bytes.Buffer
}

func (r *reply) Header() http.Header { return r.head }
func (r *reply) WriteHeader(n int)   { r.status = n }
func (r *reply) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = 200
	}
	return r.body.Write(b)
}

type obj = map[string]any

func (m *maker) send(method, path string, body, out any) {
	if m.err != nil {
		return
	}
	raw, err := json.Marshal(body)
	if err != nil {
		m.err = err
		return
	}
	if body == nil {
		raw = nil
	}
	r, err := http.NewRequestWithContext(m.ctx, method, path, bytes.NewReader(raw))
	if err != nil {
		m.err = err
		return
	}
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("X-Requested-With", m.header)
	r.Header.Set("X-Sure", "*") // nobody is here to answer "is that right?"
	for k, v := range m.cookies {
		r.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	w := &reply{head: http.Header{}}
	m.host.ServeHTTP(w, r)
	if w.status >= 300 {
		m.err = fmt.Errorf("%s %s %s: %d %s", method, path, raw, w.status, w.body.String())
		return
	}
	for _, c := range (&http.Response{Header: w.head}).Cookies() {
		m.cookies[c.Name] = c.Value
	}
	if out != nil {
		if err := json.Unmarshal(w.body.Bytes(), out); err != nil {
			m.err = fmt.Errorf("%s %s: %w", method, path, err)
		}
	}
}

// add sends a record and returns its id.
func (m *maker) add(path string, body obj) string {
	var out obj
	m.send("POST", path, body, &out)
	if id, ok := out["id"].(string); ok {
		return id
	}
	for _, v := range out { // some answers wrap the record: {"plot": {...}}
		if in, ok := v.(map[string]any); ok {
			if id, ok := in["id"].(string); ok {
				return id
			}
		}
	}
	return ""
}

func (m *maker) ago(days int) string { return m.today.AddDate(0, 0, -days).Format("2006-01-02") }

// makeSeed builds the farm in a new file and puts it in place in one step.
func (h *Host) makeSeed(ctx context.Context, file string) (owner string, err error) {
	work, done := file+".work", file+".new"
	removeDB(work)
	removeDB(done)
	rm, err := h.build(work)
	if err != nil {
		return "", err
	}
	defer rm.stop()
	m := &maker{ctx: ctx, host: rm.farm, header: "farm-manager", cookies: map[string]string{}, today: h.now()}
	farmID, goat, listed := m.farm()
	m.shopOrders(rm.shop, listed)
	if m.err != nil {
		return "", m.err
	}
	conn, err := db.Open(work)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if err := conn.QueryRowContext(ctx, `SELECT user_id FROM farm_members WHERE farm_id=? AND role='owner'`, farmID).Scan(&owner); err != nil {
		return "", err
	}
	result, err := json.Marshal(exampleAnswer)
	if err != nil {
		return "", err
	}
	at := m.today.AddDate(0, 0, -3).UTC().Format(time.RFC3339)
	if _, err := conn.ExecContext(ctx, `INSERT INTO help_requests(id,farm_id,subject_type,subject_id,label,status,question,result,created_by,created_at,finished_at)
		VALUES ('demo-answer',?,'animal',?,'Chinna','done','She is thin, has loose dung and her gums look pale. What should I do?',?,?,?,?)`, farmID, goat, string(result), owner, at, at); err != nil {
		return "", err
	}
	if _, err := conn.ExecContext(ctx, `VACUUM INTO ?`, done); err != nil {
		return "", err
	}
	return owner, os.Rename(done, file)
}

// exampleAnswer shows what an answer looks like. It says that it was written for the demo.
var exampleAnswer = agent.HelpResult{
	Summary:    "Example answer, written for this demo. She may have a heavy load of stomach worms: loose dung, pale gums and thinness together point to it, more so after rain.",
	Urgency:    "now",
	UrgencyWhy: "Pale gums can mean she is losing blood, and a weak goat can go downhill within days.",
	Causes: []agent.HelpCause{
		{Name: "Stomach worms", English: "Haemonchosis", Kind: "parasite", Likelihood: "high", Why: "Pale gums with weight loss are typical.", Check: []string{"The colour inside the lower eyelid", "Swelling under the jaw"}},
		{Name: "Coccidiosis", English: "Coccidiosis", Kind: "disease", Likelihood: "medium", Why: "Common in young goats kept close together.", Check: []string{"Blood in the dung"}},
		{Name: "Too little copper or cobalt", English: "Trace mineral deficiency", Kind: "deficiency", Likelihood: "low", Why: "Can cause slow growth and a dull coat.", Check: []string{}},
	},
	DoNow:      []string{"Call a vet today and ask for a dung test.", "Keep her apart in a dry shed with clean water and good fodder."},
	Organic:    []agent.Remedy{{Name: "Rested, dry grazing", For: "Fewer worms picked up", How: "Let the pasture rest before she grazes it again, and keep her off wet grass early in the morning."}},
	Inorganic:  []agent.Remedy{{Name: "A dewormer chosen by the vet", For: "Stomach worms", Amount: "By body weight, as the vet writes", How: "Weigh her first.", Wait: "Keep milk and meat back for as long as the label says.", Safety: "Wear gloves and keep it away from children.", Vet: true}},
	Avoid:      []string{"Giving the same dewormer again and again without a test."},
	Prevention: []string{"Test dung before the rains.", "Keep the feed trough off the ground."},
	Ask:        []string{"A photo of the inside of her lower eyelid in daylight"},
	Sources:    []agent.Source{},
	Unchecked:  true,
	Model:      "example",
}

// farm makes the farm and its shop. All names, places and prices are invented.
func (m *maker) farm() (farmID, goat string, listed map[string]string) {
	m.send("POST", "/api/auth/register", obj{"email": "farmer@example.com", "name": "Madhu", "password": newToken()}, nil)
	farmID = m.add("/api/farms", obj{"name": "Green Hollow Farm", "country": "IN", "currency": "INR", "region": "Tamil Nadu",
		"species": []string{"cow", "goat", "chicken", "quail", "rabbit", "dog", "guppy", "rohu"}})
	b := "/api/farms/" + farmID
	m.send("PUT", b+"/land", obj{"total_area_m2": 16187, "area_unit": "acre", "soil": "loam", "water_source": "Borewell",
		"district": spots[0].Name, "latitude": spots[0].Latitude, "longitude": spots[0].Longitude}, nil)

	place := func(kind, name, species string, l, w, yard float64) string {
		return m.add(b+"/locations", obj{"kind": kind, "name": name, "species_id": species, "length_m": l, "width_m": w, "open_m2": yard, "notes": ""})
	}
	cowShed := place("shed", "Cow shed", "cow", 9, 5, 60)
	place("pen", "Hen house", "chicken", 8, 5, 200)

	animal := func(species, name, sex, breed string, age int, more obj) string {
		in := obj{"species_id": species, "nickname": name, "sex": sex, "breed": breed, "dob": m.ago(age)}
		for k, v := range more {
			in[k] = v
		}
		return m.add(b+"/animals", in)
	}
	lakshmi := animal("cow", "Lakshmi", "female", "Gir", 1700, obj{"status": "lactating", "location_id": cowShed})
	gauri := animal("cow", "Gauri", "female", "Sahiwal", 1500, obj{"status": "lactating", "location_id": cowShed})
	raja := animal("cow", "Raja", "male", "Kangayam", 1400, nil)
	animal("cow", "Kutti", "female", "Gir", 95, obj{"source": "born", "dam_id": lakshmi, "sire_id": raja})
	goat = animal("goat", "Chinna", "female", "Tellicherry", 600, nil)
	muthu := animal("goat", "Muthu", "male", "Boer", 560, nil)
	kaveri := animal("dog", "Kaveri", "female", "Rajapalayam", 1300, nil)
	bolt := animal("dog", "Bolt", "male", "Rajapalayam", 70, obj{"source": "born", "dam_id": kaveri})

	batch := func(species, name, purpose, stage string, n, age int) string {
		return m.add(b+"/batches", obj{"species_id": species, "name": name, "purpose": purpose, "stage": stage, "live_count": n, "start_date": m.ago(age)})
	}
	hill := batch("chicken", "Hill flock", "layer", "laying", 48, 260)
	grow := batch("chicken", "Young flock", "dual", "growing", 60, 48)
	guppy := batch("guppy", "Red tail guppies", "", "", 80, 90)
	batch("rohu", "Pond rohu", "", "", 300, 150)
	quail := batch("quail", "Quail", "layer", "laying", 40, 80)

	event := func(kind, id, what string, days int, data obj) {
		m.send("POST", b+"/events", obj{"subject_type": kind, "subject_id": id, "type": what, "date": m.ago(days), "data": data}, nil)
	}
	for n := 45; n >= 0; n-- {
		wave := (n * 7) % 5
		event("batch", hill, "production", n, obj{"product": "eggs", "qty": 30 + wave})
		event("animal", lakshmi, "production", n, obj{"product": "milk", "qty": 9 + float64(wave)/2})
		event("animal", gauri, "production", n, obj{"product": "milk", "qty": 7 + float64((n*3)%4)/2})
	}
	for n := 28; n >= 0; n-- { // fewer eggs this last week, so Early warnings has something to show
		qty := 29 + (n*5)%4
		if n < 7 {
			qty = 17 + n%3
		}
		event("batch", quail, "production", n, obj{"product": "eggs", "qty": qty})
	}
	event("batch", grow, "weigh", 20, obj{"avg_weight_g": 420})
	event("batch", grow, "weigh", 4, obj{"avg_weight_g": 680})
	event("batch", grow, "death", 30, obj{"count": 2, "cause": "coccidiosis"})
	event("animal", muthu, "weigh", 6, obj{"weight_kg": 34})
	event("animal", goat, "service", 60, obj{"sire_id": muthu})
	event("animal", lakshmi, "vaccination", 120, obj{"product": "Foot and mouth disease vaccine"})
	event("batch", hill, "deworming", 40, obj{"product": "Dewormer"})
	event("animal", lakshmi, "illness", 41, obj{"illness": "Mastitis", "signs": "One quarter warm and hard"})
	event("animal", lakshmi, "vet_visit", 40, obj{"reason": "Swollen udder", "cost_minor": 60000})
	event("animal", lakshmi, "labour", 5, obj{"people": 1, "work": "Hoof trimming", "cost_minor": 30000})
	event("batch", hill, "vaccination", 60, obj{"product": "Newcastle disease vaccine"})
	event("batch", hill, "cleaning", 15, obj{"work": "Fresh litter"})
	event("batch", hill, "labour", 15, obj{"people": 2, "work": "Cleaning the hen house", "cost_minor": 80000})

	feed := func(name, species string, kg, use float64, cost int) {
		id := m.add(b+"/stock", obj{"name": name, "kind": "feed", "unit": "kg", "species_id": species, "low_days_threshold": 7})
		m.send("POST", b+"/stock/"+id+"/moves", obj{"direction": "in", "qty": kg, "date": m.ago(30), "cost_minor": cost}, nil)
		for n := 24; n >= 0; n-- {
			m.send("POST", b+"/stock/"+id+"/moves", obj{"direction": "out", "qty": use, "date": m.ago(n)}, nil)
		}
	}
	feed("Layer mash", "chicken", 400, 9, 1400000)
	feed("Cattle feed", "cow", 135, 5, 405000)
	feed("Paddy straw", "cow", 900, 18, 540000)

	plot := func(name, crop string, area, age int, more obj) string {
		in := obj{"name": name, "area_m2": area, "crop_id": crop, "planted_on": m.ago(age), "status": "growing", "method": "organic", "irrigation": "drip"}
		for k, v := range more {
			in[k] = v
		}
		return m.add(b+"/plots", in)
	}
	well := plot("Well side", "tomato", 2000, 82, nil)
	plot("North field", "rice", 6000, 55, obj{"irrigation": "flood"})
	coconut, _ := catalog.GetCropInfo("coconut")
	grove := plot("Coconut grove", "custom", 4500, 3300, obj{"trees": 70, "crop_name": "Coconut", "crop_info": coconut})
	work := func(what string, days int, data obj) {
		m.send("POST", b+"/plots/"+grove+"/logs", obj{"type": what, "date": m.ago(days), "data": data}, nil)
	}
	for i, nuts := range []int{310, 280, 340, 365, 330, 390} { // a harvest a month, with the people who picked it
		days := 154 - 30*i
		work("harvest", days, obj{"qty": nuts, "unit": "nuts"})
		work("labour", days, obj{"people": 2 + i%2, "work": "Picking coconuts", "cost_minor": 60000 * (2 + i%2)})
	}
	work("fertilizer", 95, obj{"product": "Compost", "kg": 350})
	work("fertilizer", 20, obj{"product": "Compost", "kg": 300})
	for _, days := range []int{37, 23, 9, 2} {
		work("watering", days, obj{"litres": 2800})
	}
	work("weeding", 48, obj{})
	work("trees", 1000, obj{"change": "planted", "count": 24, "new_group": true}) // younger ones, not bearing yet
	m.add(b+"/plots/"+well+"/crops", obj{"crop_id": "onion", "status": "growing", "planted_on": m.ago(30)})
	for i, kg := range []float64{14, 22, 18} {
		m.send("POST", b+"/plots/"+well+"/logs", obj{"type": "harvest", "date": m.ago(8 - 4*i), "data": obj{"qty_kg": kg}}, nil)
	}
	m.send("POST", b+"/plots/"+well+"/logs", obj{"type": "watering", "date": m.ago(1), "data": obj{"litres": 900}}, nil)

	hive := m.add(b+"/hives", obj{"name": "Mango tree hive", "bee": "apis_cerana", "box_type": "isi_a", "site": "Orchard", "frames": 8, "colony_started_on": m.ago(300), "queen_born_on": m.ago(320)})
	m.send("POST", b+"/hives/"+hive+"/logs", obj{"type": "harvest", "date": m.ago(25), "data": obj{"honey_kg": 4.5}}, nil)
	for _, p := range [][2]string{{"pothos", "Front window"}, {"tulsi", "Porch"}} {
		id := m.add(b+"/houseplants", obj{"plant_id": p[0], "room": p[1], "light": "medium", "acquired_on": m.ago(200), "planted_on": m.ago(260)})
		for _, days := range []int{17, 10, 3} {
			m.send("POST", b+"/houseplants/"+id+"/logs", obj{"type": "water", "date": m.ago(days), "data": obj{}}, nil)
		}
		m.send("POST", b+"/houseplants/"+id+"/logs", obj{"type": "feed", "date": m.ago(24), "data": obj{}}, nil)
	}
	m.add(b+"/stores", obj{"kind": "vermicompost", "name": "Worm bed", "input_kg": 400, "worms_kg": 2, "started_on": m.ago(50)})

	for _, e := range []struct {
		kind, cat, what string
		amount, days    int
		species         string
	}{
		{"income", "milk", "Milk to the village dairy", 1450000, 32, "cow"}, {"income", "milk", "Milk to the village dairy", 1510000, 2, "cow"},
		{"income", "eggs", "Eggs, weekly market", 380000, 28, "chicken"}, {"income", "eggs", "Eggs, weekly market", 410000, 6, "chicken"},
		{"running", "vet", "Vet visit", 85000, 18, "cow"}, {"running", "electricity", "Pump and lights", 142000, 12, ""},
		{"running", "labour", "Weeding", 240000, 9, ""}, {"setup", "housing", "Hen house roof", 2800000, 200, "chicken"},
	} {
		in := obj{"kind": e.kind, "category": e.cat, "description": e.what, "amount_minor": e.amount, "date": m.ago(e.days)}
		if e.species != "" {
			in["link_type"], in["link_id"] = "species", e.species
		}
		m.send("POST", b+"/money", in, nil)
	}
	for _, p := range []struct {
		item  string
		price int
	}{{"eggs:chicken", 900}, {"milk:cow", 6000}, {"crop:tomato", 3500}} {
		m.send("POST", b+"/market/prices", obj{"item": p.item, "price_minor": p.price, "market": "Village shop"}, nil)
	}
	for _, n := range []struct {
		title, kind, id string
		in              int
	}{{"Spread compost on the tomatoes", "plot", well, 0}, {"Clean the hen house", "farm", "", 1}, {"Check the hive for queen cells", "hive", hive, 4}} {
		m.send("POST", b+"/notes", obj{"subject_type": n.kind, "subject_id": n.id, "title": n.title, "note": "", "due_on": m.ago(-n.in), "due_time": "09:00", "repeats": "none"}, nil)
	}
	m.send("POST", b+"/written-notes", obj{"subject_type": "animal", "subject_id": lakshmi, "text": "Calm at milking. Likes to be milked first."}, nil)
	worker := m.add(b+"/workers", obj{"name": "Selvi", "phone": "", "pay": "day", "rate_minor": 60000, "started_on": m.ago(90)})
	m.send("POST", b+"/work-days", obj{"days": []obj{{"worker_id": worker, "date": m.ago(3), "part": 1}, {"worker_id": worker, "date": m.ago(2), "part": 0.5}, {"worker_id": worker, "date": m.ago(1), "part": 1}}}, nil)

	return farmID, goat, m.shop(b+"/shop", bolt, guppy)
}

// shop opens the farm's website shop with something in most of its departments.
func (m *maker) shop(at, puppy, guppies string) map[string]string {
	var now struct {
		Settings obj `json:"settings"`
	}
	m.send("GET", at, nil, &now)
	if m.err != nil {
		return nil
	}
	about := obj{"tagline": "Fresh from Green Hollow, straight to you", "about": "We are a small family farm. Everything here comes from our own animals, plots and ponds.",
		"phone": "90000 00001", "email": "shop@example.com", "address": "1 Sample Road\nExampleville 600001", "dog_breeder_reg": "SAMPLE-123"}
	for k, v := range about {
		now.Settings[k] = v
	}
	m.send("PUT", at+"/settings", obj{"name": "Green Hollow Farm", "open": true, "settings": now.Settings}, nil)
	slots := []obj{}
	for _, mode := range []string{"delivery", "pickup"} {
		for _, day := range []int{1, 3, 6} {
			slots = append(slots, obj{"mode": mode, "weekday": day, "from": "07:00", "to": "09:00", "capacity": 20})
		}
	}
	m.send("PUT", at+"/delivery", obj{"zones": []obj{{"category": "", "prefixes": "600, 601", "fee_minor": 4000, "free_minor": 50000}}, "slots": slots}, nil)

	var can []struct {
		Title, Category string
		UnitLabel       string `json:"unit_label"`
		SubjectType     string `json:"subject_type"`
		SubjectID       string `json:"subject_id"`
		PreorderOn      string `json:"preorder_on"`
		Source          obj    `json:"source"`
	}
	m.send("GET", at+"/candidates", nil, &can)
	ids := map[string]string{}
	put := func(name string, listing, source obj, stock int) {
		listing["status"] = "live"
		if listing["max_per_cart"] == nil {
			listing["max_per_cart"] = 20
		}
		var out obj
		m.send("POST", at+"/listings", obj{"listing": listing, "from": []obj{source}, "stock": stock}, &out)
		ids[name], _ = out["id"].(string)
	}
	from := func(name, category, subject string, price int, more obj) {
		if m.err != nil {
			return
		}
		for _, c := range can {
			if c.Category != category || c.PreorderOn != "" || subject != "" && c.SubjectID != subject {
				continue
			}
			l := obj{"title": c.Title, "category": c.Category, "unit_label": c.UnitLabel, "price_minor": price, "subject_type": c.SubjectType, "subject_id": c.SubjectID}
			for k, v := range more {
				l[k] = v
			}
			put(name, l, c.Source, 0)
			return
		}
		m.err = fmt.Errorf("the demo shop has no %s to sell", category)
	}
	from("eggs", "eggs", "", 5400, obj{"description": "Eggs from hens that walk outside all day."})
	from("milk", "dairy", "", 6500, obj{"description": "Whole cow milk, chilled within the hour."})
	from("tomato", "produce", "", 4000, obj{"description": "Ripe tomatoes, picked from the plot by the well."})
	from("guppy", "ornamental", guppies, 6000, obj{"description": "Bright red tails, home bred.", "care": "Float the bag for 15 minutes, then add tank water little by little."})
	from("puppy", "puppies", puppy, 1500000, obj{"deposit_minor": 300000, "max_per_cart": 1, "description": "A calm, friendly boy."})
	made := func(name, title, category, unit, text string, price, stock int) {
		put(name, obj{"title": title, "category": category, "unit_label": unit, "price_minor": price, "description": text}, obj{"kind": "manual", "unit": "piece", "qty": 1}, stock)
	}
	made("ghee", "Cow ghee", "dairy", "500 ml jar", "Slow cooked in small batches.", 60000, 1)
	made("honey", "Wild flower honey", "honey", "500 g jar", "From the hive under the mango tree.", 35000, 12)
	made("curry", "Curry leaf plant", "plants", "each", "A young, well rooted plant.", 8000, 6)
	made("compost", "Vermicompost", "compost", "5 kg bag", "Dark, crumbly and ready to use.", 15000, 20)
	return ids
}

// shopOrders buys two things, so that the farm has orders to look after.
func (m *maker) shopOrders(site http.Handler, listed map[string]string) {
	for i, who := range []struct{ name, email, item, mode string }{{"Meena", "meena@example.com", "honey", "pickup"}, {"Ravi", "ravi@example.com", "compost", "delivery"}} {
		c := &maker{ctx: m.ctx, host: site, header: "farm-shop", cookies: map[string]string{}, today: m.today, err: m.err}
		c.send("POST", "/shop/api/register", obj{"email": who.email, "name": who.name, "password": newToken()}, nil)
		c.send("POST", "/shop/api/cart", obj{"listing_id": listed[who.item], "qty": i + 1}, nil)
		var slots struct {
			Slots []struct {
				ID, Mode string
				Dates    []string
			} `json:"slots"`
		}
		c.send("GET", "/shop/api/delivery", nil, &slots)
		in := obj{"name": who.name, "email": who.email, "phone": "90000 0000" + fmt.Sprint(i+2), "mode": who.mode,
			"address": obj{"line1": "12 Sample Street", "city": "Exampleville", "region": "Tamil Nadu", "postcode": "600042"}}
		for _, s := range slots.Slots {
			if s.Mode == who.mode && len(s.Dates) > 0 {
				in["slot_id"], in["slot_on"] = s.ID, s.Dates[0]
				break
			}
		}
		if who.mode == "delivery" { // billed somewhere else, to show both addresses
			in["billing"] = obj{"name": "Ravi Traders", "line1": "9 Office Road", "city": "Exampleville", "region": "Tamil Nadu", "postcode": "600042"}
		}
		var out struct {
			Order struct{ ID string }
		}
		c.send("POST", "/shop/api/checkout", in, &out)
		c.send("POST", "/shop/api/orders/"+out.Order.ID+"/pay", obj{"result": "paid"}, nil)
		if m.err = c.err; m.err != nil {
			return
		}
	}
}
