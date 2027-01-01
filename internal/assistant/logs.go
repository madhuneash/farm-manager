package assistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/geo"
)

// Adding and correcting entries takes two steps: add_log or edit_log shows what would be saved and saves nothing, and
// save_log saves it once the owner has said yes. There is no tool, and no argument, that deletes, cancels or empties one.

const (
	draftLife = 30 * time.Minute
	maxDrafts = 50
)

type draft struct {
	farm, user string
	at         time.Time
	said       *farm.Said // a new entry
	ref        string     // or a correction to this one
	change     farm.LogChange
	before     farm.LogEntry
	saved      bool
}

func logKinds() []string {
	out := []string{}
	for _, k := range farm.SaidKinds {
		if k.Kind != "reminder" { // it has its own tool
			out = append(out, k.Kind)
		}
	}
	return out
}

func init() {
	number := func(desc string) arg { return arg{kind: "number", max: 1_000_000_000, desc: desc} }
	day := arg{kind: "string", max: 10, desc: "today, yesterday, or a date as YYYY-MM-DD. Never in the future."}
	tools["add_log"] = tool{writes: true,
		desc: "Prepare a new entry for the farm's records when the owner says what was done, such as \"harvested 100 coconuts\", \"gave 5 kg of layer mash to the hill flock\", \"sprayed neem oil on the tomatoes\". " +
			"It saves nothing: it answers with the entry as it would be saved and a draft_id. Read the entry back to the owner in plain words, ask whether to save it, and call save_log only after they say yes. " +
			"Never guess a missing amount, medicine, price or which animal: ask. One call for each entry: a harvest and what its labour or transport cost are two or more entries, each about the same plot.",
		args: map[string]arg{
			"kind": {kind: "string", max: 12, enum: logKinds(), desc: "feed is feed given; feed_bought is feed added to the stock; mating includes insemination; compost is compost taken out; " +
				"turning is turning a compost bed; sale is animals sold (other sales are income); inspection is of a hive; note is a written note on one thing."},
			"about":   {kind: "string", max: 80, desc: "The one thing it is about: tag, code or name of an animal, flock, plot or its crop, hive, house plant or compost bed. For a cost or income give what it was for, such as the plot that was harvested, so it shows on that page. Leave out only for costs, income and feed of the whole farm."},
			"amount":  number("How much or how many, as the owner said it: feed, honey, compost and weights in kg, milk and water in litres, eggs, births, hatchings, deaths and sales as a number. For a flock's weight, one bird's."),
			"unit":    {kind: "string", max: 40, desc: "Only when it differs from that, or for a harvest: g, bag, nuts, bunches, tonnes, crates and so on. Without it a harvest is in the crop's usual unit."},
			"money":   number("Price or cost in the farm's currency, for harvest, sale, feed_bought, expense and income. Only if the owner said it."),
			"product": {kind: "string", max: 120, desc: "The feed's name; or the medicine, vaccine, fertilizer or spray."},
			"text":    {kind: "string", max: 500, desc: "What it was, in the owner's words: needed for expense, income and note."},
			"day":     day,
			"farm":    farmArg(),
		},
		req: []string{"kind"},
	}
	tools["logs"] = tool{
		desc: "What was recorded on the farm: harvests, feed, eggs, milk, weights, treatments, vaccinations, sales, deaths, watering, fertilizer, sprays, hive and compost work, costs, income and notes. " +
			"Newest first, each with its id, day, what it was on, amount, money and words. Use it for what was done and when, and to find the entry to correct before edit_log.",
		args: map[string]arg{
			"about": {kind: "string", max: 80, desc: "Only entries on things whose code, name or feed contains this, e.g. Lakshmi, PLT-02, layer mash."},
			"type":  {kind: "string", max: 30, desc: "Only entries of this type, as the answers name them, e.g. harvest, feed, production (eggs and milk), weigh, treatment, expense."},
			"days":  {kind: "int", min: 1, max: 3650, desc: "How many days back. Default 30."},
			"limit": {kind: "int", min: 1, max: 100, desc: "Default 30."},
			"farm":  farmArg(),
		},
	}
	tools["edit_log"] = tool{writes: true,
		desc: "Prepare a correction to one entry or open reminder when the owner says something was recorded wrongly. Find its id with logs or reminders first. " +
			"It saves nothing: it answers with the entry before and after, and a draft_id. Tell the owner both, ask whether to save it, and call save_log only after they say yes. " +
			"Entries can't be deleted with these tools; if the owner wants that, say that they can do it in the Farm Manager app.",
		args: map[string]arg{
			"id":      {kind: "string", max: 80, desc: "The entry's id from logs, such as event:... or plot:.... For a reminder, reminder: followed by its id from reminders."},
			"amount":  number("The right amount, in the entry's own unit."),
			"money":   number("The right money, in the farm's currency."),
			"product": {kind: "string", max: 120, desc: "The right medicine, fertilizer or spray."},
			"text":    {kind: "string", max: 500, desc: "The right words of the entry, note or reminder."},
			"about":   {kind: "string", max: 80, desc: "Only for a cost or income: what it was really for (tag, code, name or crop), or farm for the whole farm."},
			"day":     {kind: "string", max: 10, desc: "The right day: today, yesterday, tomorrow (reminders only), or a date as YYYY-MM-DD."},
			"farm":    farmArg(),
		},
		req: []string{"id"},
	}
	tools["save_log"] = tool{writes: true,
		desc: "Save the entry or correction that add_log or edit_log prepared. Only call it after the owner has seen it and said yes to it in their latest message.",
		args: map[string]arg{
			"draft_id": {kind: "string", max: 40, desc: "From add_log or edit_log. It works once, for 30 minutes."},
		},
		req: []string{"draft_id"},
	}
}

func (s *Server) day(farmID string, args map[string]any) string {
	d := strings.ToLower(str(args, "day"))
	if n, ok := map[string]int{"yesterday": -1, "today": 0, "tomorrow": 1}[d]; ok {
		return s.at(farmID).AddDate(0, 0, n).Format("2006-01-02")
	}
	return d
}

func amount(args map[string]any, k string) float64 {
	f, _ := args[k].(float64)
	return f
}

func plain(err error) error {
	if msg, ok := farm.InvalidMessage(err); ok {
		return refuse("%s", msg)
	}
	return err
}

func (s *Server) keepDraft(d draft) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	d.at = s.now()
	s.draftMu.Lock()
	defer s.draftMu.Unlock()
	if s.drafts == nil {
		s.drafts = map[string]*draft{}
	}
	oldest := ""
	for k, x := range s.drafts {
		if d.at.Sub(x.at) > draftLife {
			delete(s.drafts, k)
		} else if oldest == "" || x.at.Before(s.drafts[oldest].at) {
			oldest = k
		}
	}
	if len(s.drafts) >= maxDrafts {
		delete(s.drafts, oldest)
	}
	s.drafts[id] = &d
	return id
}

const askFirst = "Nothing is saved yet. Tell the owner this entry in plain words and ask whether to save it; call save_log only when they say yes."

// view is an entry as the assistant reads it, with money in the farm's currency.
func view(e farm.LogEntry, currency string) map[string]any {
	m := map[string]any{"id": e.ID, "day": e.Date, "type": e.Type}
	put := func(k string, v any, there bool) {
		if there {
			m[k] = v
		}
	}
	put("on", e.On, e.On != "")
	put("on", "the whole farm, not one plot or animal", e.WholeFarm)
	put("amount", e.Amount, e.Amount != 0)
	put("unit", e.Unit, e.Unit != "")
	put("money", major(e.AmountMinor, currency), e.AmountMinor != 0)
	put("product", e.Product, e.Product != "")
	put("text", e.Text, e.Text != "")
	put("details", e.Details, len(e.Details) > 0)
	return m
}

func major(minor int64, currency string) float64 {
	return float64(minor) / math.Pow10(geo.MinorDigits(currency))
}

func minor(v float64, currency string) int64 {
	return int64(math.Round(v * math.Pow10(geo.MinorDigits(currency))))
}

func (s *Server) addLog(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	u, err := s.owner(ctx)
	if err != nil {
		return err
	}
	d, err := s.Farms.DraftLog(ctx, f.ID, farm.LogParts{Kind: str(args, "kind"), About: str(args, "about"), Qty: amount(args, "amount"), Unit: str(args, "unit"),
		AmountMinor: minor(amount(args, "money"), f.Currency), Product: str(args, "product"), Text: str(args, "text"), Date: s.day(f.ID, args)})
	if err != nil {
		return plain(err)
	}
	e := farm.LogEntry{Date: d.Date, Type: d.Kind, On: d.SubjectName, Amount: d.Qty, Unit: d.Unit, AmountMinor: d.AmountMinor, Product: d.Product, Text: d.Text}
	if d.ItemName != "" {
		e.Product = d.ItemName
	}
	if e.Unit == "count" {
		e.Unit = ""
	}
	e.WholeFarm = d.SubjectID == "" && (d.Kind == "expense" || d.Kind == "income")
	v := view(e, f.Currency)
	delete(v, "id")
	if d.Unit != "kg" && d.UnitG > 0 {
		v["about_kg"] = math.Round(d.Qty*d.UnitG) / 1000
	}
	out["entry"], out["draft_id"], out["saved"], out["next"] = v, s.keepDraft(draft{farm: f.ID, user: u.ID, said: &d}), false, askFirst
	return nil
}

func (s *Server) logs(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	list, err := s.Farms.Logbook(ctx, f.ID, farm.LogFilter{About: str(args, "about"), Type: str(args, "type"), From: s.at(f.ID).AddDate(0, 0, -num(args, "days", 30)).Format("2006-01-02")})
	if err != nil {
		return plain(err)
	}
	kept := []map[string]any{}
	for _, e := range firstN(list, num(args, "limit", 30)) {
		kept = append(kept, view(e, f.Currency))
	}
	out["entries"], out["found"] = kept, len(list)
	return nil
}

func (s *Server) editLog(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	u, err := s.owner(ctx)
	if err != nil {
		return err
	}
	for _, k := range []string{"amount", "money"} { // nothing is taken out by setting it to nothing
		if v, given := args[k]; given && v == 0.0 {
			return refuse("%s can't be set to nothing; the owner can delete an entry in the Farm Manager app", k)
		}
	}
	ch := farm.LogChange{Date: s.day(f.ID, args), Amount: amount(args, "amount"), AmountMinor: minor(amount(args, "money"), f.Currency), Product: str(args, "product"), Text: str(args, "text"), About: str(args, "about")}
	ref := str(args, "id")
	before, after, err := s.Farms.CorrectLog(ctx, f.ID, u.ID, f.Currency, ref, ch, false)
	if err != nil {
		return plain(err)
	}
	out["before"], out["after"] = view(before, f.Currency), view(after, f.Currency)
	out["draft_id"], out["saved"], out["next"] = s.keepDraft(draft{farm: f.ID, user: u.ID, ref: ref, change: ch, before: before}), false, askFirst
	return nil
}

func (s *Server) saveLog(ctx context.Context, args map[string]any, out map[string]any) error {
	u, err := s.owner(ctx)
	if err != nil {
		return err
	}
	s.draftMu.Lock() // held while saving, so a repeated call can't save twice
	defer s.draftMu.Unlock()
	d := s.drafts[str(args, "draft_id")]
	if d == nil || d.user != u.ID || s.now().Sub(d.at) > draftLife {
		return refuse("that draft is gone: prepare the entry again and ask the owner")
	}
	if d.saved {
		out["saved"], out["already_saved"] = true, true
		return nil
	}
	farms, err := s.Accounts.Farms(ctx, u.ID)
	if err != nil {
		return err
	}
	for _, f := range farms {
		if f.ID != d.farm {
			continue
		}
		if d.said != nil {
			err = s.Farms.SaveSaid(ctx, f.ID, u.ID, f.Currency, *d.said)
		} else {
			var now farm.LogEntry
			if now, _, err = s.Farms.CorrectLog(ctx, f.ID, u.ID, f.Currency, d.ref, d.change, false); err == nil {
				if now.Date != d.before.Date || now.Amount != d.before.Amount || now.AmountMinor != d.before.AmountMinor || now.Product != d.before.Product || now.Text != d.before.Text || now.On != d.before.On {
					return refuse("that entry was changed meanwhile: look it up again and ask the owner")
				}
				_, _, err = s.Farms.CorrectLog(ctx, f.ID, u.ID, f.Currency, d.ref, d.change, true)
			}
		}
		if err != nil {
			return plain(err)
		}
		d.saved = true
		out["saved"], out["farm"] = true, f.Name
		return nil
	}
	return refuse("that farm is no longer there")
}
