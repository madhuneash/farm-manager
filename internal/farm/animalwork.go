package farm

import (
	"context"
	"fmt"
	"math"
	"strings"
)

// Everyday work on one animal or flock that changes nothing else about it, and what such work, or a treatment, cost.

const maxPeople = 1000

var eventCosts = map[string]struct{ category, text string }{
	"labour": {"labour", "Labour for"}, "vet_visit": {"vet", "Vet visit for"},
	"treatment": {"medicine", "Medicine for"}, "vaccination": {"medicine", "Vaccination of"}, "deworming": {"medicine", "Deworming of"},
}

// work checks an entry of work, a disease seen or a treatment, and records its cost, if it has one, as money spent on the subject.
func (a *applier) work() error {
	for _, k := range []string{"people", "sick"} {
		if n := a.num(k); n < 0 || n != math.Trunc(n) || n > 1e6 || (k == "people" && n > maxPeople) {
			return Invalid("%s must be a whole number", map[string]string{"people": "how many people", "sick": "how many are sick"}[k])
		}
	}
	if a.e.Type == "illness" && strings.TrimSpace(a.str("illness")) == "" && strings.TrimSpace(a.str("notes")) == "" {
		return Invalid("enter the disease, or what you see")
	}
	cost := a.num("cost_minor")
	if cost < 0 || cost != math.Trunc(cost) {
		return Invalid("cost must be a whole number of minor units, and not negative")
	}
	of, ok := eventCosts[a.e.Type]
	if cost == 0 || !ok {
		return nil
	}
	text := of.text + " " + a.e.SubjectTag
	if what := firstOf(a.str("work"), a.str("product_name"), a.str("reason")); what != "" {
		text += ": " + clipRunes(what, 120)
	}
	m, err := a.s.insertMoney(a.ctx, a.tx, a.farmID, a.userID, MoneyEntry{Kind: "running", Category: of.category, AmountMinor: int64(cost), Currency: a.currency,
		Date: a.e.Date, Description: text, LinkType: a.e.SubjectType, LinkID: a.e.SubjectID, SourceEventID: &a.e.ID})
	if err != nil {
		return err
	}
	a.undo("money_id", m.ID)
	return nil
}

// FedEntry is feed given, as a line of the work log. Shared feed was logged for the whole species, not for this one.
type FedEntry struct {
	ID            string         `json:"id"`
	ItemID        string         `json:"item_id"`
	Type          string         `json:"type"` // always feed
	Date          string         `json:"date"`
	Data          map[string]any `json:"data"` // product, and kg, or qty with its unit when nobody knows what one weighs
	Notes         string         `json:"notes"`
	CreatedByName string         `json:"created_by_name"`
	Shared        bool           `json:"shared"`
}

// FeedGiven lists the feed logged for one animal or flock, and the latest logged for its whole species, newest first.
func (s *Store) FeedGiven(ctx context.Context, farmID, subjectType, subjectID, speciesID, since string) ([]FedEntry, error) {
	out := []FedEntry{}
	for _, of := range []struct {
		typ, id string
		limit   int
	}{{subjectType, subjectID, 1000}, {"species", speciesID, 60}} {
		shared := of.typ == "species"
		from := ""
		if shared {
			from = since // what the species ate before this one came is not its feed
		}
		rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.item_id, m.date, m.qty, m.note, i.name, i.unit, i.kg_per_unit, COALESCE(u.name,'')
			FROM stock_moves m JOIN stock_items i ON i.id=m.item_id LEFT JOIN users u ON u.id=m.created_by
			WHERE m.farm_id=? AND m.direction='out' AND i.kind='feed' AND m.link_type=? AND m.link_id=? AND m.date>=?
			ORDER BY m.date DESC, m.created_at DESC LIMIT ?`, farmID, of.typ, of.id, from, of.limit)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			e := FedEntry{Type: "feed", Shared: shared}
			var it StockItem
			var qty float64
			var name string
			if err := rows.Scan(&e.ID, &e.ItemID, &e.Date, &qty, &e.Notes, &name, &it.Unit, &it.KgPerUnit, &e.CreatedByName); err != nil {
				rows.Close()
				return nil, err
			}
			e.Data = map[string]any{"product": name}
			if kg := round2(qty * kgPer(it)); kg > 0 {
				e.Data["kg"] = kg
			} else {
				e.Data["qty"], e.Data["unit"] = roundStock(it, qty), it.Unit
			}
			out = append(out, e)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// PaidLabour lists labour paid for as a cost of one thing, without an entry of work.
func (s *Store) PaidLabour(ctx context.Context, farmID, linkType, linkID string) ([]MoneyEntry, error) {
	all, err := s.ListMoney(ctx, farmID, MoneyFilter{LinkType: linkType, LinkID: linkID})
	out := []MoneyEntry{}
	for _, m := range all {
		if m.Kind == "running" && m.Category == "labour" && m.VoidedAt == nil && (m.SourceEventID == nil || *m.SourceEventID == "") {
			out = append(out, m)
		}
	}
	return out, err
}

func plantCost(typ string) string {
	return map[string]string{"feed": "fertilizer", "labour": "labour", "pest": "crop_protection"}[typ]
}

// checkPlantWork checks the numbers of an entry on a house plant.
func checkPlantWork(typ string, data map[string]any) error {
	if n := num(data, "people"); n < 0 || n != math.Trunc(n) || n > maxPeople {
		return Invalid("how many people must be a whole number up to %d", maxPeople)
	}
	if num(data, "price_minor") < 0 || num(data, "qty") < 0 {
		return Invalid("amounts can't be negative")
	}
	if typ == "harvest" {
		if num(data, "qty") <= 0 {
			return Invalid("enter how many were picked")
		}
		if len(dataStr(data, "unit")) > 60 {
			return Invalid("the unit is too long")
		}
	}
	return nil
}

func plantMoneyText(typ, code string) string {
	return fmt.Sprintf("%s%s for %s", strings.ToUpper(typ[:1]), typ[1:], code)
}
