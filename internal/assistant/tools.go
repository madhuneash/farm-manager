package assistant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/geo"
	"github.com/madhuneash/farm-manager/internal/shop"
)

// arg describes one allowed argument.
type arg struct {
	kind string // string | int | date | month
	max  int    // longest string, or largest int
	min  int    // smallest int
	desc string
	enum []string
}

type tool struct {
	desc string
	args map[string]arg
	req  []string
	adds bool // it adds a reminder
	// writes: it prepares or saves an entry or a correction, for the owner's own assistant only; nothing can be deleted
	writes bool
	shop   bool // it needs the website shop, so it isn't there on a phone
	prints bool // it sends pages to the printer
}

// time is how long a call may take; drawing and printing labels is slower than reading records.
func (t tool) time() time.Duration {
	if t.prints {
		return 100 * time.Second
	}
	return 20 * time.Second
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

const farmDesc = "Farm name or id. Leave out when the owner has only one farm."

func farmArg() arg { return arg{kind: "string", max: 80, desc: farmDesc} }

var tools = map[string]tool{
	"orders_to_send": {
		shop: true,
		desc: "Paid website orders for delivery that haven't left the farm yet, most pressing first, each with the day it must leave by, the days left (below 0 is late) and its priority: high once two days have gone by. Without customers' names or addresses.",
		args: map[string]arg{"farm": farmArg()},
	},
	"print_labels": {
		shop: true, prints: true,
		desc: "Send address labels to the printer connected to the owner's laptop. Only when the owner asks for it in their latest message. Without a printer it answers that no printer is connected; pass that on. " +
			"It never shows the address to you.",
		args: map[string]arg{"order": {kind: "string", max: 40, desc: "The order's number, such as W1001, or the word all for every order that still has to be sent."}, "farm": farmArg()},
		req:  []string{"order"},
	},
	"farm_overview": {
		desc: "Start here. The farms the owner can see and, for each, head counts per species (animals, flocks and fish), today's tasks, " +
			"pregnancies, crop plots, house plants and, for owners and managers, money over the last 12 months.",
		args: map[string]arg{"farm": farmArg()},
	},
	"find": {
		desc: "Find an animal, flock or fish batch, shed or pond, crop plot, house plant, propagation batch or beehive by its ID tag (e.g. COW-26-0001), " +
			"own ear tag, nickname or name. When one animal or batch matches, its full record comes back: age, parents, status, " +
			"breeding history, health treatments, withdrawal periods still running, offspring and what it has cost and earned.",
		args: map[string]arg{"query": {kind: "string", max: 60, desc: "Tag, nickname or name, or part of one."}, "farm": farmArg()},
		req:  []string{"query"},
	},
	"list_animals": {
		desc: "Individually tracked animals (cows, buffalo, goats, sheep, pigs, horses, dogs, breeding rabbits), filtered by species, status or sex, " +
			"plus flocks and fish batches for that species.",
		args: map[string]arg{
			"species": {kind: "string", max: 30, desc: "Species id, e.g. cow, buffalo, goat, sheep, pig, horse, dog, rabbit, chicken, duck, quail, or a fish id such as tilapia."},
			"status":  {kind: "string", max: 20, desc: "on_farm (default), past (sold, died, given away or removed: history kept), all, or one status such as pregnant, lactating, sick, sold, died, removed."},
			"sex":     {kind: "string", max: 6, enum: []string{"female", "male"}},
			"limit":   {kind: "int", min: 1, max: 200, desc: "Most animals to return (default 50)."},
			"farm":    farmArg(),
		},
	},
	"breeding": {
		desc: "Every served or pregnant female with the service date, sire, expected due date and days left, soonest first.",
		args: map[string]arg{"farm": farmArg()},
	},
	"tasks": {
		desc: "tasks: what the farmer asked to be reminded of (due within 3 days or overdue; days_left 0 is today). care: what the farm's records say: births due, pregnancy checks, heats, hatching, vaccines, weaning, withdrawal periods ending, " +
			"low feed, pond water problems, crop watering and fertilizer doses, and house plants to water, feed or repot. " +
			"Disease news, vaccines and government help have their own tools. To add a task, use add_reminder.",
		args: map[string]arg{"farm": farmArg()},
	},
	"reminders": {
		desc: "Reminders the farmer or the team wrote themselves (such as \"replace the queen\" on a hive, \"deworm\" on a goat, \"spray\" on a plot), " +
			"with what each is on, the day and time it is due, days left (below 0 when overdue), how it repeats and who it is for. " +
			"Open ones soonest first; status done lists the finished and cancelled ones, latest first.",
		args: map[string]arg{
			"about":  {kind: "string", max: 80, desc: "Only reminders on things whose tag, code or name contains this, e.g. HIV-01, Lakshmi, tomato, or farm."},
			"days":   {kind: "int", min: 1, max: 366, desc: "Only open reminders due within this many days (overdue ones included). Default: all."},
			"status": {kind: "string", max: 6, enum: []string{"open", "done"}, desc: "open (default) or done."},
			"farm":   farmArg(),
		},
	},
	"notes": {
		desc: "What the farmer and the team wrote down about one animal, flock, hive, plot, house plant, compost bed, fodder store or feed item: habits, " +
			"where something is kept, what the vet said, who it was bought from and so on. Newest first, each with what it is on, the day and who wrote it. " +
			"Use it whenever the owner asks what was noted or written, or for a detail the records don't have. Reminders and history entries have their own tools.",
		args: map[string]arg{
			"about":  {kind: "string", max: 80, desc: "Only notes on things whose tag, code, name or crop contains this, e.g. COW-26-0001, Lakshmi, HIV-01, tomato."},
			"search": {kind: "string", max: 80, desc: "Only notes with all of these words. Use one or two plain words, or leave it out and read them all."},
			"limit":  {kind: "int", min: 1, max: 200, desc: "Default 50."},
			"farm":   farmArg(),
		},
	},
	"add_reminder": {
		desc: "Add a task or reminder to the farm, when the owner asks for one, such as \"remind me to add fertilizer to the tomato plot tomorrow\". " +
			"It shows under Today's tasks on the day it is due, and the phone reminds them. Only use it when the owner asked for a reminder or task. " +
			"Afterwards tell them what was added, on what and for which day, from the answer.",
		args: map[string]arg{
			"title": {kind: "string", max: 120, desc: "What to do, short, in the owner's words and language, e.g. Add fertilizer. Leave out the day and the place."},
			"day":   {kind: "string", max: 10, desc: "today, tomorrow, or a date as YYYY-MM-DD."},
			"time":  {kind: "string", max: 5, desc: "Time of day as HH:MM (24 hours), only if the owner gave one."},
			"about": {kind: "string", max: 80, desc: "The one thing it is about, if any: tag, code or name of an animal, flock, plot or its crop, hive, house plant or store, " +
				"e.g. tomato, PLT-02, Lakshmi. Leave out for the whole farm."},
			"note":    {kind: "string", max: 1000, desc: "More detail, only if the owner gave some."},
			"repeats": {kind: "string", max: 7, enum: []string{"none", "daily", "weekly", "monthly", "yearly"}, desc: "Default none."},
			"farm":    farmArg(),
		},
		req:  []string{"title", "day"},
		adds: true,
	},
	"sheds": {
		desc: "The farm's sheds, pens, cages, ponds and tanks: size, what each is for, who lives there now, how many full-grown animals fit, " +
			"whether it is crowded and, for owners and managers, how much money was invested in it.",
		args: map[string]arg{"farm": farmArg()},
	},
	"plan_farm": {
		desc: "Work out a new farm or new animal housing from the land available: how many animals fit, the sheds with their size, direction and place, " +
			"feed, fodder, water, workers and building cost. First ask the owner for the shape and sides of the land for the animals (or just its area) and which kinds they want, with numbers if they have them. " +
			"Give the numbers exactly as this tool returns them; when not everything fits, say which kind was cut, to how many, and how much land all of it would need. " +
			"Nothing is saved; for the drawn blueprint, tell them to open Plan a farm in the app.",
		args: map[string]arg{
			"land": {kind: "string", max: 400, desc: "The land's sides, pieces separated by semicolons; better than the area. East-west comes first. " +
				"\"rect 120x80\"; \"L 100x80 cut 40x30 ne\" (the corner that is missing: ne, nw, se or sw); \"triangle 60,70,80\" (south, east, west side); \"sides 100,80,110,75 diagonal 130\" (north, east, south, west, then north-west to south-east corner)."},
			"land_unit":  {kind: "string", max: 2, enum: []string{"ft", "m"}, desc: "Unit of the sides in land. Default ft."},
			"area":       {kind: "int", min: 1, max: 10000000, desc: "Only when the sides aren't known: the area, as a whole number of units."},
			"unit":       {kind: "string", max: 8, enum: []string{"cent", "acre", "guntha", "hectare", "m2", "sqft"}},
			"animals":    {kind: "string", max: 300, desc: "Kinds and numbers separated by commas, e.g. \"cow 5, goat 20, chicken broiler 500, quail\". Leave a number out for as many as fit. Kinds are species ids; for poultry add the purpose: layer, broiler, dual (country chicken, let loose by day), meat. Rabbits are planned in cages two high. When it doesn't all fit, instead tells another way of keeping them that does."},
			"road":       {kind: "string", max: 5, enum: []string{"north", "south", "east", "west"}, desc: "Side the road is on. Default south."},
			"near_sea":   {kind: "string", max: 3, enum: []string{"yes", "no"}},
			"rate_sq_ft": {kind: "int", min: 0, max: 100000, desc: "Local building price for a square foot of shed, in the farm's currency, if the owner knows it."},
			"farm":       farmArg(),
		},
		req: []string{"animals"},
	},
	"plan_breeding": {
		desc: "Work out how to breed animals so that a fixed number can be sold every month, quarter, half-year or year, for any animal, fish or bee colonies: parents needed (sets of one male and his females), eggs to set in the incubator or matings, " +
			"brooder size, room, feed for each stage of life and month by month until the first sale, vaccines and other needs. Ask which animal, how many to sell and in what period. " +
			"Give the numbers exactly as this tool returns them and say they are planning figures the owner should replace with their own results. Nothing is saved; the chart is in the app under Plan breeding.",
		args: map[string]arg{
			"animal":           {kind: "string", max: 20, enum: breedingAnimals(), desc: "chicken is country chicken; clarias is magur; bees means colonies."},
			"sell":             {kind: "int", min: 1, max: 1000000, desc: "How many to sell in each period."},
			"per":              {kind: "string", max: 10, enum: []string{"month", "quarter", "half", "year"}, desc: "The period; half is half a year. Leave out for a month."},
			"females_per_male": {kind: "int", min: 1, max: 30, desc: "Leave out for the usual number, such as 5 hens to a cock."},
			"sale_weeks":       {kind: "int", min: 1, max: 160, desc: "Age in weeks when they are sold. Leave out for the usual age."},
			"eggs_a_year":      {kind: "int", min: 5, max: 365, desc: "Eggs one female lays a year, if the owner knows it."},
			"hatch_percent":    {kind: "int", min: 5, max: 100, desc: "Chicks from 100 eggs set, if the owner knows it."},
			"loss_percent":     {kind: "int", min: 1, max: 80, desc: "Young that die before they are sold, of 100, if the owner knows it."},
			"farm":             farmArg(),
		},
		req: []string{"animal", "sell"},
	},
	"farm_insights": {
		desc: "What the farm's own records say about doing better, by topic. warnings: eggs, milk or feed that dropped below usual, with what to check. weekly: the week's report. deaths: patterns by age, place, season and cause. " +
			"weather: heat, rain, cold and wind ahead for the animals. next_crop: what to plant next on each plot and what to avoid. earners: which animals to keep, breed from or sell. sell_time: the best time to sell. " +
			"prices: what the owner gets and prices found near the farm, each with its market, date and page. orders: customer orders and who owes money. workers: days worked, wages and what is owed. " +
			"The last five are for owners and managers only. Amounts are in the farm's currency.",
		args: map[string]arg{
			"topic": {kind: "string", max: 20, enum: []string{"warnings", "weekly", "deaths", "weather", "next_crop", "earners", "sell_time", "prices", "orders", "workers"}, desc: "What to look at."},
			"days":  {kind: "int", min: 7, max: 730, desc: "How far back, for deaths and earners. Default 90."},
			"date":  {kind: "date", desc: "A day in the week (weekly) or month (workers) to look at. Default: today."},
			"farm":  farmArg(),
		},
		req: []string{"topic"},
	},
	"money": {
		desc: "Profit report for a period: income, running costs, setup costs with depreciation, and profit for each species, crop and " +
			"house plants, cost per litre, egg or kg, monthly totals, money still to recover from setup, and payback time. " +
			"Owners and managers only.",
		args: map[string]arg{
			"from": {kind: "date", desc: "First day, YYYY-MM-DD. Default: 12 months ago."},
			"to":   {kind: "date", desc: "Last day, YYYY-MM-DD. Default: today."},
			"farm": farmArg(),
		},
	},
	"money_entries": {
		desc: "Individual money entries (setup, running costs, income) with category, date, description and what they are for. Owners and managers only.",
		args: map[string]arg{
			"kind":     {kind: "string", max: 10, enum: []string{"setup", "running", "income"}},
			"category": {kind: "string", max: 30, desc: "e.g. feed, medicine, vet, labour, housing, fertilizer, milk, eggs, animal_sale, crop_sale."},
			"from":     {kind: "date"},
			"to":       {kind: "date"},
			"limit":    {kind: "int", min: 1, max: 200, desc: "Default 50."},
			"farm":     farmArg(),
		},
	},
	"events": {
		desc: "Recorded events, newest first: births, matings, pregnancy checks, treatments, vaccinations, deaths, sales, weights, milk, eggs, " +
			"fish harvests and more. Filter by type and dates.",
		args: map[string]arg{
			"type":  {kind: "string", max: 30, desc: "One event type, e.g. birth, mating, treatment, vaccination, death, sale, milk, eggs, weight, harvest."},
			"from":  {kind: "date"},
			"to":    {kind: "date"},
			"limit": {kind: "int", min: 1, max: 200, desc: "Default 30."},
			"farm":  farmArg(),
		},
	},
	"feed_stock": {
		desc: "Feed, medicine and other stock: amount on hand, average daily use, days left and whether it is running low. " +
			"For feed counted in bags, left_kg and daily_use_kg give the same in kg, which is easier to talk about.",
		args: map[string]arg{"farm": farmArg()},
	},
	"crops": {
		desc: "Land and crop plots: crop, area, number of trees standing and lost, day of crop and growth stage, expected harvest, next watering and litres, and fertilizer doses " +
			"due. Name one plot to get its full watering and fertilizer plan, including fertilizer the farm can make from its own animals.",
		args: map[string]arg{"plot": {kind: "string", max: 60, desc: "Plot code or name for the full plan."}, "farm": farmArg()},
	},
	"apiary": {
		desc: "Beehives: each colony's kind of bee, box, site, colony and queen age, when the queen is due to be replaced, last inspection " +
			"(strength, queen cells), next inspection, honey taken per year, honey locked after a treatment, plus the apiary's honey per box " +
			"per year and, for owners and managers, its investment, costs, income and profit. Name a hive for its full record.",
		args: map[string]arg{"hive": {kind: "string", max: 60, desc: "Hive code (e.g. HIV-01) or name for its full record."}, "farm": farmArg()},
	},
	"compost_fodder": {
		desc: "Vermicompost beds, compost heaps and fodder stores (silage, hay, straw, cut green fodder): what is in each, when it is ready, " +
			"what is left, daily use, when to water or turn a heap, and how many days the green and dry fodder lasts for the farm's animals. " +
			"Name one (e.g. CMP-01, FOD-02) for its record.",
		args: map[string]arg{"store": {kind: "string", max: 60, desc: "Code or name of one heap or store for its record."}, "farm": farmArg()},
	},
	"house_plants": {
		desc: "House plants with when each needs watering, feeding and repotting, whether the light suits it, plus propagation batches for sale.",
		args: map[string]arg{"farm": farmArg()},
	},
	"vaccines": {
		desc: "Vaccination plan from the country's and state's official schedule: which vaccines are due or overdue for which animals and " +
			"batches (by date of birth or hatch), the disease each one prevents, and, for one animal or batch, every vaccine with the doses " +
			"already given and the next date.",
		args: map[string]arg{
			"tag":  {kind: "string", max: 60, desc: "Animal or batch tag (e.g. COW-26-0001) for its full plan. Leave out for what is due."},
			"days": {kind: "int", min: 1, max: 365, desc: "Doses due within this many days (default 30). Overdue ones are always included."},
			"farm": farmArg(),
		},
	},
	"disease_alerts": {
		desc: "Disease alerts: animal disease outbreaks reported near the farm (found in government, WOAH and news reports by the local agent, " +
			"with sources) and signs of disease spreading on the farm itself from recent deaths and treatments, with advice and which " +
			"animals are not vaccinated against each outbreak. Also when the area was last checked.",
		args: map[string]arg{"farm": farmArg()},
	},
	"farm_benefits": {
		desc: "Help on offer to the farm, found by the local agent's nightly check of public pages: free vaccination and animal health " +
			"camps in the district, and government schemes, subsidies, insurance, loans, training and free inputs that fit the farm's " +
			"animals and crops, with dates, deadlines, how to apply and sources. Also when it was last checked.",
		args: map[string]arg{"farm": farmArg()},
	},
	"feed_prices": {
		desc: "Feed suggestions from the local agent's weekly check of public pages: for each kind of animal on the farm, feed brands " +
			"that suit it, the price per pack and per kg from sellers near the farm, the seller and place, buyers' rating and what they say, " +
			"why it suits the animals, which one the agent would pick and which one the farmer chose. Also each animal's daily feed and a " +
			"monthly cost at that price, the feeds that run out within 3 days at the logged rate with what to buy and where, and when prices were last checked. Prices are what pages showed on the date given: say so.",
		args: map[string]arg{
			"species": {kind: "string", max: 30, desc: "Only this kind of animal, e.g. chicken, cow (optional)."},
			"farm":    farmArg(),
		},
	},
	"growth": {
		desc: "Where each animal, flock and fish batch is in its growth, from its birth or hatch date: age, current stage, the feed for " +
			"that stage, about how much feed one animal eats in the stage and the whole cycle, the next stage with its date and feed, and " +
			"care for the stage. Also the feeds the farm could grow itself (azolla, black soldier fly larvae, sprouted fodder ...) for its " +
			"animals. Figures are typical textbook values: say so.",
		args: map[string]arg{
			"tag":  {kind: "string", max: 40, desc: "Only this animal or batch, by its tag such as CHK-26-B001 (optional)."},
			"farm": farmArg(),
		},
	},
	"buyers": {
		desc: "People the farm sold animals, birds, fish or produce to, from the sale entries: name, phone, email, what they bought, " +
			"when, and how much they paid in total. Use it to find a buyer's contact details. Owners and managers only.",
		args: map[string]arg{
			"query": {kind: "string", max: 80, desc: "Part of the buyer's name, phone or email (optional; leave out to list all)."},
			"farm":  farmArg(),
		},
	},
	"species_info": {
		desc: "General facts the app uses for a species: gestation or incubation days, heat cycle, pregnancy check and weaning days, " +
			"and for fish the water temperature, pH and oxygen ranges. Not farm data.",
		args: map[string]arg{"species": {kind: "string", max: 30, desc: "Species id or name, e.g. goat, cow, tilapia, guppy."}},
		req:  []string{"species"},
	},
}

func (s *Server) toolList() []any {
	names := make([]string, 0, len(tools))
	for n, t := range tools {
		if t.shop && s.Shop == nil {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	out := []any{}
	for _, n := range names {
		t := tools[n]
		props := map[string]any{}
		for k, a := range t.args {
			p := map[string]any{}
			switch a.kind {
			case "int":
				p["type"], p["minimum"], p["maximum"] = "integer", a.min, a.max
			case "number":
				p["type"], p["exclusiveMinimum"], p["maximum"] = "number", 0, a.max
			case "date":
				p["type"], p["pattern"] = "string", `^\d{4}-\d{2}-\d{2}$`
			default:
				p["type"], p["maxLength"] = "string", a.max
			}
			if a.desc != "" {
				p["description"] = a.desc
			}
			if len(a.enum) > 0 {
				p["enum"] = a.enum
			}
			props[k] = p
		}
		schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(t.req) > 0 {
			schema["required"] = t.req
		}
		out = append(out, map[string]any{"name": n, "description": t.desc, "inputSchema": schema,
			"annotations": map[string]any{"readOnlyHint": !t.adds && !t.writes && !t.prints, "destructiveHint": false, "openWorldHint": false}})
	}
	return out
}

// check rejects unknown fields, wrong types, out-of-range numbers, bad dates and missing required fields.
func (t tool) check(args map[string]any) error {
	for _, r := range t.req {
		v, given := args[r]
		if text, ok := v.(string); !given || v == nil || ok && strings.TrimSpace(text) == "" {
			return fmt.Errorf("%s is required", r)
		}
	}
	for k, v := range args {
		a, ok := t.args[k]
		if !ok {
			return fmt.Errorf("unknown argument %q", safe(k))
		}
		switch a.kind {
		case "int":
			f, ok := v.(float64)
			if !ok || f != math.Trunc(f) || f < float64(a.min) || f > float64(a.max) {
				return fmt.Errorf("%s must be a whole number from %d to %d", k, a.min, a.max)
			}
		case "number":
			f, ok := v.(float64)
			if !ok || math.IsNaN(f) || f < 0 || f > float64(a.max) {
				return fmt.Errorf("%s must be a number above 0", k)
			}
		case "date":
			s, ok := v.(string)
			if !ok || !dateRe.MatchString(s) {
				return fmt.Errorf("%s must be a date like 2026-04-30", k)
			}
			if _, err := time.Parse("2006-01-02", s); err != nil {
				return fmt.Errorf("%s is not a real date", k)
			}
		default:
			s, ok := v.(string)
			if !ok || len(s) > a.max {
				return fmt.Errorf("%s must be text of at most %d characters", k, a.max)
			}
			if len(a.enum) > 0 && s != "" && !contains(a.enum, s) {
				return fmt.Errorf("%s must be one of %s", k, strings.Join(a.enum, ", "))
			}
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var unsafeRe = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// safe shortens a name taken from a request so it can be echoed back.
func safe(s string) string {
	s = unsafeRe.ReplaceAllString(s, "")
	if len(s) > 30 {
		s = s[:30]
	}
	return s
}

func str(args map[string]any, k string) string {
	s, _ := args[k].(string)
	return strings.TrimSpace(s)
}

func num(args map[string]any, k string, def int) int {
	if f, ok := args[k].(float64); ok {
		return int(f)
	}
	return def
}

// owner is the account the tools act for.
func (s *Server) owner(ctx context.Context) (account.User, error) {
	var u account.User
	q := `SELECT id, email, name FROM users`
	var args []any
	if s.User != "" {
		q += ` WHERE email = ? COLLATE NOCASE`
		args = append(args, s.User)
	}
	rows, err := s.Farms.DB.QueryContext(ctx, q+` LIMIT 2`, args...)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		if err := rows.Scan(&u.ID, &u.Email, &u.Name); err != nil {
			return u, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return u, err
	}
	switch {
	case n == 0:
		return u, refuse("no Farm Manager account is set up for the assistant (see docs/ASSISTANT.md)")
	case n > 1:
		return u, refuse("this Farm Manager has several accounts: set the assistant's account (FARM_ASSISTANT_USER, see docs/ASSISTANT.md)")
	}
	return u, nil
}

// farms returns the farms the account can see, and the one the request names (nil when it names none and there are several).
func (s *Server) pick(ctx context.Context, args map[string]any) ([]account.Farm, *account.Farm, error) {
	u, err := s.owner(ctx)
	if err != nil {
		return nil, nil, err
	}
	all, err := s.Accounts.Farms(ctx, u.ID)
	if err != nil {
		return nil, nil, err
	}
	if len(all) == 0 {
		return nil, nil, refuse("the account has no farm yet")
	}
	want := str(args, "farm")
	if want == "" {
		if len(all) == 1 {
			return all, &all[0], nil
		}
		return all, nil, nil
	}
	for i := range all {
		if all[i].ID == want || strings.EqualFold(all[i].Name, want) {
			return all, &all[i], nil
		}
	}
	for i := range all {
		if strings.Contains(strings.ToLower(all[i].Name), strings.ToLower(want)) {
			return all, &all[i], nil
		}
	}
	return all, nil, refuse("no farm called %q; the farms are: %s", safe(want), farmNames(all))
}

func farmNames(all []account.Farm) string {
	n := []string{}
	for _, f := range all {
		n = append(n, f.Name)
	}
	return strings.Join(n, ", ")
}

// one returns the named farm, or refuses when the request must name one.
func (s *Server) one(ctx context.Context, args map[string]any) (account.Farm, error) {
	all, f, err := s.pick(ctx, args)
	if err != nil {
		return account.Farm{}, err
	}
	if f == nil {
		return account.Farm{}, refuse("there are several farms; pass farm as one of: %s", farmNames(all))
	}
	return *f, nil
}

func canSeeMoney(f account.Farm) bool { return f.Role == "owner" || f.Role == "manager" }

// money turns minor units into an amount in the farm's currency.
type money struct {
	digits int
}

func moneyFor(f account.Farm) money { return money{geo.MinorDigits(f.Currency)} }

func (m money) v(minor int64) float64 {
	return float64(minor) / math.Pow10(m.digits)
}

func farmHeader(f account.Farm) map[string]any {
	return map[string]any{"name": f.Name, "id": f.ID, "country": f.Country, "region": f.Region, "currency": f.Currency, "units": f.Units, "role": f.Role}
}

func (s *Server) answer(ctx context.Context, name string, args map[string]any) (any, error) {
	if name == "species_info" {
		return speciesInfo(str(args, "species"))
	}
	if name == "save_log" { // the draft knows its farm
		out := map[string]any{}
		return out, s.saveLog(ctx, args, out)
	}
	if name == "farm_overview" {
		all, f, err := s.pick(ctx, args)
		if err != nil {
			return nil, err
		}
		list := all
		if f != nil {
			list = []account.Farm{*f}
		}
		out := []any{}
		for _, fm := range list {
			o, err := s.overview(ctx, fm)
			if err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return map[string]any{"today": s.now().Format("2006-01-02"), "farms": out}, nil
	}
	f, err := s.one(ctx, args)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"farm": farmHeader(f), "today": s.at(f.ID).Format("2006-01-02")}
	switch name {
	case "orders_to_send":
		out["send_within_days"] = 5
		out["orders"], err = s.Shop.ToSendOut(ctx, f.ID)
	case "print_labels":
		var p shop.Printed
		if p, err = s.Shop.PrintLabels(ctx, f.ID, str(args, "order")); err != nil {
			return nil, plain(err)
		}
		out["sent_to_printer"] = p
	case "find":
		err = s.find(ctx, f, str(args, "query"), out)
	case "list_animals":
		err = s.listAnimals(ctx, f, args, out)
	case "breeding":
		var p []farm.Pregnancy
		p, err = s.Farms.Pregnancies(ctx, f.ID)
		out["pregnancies"] = p
	case "tasks":
		var r []farm.Reminder
		r, err = s.Farms.Reminders(ctx, f.ID)
		out["tasks"], out["care"] = inGroup(r, farm.GroupTask), inGroup(r, farm.GroupCare)
	case "add_reminder":
		err = s.addReminder(ctx, f, args, out)
	case "add_log":
		err = s.addLog(ctx, f, args, out)
	case "edit_log":
		err = s.editLog(ctx, f, args, out)
	case "logs":
		err = s.logs(ctx, f, args, out)
	case "reminders":
		var notes []farm.Note
		status := str(args, "status")
		notes, err = s.Farms.ListNotes(ctx, f.ID, farm.NoteFilter{Status: status})
		about := strings.ToLower(str(args, "about"))
		days := num(args, "days", 0)
		kept := []farm.Note{}
		for _, n := range notes {
			if about != "" && !strings.Contains(strings.ToLower(n.SubjectLabel), about) {
				continue
			}
			if days > 0 && n.Status == "open" && n.DaysLeft > days {
				continue
			}
			kept = append(kept, n)
		}
		out["reminders"] = firstN(kept, 100)
	case "notes":
		err = s.notes(ctx, f, args, out)
	case "sheds":
		err = s.sheds(ctx, f, out)
	case "plan_farm":
		err = s.planFarm(ctx, f, args, out)
	case "plan_breeding":
		err = s.planBreeding(f, args, out)
	case "farm_insights":
		err = s.insights(ctx, f, args, out)
	case "money":
		err = s.profit(ctx, f, args, out)
	case "money_entries":
		err = s.entries(ctx, f, args, out)
	case "events":
		var ev []farm.Event
		filter := farm.EventFilter{From: str(args, "from"), To: str(args, "to"), Limit: num(args, "limit", 30)}
		if t := str(args, "type"); t != "" {
			filter.Types = []string{t}
		}
		ev, err = s.Farms.ListEvents(ctx, f.ID, filter)
		out["events"] = trimEvents(ev, canSeeMoney(f))
	case "feed_stock":
		var st []farm.StockItem
		st, err = s.Farms.ListStock(ctx, f.ID)
		out["stock"] = st
	case "crops":
		err = s.crops(ctx, f, str(args, "plot"), out)
	case "house_plants":
		err = s.housePlants(ctx, f, out)
	case "apiary":
		err = s.apiary(ctx, f, str(args, "hive"), out)
	case "compost_fodder":
		err = s.compostFodder(ctx, f, str(args, "store"), out)
	case "vaccines":
		err = s.vaccines(ctx, f, str(args, "tag"), num(args, "days", 30), out)
	case "disease_alerts":
		err = s.diseaseAlerts(ctx, f, out)
	case "farm_benefits":
		err = s.farmBenefits(ctx, f, out)
	case "buyers":
		err = s.buyers(ctx, f, str(args, "query"), out)
	case "feed_prices":
		err = s.feedPrices(ctx, f, str(args, "species"), out)
	case "growth":
		err = s.growthTool(ctx, f, str(args, "tag"), out)
	default:
		return nil, refuse("unknown tool")
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Server) overview(ctx context.Context, f account.Farm) (map[string]any, error) {
	counts, err := s.Farms.HeadCounts(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	herd := []any{}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c := counts[k]
		sp, _ := catalog.Get(k)
		herd = append(herd, map[string]any{"species": k, "name": sp.Name, "total": c.Total, "females": c.Females, "males": c.Males,
			"tracked_one_by_one": c.Individuals, "in_flocks_or_batches": c.InBatches, "flocks_or_batches": c.Batches})
	}
	rem, err := s.Farms.Reminders(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	preg, err := s.Farms.Pregnancies(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	plots, err := s.Farms.ListPlots(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	plants, err := s.Farms.ListHousePlants(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	land, err := s.Farms.GetLand(ctx, f.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, farm.ErrNotFound) {
		return nil, err
	}
	o := map[string]any{"farm": farmHeader(f), "animals": herd, "tasks": firstN(inGroup(rem, farm.GroupTask), 10), "care": firstN(inGroup(rem, farm.GroupCare), 10),
		"alerts":      map[string]int{"disease": len(inGroup(rem, farm.GroupDisease)), "vaccination": len(inGroup(rem, farm.GroupVaccination)), "schemes": len(inGroup(rem, farm.GroupScheme))},
		"pregnancies": len(preg), "crop_plots": len(plots), "house_plants": len(plants), "land": land}
	if canSeeMoney(f) {
		now := s.at(f.ID)
		rep, err := s.Farms.Profit(ctx, f.ID, f.Currency, now.AddDate(0, -11, 0).Format("2006-01")+"-01", now.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		m := moneyFor(f)
		o["money_last_12_months"] = map[string]any{"currency": f.Currency, "income": m.v(rep.Totals.Income), "running_costs": m.v(rep.Totals.Running),
			"setup_costs": m.v(rep.Totals.Setup), "profit": m.v(rep.Totals.Profit), "all_setup_ever": m.v(rep.Investment),
			"net_since_start": m.v(rep.CumulativeNet), "setup_recovered": rep.Recovered}
	}
	return o, nil
}

func firstN[T any](list []T, n int) []T {
	if len(list) > n {
		return list[:n]
	}
	return list
}

func (s *Server) find(ctx context.Context, f account.Farm, q string, out map[string]any) error {
	found, err := s.Farms.Lookup(ctx, f.ID, q)
	if err != nil {
		return err
	}
	out["matches"] = found
	if len(found) == 0 {
		out["note"] = "Nothing on this farm matches. Try part of the tag, e.g. 0001, or a nickname."
		return nil
	}
	// Exact tag wins; otherwise show the record only when there is one match.
	pick := -1
	for i, r := range found {
		if strings.EqualFold(r.Tag, q) {
			pick = i
			break
		}
	}
	if pick < 0 && len(found) == 1 {
		pick = 0
	}
	if pick < 0 {
		return nil
	}
	r := found[pick]
	switch r.Type {
	case "animal":
		rec, err := s.animal(ctx, f, r.ID)
		if err != nil {
			return err
		}
		out["record"] = rec
	case "batch":
		b, err := s.Farms.GetBatch(ctx, f.ID, r.ID)
		if err != nil {
			return err
		}
		ev, err := s.Farms.ListEvents(ctx, f.ID, farm.EventFilter{SubjectType: "batch", SubjectID: b.ID, Limit: 40})
		if err != nil {
			return err
		}
		wd, err := s.Farms.ActiveWithdrawals(ctx, f.ID, "batch", b.ID)
		if err != nil {
			return err
		}
		rec := map[string]any{"type": "batch", "batch": b, "events": trimEvents(ev, canSeeMoney(f)), "withdrawals_running": wd}
		if canSeeMoney(f) {
			sm, err := s.Farms.MoneyForSubject(ctx, f.ID, f.Currency, "batch", b.ID, b.SpeciesID, b.LiveCount)
			if err != nil {
				return err
			}
			rec["money"] = subjectMoney(f, sm)
		}
		out["record"] = rec
	case "houseplant":
		h, err := s.Farms.GetHousePlant(ctx, f.ID, r.ID)
		if err != nil {
			return err
		}
		logs, err := s.Farms.ListHousePlantLogs(ctx, f.ID, h.ID)
		if err != nil {
			return err
		}
		h.Care = nil
		out["record"] = map[string]any{"type": "houseplant", "plant": h, "history": firstN(logs, 20)}
	case "propagation":
		p, err := s.Farms.GetPropagation(ctx, f.ID, r.ID)
		if err != nil {
			return err
		}
		if !canSeeMoney(f) {
			p.IncomeMinor = 0
		}
		out["record"] = map[string]any{"type": "propagation", "batch": p, "income": moneyFor(f).v(p.IncomeMinor)}
	case "plot":
		return s.crops(ctx, f, r.Tag, out)
	case "hive":
		return s.apiary(ctx, f, r.Tag, out)
	case "store":
		return s.compostFodder(ctx, f, r.Tag, out)
	}
	return nil
}

func (s *Server) animal(ctx context.Context, f account.Farm, id string) (map[string]any, error) {
	a, err := s.Farms.GetAnimal(ctx, f.ID, id)
	if err != nil {
		return nil, err
	}
	ev, err := s.Farms.ListEvents(ctx, f.ID, farm.EventFilter{SubjectType: "animal", SubjectID: a.ID, Limit: 40})
	if err != nil {
		return nil, err
	}
	wd, err := s.Farms.ActiveWithdrawals(ctx, f.ID, "animal", a.ID)
	if err != nil {
		return nil, err
	}
	_, kids, err := s.Farms.FamilyTree(ctx, f.ID, a.ID)
	if err != nil {
		return nil, err
	}
	perf, err := s.Farms.Performance(ctx, f.ID, a.ID)
	if err != nil {
		return nil, err
	}
	offspring := []any{}
	for _, k := range kids {
		offspring = append(offspring, map[string]any{"tag": k.Tag, "nickname": k.Nickname, "sex": k.Sex, "dob": k.DOB, "status": k.Status})
	}
	rec := map[string]any{"type": "animal", "animal": a, "age": age(a.DOB, s.now()), "events": trimEvents(ev, canSeeMoney(f)),
		"withdrawals_running": wd, "offspring": offspring, "breeding_performance": perf}
	if canSeeMoney(f) {
		heads := 0
		for _, st := range farm.ActiveStatuses {
			if st == a.Status {
				heads = 1
			}
		}
		sm, err := s.Farms.MoneyForSubject(ctx, f.ID, f.Currency, "animal", a.ID, a.SpeciesID, heads)
		if err != nil {
			return nil, err
		}
		rec["money"] = subjectMoney(f, sm)
	}
	return rec, nil
}

func subjectMoney(f account.Farm, sm farm.SubjectMoney) map[string]any {
	m := moneyFor(f)
	return map[string]any{"currency": f.Currency, "spent_directly": m.v(sm.DirectCost), "earned_directly": m.v(sm.DirectIncome),
		"share_of_shared_costs": m.v(sm.SharedCost), "net": m.v(sm.Net)}
}

// age says how old an animal is, from its date of birth.
func age(dob *string, now time.Time) string {
	if dob == nil || *dob == "" {
		return "unknown"
	}
	d, err := time.Parse("2006-01-02", *dob)
	if err != nil {
		return "unknown"
	}
	days := int(now.Sub(d).Hours() / 24)
	switch {
	case days < 0:
		return "unknown"
	case days < 60:
		return fmt.Sprintf("%d days", days)
	case days < 730:
		return fmt.Sprintf("%d months", days/30)
	}
	y, mo := days/365, (days%365)/30
	if mo == 0 {
		return fmt.Sprintf("%d years", y)
	}
	return fmt.Sprintf("%d years %d months", y, mo)
}

// trimEvents leaves out who typed each entry and money amounts for workers.
func trimEvents(ev []farm.Event, money bool) []any {
	out := []any{}
	for _, e := range ev {
		data := map[string]any{}
		for k, v := range e.Data {
			if k == "undo" || k == "created" {
				continue
			}
			if !money && (strings.Contains(k, "price") || strings.Contains(k, "cost") || strings.HasSuffix(k, "_minor")) {
				continue
			}
			data[k] = v
		}
		out = append(out, map[string]any{"type": e.Type, "date": e.Date, "subject": e.SubjectTag, "details": data})
	}
	return out
}

func (s *Server) listAnimals(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	status := str(args, "status")
	if status == "on_farm" {
		status = ""
	}
	sp := str(args, "species")
	if sp != "" {
		if c, ok := lookupSpecies(sp); ok {
			sp = c.ID
		}
	}
	list, err := s.Farms.ListAnimals(ctx, f.ID, farm.AnimalFilter{SpeciesID: sp, Status: status, Sex: str(args, "sex")})
	if err != nil {
		return err
	}
	limit := num(args, "limit", 50)
	rows := []any{}
	for _, a := range firstN(list, limit) {
		rows = append(rows, map[string]any{"tag": a.Tag, "own_tag": a.OwnTag, "nickname": a.Nickname, "species": a.SpeciesID, "breed": a.Breed,
			"sex": a.Sex, "age": age(a.DOB, s.now()), "status": a.Status, "shed": a.LocationCode, "mother": a.DamTag, "father": a.SireTag})
	}
	out["animals"], out["total_matching"] = rows, len(list)
	if len(list) > limit {
		out["note"] = fmt.Sprintf("Showing %d of %d; raise limit for more.", limit, len(list))
	}
	if status == "" || status == "all" {
		bs, err := s.Farms.ListBatches(ctx, f.ID, sp, "", "")
		if err != nil {
			return err
		}
		batches := []any{}
		for _, b := range bs {
			batches = append(batches, map[string]any{"tag": b.Tag, "name": b.Name, "species": b.SpeciesID, "purpose": b.Purpose, "stage": b.Stage,
				"live_count": b.LiveCount, "started": b.StartDate, "status": b.Status, "location": b.LocationCode})
		}
		out["flocks_and_batches"] = batches
	}
	return nil
}

func (s *Server) profit(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	if !canSeeMoney(f) {
		return refuse("money is only for the farm's owner and managers")
	}
	now := s.at(f.ID)
	from, to := str(args, "from"), str(args, "to")
	if from == "" {
		from = now.AddDate(0, -11, 0).Format("2006-01") + "-01"
	}
	if to == "" {
		to = now.Format("2006-01-02")
	}
	if from > to {
		return refuse("from must be on or before to")
	}
	rep, err := s.Farms.Profit(ctx, f.ID, f.Currency, from, to)
	if err != nil {
		return err
	}
	m := moneyFor(f)
	parts := []any{}
	for _, sp := range rep.Species {
		cpu := map[string]float64{}
		for k, v := range sp.CostPerUnit {
			cpu[k] = m.v(v)
		}
		parts = append(parts, map[string]any{"what": label(sp.SpeciesID), "income": m.v(sp.Income), "running_costs": m.v(sp.Running),
			"setup_costs": m.v(sp.Setup), "depreciation": m.v(sp.Depreciation), "profit": m.v(sp.Profit),
			"production": sp.Production, "running_cost_per_unit": cpu})
	}
	cats := map[string]map[string]float64{}
	for kind, byCat := range rep.ByCategory {
		cats[kind] = map[string]float64{}
		for c, v := range byCat {
			cats[kind][c] = m.v(v)
		}
	}
	months := []any{}
	for _, mo := range rep.Monthly {
		months = append(months, map[string]any{"month": mo.Month, "income": m.v(mo.Income), "running": m.v(mo.Running), "setup": m.v(mo.Setup)})
	}
	t := rep.Totals
	out["money"] = map[string]any{"currency": f.Currency, "from": from, "to": to,
		"totals": map[string]any{"income": m.v(t.Income), "running_costs": m.v(t.Running), "setup_costs": m.v(t.Setup),
			"depreciation": m.v(t.Depreciation), "profit": m.v(t.Profit)},
		"by_species_or_crop": parts, "by_category": cats, "monthly": months,
		"all_setup_ever": m.v(rep.Investment), "net_since_start": m.v(rep.CumulativeNet),
		"average_monthly_net_last_6_months": m.v(rep.AvgMonthlyNet), "payback_months_left": rep.PaybackMonths, "setup_recovered": rep.Recovered,
		"how": "profit = income - running costs - depreciation of setup costs; shared costs are split by head count"}
	return nil
}

// label names a profit row: a species, a crop ("crop:<id>") or the house plants.
func label(key string) string {
	if key == farm.PlantsKey {
		return "house plants and nursery"
	}
	if key == farm.ApiaryKey {
		return "apiary (beehives)"
	}
	if strings.HasPrefix(key, "crop:") {
		if c, ok := catalog.GetCrop(strings.TrimPrefix(key, "crop:")); ok {
			return "crop: " + c.Name
		}
		return key
	}
	if sp, ok := catalog.Get(key); ok {
		return sp.Name
	}
	return key
}

func (s *Server) entries(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	if !canSeeMoney(f) {
		return refuse("money is only for the farm's owner and managers")
	}
	list, err := s.Farms.ListMoney(ctx, f.ID, farm.MoneyFilter{Kind: str(args, "kind"), From: str(args, "from"), To: str(args, "to")})
	if err != nil {
		return err
	}
	cat := str(args, "category")
	m := moneyFor(f)
	rows := []any{}
	var total int64
	for _, e := range list {
		if cat != "" && e.Category != cat {
			continue
		}
		total += e.AmountMinor
		rows = append(rows, map[string]any{"date": e.Date, "kind": e.Kind, "category": e.Category, "amount": m.v(e.AmountMinor),
			"description": e.Description, "for": e.LinkLabel})
	}
	limit := num(args, "limit", 50)
	out["currency"], out["count"], out["total_of_all_matching"] = f.Currency, len(rows), m.v(total)
	out["entries"] = firstN(rows, limit)
	return nil
}

func (s *Server) crops(ctx context.Context, f account.Farm, want string, out map[string]any) error {
	land, err := s.Farms.GetLand(ctx, f.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, farm.ErrNotFound) {
		return err
	}
	out["land"] = land
	plots, err := s.Farms.ListPlots(ctx, f.ID)
	if err != nil {
		return err
	}
	rows := []any{}
	for _, p := range plots {
		if want != "" && !strings.EqualFold(p.Code, want) && !strings.EqualFold(p.Name, want) {
			continue
		}
		plan, err := s.Farms.PlotPlan(ctx, f.ID, p.ID, "", false)
		if err != nil {
			return err
		}
		row := map[string]any{"code": p.Code, "name": p.Name, "crop": plan.CropName, "variety": p.Variety, "area_m2": p.AreaM2, "status": p.Status,
			"planted_on": p.PlantedOn, "method": p.Method, "irrigation": p.Irrigation, "day_of_crop": plan.DayOfCrop, "stage": plan.Stage.Name,
			"harvest": plan.Harvest}
		if p.Trees != nil {
			row["trees"], row["trees_lost"], row["trees_replaced"] = *p.Trees, p.TreesLost, p.TreesReplaced
		}
		if p.TreeCrop && p.Stage != "" {
			row["tree_age_group"] = p.TreeAge.Stage
		}
		more := []any{}
		for _, c := range p.Crops {
			if c.Status == "harvested" {
				continue
			}
			x := map[string]any{"crop": c.CropName, "variety": c.Variety, "status": c.Status, "planted_on": c.PlantedOn}
			if c.Trees != nil {
				x["trees"], x["trees_lost"], x["trees_replaced"] = *c.Trees, c.TreesLost, c.TreesReplaced
			}
			if c.TreeCrop && c.Stage != "" {
				x["tree_age_group"] = c.Stage
			}
			more = append(more, x)
		}
		if len(more) > 0 {
			row["other_crops_in_the_plot"] = more
		}
		if plan.Planted && !plan.Water.Rainfed {
			row["next_watering"], row["litres_per_watering"], row["water_every_days"] = plan.Water.NextDate, plan.Water.PerWateringL, plan.Water.IntervalDays
		}
		if plan.Planted {
			schedule := []any{}
			for _, e := range plan.Water.Schedule {
				schedule = append(schedule, map[string]any{"date": e.Date, "time": e.Window, "litres": e.Litres, "how": e.How})
			}
			row["watering_today"], row["watering_schedule"], row["watering_postponed_by_rain"] = plan.Water.Headline, schedule, plan.Water.Postponed
		}
		due := []any{}
		for _, d := range plan.Fertilizer.Doses {
			if d.Status == "due" || d.Status == "upcoming" || (want != "" && d.Status != "done") {
				due = append(due, d)
			}
		}
		row["fertilizer_doses"] = due
		if want != "" {
			water := plan.Water
			water.Balance = nil // the day-by-day soil figures are for the chart, not for answers
			row["water"], row["fertilizer_need_kg_npk"], row["fertilizer_notes"] = water, plan.Fertilizer.NeedKg, plan.Fertilizer.Notes
			row["farm_made_fertilizer"], row["care"], row["figures_verified"] = plan.FarmMade, plan.Care, plan.Verified
		}
		rows = append(rows, row)
	}
	if want != "" && len(rows) == 0 {
		return refuse("no plot called %q", safe(want))
	}
	out["plots"] = rows
	return nil
}

func (s *Server) housePlants(ctx context.Context, f account.Farm, out map[string]any) error {
	plants, err := s.Farms.ListHousePlants(ctx, f.ID)
	if err != nil {
		return err
	}
	rows := []any{}
	for _, h := range plants {
		row := map[string]any{"code": h.Code, "name": h.Name, "nickname": h.Nickname, "room": h.Room, "light": h.Light, "pot_cm": h.PotCm, "potting_mix": h.Soil, "cold_draught": h.Draughty,
			"purpose": h.Purpose, "status": h.Status}
		if sc := h.Schedule; sc != nil {
			row["season"], row["water_every_days"], row["next_water"], row["water_status"] = sc.Season, sc.WaterEvery, sc.NextWater, sc.WaterStatus
			row["next_feed"], row["feed_status"], row["feed"], row["repot_due"], row["light_match"] = sc.NextFeed, sc.FeedStatus, sc.Feed, sc.RepotDue, sc.LightMatch
		}
		rows = append(rows, row)
	}
	props, err := s.Farms.ListPropagations(ctx, f.ID)
	if err != nil {
		return err
	}
	m := moneyFor(f)
	pr := []any{}
	for _, p := range props {
		row := map[string]any{"code": p.Code, "plant": p.Name, "method": p.Method, "started_on": p.StartedOn, "started": p.Started, "rooted": p.Rooted,
			"sold": p.Sold, "lost": p.Lost, "kept": p.Kept, "ready_to_sell": p.Sellable, "stage": p.Stage, "ready_around": p.ReadyAround}
		if canSeeMoney(f) {
			row["income"] = m.v(p.IncomeMinor)
		}
		pr = append(pr, row)
	}
	out["house_plants"], out["propagation_batches"] = rows, pr
	return nil
}

func lookupSpecies(q string) (catalog.Species, bool) {
	if sp, ok := catalog.Get(strings.ToLower(q)); ok {
		return sp, true
	}
	for _, sp := range catalog.All() {
		if strings.EqualFold(sp.Name, q) || strings.EqualFold(sp.ScientificName, q) || strings.EqualFold(sp.Code, q) {
			return sp, true
		}
	}
	return catalog.Species{}, false
}

func speciesInfo(q string) (any, error) {
	sp, ok := lookupSpecies(q)
	if !ok {
		ids := []string{}
		for _, s := range catalog.All() {
			ids = append(ids, s.ID)
		}
		return nil, refuse("unknown species; known ids: %s", strings.Join(ids, ", "))
	}
	return map[string]any{"species": sp, "note": "Typical values from the app's catalog; a farm may override them."}, nil
}

// vaccines answers what is due, or one animal's or batch's full plan.
func (s *Server) vaccines(ctx context.Context, f account.Farm, tag string, days int, out map[string]any) error {
	plan, err := s.Farms.VaccinePlan(ctx, f.ID)
	if err != nil {
		return err
	}
	sched := plan.Schedule
	out["schedule"] = map[string]any{"country": sched.Name, "state": sched.State, "state_note": sched.StateNote, "authority": sched.Authority,
		"built_in": sched.Builtin, "note": "Ages and intervals differ between vaccine brands: the vet and the label decide."}
	if tag = strings.TrimSpace(tag); tag != "" {
		for _, sv := range plan.Subjects {
			if strings.EqualFold(sv.Tag, tag) || (sv.Name != "" && strings.EqualFold(sv.Name, tag)) {
				out["subject"] = sv
				return nil
			}
		}
		animals, err := s.Farms.ListAnimals(ctx, f.ID, farm.AnimalFilter{Query: tag})
		if err != nil {
			return err
		}
		for _, a := range animals {
			if a.DOB == nil && (strings.EqualFold(a.Tag, tag) || strings.EqualFold(a.Nickname, tag) || strings.EqualFold(a.OwnTag, tag)) {
				out["subject"] = map[string]string{"tag": a.Tag, "name": a.Nickname, "problem": "no date of birth recorded, so its vaccines can't be planned"}
				return nil
			}
		}
		return refuse("no animal or batch with vaccines matches %s", tag)
	}
	due := plan.DueVaccines(days)
	if due == nil {
		due = []farm.VaccineGroup{}
	}
	out["due"] = due
	out["no_birth_date"] = plan.NoBirthDate
	return nil
}

// diseaseAlerts lists current alerts and the last check of official sources.
func (s *Server) farmBenefits(ctx context.Context, f account.Farm, out map[string]any) error {
	items, err := s.Farms.Benefits(ctx, f.ID, false)
	if err != nil {
		return err
	}
	out["benefits"] = items
	last, err := s.Farms.LastWatch(ctx, f.ID)
	if err != nil {
		return err
	}
	if last != nil {
		out["last_check"] = map[string]any{"status": last.Status, "started_at": last.StartedAt, "summary": last.BenefitsSummary, "error": last.BenefitsError}
	} else {
		out["last_check"] = "never: the nightly check needs the local agent"
	}
	return nil
}

func (s *Server) feedPrices(ctx context.Context, f account.Farm, species string, out map[string]any) error {
	offers, err := s.Farms.FeedOffers(ctx, f.ID, false)
	if err != nil {
		return err
	}
	needs, err := s.Farms.FeedNeeds(ctx, f.ID)
	if err != nil {
		return err
	}
	want := ""
	if species != "" {
		sp, ok := lookupSpecies(species)
		if !ok {
			return refuse("unknown kind of animal: use an id such as chicken, cow or goat")
		}
		want = sp.ID
	}
	m := moneyFor(f)
	daily := map[string]float64{}
	list := []any{}
	for _, n := range needs {
		if want == "" || n.SpeciesID == want {
			daily[n.SpeciesID] = n.KgPerDay
			list = append(list, map[string]any{"species": n.SpeciesID, "head": n.Head, "groups": n.Groups, "kg_per_day": n.KgPerDay,
				"from": map[bool]string{true: "the farm's logged feed use", false: "a typical amount per head"}[n.Logged]})
		}
	}
	items := []any{}
	for _, o := range offers {
		if want != "" && !contains(o.Species, want) {
			continue
		}
		it := map[string]any{"species": o.Species, "brand": o.Brand, "product": o.Product, "kind": o.Kind, "pack": o.Pack, "pack_kg": o.PackKg,
			"price_per_pack": m.v(o.PriceMinor), "currency": o.Currency, "price_confirmed_on_page": o.PriceSeen, "price_on": o.PriceOn,
			"seller": o.Seller, "seller_type": o.SellerType, "place": o.Place, "contact": o.Contact, "distance_km": o.DistanceKm, "ingredients": o.Ingredients, "nutrition": o.Nutrition, "rating": o.Rating, "reviews": o.Reviews,
			"what_buyers_say": o.ReviewSummary, "why_it_suits": o.Why, "agents_pick": o.Pick, "chosen_by_farmer": o.ChosenAt != nil, "sources": o.Sources}
		if o.PerKgMinor > 0 {
			it["price_per_kg"] = m.v(o.PerKgMinor)
			if len(o.Species) == 1 && daily[o.Species[0]] > 0 {
				it["monthly_cost_for_the_animals"] = math.Round(m.v(o.PerKgMinor) * daily[o.Species[0]] * 30)
			}
		}
		if o.PrevPriceMinor > 0 && o.PrevPriceMinor != o.PriceMinor {
			it["previous_price_per_pack"] = m.v(o.PrevPriceMinor)
		}
		items = append(items, it)
	}
	out["feeds"] = items
	out["animals"] = list
	low, err := s.Farms.FeedRunningOut(ctx, f.ID)
	if err != nil {
		return err
	}
	soon := []any{}
	for _, r := range low {
		if want == "" || r.SpeciesID == want {
			soon = append(soon, map[string]any{"feed": r.Name, "species": r.SpeciesID, "left": r.OnHand, "unit": r.Unit, "use_per_day": r.AvgDailyUse,
				"runs_out_on": r.RunsOutOn, "alert": r.Headline(), "suggestion": r.SuggestionLine()})
		}
	}
	out["running_out_within_3_days"] = soon
	last, err := s.Farms.LastFeedRun(ctx, f.ID)
	if err != nil {
		return err
	}
	if last != nil {
		out["last_check"] = map[string]any{"status": last.Status, "started_at": last.StartedAt, "summary": last.Summary, "error": last.Error}
	} else {
		out["last_check"] = "never: the weekly price check needs the local agent"
	}
	return nil
}

func (s *Server) diseaseAlerts(ctx context.Context, f account.Farm, out map[string]any) error {
	alerts, err := s.Farms.DiseaseAlerts(ctx, f.ID, false)
	if err != nil {
		return err
	}
	out["alerts"] = alerts
	last, err := s.Farms.LastWatch(ctx, f.ID)
	if err != nil {
		return err
	}
	if last != nil {
		out["last_check"] = map[string]any{"status": last.Status, "started_at": last.StartedAt, "summary": last.Summary, "error": last.Error}
	} else {
		out["last_check"] = "never: outbreak checks need the local agent"
	}
	return nil
}

func (s *Server) buyers(ctx context.Context, f account.Farm, query string, out map[string]any) error {
	if !canSeeMoney(f) {
		return refuse("buyer details are for the farm's owner and managers")
	}
	list, err := s.Farms.Buyers(ctx, f.ID, query)
	if err != nil {
		return err
	}
	m := moneyFor(f)
	rows := []any{}
	for _, b := range list {
		bought := []any{}
		for i, x := range b.Bought {
			if i == 10 {
				break
			}
			row := map[string]any{"date": x.Date, "what": x.Type + " of " + x.Subject}
			if x.Count > 0 {
				row["count"] = x.Count
			}
			if x.PriceMinor > 0 {
				row["price"] = m.v(x.PriceMinor)
			}
			bought = append(bought, row)
		}
		rows = append(rows, map[string]any{"name": b.Name, "phone": b.Phone, "email": b.Email, "sales": b.Sales,
			"total_paid": m.v(b.TotalMinor), "last_sale": b.LastDate, "bought": bought})
	}
	out["buyers"] = rows
	out["currency"] = f.Currency
	if len(rows) == 0 {
		out["note"] = "no sales with a buyer's name recorded"
	}
	return nil
}

// apiary describes the beehives, or one hive's full record when hive names one.
func (s *Server) apiary(ctx context.Context, f account.Farm, hive string, out map[string]any) error {
	a, err := s.Farms.Apiary(ctx, f.ID)
	if err != nil {
		return err
	}
	m := moneyFor(f)
	hive = strings.ToLower(strings.TrimSpace(hive))
	rows := []any{}
	for _, h := range a.Hives {
		if hive != "" && strings.ToLower(h.Code) != hive && strings.ToLower(h.Name) != hive {
			continue
		}
		row := map[string]any{"code": h.Code, "name": h.Name, "bee": h.BeeName, "box": a.Boxes[h.BoxType], "site": h.Site, "status": h.Status,
			"colony_started_on": h.ColonyStartedOn, "colony_age_days": h.ColonyAgeDays, "queen_born_on": h.QueenBornOn, "queen_age_days": h.QueenAgeDays,
			"queen_mark": h.QueenMark, "requeen_due": h.RequeenDue, "last_inspection": h.LastInspection, "next_inspection": h.NextInspection,
			"strength": h.Strength, "swarm_risk": h.SwarmRisk, "honey_locked_until": h.HarvestLockTill, "honey_kg_by_year": h.HoneyKgByYear,
			"honey_kg_total": h.HoneyKgTotal, "wax_kg_total": h.WaxKgTotal, "split_from": h.ParentCode}
		if hive != "" {
			logs, err := s.Farms.ListHiveLogs(ctx, f.ID, h.ID)
			if err != nil {
				return err
			}
			if !canSeeMoney(f) {
				for i := range logs {
					delete(logs[i].Data, "cost_minor")
					delete(logs[i].Data, "price_minor")
				}
			}
			row["history"] = firstN(logs, 30)
		}
		rows = append(rows, row)
	}
	if hive != "" && len(rows) == 0 {
		return refuse("no hive called %s", hive)
	}
	out["hives"] = rows
	years := []any{}
	for _, y := range a.Years {
		row := map[string]any{"year": y.Year, "honey_kg": y.HoneyKg, "boxes_harvested": y.Boxes, "kg_per_box": y.KgPerBox}
		if canSeeMoney(f) {
			row["income"] = m.v(y.IncomeMinor)
		}
		years = append(years, row)
	}
	out["summary"] = map[string]any{"colonies_kept": a.Kept, "queenless": a.Queenless, "weak": a.Weak, "lost": a.Lost, "honey_kg_total": a.HoneyKgTotal, "by_year": years}
	if canSeeMoney(f) {
		out["money"] = map[string]any{"investment": m.v(a.SetupMinor), "running_costs": m.v(a.RunningMinor), "income": m.v(a.IncomeMinor),
			"profit_after_investment": m.v(a.ProfitMinor), "currency": f.Currency}
	}
	return nil
}

func (s *Server) compostFodder(ctx context.Context, f account.Farm, store string, out map[string]any) error {
	sum, err := s.Farms.Stores(ctx, f.ID)
	if err != nil {
		return err
	}
	store = strings.ToLower(strings.TrimSpace(store))
	rows := []any{}
	for _, st := range sum.Stores {
		if store != "" && strings.ToLower(st.Code) != store && strings.ToLower(st.Name) != store {
			continue
		}
		row := map[string]any{"code": st.Code, "name": st.Name, "kind": st.KindName, "made_from": st.Crop, "site": st.Site, "stage": st.Stage,
			"started_on": st.StartedOn, "ready_on": st.ReadyOn, "material_in_kg": st.InputKg, "made_kg": st.MadeKg, "used_kg": st.UsedKg,
			"sold_kg": st.SoldKg, "spoilt_kg": st.SpoiltKg, "left_kg": st.LeftKg, "use_per_day_kg": st.UsePerDayKg,
			"next_water": st.NextWater, "next_turn": st.NextTurn}
		if st.Group == "compost" {
			row["worms_kg"] = st.WormsKg
			delete(row, "use_per_day_kg")
		}
		if store != "" {
			logs, err := s.Farms.ListStoreLogs(ctx, f.ID, st.ID)
			if err != nil {
				return err
			}
			if !canSeeMoney(f) {
				for i := range logs {
					delete(logs[i].Data, "cost_minor")
					delete(logs[i].Data, "price_minor")
				}
			}
			row["history"] = firstN(logs, 30)
		}
		rows = append(rows, row)
	}
	if store != "" && len(rows) == 0 {
		return refuse("no compost heap or fodder store called %s", store)
	}
	out["stores"] = rows
	b := sum.Fodder
	out["fodder"] = map[string]any{"green_need_kg_per_day": b.GreenNeedKg, "dry_need_kg_per_day": b.DryNeedKg, "green_left_kg": b.GreenLeftKg,
		"dry_left_kg": b.DryLeftKg, "silage_still_fermenting_kg": b.GreenComing, "green_days_left": b.GreenDays, "dry_days_left": b.DryDays,
		"by_species": b.Needs, "note": b.Note}
	out["compost"] = map[string]any{"left_kg": b.CompostLeft, "heaps_making": b.CompostSoon, "heaps_ready_to_harvest": b.CompostReady}
	return nil
}

func (s *Server) growthTool(ctx context.Context, f account.Farm, tag string, out map[string]any) error {
	list, err := s.Farms.FarmGrowth(ctx, f.ID)
	if err != nil {
		return err
	}
	rows := []map[string]any{}
	for _, g := range list {
		if tag != "" && !strings.EqualFold(g.Tag, strings.TrimSpace(tag)) {
			continue
		}
		row := map[string]any{"tag": g.Tag, "label": g.Label, "species": g.SpeciesID, "head": g.Head, "age_days": g.AgeDays,
			"stage": g.Stage.Name, "feed_now": g.Stage.Feed, "kg_per_head_per_day": g.Stage.KgPerDay, "stage_since": g.StageSince,
			"stage_kg_per_head": g.StageKg, "cycle_kg_per_head": g.CycleKg, "care": g.Stage.Care}
		if g.InStage {
			row["age_days_note"] = "days in this stage (fish are counted from stocking or the last stage change)"
		}
		if g.FromStart {
			row["age_note"] = "no hatch date was recorded: age counted from the batch's start"
		}
		if g.Next != nil {
			row["next_stage"], row["next_on"], row["next_feed"], row["days_to_next"] = g.Next.Name, g.NextOn, g.Next.Feed, g.DaysToNext
		}
		rows = append(rows, row)
	}
	out["growth"] = rows
	out["note"] = catalog.GrowthNote()
	species := []string{}
	for _, g := range list {
		species = append(species, g.SpeciesID)
	}
	diy := []map[string]any{}
	for _, d := range catalog.DIYFeeds(species) {
		diy = append(diy, map[string]any{"name": d.Name, "needs": d.Space, "what": d.What, "first_harvest_days": d.StartDays, "yield": d.Yield, "how_to_grow": d.Grow, "feeding": d.Feeding, "care": d.Care, "sources": d.Sources})
	}
	out["grow_your_own_feed"] = diy
	return nil
}
